"""Black-box E2E tests for v1.4.6 fixes: protocol/hardware flags, hardware class, explained attributes, and usable bool."""

from __future__ import annotations

import json
import os
import shutil
from pathlib import Path

import anyio
from contract_v2 import WireFormat
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client
from v2_helpers import assert_valid_v2_envelope, decode_single, run_raw


def test_v146_protocol_flags_and_hardware_filter_classification(binary: Path, cli, fake_trio: Path) -> None:
    """Verify #1 (protocols --flags Input/Output), #2 (encoders/filters --flags Hardware/Software), and #3 (hardware class)."""
    env = cli.env()
    env["OMF_FAKE_STDOUT_PROTOCOLS"] = (
        "Supported file protocols:\n"
        "Input:\n"
        "  file\n"
        "  http\n"
        "  concat\n"
        "Output:\n"
        "  file\n"
        "  http\n"
        "  icecast\n"
    )
    env["OMF_FAKE_STDOUT_FILTERS"] = (
        "Filters:\n"
        " T.. = Timeline support\n"
        " T.. scale V->V Scale input video\n"
        " ... scale_cuda V->V CUDA GPU scaler\n"
        " ... tonemap_opencl V->V OpenCL tonemap\n"
        " ... hwupload V->V Upload system memory frames to hardware device\n"
        " ... volume A->A Adjust audio volume\n"
    )
    env["OMF_FAKE_STDOUT_PIX_FMTS"] = (
        "Pixel formats:\n"
        "FLAGS NAME NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n"
        "-----\n"
        "IO... yuv420p 3 12 8-8-8\n"
        "..H.. cuda 0 0\n"
    )

    # 1. protocols --flags Input / Output / Input,Output / I / O / IO
    for flag, want in [
        ("Input", ["concat", "file", "http"]),
        ("Output", ["file", "http", "icecast"]),
        ("Input,Output", ["file", "http"]),
        ("io", ["file", "http"]),
        ("i", ["concat", "file", "http"]),
        ("o", ["file", "http", "icecast"]),
    ]:
        res = run_raw(
            binary,
            ["capabilities", "protocols", "--dir", str(fake_trio), "--no-cache", "--flags", flag, "--output-format", "json", "--detail", "standard"],
            env=env,
        )
        assert res.returncode == 0, res.stderr.decode("utf-8", "replace")
        obj = decode_single(WireFormat.JSON, res.stdout)
        assert_valid_v2_envelope(obj, expect_ok=True)
        got = [it["name"] for it in obj["data"]["items"]]
        assert got == want, f"protocols --flags {flag}: got={got} want={want}"
        assert all(it["hardware"] == "none" and it["hwaccel"] is None for it in obj["data"]["items"])

    # 2. encoders --flags Video,Hardware vs Video,Software
    res_hw = run_raw(
        binary,
        ["capabilities", "encoders", "--dir", str(fake_trio), "--no-cache", "--flags", "Video,Hardware", "--output-format", "json", "--detail", "standard"],
        env=env,
    )
    assert res_hw.returncode == 0, res_hw.stderr.decode("utf-8", "replace")
    hw_obj = decode_single(WireFormat.JSON, res_hw.stdout)
    hw_names = {it["name"] for it in hw_obj["data"]["items"]}
    assert {"h264_nvenc", "av1_amf"}.issubset(hw_names)
    assert "libx264" not in hw_names
    assert all(it["hardware"] == "hardware" and it["hwaccel"] is True for it in hw_obj["data"]["items"])

    res_sw = run_raw(
        binary,
        ["capabilities", "encoders", "--dir", str(fake_trio), "--no-cache", "--flags", "Video,Software", "--output-format", "json", "--detail", "standard"],
        env=env,
    )
    assert res_sw.returncode == 0, res_sw.stderr.decode("utf-8", "replace")
    sw_obj = decode_single(WireFormat.JSON, res_sw.stdout)
    sw_names = {it["name"] for it in sw_obj["data"]["items"]}
    assert "libx264" in sw_names
    assert "h264_nvenc" not in sw_names
    assert all(it["hardware"] == "software" and it["hwaccel"] is False for it in sw_obj["data"]["items"])

    # 3. filters --where "hardware == 'hardware'" catches _cuda, _opencl, and hwupload
    res_flt = run_raw(
        binary,
        ["capabilities", "filters", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "standard", "--where", "hardware == 'hardware'"],
        env=env,
    )
    assert res_flt.returncode == 0, res_flt.stderr.decode("utf-8", "replace")
    flt_obj = decode_single(WireFormat.JSON, res_flt.stdout)
    flt_names = [it["name"] for it in flt_obj["data"]["items"]]
    assert flt_names == ["hwupload", "scale_cuda", "tonemap_opencl"]

    # 4. #9: pix-fmts / sample-fmts / layouts emit explained + structured attributes in standard/full
    res_px = run_raw(
        binary,
        ["capabilities", "pix-fmts", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "standard"],
        env=env,
    )
    assert res_px.returncode == 0, res_px.stderr.decode("utf-8", "replace")
    px_items = {it["name"]: it for it in decode_single(WireFormat.JSON, res_px.stdout)["data"]["items"]}
    assert px_items["yuv420p"]["hardware"] == "software"
    assert px_items["yuv420p"]["explained"] == "3 components, 12 bpp, bit depths 8-8-8"
    assert px_items["yuv420p"]["attributes"]["components"] == 3
    assert px_items["yuv420p"]["attributes"]["bits_per_pixel"] == 12
    assert px_items["yuv420p"]["attributes"]["bit_depths"] == [8, 8, 8]
    assert px_items["cuda"]["hardware"] == "hardware"
    assert px_items["cuda"]["attributes"]["hardware_frame"] is True

    res_sf = run_raw(
        binary,
        ["capabilities", "sample-fmts", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "standard"],
        env=env,
    )
    assert res_sf.returncode == 0
    sf_items = {it["name"]: it for it in decode_single(WireFormat.JSON, res_sf.stdout)["data"]["items"]}
    assert sf_items["s16"]["explained"] == "16-bit signed integer, interleaved"
    assert sf_items["s16"]["attributes"]["bit_depth"] == 16
    assert sf_items["s16"]["attributes"]["sample_layout"] == "interleaved"

    res_cl = run_raw(
        binary,
        ["capabilities", "layouts", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "standard"],
        env=env,
    )
    assert res_cl.returncode == 0
    cl_items = {it["name"]: it for it in decode_single(WireFormat.JSON, res_cl.stdout)["data"]["items"]}
    assert "2 ch" in cl_items["stereo"]["explained"]
    assert cl_items["stereo"]["attributes"]["channel_count"] == 2
    assert cl_items["stereo"]["attributes"]["channels"] == ["FL", "FR"]


