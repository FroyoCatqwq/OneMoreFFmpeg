"""End-to-end tests for the read-only MCP stdio server (`one-more-ffmpeg mcp serve`)."""
from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

import anyio
import pytest
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

EXPECTED_TOOLS = {
    "ffmpeg_version",
    "ffmpeg_detect",
    "ffmpeg_validate",
    "ffmpeg_hardware_profile",
    "ffmpeg_doctor",
    "ffmpeg_capabilities_list",
    "ffmpeg_capabilities_topic",
    "ffmpeg_capabilities_options",
    "ffmpeg_capabilities_profile",
    "ffmpeg_capabilities_common_args",
    "ffmpeg_capabilities_inspect",
    "ffmpeg_capabilities_batch",
    "ffmpeg_capabilities_check_args",
    "ffmpeg_preflight",
}


def _mcp_env(tmp_path: Path) -> dict[str, str]:
    home = tmp_path / "mcp-home"
    home.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(home)
    env["NO_COLOR"] = "1"
    return env


def _decode_tool_json(result) -> dict:
    assert result.content, f"expected non-empty content, got {result}"
    text = getattr(result.content[0], "text", None)
    assert isinstance(text, str) and text.strip(), f"expected text content, got {result.content[0]}"
    return json.loads(text)


@pytest.mark.e2e
@pytest.mark.smoke
def test_mcp_stdio_sdk_initialize_list_and_all_tools(binary: Path, fake_trio: Path, tmp_path: Path) -> None:
    env = _mcp_env(tmp_path)
    ffmpeg_bin = fake_trio / ("ffmpeg.exe" if os.name == "nt" else "ffmpeg")
    assert ffmpeg_bin.exists()

    async def _run() -> None:
        params = StdioServerParameters(
            command=str(binary),
            args=["mcp", "serve", "--request-timeout", "30s"],
            env=env,
        )
        async with stdio_client(params) as (read_stream, write_stream):
            async with ClientSession(read_stream, write_stream) as session:
                init = await session.initialize()
                assert init.server_info.name == "one-more-ffmpeg"
                assert init.capabilities.tools is not None

                listed = await session.list_tools()
                names = {t.name for t in listed.tools}
                assert names == EXPECTED_TOOLS

                info_res = await session.read_resource("omf://server/info")
                info_doc = json.loads(info_res.contents[0].text)
                assert info_doc["read_only"] is True
                assert info_doc["tool_count"] == 14
                assert info_doc["resource_count"] == 3
                assert info_doc["header_target_headers"] == [
                    "X-OMF-Default-FFmpeg",
                    "X-OMF-Default-Dir",
                    "X-OMF-Default-Installation-Id",
                ]
                for tool in listed.tools:
                    assert tool.annotations is not None, f"{tool.name} missing annotations"
                    assert tool.annotations.read_only_hint is True
                    assert tool.annotations.destructive_hint is False
                    assert tool.annotations.idempotent_hint is True
                    assert tool.annotations.open_world_hint is False

                # 1. ffmpeg_version
                ver = await session.call_tool("ffmpeg_version", {"detail": "full"})
                assert not ver.is_error
                ver_env = _decode_tool_json(ver)
                assert ver_env["schema"] == "omf.version/v2"
                assert ver_env["ok"] is True

                # 2. ffmpeg_detect (defaults to compact)
                det = await session.call_tool("ffmpeg_detect", {"dir": str(fake_trio), "no_cache": True})
                assert not det.is_error
                assert det.structured_content is not None
                det_env = _decode_tool_json(det)
                assert det_env["schema"] == "omf.detect/v2"
                assert det_env["ok"] is True
                assert det_env["detail"] == "compact"
                assert det_env["data"]["count"] >= 1

                # 3. ffmpeg_validate
                val = await session.call_tool("ffmpeg_validate", {"dir": str(fake_trio)})
                assert not val.is_error
                val_env = _decode_tool_json(val)
                assert val_env["schema"] == "omf.validate/v2"
                assert val_env["ok"] is True

                # 2. ffmpeg_hardware_profile
                hw = await session.call_tool("ffmpeg_hardware_profile", {"skip_runtime_probe": True})
                assert not hw.is_error
                hw_env = _decode_tool_json(hw)
                assert hw_env["schema"] == "omf.hardware/v2"
                assert hw_env["ok"] is True
                assert hw_env["detail"] == "compact"
                assert "host" in hw_env["data"]

                # 3. ffmpeg_doctor
                doc = await session.call_tool("ffmpeg_doctor", {"detail": "standard"})
                assert not doc.is_error
                doc_env = _decode_tool_json(doc)
                assert doc_env["schema"] == "omf.doctor/v2"
                assert doc_env["ok"] is True
                assert doc_env["detail"] == "standard"

                # 4. ffmpeg_capabilities_list (cold -> warm L1 reuse)
                cap1 = await session.call_tool(
                    "ffmpeg_capabilities_list",
                    {"kind": "encoders", "ffmpeg": str(ffmpeg_bin), "detail": "full"},
                )
                assert not cap1.is_error
                cap1_env = _decode_tool_json(cap1)
                assert cap1_env["schema"] == "omf.capabilities/v2"
                assert cap1_env["data"]["cache_hit"] is False
                assert cap1_env["data"]["count"] >= 1

                cap2 = await session.call_tool(
                    "ffmpeg_capabilities_list",
                    {"kind": "encoders", "ffmpeg": str(ffmpeg_bin), "detail": "full"},
                )
                assert not cap2.is_error
                cap2_env = _decode_tool_json(cap2)
                assert cap2_env["data"]["cache_hit"] is True

                # 5. ffmpeg_capabilities_topic
                topic = await session.call_tool(
                    "ffmpeg_capabilities_topic",
                    {"topic": "encoder=libx264", "ffmpeg": str(ffmpeg_bin)},
                )
                assert not topic.is_error
                topic_env = _decode_tool_json(topic)
                assert topic_env["schema"] == "omf.capabilities/v2"
                assert topic_env["data"]["topic"] == "encoder=libx264"

                # 5b. ffmpeg_capabilities_common_args
                ca = await session.call_tool(
                    "ffmpeg_capabilities_common_args",
                    {"arg": "-crf", "ffmpeg": str(ffmpeg_bin)},
                )
                assert not ca.is_error
                ca_env = _decode_tool_json(ca)
                assert ca_env["schema"] == "omf.capabilities/v2"
                assert ca_env["ok"] is True

                # 5c. ffmpeg_capabilities_inspect
                insp = await session.call_tool(
                    "ffmpeg_capabilities_inspect",
                    {"args": ["-c:v", "libx264"], "ffmpeg": str(ffmpeg_bin)},
                )
                assert not insp.is_error
                insp_env = _decode_tool_json(insp)
                assert insp_env["schema"] == "omf.capabilities/v2"
                assert insp_env["ok"] is True

                # 5d. ffmpeg_capabilities_batch
                bat = await session.call_tool(
                    "ffmpeg_capabilities_batch",
                    {"lists": ["encoders"], "topics": ["encoder=libx264"], "ffmpeg": str(ffmpeg_bin)},
                )
                assert not bat.is_error
                bat_env = _decode_tool_json(bat)
                assert bat_env["schema"] == "omf.capabilities/v2"
                assert bat_env["ok"] is True
                assert bat_env["data"]["total"] == 2

                # 6. ffmpeg_capabilities_check_args (blocks dangerous options)
                chk = await session.call_tool(
                    "ffmpeg_capabilities_check_args",
                    {
                        "ffmpeg": str(ffmpeg_bin),
                        "detail": "full",
                        "commands": [
                            "ffmpeg -report -i in.mp4 -c:v libx264 out.mp4",
                            "ffmpeg -i http://169.254.169.254/x.mp4 -c:v libx264 out.mp4",
                            "ffmpeg -i in.mp4 -vf movie=/etc/passwd out.mp4",
                        ],
                    },
                )
                assert not chk.is_error
                chk_env = _decode_tool_json(chk)
                results = chk_env["data"]["results"]
                assert len(results) == 3
                for item in results:
                    assert item["valid"] is False
                    assert item["probe_status"] == "failed"
                    codes = {d["code"] for d in item["diagnostics"]}
                    assert "unsafe_probe_option" in codes

                # 7. ffmpeg_preflight (security blocking + real probe on fake_trio)
                for bad_input in (
                    "http://169.254.169.254/latest",
                    r"\\10.0.0.1\share\video.mp4",
                    "file:///etc/passwd",
                ):
                    blocked = await session.call_tool(
                        "ffmpeg_preflight",
                        {"codec": "libx264", "input": bad_input, "ffmpeg": str(ffmpeg_bin)},
                    )
                    assert blocked.is_error is True
                    err_env = _decode_tool_json(blocked)
                    assert err_env["schema"] == "omf.error/v2"
                    assert err_env["error"]["code"] == "OMF-E1001"

                pf = await session.call_tool(
                    "ffmpeg_preflight",
                    {"codec": "libx264", "ffmpeg": str(ffmpeg_bin), "skip_hardware": True},
                )
                assert not pf.is_error
                pf_env = _decode_tool_json(pf)
                assert pf_env["schema"] == "omf.preflight/v2"
                assert pf_env["ok"] is True

    anyio.run(_run)


