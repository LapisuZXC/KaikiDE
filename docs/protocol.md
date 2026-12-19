# The `kaiki.sock` contract (`internal/protocol` + `internal/platform/ipc`)

Implements [ADR-0002](adr/0002-ipc-ndjson-jsonrpc.md): a single versioned NDJSON seam between `kaikid`, `kaiki`, streaming Waybar modules, and the Quickshell `pretty` UI ([ADR-0006](adr/0006-quickshell-pretty-ui-and-templates.md)).

## Interaction

```mermaid
sequenceDiagram
  participant C as Client (kaiki / Waybar / Quickshell)
  participant S as ipc.Server ($XDG_RUNTIME_DIR/kaiki.sock)
  C->>S: {"jsonrpc":"2.0","id":1,"method":"v1/ping"}\n
  S-->>C: {"jsonrpc":"2.0","id":1,"result":{"version":"...","protocol_version":"1.0"}}\n
  C->>S: {"jsonrpc":"2.0","id":2,"method":"v1/subscribe","params":{"topics":["pomodoro"]}}\n
  S-->>C: {"jsonrpc":"2.0","id":2,"result":{"topics":["pomodoro"]}}\n
  S--)C: {"jsonrpc":"2.0","method":"v1/event","params":{"topic":"pomodoro","type":"tick","data":{...}}}\n
```

## Guarantees and invariants

- **Socket permissions and protection:** `$XDG_RUNTIME_DIR/kaiki.sock` is created with mode `0600`. Before removing an old file, the server checks that it is a Unix socket and tries to `Dial` it (`200ms`): a live instance yields `ErrAlreadyRunning`, a dead stale socket is removed safely, and a regular file or symlink is never touched.
- **OOM protection:** each NDJSON line is capped at `MaxLineBytes` (`1 MiB`). On overflow the server responds with `-32600` (`InvalidRequest`) and closes that connection without affecting other clients.
- **Non-blocking pub-sub:** each connection has its own writer goroutine and a bounded buffer (32 events). When a slow subscriber's buffer overflows, the event is dropped (`DroppedEvents()`), so a stuck client never blocks `kaikid` or other subscribers.
- **Compatibility control:** JSON schemas (`internal/protocol/schemas/v1/`) and golden fixtures (`internal/protocol/testdata/*.golden.json`) pin the envelope format and `WaybarPayload` for clients in other languages.
- **Manual debugging with `socat`:**
  ```bash
  printf '{"jsonrpc":"2.0","id":1,"method":"v1/ping"}\n' | socat - UNIX-CONNECT:"$XDG_RUNTIME_DIR/kaiki.sock"
  ```