def test_v146_degraded_without_ffplay_is_usable_and_mcp_flags_work(
    binary: Path, cli, fake_trio: Path, tmp_path: Path
) -> None:
    """Verify #7 (usable=true on degraded headless FFmpeg) and MCP ffmpeg_capabilities_list with Video,Hardware & Input."""
    headless_dir = tmp_path / "headless-ffmpeg"
    headless_dir.mkdir()
    ext = ".exe" if os.name == "nt" else ""
    for tool in ("ffmpeg", "ffprobe"):
        shutil.copy2(fake_trio / f"{tool}{ext}", headless_dir / f"{tool}{ext}")

    env = cli.env()
    # detect --dir headless_dir (isolated from host PATH/env/common) -> status="degraded", usable=True
    det_res = run_raw(
        binary,
        [
            "detect",
            "--dir",
            str(headless_dir),
            "--no-path",
            "--no-env",
            "--no-common",
            "--output-format",
            "json",
            "--detail",
            "compact",
            "--where",
            "usable == true",
        ],
        env=env,
    )
    assert det_res.returncode == 0, det_res.stderr.decode("utf-8", "replace")
    det_obj = decode_single(WireFormat.JSON, det_res.stdout)
    assert det_obj["data"]["count"] == 1
    inst = det_obj["data"]["installations"][0]
    assert inst["status"] == "degraded"
    assert inst["usable"] is True

    # validate --dir headless_dir -> status="degraded", usable=True
    val_res = run_raw(
        binary,
        ["validate", "--dir", str(headless_dir), "--output-format", "json", "--detail", "compact"],
        env=env,
    )
    assert val_res.returncode == 0, val_res.stderr.decode("utf-8", "replace")
    val_obj = decode_single(WireFormat.JSON, val_res.stdout)
    assert val_obj["data"]["status"] == "degraded"
    assert val_obj["data"]["usable"] is True

    # MCP stdio round-trip: Video,Hardware on encoders & Input on protocols
    async def _run_mcp() -> None:
        mcp_env = env.copy()
        mcp_env["OMF_FAKE_STDOUT_PROTOCOLS"] = "Supported file protocols:\nInput:\n  file\nOutput:\n  icecast\n"
        params = StdioServerParameters(command=str(binary), args=["mcp", "serve"], env=mcp_env)
        async with stdio_client(params) as (r, w):
            async with ClientSession(r, w) as session:
                await session.initialize()
                enc = await session.call_tool(
                    "ffmpeg_capabilities_list",
                    {"kind": "encoders", "flags": "Video,Hardware", "dir": str(headless_dir), "no_cache": True, "detail": "standard"},
                )
                assert not enc.is_error
                enc_env = json.loads(enc.content[0].text)
                assert enc_env["data"]["count"] >= 2
                assert all(it["hardware"] == "hardware" for it in enc_env["data"]["items"])

                proto = await session.call_tool(
                    "ffmpeg_capabilities_list",
                    {"kind": "protocols", "flags": "Input", "dir": str(headless_dir), "no_cache": True},
                )
                assert not proto.is_error
                proto_env = json.loads(proto.content[0].text)
                assert [it["name"] for it in proto_env["data"]["items"]] == ["file"]

                val = await session.call_tool("ffmpeg_validate", {"dir": str(headless_dir)})
                assert not val.is_error
                val_mcp = json.loads(val.content[0].text)
                assert val_mcp["data"]["status"] == "degraded"
                assert val_mcp["data"]["usable"] is True

    anyio.run(_run_mcp)
