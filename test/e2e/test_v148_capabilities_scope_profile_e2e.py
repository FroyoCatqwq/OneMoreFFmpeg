"""Black-box E2E tests for v1.4.8: common-args bare scope disambiguation, capabilities profile/options, batch --count-only, and compact identity."""

from __future__ import annotations

import json
import platform
from pathlib import Path

import anyio
import httpx
import pytest
from contract_v2 import WireFormat
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client
from rpc_e2e_helpers import CONNECT_SVC, running_rpc_server
from v2_helpers import assert_valid_v2_envelope, decode_single, run_raw

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


def test_v148_cli_profile_batch_count_only_bare_scope_and_compact_identity(
    binary: Path, cli, fake_trio: Path
) -> None:
    env = cli.env()

    # 1. capabilities profile (compact / standard / full)
    r_compact = run_raw(
        binary,
        ["capabilities", "profile", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "compact"],
        env=env,
    )
    assert r_compact.returncode == 0, r_compact.stderr.decode("utf-8", "replace")
    prof_c = decode_single(WireFormat.JSON, r_compact.stdout)
    assert_valid_v2_envelope(prof_c, expect_ok=True)
    assert prof_c["schema"] == "omf.capabilities/v2"
    data_c = prof_c["data"]
    assert data_c["installation_id"]
    assert data_c["fingerprint"]
    assert data_c["usable"] is True
    assert data_c["has_hw_encoders"] is True
    assert "cuda" in data_c["hwaccels"]
    assert data_c["counts"]["encoders"] >= 2
    assert "kinds" not in data_c

    r_full = run_raw(
        binary,
        ["capabilities", "profile", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"],
        env=env,
    )
    assert r_full.returncode == 0, r_full.stderr.decode("utf-8", "replace")
    prof_f = decode_single(WireFormat.JSON, r_full.stdout)
    assert len(prof_f["data"]["kinds"]) == 15
    assert any(k["kind"] == "encoders" and k.get("samples") for k in prof_f["data"]["kinds"])

    # 2. capabilities encoders --detail compact now preserves installation_id & fingerprint
    r_enc = run_raw(
        binary,
        ["capabilities", "encoders", "--dir", str(fake_trio), "--no-cache", "--limit", "2", "--output-format", "json", "--detail", "compact"],
        env=env,
    )
    assert r_enc.returncode == 0, r_enc.stderr.decode("utf-8", "replace")
    enc_obj = decode_single(WireFormat.JSON, r_enc.stdout)
    assert enc_obj["data"]["installation_id"]
    assert enc_obj["data"]["fingerprint"]

    # 3. capabilities batch --count-only omits rows while returning counts & hardware_count
    r_batch = run_raw(
        binary,
        ["capabilities", "batch", "--list", "encoders,filters", "--count-only", "--dir", str(fake_trio), "--no-cache", "--output-format", "json"],
        env=env,
    )
    assert r_batch.returncode == 0, r_batch.stderr.decode("utf-8", "replace")
    batch_obj = decode_single(WireFormat.JSON, r_batch.stdout)
    items = batch_obj["data"]["items"]
    assert len(items) == 2
    assert items[0]["count"] >= 2
    assert items[0]["hardware_count"] >= 1
    assert items[0]["list"]["count_only"] is True
    assert items[0]["list"]["entries"] == []

    # 4. capabilities common-args bare scope + bare option AND empty-arg full-scope lookup
    r_bare = run_raw(
        binary,
        ["capabilities", "common-args", "crf", "--help-topic", "libx264", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"],
        env=env,
    )
    assert r_bare.returncode == 0, r_bare.stderr.decode("utf-8", "replace")
    bare_obj = decode_single(WireFormat.JSON, r_bare.stdout)
    assert bare_obj["data"]["found"] is True
    assert bare_obj["data"]["scope_topic"] == "encoder=libx264"
    assert bare_obj["data"]["matched_scopes"] == ["encoder=libx264"]

    r_scope_only = run_raw(
        binary,
        ["capabilities", "common-args", "--help-topic", "libx264", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"],
        env=env,
    )
    assert r_scope_only.returncode == 0, r_scope_only.stderr.decode("utf-8", "replace")
    so_obj = decode_single(WireFormat.JSON, r_scope_only.stdout)
    assert so_obj["data"]["found"] is True
    assert so_obj["data"]["scope_topic"] == "encoder=libx264"
    assert len(so_obj["data"]["options"]) >= 2


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_v148_rpc_and_mcp_new_capabilities_procedures_and_tools_e2e(
    binary: Path, cli, fake_trio: Path, tmp_path: Path
) -> None:
    env = cli.env()

    # 1. Connect-RPC v2: CapabilitiesProfile, CapabilitiesOptions, CapabilitiesBatch(count_only), CapabilitiesCommonArgs(bare scope)
    with running_rpc_server(
        binary,
        tmp_path,
        listen="http://127.0.0.1:0",
        insecure_http=True,
        extra_args=["--default-dir", str(fake_trio)],
        env=env,
        ready_name="v148-rpc-ready.json",
    ) as (info, _proc, _env):
        with httpx.Client(base_url=info["endpoint"], timeout=15.0, trust_env=False) as hc:
            r_prof = hc.post(
                f"{CONNECT_SVC}/CapabilitiesProfile",
                json={"detail": "standard", "no_cache": True},
                headers={"Content-Type": "application/json"},
            )
            assert r_prof.status_code == 200, r_prof.text
            prof_payload = r_prof.json()["payload"]
            assert prof_payload["ok"] is True
            assert prof_payload["data"]["counts"]["encoders"] >= 2

            r_opt = hc.post(
                f"{CONNECT_SVC}/CapabilitiesOptions",
                json={"scope": "long", "no_cache": True},
                headers={"Content-Type": "application/json"},
            )
            assert r_opt.status_code == 200, r_opt.text
            assert r_opt.json()["payload"]["ok"] is True

            r_ca = hc.post(
                f"{CONNECT_SVC}/CapabilitiesCommonArgs",
                json={"scope_topic": "libx264", "no_cache": True},
                headers={"Content-Type": "application/json"},
            )
            assert r_ca.status_code == 200, r_ca.text
            ca_data = r_ca.json()["payload"]["data"]
            assert ca_data["found"] is True
            assert ca_data["scope_topic"] == "encoder=libx264"

            r_bat = hc.post(
                f"{CONNECT_SVC}/CapabilitiesBatch",
                json={"lists": ["encoders"], "count_only": True, "no_cache": True},
                headers={"Content-Type": "application/json"},
            )
            assert r_bat.status_code == 200, r_bat.text
            bat_item = r_bat.json()["payload"]["data"]["items"][0]
            assert bat_item["count"] >= 2
            assert bat_item["list"]["entries"] == []

    # 2. MCP stdio: 14 tools including ffmpeg_capabilities_profile, ffmpeg_capabilities_options, bare scope common_args
    async def _run_mcp() -> None:
        params = StdioServerParameters(
            command=str(binary),
            args=["mcp", "serve", "--default-dir", str(fake_trio)],
            env=env,
        )
        async with stdio_client(params) as (r, w):
            async with ClientSession(r, w) as session:
                await session.initialize()
                tools = await session.list_tools()
                assert len(tools.tools) == 14

                prof = await session.call_tool("ffmpeg_capabilities_profile", {"detail": "standard", "no_cache": True})
                assert not prof.is_error, prof.content
                prof_env = json.loads(prof.content[0].text)
                assert prof_env["data"]["counts"]["encoders"] >= 2

                opt = await session.call_tool("ffmpeg_capabilities_options", {"scope": "long", "no_cache": True})
                assert not opt.is_error, opt.content
                assert json.loads(opt.content[0].text)["ok"] is True

                ca = await session.call_tool("ffmpeg_capabilities_common_args", {"scope_topic": "libx264", "no_cache": True})
                assert not ca.is_error, ca.content
                ca_env = json.loads(ca.content[0].text)
                assert ca_env["data"]["scope_topic"] == "encoder=libx264"

                bat = await session.call_tool(
                    "ffmpeg_capabilities_batch",
                    {"lists": ["encoders"], "count_only": True, "no_cache": True},
                )
                assert not bat.is_error, bat.content
                bat_env = json.loads(bat.content[0].text)
                assert bat_env["data"]["items"][0]["count"] >= 2
                assert bat_env["data"]["items"][0]["list"]["entries"] == []

    anyio.run(_run_mcp)
