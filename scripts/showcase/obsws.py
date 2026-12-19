#!/usr/bin/env python3
"""Minimal obs-websocket 5 client, Python standard library only.

Used by the showcase script to start and stop OBS recordings for the README
media. OBS 28+ ships obs-websocket; enable it in Tools -> WebSocket Server
Settings. The password comes from --password-file or $OBS_WS_PASSWORD and is
never printed.

    obsws.py [--host H] [--port P] [--password-file F] <RequestType> [json-request-data]

Prints the response data as JSON. A request OBS rejects exits 1 with its comment.
"""

import argparse
import base64
import hashlib
import json
import os
import socket
import struct
import sys

_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
_OP_HELLO, _OP_IDENTIFY, _OP_IDENTIFIED, _OP_REQUEST, _OP_RESPONSE = 0, 1, 2, 6, 7


class AuthError(Exception):
    """OBS rejected the password."""


class RequestError(Exception):
    """OBS answered a request with a non-success status."""


def auth_string(password, salt, challenge):
    """The obs-websocket 5 authentication string for Identify."""
    secret = base64.b64encode(hashlib.sha256((password + salt).encode()).digest())
    return base64.b64encode(hashlib.sha256(secret + challenge.encode()).digest()).decode()


class Client:
    """One authenticated connection; use as a context manager."""

    def __init__(self, host, port, password, timeout=10.0):
        self.host, self.port, self.password, self.timeout = host, port, password, timeout
        self.sock = None
        self._next_id = 0

    def __enter__(self):
        self.connect()
        return self

    def __exit__(self, *exc):
        self.close()

    def connect(self):
        self.sock = socket.create_connection((self.host, self.port), timeout=self.timeout)
        try:
            self._handshake()
            hello = self._recv_json()
            if hello.get("op") != _OP_HELLO:
                raise ConnectionError("expected Hello, got op %r" % hello.get("op"))
            identify = {"rpcVersion": 1, "eventSubscriptions": 0}
            auth = hello["d"].get("authentication")
            if auth:
                if not self.password:
                    raise AuthError("OBS requires a password (--password-file or $OBS_WS_PASSWORD)")
                identify["authentication"] = auth_string(self.password, auth["salt"], auth["challenge"])
            self._send_json({"op": _OP_IDENTIFY, "d": identify})
            try:
                ident = self._recv_json()
            except _Closed as closed:
                if closed.code == 4009:
                    raise AuthError("OBS rejected the password") from None
                raise ConnectionError("OBS closed the connection (code %s)" % closed.code) from None
            if ident.get("op") != _OP_IDENTIFIED:
                raise ConnectionError("expected Identified, got op %r" % ident.get("op"))
        except BaseException:
            self.close()
            raise

    def request(self, request_type, data=None):
        """Sends one request and returns its responseData (or {})."""
        self._next_id += 1
        rid = str(self._next_id)
        d = {"requestType": request_type, "requestId": rid}
        if data is not None:
            d["requestData"] = data
        self._send_json({"op": _OP_REQUEST, "d": d})
        while True:
            msg = self._recv_json()
            if msg.get("op") == _OP_RESPONSE and msg["d"].get("requestId") == rid:
                break
        status = msg["d"]["requestStatus"]
        if not status.get("result"):
            raise RequestError("%s failed (%s): %s" % (request_type, status.get("code"), status.get("comment", "")))
        return msg["d"].get("responseData") or {}

    def close(self):
        if self.sock is None:
            return
        try:
            self._send_frame(0x8, struct.pack(">H", 1000))
        except OSError:
            pass
        self.sock.close()
        self.sock = None

    # --- RFC 6455, client side ---

    def _handshake(self):
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall((
            "GET / HTTP/1.1\r\nHost: %s:%d\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
            "Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n"
            "Sec-WebSocket-Protocol: obswebsocket.json\r\n\r\n" % (self.host, self.port, key)
        ).encode())
        head = b""
        while b"\r\n\r\n" not in head:
            chunk = self.sock.recv(1024)
            if not chunk:
                raise ConnectionError("connection closed during the WebSocket handshake")
            head += chunk
        head, self._buf = head.split(b"\r\n\r\n", 1)
        lines = head.decode("latin-1").split("\r\n")
        if " 101 " not in lines[0] + " ":
            raise ConnectionError("WebSocket upgrade refused: %s" % lines[0])
        want = base64.b64encode(hashlib.sha1((key + _GUID).encode()).digest()).decode()
        headers = {l.split(":", 1)[0].strip().lower(): l.split(":", 1)[1].strip() for l in lines[1:] if ":" in l}
        if headers.get("sec-websocket-accept") != want:
            raise ConnectionError("bad Sec-WebSocket-Accept")

    def _read(self, n):
        while len(self._buf) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise ConnectionError("connection closed")
            self._buf += chunk
        data, self._buf = self._buf[:n], self._buf[n:]
        return data

    def _send_frame(self, opcode, payload):
        n = len(payload)
        if n < 126:
            header = struct.pack(">BB", 0x80 | opcode, 0x80 | n)
        elif n < 65536:
            header = struct.pack(">BBH", 0x80 | opcode, 0x80 | 126, n)
        else:
            header = struct.pack(">BBQ", 0x80 | opcode, 0x80 | 127, n)
        mask = os.urandom(4)
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
        self.sock.sendall(header + mask + masked)

    def _send_json(self, obj):
        self._send_frame(0x1, json.dumps(obj).encode())

    def _recv_message(self):
        """Returns one complete text message, answering pings on the way."""
        parts = []
        while True:
            b0, b1 = self._read(2)
            opcode, fin = b0 & 0x0F, b0 & 0x80
            n = b1 & 0x7F
            if n == 126:
                n = struct.unpack(">H", self._read(2))[0]
            elif n == 127:
                n = struct.unpack(">Q", self._read(8))[0]
            mask = self._read(4) if b1 & 0x80 else None
            payload = self._read(n)
            if mask:
                payload = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
            if opcode == 0x8:
                code = struct.unpack(">H", payload[:2])[0] if len(payload) >= 2 else None
                raise _Closed(code)
            if opcode == 0x9:
                self._send_frame(0xA, payload)
                continue
            if opcode == 0xA:
                continue
            parts.append(payload)
            if fin:
                return b"".join(parts)

    def _recv_json(self):
        return json.loads(self._recv_message())


