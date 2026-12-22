"""E2E regression tests for v1.4.1 fixes: check-args container hints, --verify-decode, and preflight auto scope."""
from __future__ import annotations

import json
import platform
from pathlib import Path

import httpx
import pytest
from helpers import assert_error, assert_result
from rpc_e2e_helpers import CONNECT_SVC, CONNECT_UNARY_HEADERS, running_rpc_server

pytestmark = pytest.mark.e2e


def test_check_args_verify_decode_and_where_filter_e2e(cli, fake_trio: Path) -> None:
    """Verify --verify-decode propagates through CLI JSON, contractv2, and --where filtering."""
    res = cli.run(
        "--output-format", "json", "--detail", "full",
        "capabilities", "check-args",
        "--dir", str(fake_trio),
        "--no-cache",
        "--verify-decode",
        "--cmd", "ffmpeg -i in.mp4 -c:v libx264 out.mp4",
    )
    data = assert_result(res, "capabilities", "onemoreffmpeg.capability-check-args/v1")
    assert data["verify_decode"] is True
    assert len(data["results"]) == 1
    item = data["results"][0]
    assert item["valid"] is True
    assert item["decode_status"] == "passed"
    assert item["decode_command"] != ""

    filtered = cli.run(
        "--output-format", "json", "--detail", "standard",
        "--where", 'decode_status == "passed"',
        "capabilities", "check-args",
        "--dir", str(fake_trio),
        "--no-cache",
        "--verify-decode",
        "--cmd", "ffmpeg -i in.mp4 -c:v libx264 out.mp4",
    )
    assert filtered.returncode == 0, filtered.stderr
    env = json.loads(filtered.stdout)
    assert env["ok"] is True
    items = env["data"]["results"]
    assert len(items) == 1
    assert items[0]["decode_status"] == "passed"


def test_check_args_mp4_flv_mismatch_suggests_native_container_e2e(cli, fake_trio: Path) -> None:
    """When -c:v flv -f mp4 fails codec muxing, check-args suggests native -f flv container and rewrite."""
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS="flv=Could not write header for output file #0 (incorrect codec parameters ?): Invalid argument",
    )
    res = cli.run(
        "--output-format", "json", "--detail", "full",
        "capabilities", "check-args",
        "--dir", str(fake_trio),
        "--no-cache",
        "--cmd", "ffmpeg -i in.mp4 -c:v flv -f mp4 out.mp4",
        env=env,
    )
    data = assert_result(res, "capabilities", "onemoreffmpeg.capability-check-args/v1")
    item = data["results"][0]
    assert item["valid"] is False
    codes = [d["code"] for d in item["diagnostics"]]
    assert "format_codec_mismatch" in codes
    mismatch = next(d for d in item["diagnostics"] if d["code"] == "format_codec_mismatch")
    assert "-f flv" in mismatch["suggestion"]
    assert item.get("suggested_command", "") != ""
    assert "-f flv" in item["suggested_command"]


def test_preflight_auto_scope_and_invalid_scope_e2e(cli, fake_trio: Path) -> None:
    """Bare preflight and --scope auto both succeed with scope=auto; invalid scope returns OMF-E7005."""
    for extra in ([], ["--scope", "auto"]):
        data = assert_result(
            cli.run(
                "preflight",
                "--dir", str(fake_trio),
                "--no-hardware",
                "--no-cache",
                "--output-format", "json", "--detail", "full",
                *extra,
            ),
            "preflight",
            "onemoreffmpeg.preflight/v1",
        )
        assert data["scope"] == "auto"
        assert data["summary"]["total"] >= 1

    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--scope", "invalid_scope", "--output-format", "json", "--detail", "full"),
        "OMF-E7005",
        2,
    )


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_preflight_empty_and_scope_forwarding_e2e(binary: Path, fake_trio: Path, tmp_path: Path) -> None:
    """Connect-RPC Preflight with empty params defaults to auto; scope and all are forwarded."""
    with running_rpc_server(binary, tmp_path, listen="http://127.0.0.1:0", extra_args=["--insecure-http"]) as (info, _, _):
        with httpx.Client(base_url=info["endpoint"], timeout=30.0, trust_env=False) as hc:
            r_auto = hc.post(
                f"{CONNECT_SVC}/Preflight",
                json={"dir": str(fake_trio), "no_hardware": True, "no_cache": True, "detail": "standard"},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert r_auto.status_code == 200, r_auto.text
            body_auto = r_auto.json()
            assert body_auto["exit_code"] == 0, body_auto
            assert body_auto["payload"]["data"]["scope"] == "auto"

            r_hw = hc.post(
                f"{CONNECT_SVC}/Preflight",
                json={"dir": str(fake_trio), "scope": "hardware", "no_cache": True, "detail": "standard"},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert r_hw.status_code == 200, r_hw.text
            body_hw = r_hw.json()
            assert body_hw["exit_code"] == 0, body_hw
            assert body_hw["payload"]["data"]["scope"] == "hardware"

            r_all = hc.post(
                f"{CONNECT_SVC}/Preflight",
                json={"dir": str(fake_trio), "all": True, "no_hardware": True, "no_cache": True, "detail": "standard"},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert r_all.status_code == 200, r_all.text
            body_all = r_all.json()
            assert body_all["exit_code"] == 0, body_all
            assert body_all["payload"]["data"]["scope"] == "all"
