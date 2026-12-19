"""Stage 2 E2E tests for merged Local IPC (Named Pipe / UDS) + Plaintext HTTP JSON-RPC 2.0 server & client.

Uses actively maintained libraries (`httpx`, `hypothesis`, `Faker`, `asyncio`) to verify:
- Mandatory `--insecure-http` opt-in & non-loopback security warnings (and macOS client-only rejection)
- Open cross-user / cross-client Local IPC (Windows Named Pipe / Linux UDS) and Plaintext HTTP parity (no auth)
- CORS preflight, JSON-RPC 2.0 single/batch/notification, and live NDJSON `/stream`
- High-concurrency mixed bursts (`httpx.AsyncClient`), mid-flight disconnects, and abrupt raw TCP drops
- Dynamic `hypothesis` + `Faker` parity & chaos tests (never crashes or degrades to OMF-E9001)
"""

from __future__ import annotations

import asyncio
import json
import os
import platform
import socket
import subprocess
import time
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

import httpx
import pytest
from faker import Faker
from hypothesis import HealthCheck, given, settings
from hypothesis import strategies as st

pytestmark = [pytest.mark.e2e, pytest.mark.regression]

_FAKER = Faker()


def _parse_json(stdout: str) -> dict[str, Any]:
    return json.loads(stdout.strip())


def _run_cli(binary: Path, args: list[str], env: dict[str, str]) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [str(binary), *args],
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        timeout=30,
    )


def _wait_ready_file(path: Path, proc: subprocess.Popen[str], timeout: float = 8.0) -> dict[str, Any]:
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


