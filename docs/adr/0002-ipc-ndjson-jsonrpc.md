# ADR-0002: Main seam `kaiki.sock` — versioned NDJSON (JSON-RPC 2.0 + subscriptions)

- **Status:** Accepted (2026-12-10)

## Context

`kaikid` serves four kinds of clients: the CLI/TUI (`kaiki`), the Quickshell QML shell (originally a Go `kaiki-ui`, see [ADR-0006](0006-quickshell-pretty-ui-and-templates.md)), streaming Waybar modules (without a fork/exec on every Pomodoro tick), and manual debugging by a developer. One stable seam without heavy infrastructure is needed.

## Decision

The only way to talk to `kaikid` is the Unix domain socket `$XDG_RUNTIME_DIR/kaiki.sock` with **NDJSON** framing (one JSON message per `\n`-terminated line):

- **Requests and responses:** standard **JSON-RPC 2.0** (`jsonrpc: "2.0"`, `id`, `method`, `params` / `result` / `error`), with the protocol version in the method prefix (`v1/...`).
- **Streaming subscriptions:** the client sends `subscribe` with a topic filter (`theme`, `pomodoro`, `calendar`, `assets`, `anim`, `overlay`) and receives JSON-RPC notifications (no `id`) on the same connection. Waybar gets a streaming adapter without fork/exec.
- **Contract control:** the `internal/protocol` package owns the Go types, JSON schemas, and golden serialization tests.

## Rejected alternatives

- **Protobuf / gRPC over UDS:** needs `protoc`/`buf`, grows binaries and memory, cannot be read by eye through `socat`, and is awkward for Waybar.
- **OpenRPC / JSON Schema code generation from day one:** an unnecessary generator for a handful of in-repo clients; the JSON schemas are already in place for any other client.

## Consequences

- **Plus:** no external Go dependencies (`encoding/json`), a trivial Rust implementation (`serde_json`), one-command debugging with `socat`, direct Waybar connection.
- **Cost:** backward compatibility is kept by golden tests and review discipline in `internal/protocol`.