class _Closed(Exception):
    def __init__(self, code):
        super().__init__("closed: %s" % code)
        self.code = code


def main(argv=None, environ=None):
    environ = os.environ if environ is None else environ
    p = argparse.ArgumentParser(prog="obsws.py", description="Send one request to OBS over obs-websocket 5.")
    p.add_argument("--host", default="127.0.0.1")
    p.add_argument("--port", type=int, default=4455)
    p.add_argument("--password-file", help="file holding the obs-websocket password (default: $OBS_WS_PASSWORD)")
    p.add_argument("request_type", help="e.g. GetVersion, StartRecord, StopRecord")
    p.add_argument("request_data", nargs="?", help="request data as a JSON object")
    args = p.parse_args(argv)

    password = environ.get("OBS_WS_PASSWORD", "")
    if args.password_file:
        with open(args.password_file, encoding="utf-8") as f:
            password = f.read().strip()
    data = json.loads(args.request_data) if args.request_data else None
    try:
        with Client(args.host, args.port, password) as c:
            resp = c.request(args.request_type, data)
    except (AuthError, RequestError) as exc:
        print("obsws: %s" % exc, file=sys.stderr)
        return 1
    except OSError as exc:
        print("obsws: cannot reach OBS at %s:%d: %s (is the WebSocket server enabled?)" % (args.host, args.port, exc),
              file=sys.stderr)
        return 2
    print(json.dumps(resp, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