def _stop_server(proc: subprocess.Popen[str]) -> tuple[str, str]:
    if proc.poll() is None:
        proc.terminate()
        try:
            return proc.communicate(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            return proc.communicate(timeout=3)
    return proc.communicate(timeout=2)


def test_serve_rejects_plaintext_http_without_insecure_flag(cli, tmp_path: Path) -> None:
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(tmp_path / "home")
    env.pop("OMF_INSECURE_HTTP", None)
    r = _run_cli(
        cli._binary,
        ["--output-format", "json", "serve", "--listen", "http://127.0.0.1:0"],
        env=env,
    )
    assert r.returncode != 0
    err = _parse_json(r.stdout)
    assert err["schema"] == "omf.error/v2"
    assert err["error"]["code"] == "OMF-E1001"
    if platform.system() == "Darwin":
        assert "macOS" in err["error"]["message"]
    else:
        assert "--insecure-http" in err["error"]["message"]


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_local_ipc_and_plaintext_http_e2e_parity(cli, tmp_path: Path) -> None:
    omf_bin = cli._binary
    home = tmp_path / "home"
    home.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(home)

    local_ready = tmp_path / "local-ready.json"
    http_ready = tmp_path / "http-ready.json"

    local_proc = subprocess.Popen(
        [str(omf_bin), "serve", "--listen", "local", "--ready-file", str(local_ready)],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    http_proc = subprocess.Popen(
        [
            str(omf_bin),
            "serve",
            "--listen",
            "http://127.0.0.1:0",
            "--insecure-http",
            "--ready-file",
            str(http_ready),
        ],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        local_info = _wait_ready_file(local_ready, local_proc)
        http_info = _wait_ready_file(http_ready, http_proc)

        expected_local_transport = "pipe" if platform.system() == "Windows" else "unix"
        assert local_info["transport"] == expected_local_transport
        assert http_info["transport"] == "http"

        # 1. CLI client ping & methods over Local IPC and open HTTP (no auth).
        r_ping = _run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", local_info["endpoint"], "ping"],
            env=env,
        )
        assert r_ping.returncode == 0, r_ping.stderr
        ping_obj = json.loads(r_ping.stdout)
        assert ping_obj["ok"] is True
        assert ping_obj["transport"] == expected_local_transport

        r_methods = _run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", http_info["endpoint"], "methods"],
            env=env,
        )
        assert r_methods.returncode == 0, r_methods.stderr
        methods_obj = json.loads(r_methods.stdout)
        method_names = {m["name"] for m in methods_obj["methods"]}
        assert {"omf.ping", "omf.methods", "omf.exec", "omf.version", "omf.hardware"}.issubset(method_names)

        # 2. CLI client exec parity (Local IPC == Plaintext HTTP == Direct CLI).
        r_direct = _run_cli(omf_bin, ["--output-format", "json", "--detail", "full", "version"], env=env)
        assert r_direct.returncode == 0
        direct_env = _parse_json(r_direct.stdout)

        r_local_exec = _run_cli(
            omf_bin,
            ["--detail", "full", "client", "--endpoint", local_info["endpoint"], "exec", "--", "version"],
            env=env,
        )
        assert r_local_exec.returncode == 0, r_local_exec.stderr
        assert _parse_json(r_local_exec.stdout) == direct_env

        r_http_exec = _run_cli(
            omf_bin,
            [
                "--detail",
                "full",
                "client",
                "--endpoint",
                http_info["endpoint"],
                "exec",
                "--",
                "version",
            ],
            env=env,
        )
        assert r_http_exec.returncode == 0, r_http_exec.stderr
        assert _parse_json(r_http_exec.stdout) == direct_env

        # 3. CLI client exec --stream (live NDJSON frames).
        r_stream = _run_cli(
            omf_bin,
            [
                "--detail",
                "standard",
                "client",
                "--endpoint",
                http_info["endpoint"],
                "exec",
                "--stream",
                "--",
                "version",
            ],
            env=env,
        )
        assert r_stream.returncode == 0, r_stream.stderr
        frames = [json.loads(line) for line in r_stream.stdout.splitlines() if line.strip()]
        assert frames[0]["type"] == "meta"
        assert frames[-1]["type"] == "end"

        # 4. Direct third-party httpx client: CORS preflight, /healthz, open JSON-RPC batch, and UDS (on Linux).
        with httpx.Client(base_url=http_info["endpoint"], timeout=10.0) as hc:
            preflight = hc.options("/rpc")
            assert preflight.status_code == 204
            assert preflight.headers.get("access-control-allow-origin") == "*"

            hz = hc.get("/healthz")
            assert hz.status_code == 200
            assert hz.json()["ok"] is True

            batch = hc.post(
                "/rpc",
                json=[
                    {"jsonrpc": "2.0", "id": "a", "method": "omf.ping"},
                    {"jsonrpc": "2.0", "method": "omf.ping"},  # notification
                    {"jsonrpc": "2.0", "id": 2, "method": "omf.version", "params": {"detail": "compact"}},
                ],
            )
            assert batch.status_code == 200
            batch_items = batch.json()
            assert len(batch_items) == 2

        if platform.system() != "Windows":
            sock_path = local_info["endpoint"].removeprefix("unix://")
            with httpx.Client(transport=httpx.HTTPTransport(uds=sock_path), base_url="http://omf.local") as uc:
                assert uc.get("/healthz").json()["ok"] is True
    finally:
        _, local_err = _stop_server(local_proc)
        _, http_err = _stop_server(http_proc)
        assert "OMF-W1008" in http_err


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_high_concurrency_mixed_burst_and_disconnects(cli, tmp_path: Path) -> None:
    """Verify high-concurrency mixed bursts, abrupt TCP disconnects, and stream aborts against the live binary."""
    omf_bin = cli._binary
    home = tmp_path / "home"
    home.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(home)
    ready = tmp_path / "conc-ready.json"

    proc = subprocess.Popen(
        [
            str(omf_bin),
            "serve",
            "--listen",
            "http://127.0.0.1:0",
            "--insecure-http",
            "--max-concurrent",
            "4",
            "--ready-file",
            str(ready),
        ],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        info = _wait_ready_file(ready, proc)
        endpoint = info["endpoint"]
        parsed = urlparse(endpoint)
        host, port = parsed.hostname or "127.0.0.1", parsed.port or 0

        # 1. Abrupt raw TCP disconnects: truncated headers & half-closed body.
        for payload in (
            b"POST /rpc HTTP/1.1\r\nHost: localhost\r\n",
            b"POST /rpc HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: 4096\r\n\r\n{\"jsonrpc\":",
        ):
            with socket.create_connection((host, port), timeout=3.0) as s:
                s.sendall(payload)

        # 2. High-concurrency mixed burst across 24 async tasks (/rpc single, batch, /stream, /healthz).
        async def run_burst() -> None:
            async with httpx.AsyncClient(base_url=endpoint, timeout=15.0) as ac:
                async def worker(idx: int) -> None:
                    mode = idx % 4
                    if mode == 0:
                        r = await ac.post(
                            "/rpc",
                            json={"jsonrpc": "2.0", "id": idx, "method": "omf.version", "params": {"detail": "compact"}},
                        )
                        assert r.status_code == 200
                        assert r.json()["result"]["exit_code"] == 0
                    elif mode == 1:
                        r = await ac.post(
                            "/rpc",
                            json=[
                                {"jsonrpc": "2.0", "id": f"b-{idx}-1", "method": "omf.ping"},
                                {"jsonrpc": "2.0", "method": "omf.ping"},
                                {"jsonrpc": "2.0", "id": f"b-{idx}-2", "method": "omf.methods"},
                            ],
                        )
                        assert r.status_code == 200
                        assert len(r.json()) == 2
                    elif mode == 2:
                        async with ac.stream("POST", "/stream", json={"args": ["version"], "detail": "compact"}) as sr:
                            assert sr.status_code == 200
                            lines = [json.loads(line) async for line in sr.aiter_lines() if line.strip()]
                            assert lines[0]["type"] == "meta"
                            assert lines[-1]["type"] == "end"
                    else:
                        r = await ac.get("/healthz")
                        assert r.status_code == 200
                        assert r.json()["ok"] is True

                await asyncio.gather(*(worker(i) for i in range(24)))

                # 3. Client-side mid-stream abort (break after first frame).
                async with ac.stream("POST", "/stream", json={"args": ["version"], "detail": "full"}) as sr:
                    assert sr.status_code == 200
                    async for line in sr.aiter_lines():
                        if line.strip():
                            assert json.loads(line)["type"] == "meta"
                            break

        asyncio.run(run_burst())

        # 4. Live server must remain 100% healthy and responsive to fresh CLI clients.
        r_after = _run_cli(
            omf_bin,
            ["--detail", "compact", "client", "--endpoint", endpoint, "exec", "--", "version"],
            env=env,
        )
        assert r_after.returncode == 0, r_after.stderr
        assert _parse_json(r_after.stdout)["ok"] is True
    finally:
        _stop_server(proc)


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_dynamic_rpc_hypothesis_faker_parity_and_chaos(cli, tmp_path: Path) -> None:
    """Dynamically fuzz the live HTTP JSON-RPC 2.0 server with Hypothesis + Faker."""
    omf_bin = cli._binary
    home = tmp_path / "home"
    home.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(home)
    ready = tmp_path / "chaos-ready.json"

    proc = subprocess.Popen(
        [str(omf_bin), "serve", "--listen", "http://127.0.0.1:0", "--insecure-http", "--ready-file", str(ready)],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        info = _wait_ready_file(ready, proc)
        with httpx.Client(base_url=info["endpoint"], timeout=10.0) as hc:
            # Introspect live version payload to build dynamic --where predicates.
            base_ver = hc.post(
                "/rpc",
                json={"jsonrpc": "2.0", "id": 1, "method": "omf.version", "params": {"detail": "full"}},
            ).json()["result"]["payload"]
            os_val = base_ver["data"]["os"]
            arch_val = base_ver["data"]["arch"]

            @settings(max_examples=15, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
            @given(
                detail=st.sampled_from(["compact", "standard", "full"]),
                use_complement=st.booleans(),
                req_id=st.one_of(st.integers(min_value=1, max_value=10**9), st.text(min_size=1, max_size=12)),
                chaos_mode=st.sampled_from(["valid_where", "unknown_method", "bad_json", "blocked_cmd"]),
            )
            def check_rpc(detail: str, use_complement: bool, req_id: int | str, chaos_mode: str) -> None:
                if chaos_mode == "valid_where":
                    expr = f"os == '{os_val}' && arch == '{arch_val}'"
                    if use_complement:
                        expr = f"!({expr})"
                    resp = hc.post(
                        "/rpc",
                        json={
                            "jsonrpc": "2.0",
                            "id": req_id,
                            "method": "omf.version",
                            "params": {"detail": detail, "where": expr},
                        },
                    )
                    assert resp.status_code == 200
                    body = resp.json()
                    assert "result" in body
                    payload = body["result"]["payload"]
                    if use_complement:
                        assert payload["data"] is None
                    else:
                        assert payload["data"]["os"] == os_val
                elif chaos_mode == "unknown_method":
                    fake_method = f"omf.{_FAKER.word()}.{_FAKER.lexify('??????')}"
                    resp = hc.post("/rpc", json={"jsonrpc": "2.0", "id": req_id, "method": fake_method})
                    assert resp.status_code == 200
                    assert resp.json()["error"]["code"] == -32601
                elif chaos_mode == "bad_json":
                    garbage = "{" + _FAKER.sentence()
                    resp = hc.post("/rpc", content=garbage.encode("utf-8"), headers={"Content-Type": "application/json"})
                    assert resp.json()["error"]["code"] == -32700
                else:
                    blocked = _FAKER.random_element(["serve", "client"])
                    resp = hc.post(
                        "/rpc",
                        json={"jsonrpc": "2.0", "id": req_id, "method": "omf.exec", "params": {"args": [blocked]}},
                    )
                    assert resp.json()["error"]["code"] == -32602

            check_rpc()

            # Server must remain completely healthy after all chaotic requests.
            assert hc.get("/healthz").json()["ok"] is True
    finally:
        _stop_server(proc)
