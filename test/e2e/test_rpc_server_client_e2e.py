"""E2E tests for Local IPC (Named Pipe / UDS) and Plaintext HTTP JSON-RPC 2.0 parity."""
from __future__ import annotations

import json
import os
import platform
import subprocess
from pathlib import Path

import httpx
import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import parse_json, run_cli, stop_server, wait_ready_file

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


def test_serve_rejects_plaintext_http_without_insecure_flag(cli, tmp_path: Path) -> None:
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(tmp_path / "home")
    env.pop("OMF_INSECURE_HTTP", None)
    r = run_cli(
        cli._binary,
        ["--output-format", "json", "serve", "--listen", "http://127.0.0.1:0"],
        env=env,
    )
    assert r.returncode != 0
    err = parse_json(r.stdout)
    assert err == IsPartialDict(schema="omf.error/v2", error=IsPartialDict(code="OMF-E1001"))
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
        local_info = wait_ready_file(local_ready, local_proc)
        http_info = wait_ready_file(http_ready, http_proc)

        expected_local_transport = "pipe" if platform.system() == "Windows" else "unix"
        assert local_info["transport"] == expected_local_transport
        assert http_info["transport"] == "http"

        r_ping = run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", local_info["endpoint"], "ping"],
            env=env,
        )
        assert r_ping.returncode == 0, r_ping.stderr
        assert json.loads(r_ping.stdout) == IsPartialDict(ok=True, transport=expected_local_transport)

        r_methods = run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", http_info["endpoint"], "methods"],
            env=env,
        )
        assert r_methods.returncode == 0, r_methods.stderr
        method_names = {m["name"] for m in json.loads(r_methods.stdout)["methods"]}
        assert {"omf.ping", "omf.methods", "omf.exec", "omf.version", "omf.hardware"}.issubset(method_names)

        r_direct = run_cli(omf_bin, ["--output-format", "json", "--detail", "full", "version"], env=env)
        assert r_direct.returncode == 0
        direct_env = parse_json(r_direct.stdout)

        r_local_exec = run_cli(
            omf_bin,
            ["--detail", "full", "client", "--endpoint", local_info["endpoint"], "exec", "--", "version"],
            env=env,
        )
        assert r_local_exec.returncode == 0, r_local_exec.stderr
        assert parse_json(r_local_exec.stdout) == direct_env

        r_http_exec = run_cli(
            omf_bin,
            ["--detail", "full", "client", "--endpoint", http_info["endpoint"], "exec", "--", "version"],
            env=env,
        )
        assert r_http_exec.returncode == 0, r_http_exec.stderr
        assert parse_json(r_http_exec.stdout) == direct_env

        r_stream = run_cli(
            omf_bin,
            ["--detail", "standard", "client", "--endpoint", http_info["endpoint"], "exec", "--stream", "--", "version"],
            env=env,
        )
        assert r_stream.returncode == 0, r_stream.stderr
        frames = [json.loads(line) for line in r_stream.stdout.splitlines() if line.strip()]
        assert frames[0]["type"] == "meta"
        assert frames[-1]["type"] == "end"

        with httpx.Client(base_url=http_info["endpoint"], timeout=10.0, trust_env=False) as hc:
            preflight = hc.options("/rpc")
            assert preflight.status_code == 204
            assert preflight.headers.get("access-control-allow-origin") == "*"

            hz = hc.get("/healthz")
            assert hz.status_code == 200
            assert hz.json() == IsPartialDict(ok=True, status="ready")

            batch = hc.post(
                "/rpc",
                json=[
                    {"jsonrpc": "2.0", "id": "a", "method": "omf.ping"},
                    {"jsonrpc": "2.0", "method": "omf.ping"},
                    {"jsonrpc": "2.0", "id": 2, "method": "omf.version", "params": {"detail": "compact"}},
                ],
            )
            assert batch.status_code == 200
            assert len(batch.json()) == 2

        if platform.system() != "Windows":
            sock_path = local_info["endpoint"].removeprefix("unix://")
            with httpx.Client(
                transport=httpx.HTTPTransport(uds=sock_path),
                base_url="http://omf.local",
                trust_env=False,
            ) as uc:
                assert uc.get("/healthz").json()["ok"] is True
    finally:
        _, local_err = stop_server(local_proc)
        _, http_err = stop_server(http_proc)
        assert "OMF-W1008" in http_err
