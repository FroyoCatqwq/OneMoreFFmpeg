"""Focused E2E coverage for Connect-RPC v2 protocol edge cases and networking CLI guardrails."""
from __future__ import annotations

import platform
from pathlib import Path

import httpx
import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import (
    CONNECT_STREAM_HEADERS,
    CONNECT_SVC,
    CONNECT_UNARY_HEADERS,
    decode_connect_stream_frames,
    encode_connect_envelope,
    parse_json,
    parse_ndjson,
    running_rpc_server,
)

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_protocol_edges_and_stream_probing_e2e(cli, fake_trio: Path, tmp_path: Path) -> None:
    with running_rpc_server(cli._binary, tmp_path, max_concurrent=8, ready_name="edge-ready.json") as (info, _proc, _env):
        base_url = info["endpoint"]

        with httpx.Client(base_url=base_url, timeout=15.0, trust_env=False) as client:
            opt = client.options(f"{CONNECT_SVC}/Ping")
            assert opt.status_code == 204
            assert opt.headers.get("access-control-allow-origin") == "*"
            assert "Connect-Protocol-Version" in opt.headers.get("access-control-allow-headers", "")

            assert client.post("/healthz").status_code == 405
            assert client.get("/healthz").status_code == 200

            body = encode_connect_envelope(
                {
                    "args": ["capabilities", "common-args", "--dir", str(fake_trio), "[-bufsize|-crf]"],
                    "output_format": "ndjson",
                }
            )
            stream_resp = client.post(f"{CONNECT_SVC}/ExecStream", content=body, headers=CONNECT_STREAM_HEADERS)
            assert stream_resp.status_code == 200
            frames = decode_connect_stream_frames(stream_resp.content)
            assert frames[0]["type"] == "meta"
            assert frames[-1] == IsPartialDict(type="end", exit_code=0)

            pf_resp = client.post(
                f"{CONNECT_SVC}/Exec",
                json={
                    "args": ["preflight", "--dir", str(fake_trio), "--codec", "libx264", "--no-hardware"],
                    "output_format": "json",
                },
                headers=CONNECT_UNARY_HEADERS,
            )
            assert pf_resp.status_code == 200
            assert pf_resp.json() == IsPartialDict(exit_code=0)

        c_res = cli.run(
            "client",
            "--endpoint",
            base_url,
            "exec",
            "--stream",
            "--",
            "capabilities",
            "formats",
            "--dir",
            str(fake_trio),
            "--limit",
            "5",
        )
        assert c_res.returncode == 0
        c_frames = parse_ndjson(c_res.stdout)
        assert c_frames[0]["type"] == "meta"
        assert c_frames[-1] == IsPartialDict(type="end", exit_code=0)


def test_networking_mirror_and_proxy_flag_guardrails(cli) -> None:
    bad_mirror = cli.run(
        "--output-format",
        "json",
        "--github-mirror",
        "http://insecure-mirror.example.invalid",
        "update",
        "--check",
    )
    assert bad_mirror.returncode != 0
    payload = parse_json(bad_mirror.stdout)
    assert payload["ok"] is False
    assert payload["error"]["code"] != "OMF-E9001"

    bad_proxy = cli.run(
        "--output-format",
        "json",
        "--proxy",
        "://not-a-valid-proxy",
        "update",
        "--check",
    )
    assert bad_proxy.returncode != 0
    payload_p = parse_json(bad_proxy.stdout)
    assert payload_p["ok"] is False
    assert payload_p["error"]["code"] != "OMF-E9001"
