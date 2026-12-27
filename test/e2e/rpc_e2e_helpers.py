"""Shared Connect-RPC v2 subprocess lifecycle and framing helpers for E2E and stress suites."""
from __future__ import annotations

import json
import os
import struct
import subprocess
import time
from collections.abc import Iterator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

import cbor2

CONNECT_SVC = "/omf.v2.Service"
CONNECT_UNARY_HEADERS = {"Content-Type": "application/json", "Connect-Protocol-Version": "1"}
CONNECT_STREAM_HEADERS = {"Content-Type": "application/connect+json", "Connect-Protocol-Version": "1"}
CONNECT_CBOR_UNARY_HEADERS = {"Content-Type": "application/cbor", "Connect-Protocol-Version": "1"}
CONNECT_CBOR_STREAM_HEADERS = {"Content-Type": "application/connect+cbor", "Connect-Protocol-Version": "1"}


def parse_json(stdout: str) -> dict[str, Any]:
    return json.loads(stdout.strip())


def parse_ndjson(stdout: str) -> list[dict[str, Any]]:
    return [json.loads(line) for line in stdout.splitlines() if line.strip()]


def encode_connect_envelope(payload: dict[str, Any]) -> bytes:
    """Encode a single uncompressed Connect-RPC streaming envelope frame."""
    raw = json.dumps(payload, separators=(",", ":")).encode("utf-8")
    return struct.pack(">BI", 0, len(raw)) + raw


def decode_connect_stream_frames(raw: bytes) -> list[dict[str, Any]]:
    """Decode Connect-RPC server-stream envelopes into inner contractv2 JSON frames."""
    frames: list[dict[str, Any]] = []
    pos = 0
    total = len(raw)
    while pos + 5 <= total:
        flags, length = struct.unpack(">BI", raw[pos : pos + 5])
        pos += 5
        chunk = raw[pos : pos + length]
        pos += length
        if flags & 0x02:
            # End-of-stream metadata envelope.
            continue
        msg = json.loads(chunk.decode("utf-8"))
        frame = msg.get("frame")
        if isinstance(frame, dict):
            frames.append(frame)
    return frames


def encode_connect_cbor_envelope(payload: dict[str, Any]) -> bytes:
    """Encode a single uncompressed Connect-RPC CBOR streaming envelope frame."""
    raw = cbor2.dumps(payload)
    return struct.pack(">BI", 0, len(raw)) + raw


def decode_connect_cbor_stream_frames(raw: bytes) -> list[dict[str, Any]]:
    """Decode Connect-RPC CBOR server-stream envelopes into native CBOR dicts (never bstr)."""
    frames: list[dict[str, Any]] = []
    pos = 0
    total = len(raw)
    while pos + 5 <= total:
        flags, length = struct.unpack(">BI", raw[pos : pos + 5])
        pos += 5
        chunk = raw[pos : pos + length]
        pos += length
        if flags & 0x02:
            continue
        msg = cbor2.loads(chunk)
        assert isinstance(msg, dict), f"expected CBOR dict envelope, got {type(msg)}"
        frame = msg.get("frame")
        assert not isinstance(frame, (bytes, bytearray)), "CBOR stream frame must be native map, not bstr"
        assert isinstance(frame, dict), f"expected native CBOR dict frame, got {type(frame)}"
        frames.append(frame)
    return frames


def run_cli(binary: Path, args: list[str], env: dict[str, str], timeout: float = 30.0) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [str(binary), *args],
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        timeout=timeout,
    )


def wait_ready_file(path: Path, proc: subprocess.Popen[str], timeout: float = 8.0) -> dict[str, Any]:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if proc.poll() is not None:
            out, err = proc.communicate(timeout=2)
            raise AssertionError(f"serve exited early rc={proc.returncode}\nstdout={out}\nstderr={err}")
        if path.exists():
            raw = path.read_text(encoding="utf-8").strip()
            if raw:
                try:
                    data = json.loads(raw)
                    if data.get("endpoint"):
                        return data
                except json.JSONDecodeError:
                    pass
        time.sleep(0.05)
    proc.terminate()
    out, err = proc.communicate(timeout=3)
    raise AssertionError(f"timed out waiting for ready file {path}\nstdout={out}\nstderr={err}")


def stop_server(proc: subprocess.Popen[str]) -> tuple[str, str]:
    if proc.poll() is None:
        proc.terminate()
        try:
            return proc.communicate(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            return proc.communicate(timeout=3)
    return proc.communicate(timeout=2)


@contextmanager
def running_rpc_server(
    binary: Path,
    tmp_path: Path,
    *,
    listen: str = "http://127.0.0.1:0",
    insecure_http: bool = True,
    extra_args: list[str] | None = None,
    max_concurrent: int = 8,
    ready_name: str = "ready.json",
    home_dir: Path | None = None,
    env: dict[str, str] | None = None,
) -> Iterator[tuple[dict[str, Any], subprocess.Popen[str], dict[str, str]]]:
    home = home_dir or (tmp_path / "omf-home")
    home.mkdir(parents=True, exist_ok=True)
    proc_env = env.copy() if env is not None else os.environ.copy()
    proc_env.setdefault("ONE_MORE_FFMPEG_HOME", str(home))
    ready_file = tmp_path / ready_name

    cmd = [
        str(binary),
        "serve",
        "--listen",
        listen,
        "--max-concurrent",
        str(max_concurrent),
        "--ready-file",
        str(ready_file),
    ]
    if insecure_http:
        cmd.append("--insecure-http")
    if extra_args:
        cmd.extend(extra_args)

    proc = subprocess.Popen(
        cmd,
        env=proc_env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
    )
    try:
        info = wait_ready_file(ready_file, proc)
        yield info, proc, proc_env
    finally:
        stop_server(proc)
