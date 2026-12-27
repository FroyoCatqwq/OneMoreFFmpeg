"""Black-box E2E tests for v1.4.7: serve/mcp default targets, dual-written next_cursor, and Preflight codecs array/CSV."""

from __future__ import annotations

import json
import os
import platform
import shutil
import subprocess
from pathlib import Path

import anyio
import httpx
import pytest
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client
from rpc_e2e_helpers import CONNECT_SVC, run_cli, running_rpc_server, stop_server, wait_ready_file

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


def _make_dual_ffmpeg_env(fake_trio: Path, tmp_path: Path) -> tuple[Path, Path, dict[str, str]]:
    """Create two distinct fake FFmpeg directories both on PATH so auto-discovery is ambiguous (OMF-E7001)."""
    dir_a = tmp_path / "ffmpeg-a"
    dir_b = tmp_path / "ffmpeg-b"
    dir_a.mkdir()
    dir_b.mkdir()
    ext = ".exe" if os.name == "nt" else ""
    for dst in (dir_a, dir_b):
        for tool in ("ffmpeg", "ffprobe", "ffplay"):
            shutil.copy2(fake_trio / f"{tool}{ext}", dst / f"{tool}{ext}")
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(tmp_path / "home")
    env["NO_COLOR"] = "1"
    env["PATH"] = os.pathsep.join([str(dir_a), str(dir_b), env.get("PATH", "")])
    env.pop("ONE_MORE_FFMPEG_DIR", None)
    env.pop("FFMPEG_DIR", None)
    return dir_a, dir_b, env


def test_v147_cli_rejects_conflicting_default_target_flags(binary: Path, tmp_path: Path) -> None:
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(tmp_path / "home")
    for cmd in (
        ["serve", "--listen", "http://127.0.0.1:0", "--insecure-http", "--default-dir", str(tmp_path), "--default-from-env"],
        ["mcp", "serve", "--default-dir", str(tmp_path), "--default-ffmpeg", str(tmp_path / "ffmpeg")],
    ):
        r = run_cli(binary, cmd, env=env)
        assert r.returncode != 0
        assert "OMF-E7001" in r.stderr


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_v147_serve_default_target_pagination_and_codecs_array_e2e(
    cli, fake_trio: Path, tmp_path: Path
) -> None:
    dir_a, dir_b, base_env = _make_dual_ffmpeg_env(fake_trio, tmp_path)

    with running_rpc_server(
        cli._binary,
        tmp_path,
        listen="http://127.0.0.1:0",
        insecure_http=True,
        extra_args=["--default-dir", str(dir_a)],
        env=base_env,
        ready_name="v147-ready.json",
    ) as (info, _proc, _env):
        ep = info["endpoint"]
        with httpx.Client(base_url=ep, timeout=15.0, trust_env=False) as hc:
            # 1. CapabilitiesList omits target -> server --default-dir prevents OMF-E7001 & dual-writes next_cursor.
            r_list = hc.post(
                f"{CONNECT_SVC}/CapabilitiesList",
                json={"kind": "encoders", "limit": 2, "detail": "standard", "no_cache": True},
                headers={"Content-Type": "application/json"},
            )
            assert r_list.status_code == 200, r_list.text
            body = r_list.json()
            assert body["exit_code"] == 0, body
            payload = body["payload"]
            assert payload["ok"] is True
            assert payload.get("cursor"), "expected top-level envelope cursor"
            assert payload["data"].get("next_cursor") == payload["cursor"]
            assert len(payload["data"]["items"]) == 2

            # 2. Preflight accepts both JSON string array and legacy comma-separated string for codecs.
            for codecs_val in (["libx264"], "libx264"):
                r_pf = hc.post(
                    f"{CONNECT_SVC}/Preflight",
                    json={"codecs": codecs_val, "skip_hardware": True, "no_cache": True},
                    headers={"Content-Type": "application/json"},
                )
                assert r_pf.status_code == 200, f"codecs={codecs_val!r}: {r_pf.text}"
                pf_body = r_pf.json()
                assert pf_body["exit_code"] == 0, pf_body
                assert pf_body["payload"]["ok"] is True

            # 3. Explicit per-request dir overrides --default-dir cleanly.
            r_ovr = hc.post(
                f"{CONNECT_SVC}/Validate",
                json={"dir": str(dir_b)},
                headers={"Content-Type": "application/json"},
            )
            assert r_ovr.status_code == 200, r_ovr.text
            assert r_ovr.json()["exit_code"] == 0