@pytest.mark.e2e
@pytest.mark.regression
def test_mcp_stdio_raw_stdout_purity_and_clean_eof(binary: Path, tmp_path: Path) -> None:
    env = _mcp_env(tmp_path)
    proc = subprocess.Popen(
        [str(binary), "mcp", "serve"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
        env=env,
    )
    assert proc.stdin is not None and proc.stdout is not None and proc.stderr is not None

    try:
        def send(obj: dict) -> None:
            proc.stdin.write(json.dumps(obj) + "\n")
            proc.stdin.flush()

        def recv() -> dict:
            line = proc.stdout.readline()
            assert line, "unexpected EOF on MCP server stdout"
            parsed = json.loads(line)
            assert parsed.get("jsonrpc") == "2.0"
            return parsed

        send(
            {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "initialize",
                "params": {
                    "protocolVersion": "2025-06-18",
                    "capabilities": {},
                    "clientInfo": {"name": "raw-e2e", "version": "1.0.0"},
                },
            }
        )
        init_resp = recv()
        assert init_resp["id"] == 1
        assert init_resp["result"]["serverInfo"]["name"] == "one-more-ffmpeg"

        send({"jsonrpc": "2.0", "method": "notifications/initialized", "params": {}})
        send({"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": {}})
        list_resp = recv()
        assert list_resp["id"] == 2
        assert {t["name"] for t in list_resp["result"]["tools"]} == EXPECTED_TOOLS

        send(
            {
                "jsonrpc": "2.0",
                "id": 3,
                "method": "tools/call",
                "params": {"name": "ffmpeg_hardware_profile", "arguments": {"skip_runtime_probe": True}},
            }
        )
        call_resp = recv()
        assert call_resp["id"] == 3
        assert call_resp["result"].get("isError") is not True

        proc.stdin.close()
        trailing = proc.stdout.read()
        stderr_out = proc.stderr.read()
        rc = proc.wait(timeout=15)
        assert rc == 0, f"expected clean exit 0 on stdin EOF, got {rc}, stderr={stderr_out!r}"
        assert trailing.strip() == "", f"unexpected trailing stdout bytes: {trailing!r}"
        assert stderr_out.strip() == "", f"expected silent stderr by default, got: {stderr_out!r}"
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait(timeout=5)


@pytest.mark.e2e
@pytest.mark.regression
def test_mcp_cli_guards_and_usage(cli, tmp_path: Path) -> None:
    for args in (
        ("mcp", "--help"),
        ("mcp", "serve", "--help"),
        ("mcp", "--usage"),
        ("mcp", "serve", "--usage"),
    ):
        res = cli.run(*args)
        assert res.returncode == 0, f"{args} failed: {res.stderr}"
        assert "mcp" in res.stdout.lower()

    bad_format = cli.run("--output-format", "json", "mcp", "serve")
    assert bad_format.returncode != 0
    err_env = json.loads(bad_format.stdout)
    assert err_env["schema"] == "omf.error/v2"
    assert err_env["error"]["code"] == "OMF-E7001"

    bad_where = cli.run("--where", "ok == true", "mcp", "serve")
    assert bad_where.returncode != 0
    assert "OMF-E7001" in bad_where.stderr

    bad_file = cli.run("--output-file", str(tmp_path / "mcp.json"), "mcp", "serve")
    assert bad_file.returncode != 0
    assert "OMF-E7001" in bad_file.stderr

    comp = cli.run("mcp", "serve", "--", "--generate-shell-completion")
    assert comp.returncode == 0
    assert "--request-timeout" in comp.stdout
    assert "--where" not in comp.stdout
    assert "--output-file" not in comp.stdout
    assert "--output-format" not in comp.stdout
