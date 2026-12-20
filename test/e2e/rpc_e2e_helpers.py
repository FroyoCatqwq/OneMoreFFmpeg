"""Shared RPC subprocess lifecycle and parsing helpers for E2E and stress suites."""
from __future__ import annotations

import json
import os
import subprocess
import time
from collections.abc import Iterator
from contextlib import contextmanager
from pathlib import Path
from typing import Any


def parse_json(stdout: str) -> dict[str, Any]:
    return json.loads(stdout.strip())


def parse_ndjson(stdout: str) -> list[dict[str, Any]]:
    return [json.loads(line) for line in stdout.splitlines() if line.strip()]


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
    max_concurrent: int = 8,
    ready_name: str = "ready.json",
    home_dir: Path | None = None,
) -> Iterator[tuple[dict[str, Any], subprocess.Popen[str], dict[str, str]]]:
    home = home_dir or (tmp_path / "omf-home")
    home.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(home)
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

    proc = subprocess.Popen(
        cmd,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
    )
    try:
        info = wait_ready_file(ready_file, proc)
        yield info, proc, env
    finally:
        stop_server(proc)