def test_v147_mcp_stdio_default_target_eliminates_ambiguity_e2e(
    binary: Path, fake_trio: Path, tmp_path: Path
) -> None:
    dir_a, _dir_b, env = _make_dual_ffmpeg_env(fake_trio, tmp_path)

    async def _run() -> None:
        params = StdioServerParameters(
            command=str(binary),
            args=["mcp", "serve", "--default-dir", str(dir_a)],
            env=env,
        )
        async with stdio_client(params) as (r, w):
            async with ClientSession(r, w) as session:
                await session.initialize()
                # Without --default-dir this multi-FFmpeg PATH would fail with OMF-E7001.
                res = await session.call_tool(
                    "ffmpeg_capabilities_list",
                    {"kind": "encoders", "limit": 2, "no_cache": True},
                )
                assert not res.is_error, res.content
                parsed = json.loads(res.content[0].text)
                assert parsed["ok"] is True
                assert parsed.get("cursor")
                assert parsed["data"]["next_cursor"] == parsed["cursor"]

                val = await session.call_tool("ffmpeg_validate", {})
                assert not val.is_error, val.content
                val_parsed = json.loads(val.content[0].text)
                assert val_parsed["ok"] is True
                assert val_parsed["data"]["usable"] is True

    anyio.run(_run)


@pytest.mark.skipif(platform.system() == "Darwin", reason="mcp serve --listen is not supported on macOS")
def test_v147_mcp_streamable_http_default_target_e2e(
    binary: Path, fake_trio: Path, tmp_path: Path
) -> None:
    dir_a, _dir_b, env = _make_dual_ffmpeg_env(fake_trio, tmp_path)
    ready_file = tmp_path / "mcp-http-ready.json"
    proc = subprocess.Popen(
        [
            str(binary),
            "mcp",
            "serve",
            "--listen",
            "http://127.0.0.1:0",
            "--insecure-http",
            "--response-format",
            "json",
            "--stateless",
            "--default-dir",
            str(dir_a),
            "--ready-file",
            str(ready_file),
        ],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
    )
    try:
        info = wait_ready_file(ready_file, proc)
        mcp_url = info["mcp_url"]
        headers = {
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
        }
        with httpx.Client(timeout=15.0, trust_env=False) as hc:
            r_init = hc.post(
                mcp_url,
                headers=headers,
                json={
                    "jsonrpc": "2.0",
                    "id": 1,
                    "method": "initialize",
                    "params": {
                        "protocolVersion": "2025-06-18",
                        "capabilities": {},
                        "clientInfo": {"name": "v147-http-e2e", "version": "1.0"},
                    },
                },
            )
            assert r_init.status_code == 200, r_init.text

            r_call = hc.post(
                mcp_url,
                headers=headers,
                json={
                    "jsonrpc": "2.0",
                    "id": 2,
                    "method": "tools/call",
                    "params": {
                        "name": "ffmpeg_capabilities_list",
                        "arguments": {"kind": "encoders", "limit": 2, "no_cache": True},
                    },
                },
            )
            assert r_call.status_code == 200, r_call.text
            rpc_res = r_call.json()["result"]
            assert not rpc_res.get("isError"), rpc_res
            parsed = json.loads(rpc_res["content"][0]["text"])
            assert parsed["ok"] is True
            assert parsed.get("cursor")
            assert parsed["data"]["next_cursor"] == parsed["cursor"]
    finally:
        stop_server(proc)
