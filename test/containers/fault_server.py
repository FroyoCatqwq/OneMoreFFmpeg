"""Fault-injection HTTP server run inside a testcontainers-go container.

Simulates real network/server fault modes against the compiled one-more-ffmpeg CLI:
- /healthz        -> 200 ok
- /ok/ffmpeg.zip  -> 200 full payload (supports HTTP Range)
- /redirect-301   -> 301 permanent redirect to /ok/ffmpeg.zip
- /redirect-302   -> 302 temporary redirect to /ok/ffmpeg.zip
- /not-found      -> 404 Not Found
- /drop-once      -> 1st request drops TCP mid-stream; Range retry returns remainder
- /incomplete     -> always declares full Content-Length and drops connection halfway
- /corrupt        -> 200 payload with corrupted bytes (triggers SHA-256 mismatch)
- /crash          -> abruptly exits/closes socket without HTTP response
"""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
import socket
import sys
import threading

PAYLOAD = (b"OneMoreFFmpeg-Container-Fault-Payload-" * 4096)  # ~152 KiB
CORRUPT = b"CORRUPTED-" + PAYLOAD[10:]
LOCK = threading.Lock()
DROP_COUNT = {"drop-once": 0}


class FaultHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):
        sys.stderr.write(f"[fault-server] {self.address_string()} - {fmt % args}\n")
        sys.stderr.flush()

    def _send_bytes(self, data: bytes, status: int = 200, extra_headers=None):
        self.send_response(status)
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Accept-Ranges", "bytes")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Connection", "close")
        if extra_headers:
            for k, v in extra_headers.items():
                self.send_header(k, v)
        self.end_headers()
        self.wfile.write(data)
        self.wfile.flush()

    def _serve_range_or_full(self, data: bytes):
        rng = self.headers.get("Range", "")
        if rng.startswith("bytes="):
            spec = rng[len("bytes="):].strip()
            start_s, _, end_s = spec.partition("-")
            start = int(start_s) if start_s else 0
            end = int(end_s) if end_s else len(data) - 1
            if start >= len(data) or start > end:
                self.send_response(416)
                self.send_header("Content-Range", f"bytes */{len(data)}")
                self.send_header("Content-Length", "0")
                self.send_header("Connection", "close")
                self.end_headers()
                return
            chunk = data[start : end + 1]
            self._send_bytes(
                chunk,
                status=206,
                extra_headers={"Content-Range": f"bytes {start}-{end}/{len(data)}"},
            )
            return
        self._send_bytes(data, status=200)

    def do_GET(self):
        path = self.path.split("?", 1)[0]
        if path == "/healthz":
            self._send_bytes(b"ok\n", status=200)
            return
        if path == "/ok/ffmpeg.zip":
            self._serve_range_or_full(PAYLOAD)
            return
        if path == "/redirect-301":
            self.send_response(301)
            self.send_header("Location", "/ok/ffmpeg.zip")
            self.send_header("Content-Length", "0")
            self.send_header("Connection", "close")
            self.end_headers()
            return
        if path == "/redirect-302":
            self.send_response(302)
            self.send_header("Location", "/ok/ffmpeg.zip")
            self.send_header("Content-Length", "0")
            self.send_header("Connection", "close")
            self.end_headers()
            return
        if path == "/not-found":
            self._send_bytes(b"not found\n", status=404)
            return
        if path == "/corrupt":
            self._send_bytes(CORRUPT, status=200)
            return
        if path == "/drop-once":
            with LOCK:
                DROP_COUNT["drop-once"] += 1
                attempt = DROP_COUNT["drop-once"]
            if attempt == 1 and not self.headers.get("Range"):
                self._write_truncated(PAYLOAD, len(PAYLOAD) // 3)
                return
            self._serve_range_or_full(PAYLOAD)
            return
        if path == "/incomplete":
            self._write_truncated(PAYLOAD, len(PAYLOAD) // 4)
            return
        if path == "/crash":
            # Close raw TCP socket abruptly without sending any HTTP status line,
            # then terminate if requested via ?exit=1.
            self.connection.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, b"\x01\x00\x00\x00\x00\x00\x00\x00")
            self.connection.close()
            if "exit=1" in self.path:
                os._exit(137)
            return
        self._send_bytes(b"unknown route\n", status=404)

    def _write_truncated(self, data: bytes, cut: int):
        self.send_response(200)
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Accept-Ranges", "bytes")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(data[:cut])
        self.wfile.flush()
        self.close_connection = True


if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8080"))
    server = ThreadingHTTPServer(("0.0.0.0", port), FaultHandler)
    sys.stderr.write(f"[fault-server] listening on :{port}\n")
    sys.stderr.flush()
    server.serve_forever()
