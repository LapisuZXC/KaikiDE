"""Tests for obsws.py against a fake obs-websocket v5 server (stdlib only)."""

import base64
import hashlib
import io
import json
import os
import socket
import struct
import sys
import threading
import unittest
from contextlib import redirect_stderr, redirect_stdout

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import obsws  # noqa: E402

GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
PASSWORD = "secret-pw"
SALT = "c2FsdA=="
CHALLENGE = "Y2hhbGxlbmdl"


def expected_auth(password):
    secret = base64.b64encode(hashlib.sha256((password + SALT).encode()).digest())
    return base64.b64encode(hashlib.sha256(secret + CHALLENGE.encode()).digest()).decode()


def read_exact(conn, n):
    buf = b""
    while len(buf) < n:
        chunk = conn.recv(n - len(buf))
        if not chunk:
            raise ConnectionError("closed")
        buf += chunk
    return buf


def recv_frame(conn):
    """Reads one client frame; clients must mask (RFC 6455 5.3)."""
    b0, b1 = read_exact(conn, 2)
    if not b1 & 0x80:
        raise AssertionError("client frame not masked")
    length = b1 & 0x7F
    if length == 126:
        length = struct.unpack(">H", read_exact(conn, 2))[0]
    elif length == 127:
        length = struct.unpack(">Q", read_exact(conn, 8))[0]
    mask = read_exact(conn, 4)
    data = bytes(c ^ mask[i % 4] for i, c in enumerate(read_exact(conn, length)))
    return b0 & 0x0F, data


def send_text(conn, obj, fragment=False):
    data = json.dumps(obj).encode()
    parts = [data[: len(data) // 2], data[len(data) // 2 :]] if fragment else [data]
    for i, part in enumerate(parts):
        opcode = 0x1 if i == 0 else 0x0
        fin = 0x80 if i == len(parts) - 1 else 0
        n = len(part)
        if n < 126:
            header = struct.pack(">BB", fin | opcode, n)
        elif n < 65536:
            header = struct.pack(">BBH", fin | opcode, 126, n)
        else:
            header = struct.pack(">BBQ", fin | opcode, 127, n)
        conn.sendall(header + part)


class FakeOBS:
    """Accepts one connection and answers like obs-websocket 5."""

    def __init__(self, password=PASSWORD, big_response=False):
        self.password = password
        self.big_response = big_response
        self.sock = socket.socket()
        self.sock.bind(("127.0.0.1", 0))
        self.sock.listen(1)
        self.port = self.sock.getsockname()[1]
        self.identify = None
        self.requests = []
        self.error = None
        self.thread = threading.Thread(target=self._serve, daemon=True)
        self.thread.start()

    def _serve(self):
        try:
            conn, _ = self.sock.accept()
            with conn:
                self._session(conn)
        except Exception as exc:  # surfaced by the test via self.error
            self.error = exc
        finally:
            self.sock.close()

    def _session(self, conn):
        head = b""
        while b"\r\n\r\n" not in head:
            head += conn.recv(1024)
        key = [l.split(":", 1)[1].strip() for l in head.decode().split("\r\n") if l.lower().startswith("sec-websocket-key")][0]
        accept = base64.b64encode(hashlib.sha1((key + GUID).encode()).digest()).decode()
        conn.sendall(
            ("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
             "Sec-WebSocket-Accept: %s\r\nSec-WebSocket-Protocol: obswebsocket.json\r\n\r\n" % accept).encode()
        )
        send_text(conn, {"op": 0, "d": {"obsWebSocketVersion": "5.5.0", "rpcVersion": 1,
                                         "authentication": {"challenge": CHALLENGE, "salt": SALT}}})
        _, data = recv_frame(conn)
        self.identify = json.loads(data)
        if self.identify["d"].get("authentication") != expected_auth(self.password):
            # obs-websocket closes with 4009 AuthenticationFailed.
            conn.sendall(struct.pack(">BBH", 0x88, 2, 4009))
            return
        send_text(conn, {"op": 2, "d": {"negotiatedRpcVersion": 1}})
        while True:
            opcode, data = recv_frame(conn)
            if opcode == 0x8:
                return
            req = json.loads(data)
            self.requests.append(req)
            d = req["d"]
            if d["requestType"] == "StopRecord":
                status = {"result": True, "code": 100}
                payload = {"outputPath": "/videos/take.mkv", "pad": "x" * (70000 if self.big_response else 0)}
            else:
                status = {"result": False, "code": 501, "comment": "Not recording"}
                payload = None
            resp = {"op": 7, "d": {"requestType": d["requestType"], "requestId": d["requestId"], "requestStatus": status}}
            if payload is not None:
                resp["d"]["responseData"] = payload
            send_text(conn, resp, fragment=True)


class ObsWSTest(unittest.TestCase):
    def test_auth_matches_obs_websocket_v5(self):
        self.assertEqual(obsws.auth_string(PASSWORD, SALT, CHALLENGE), expected_auth(PASSWORD))

    def test_request_round_trip(self):
        srv = FakeOBS(big_response=True)
        with obsws.Client("127.0.0.1", srv.port, PASSWORD) as c:
            data = c.request("StopRecord")
        srv.thread.join(2)
        self.assertIsNone(srv.error)
        self.assertEqual(data["outputPath"], "/videos/take.mkv")
        self.assertEqual(srv.identify["op"], 1)
        self.assertEqual(srv.identify["d"]["rpcVersion"], 1)
        self.assertEqual(srv.requests[0]["op"], 6)

    def test_failed_request_raises_with_comment(self):
        srv = FakeOBS()
        with obsws.Client("127.0.0.1", srv.port, PASSWORD) as c:
            with self.assertRaisesRegex(obsws.RequestError, "Not recording"):
                c.request("StartRecord", {"x": 1})
        srv.thread.join(2)
        self.assertEqual(srv.requests[0]["d"]["requestData"], {"x": 1})

    def test_wrong_password_is_an_auth_error(self):
        srv = FakeOBS()
        with self.assertRaises(obsws.AuthError):
            obsws.Client("127.0.0.1", srv.port, "wrong").connect()

    def test_cli_prints_response_and_never_the_password(self):
        srv = FakeOBS()
        out, err = io.StringIO(), io.StringIO()
        env = {"OBS_WS_PASSWORD": PASSWORD}
        with redirect_stdout(out), redirect_stderr(err):
            code = obsws.main(["--port", str(srv.port), "StopRecord"], env)
        self.assertEqual(code, 0, err.getvalue())
        self.assertEqual(json.loads(out.getvalue())["outputPath"], "/videos/take.mkv")
        self.assertNotIn(PASSWORD, out.getvalue() + err.getvalue())

    def test_cli_failed_request_exits_1(self):
        srv = FakeOBS()
        err = io.StringIO()
        with redirect_stdout(io.StringIO()), redirect_stderr(err):
            code = obsws.main(["--port", str(srv.port), "StartRecord"], {"OBS_WS_PASSWORD": PASSWORD})
        self.assertEqual(code, 1)
        self.assertIn("Not recording", err.getvalue())


if __name__ == "__main__":
    unittest.main()
