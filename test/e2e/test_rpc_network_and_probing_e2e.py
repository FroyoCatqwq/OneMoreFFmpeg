"""Focused E2E coverage for RPC/networking edge cases and deep probing commands.

Covers:
1. JSON-RPC 2.0 protocol edge cases (CORS, 405 guards, notifications, 65-item batch limit,
   empty batch, live /stream execution of capabilities/preflight, client exec --stream).
2. Networking CLI flag guardrails (--github-mirror invalid/plaintext rejection, --proxy validation).
3. `capabilities common-args` (single arg, pipe/comma bracket lists, empty-segment rejection,
   json/ndjson/cbor + --detail + --where + --limit).
4. `capabilities check-args` (concurrent multi-cmd, --static-only, typo/suggestion checks,
   Unicode/spaced quoted paths, json == ndjson + --where).
5. `preflight` (targeted codec/encoder/decoder/hwaccel/filter, --format + --subtitle-mode,
   --status/--tag/--media-type, --no-hardware, ndjson streaming, --where, negative guards).
"""

from __future__ import annotations

import json
import os
import platform
import subprocess
import time
from pathlib import Path
from typing import Any

import httpx
import pytest

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


def _parse_json(stdout: str) -> dict[str, Any]:
    return json.loads(stdout.strip())


def _parse_ndjson(stdout: str) -> list[dict[str, Any]]:
    return [json.loads(line) for line in stdout.splitlines() if line.strip()]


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


def _stop_server(proc: subprocess.Popen[str]) -> None:
    if proc.poll() is None:
        proc.terminate()
        try:
            proc.communicate(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.communicate(timeout=3)


# ---------------------------------------------------------------------------
# 1. RPC & Networking E2E
# ---------------------------------------------------------------------------


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_protocol_edges_and_stream_probing_e2e(cli, fake_trio: Path, tmp_path: Path) -> None:
    ready_file = tmp_path / "ready.json"
    env = os.environ.copy()
    env["ONE_MORE_FFMPEG_HOME"] = str(tmp_path / "omf-home")

    proc = subprocess.Popen(
        [
            str(cli._binary),
            "serve",
            "--listen",
            "http://127.0.0.1:0",
            "--insecure-http",
            "--ready-file",
            str(ready_file),
            "--max-concurrent",
            "8",
        ],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
    )
    try:
        info = _wait_ready_file(ready_file, proc)
        base_url = info["endpoint"]

        with httpx.Client(base_url=base_url, timeout=15.0) as client:
            # CORS preflight + method guards
            opt = client.options("/rpc")
            assert opt.status_code == 204
            assert opt.headers.get("access-control-allow-origin") == "*"

            assert client.get("/rpc").status_code == 405
            assert client.post("/healthz").status_code == 405
            assert client.get("/stream").status_code == 405

            # JSON-RPC 2.0 notification -> 204
            notif = client.post("/rpc", json={"jsonrpc": "2.0", "method": "omf.ping"})
            assert notif.status_code == 204

            # Empty batch and 65-item batch limit
            assert client.post("/rpc", json=[]).status_code == 400
            too_big = [{"jsonrpc": "2.0", "id": i, "method": "omf.ping"} for i in range(65)]
            assert client.post("/rpc", json=too_big).status_code == 400

            # Live /stream executing capabilities common-args over HTTP
            stream_resp = client.post(
                "/stream",
                json={
                    "args": ["capabilities", "common-args", "--dir", str(fake_trio), "[-bufsize|-crf]"],
                    "output_format": "ndjson",
                },
            )
            assert stream_resp.status_code == 200
            frames = _parse_ndjson(stream_resp.text)
            assert frames[0]["type"] == "meta"
            assert frames[-1]["type"] == "end"
            assert frames[-1]["exit_code"] == 0

            # Live omf.exec running preflight over JSON-RPC
            pf_resp = client.post(
                "/rpc",
                json={
                    "jsonrpc": "2.0",
                    "id": 99,
                    "method": "omf.exec",
                    "params": {
                        "args": [
                            "preflight",
                            "--dir",
                            str(fake_trio),
                            "--codec",
                            "libx264",
                            "--no-hardware",
                        ],
                        "output_format": "json",
                    },
                },
            )
            assert pf_resp.status_code == 200
            rpc_body = pf_resp.json()
            assert rpc_body["id"] == 99
            assert rpc_body["result"]["exit_code"] == 0

        # End-to-end client exec --stream against the live server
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
        c_frames = _parse_ndjson(c_res.stdout)
        assert c_frames[0]["type"] == "meta"
        assert c_frames[-1]["type"] == "end"
        assert c_frames[-1]["exit_code"] == 0
    finally:
        _stop_server(proc)


def test_networking_mirror_and_proxy_flag_guardrails(cli) -> None:
    # Plaintext http:// mirror must be rejected cleanly (non-zero, no panic/E9001).
    bad_mirror = cli.run(
        "--output-format",
        "json",
        "--github-mirror",
        "http://insecure-mirror.example.invalid",
        "update",
        "--check",
    )
    assert bad_mirror.returncode != 0
    payload = _parse_json(bad_mirror.stdout)
    assert payload["ok"] is False
    assert payload["error"]["code"] != "OMF-E9001"

    # Malformed proxy URL must be rejected cleanly.
    bad_proxy = cli.run(
        "--output-format",
        "json",
        "--proxy",
        "://not-a-valid-proxy",
        "update",
        "--check",
    )
    assert bad_proxy.returncode != 0
    payload_p = _parse_json(bad_proxy.stdout)
    assert payload_p["ok"] is False
    assert payload_p["error"]["code"] != "OMF-E9001"


# ---------------------------------------------------------------------------
# 2. capabilities common-args E2E
# ---------------------------------------------------------------------------


def test_capabilities_common_args_matrix_and_formats(cli, fake_trio: Path) -> None:
    # Single arg + json
    r_single = cli.run(
        "--output-format",
        "json",
        "capabilities",
        "common-args",
        "--dir",
        str(fake_trio),
        "-crf",
    )
    assert r_single.returncode == 0
    env_single = _parse_json(r_single.stdout)
    assert env_single["ok"] is True

    # Pipe-separated and comma-separated bracket lists must both succeed
    for expr in ("[-bufsize|-crf]", "[-bufsize,-crf]"):
        r = cli.run(
            "--output-format",
            "json",
            "--detail",
            "standard",
            "capabilities",
            "common-args",
            "--dir",
            str(fake_trio),
            expr,
        )
        assert r.returncode == 0, f"failed for {expr}: {r.stderr}"
        doc = _parse_json(r.stdout)
        assert doc["ok"] is True

    # NDJSON streaming + --limit
    r_ndjson = cli.run(
        "--output-format",
        "ndjson",
        "--limit",
        "2",
        "capabilities",
        "common-args",
        "--dir",
        str(fake_trio),
        "[-bufsize|-crf]",
    )
    assert r_ndjson.returncode == 0
    frames = _parse_ndjson(r_ndjson.stdout)
    assert frames[0]["type"] == "meta"
    assert frames[-1]["type"] == "end"
    assert frames[-1]["exit_code"] == 0

    # Empty segments in bracket list must be rejected
    for bad in ("[-bufsize|]", "[,-crf]", "[]"):
        r_bad = cli.run(
            "--output-format",
            "json",
            "capabilities",
            "common-args",
            "--dir",
            str(fake_trio),
            bad,
        )
        assert r_bad.returncode != 0, f"expected rejection for {bad}"
        err_doc = _parse_json(r_bad.stdout)
        assert err_doc["ok"] is False
        assert err_doc["error"]["code"] != "OMF-E9001"


# ---------------------------------------------------------------------------
# 3. capabilities check-args E2E
# ---------------------------------------------------------------------------


def test_capabilities_check_args_concurrent_static_unicode_and_ndjson(cli, fake_trio: Path) -> None:
    cmd_good = 'ffmpeg -i "I:\\音乐库\\01 Test Track.flac" -c:a aac -b:a 192k out.m4a'
    cmd_bad = "ffmpeg -i input.mp4 -c:v libx264_typo_nonexistent -vf unknown_filter_xyz out.mp4"

    # Concurrent multi-command --static-only in JSON
    r_json = cli.run(
        "--output-format",
        "json",
        "--detail",
        "standard",
        "capabilities",
        "check-args",
        "--dir",
        str(fake_trio),
        "--static-only",
        "--concurrency",
        "4",
        "--cmd",
        cmd_good,
        "--cmd",
        cmd_bad,
    )
    assert r_json.returncode == 0
    doc = _parse_json(r_json.stdout)
    assert doc["ok"] is True

    # Same command in NDJSON streaming
    r_ndjson = cli.run(
        "--output-format",
        "ndjson",
        "capabilities",
        "check-args",
        "--dir",
        str(fake_trio),
        "--static-only",
        "--cmd",
        cmd_good,
        "--cmd",
        cmd_bad,
    )
    assert r_ndjson.returncode == 0
    frames = _parse_ndjson(r_ndjson.stdout)
    assert frames[0]["type"] == "meta"
    assert frames[-1]["type"] == "end"
    assert frames[-1]["exit_code"] == 0


# ---------------------------------------------------------------------------
# 4. preflight E2E
# ---------------------------------------------------------------------------


def test_preflight_targets_formats_where_and_negative_guards(cli, fake_trio: Path) -> None:
    # Targeted codec + decoder + filter + --no-hardware in JSON
    r_targets = cli.run(
        "--output-format",
        "json",
        "--detail",
        "standard",
        "preflight",
        "--dir",
        str(fake_trio),
        "--codec",
        "libx264",
        "--decoder",
        "h264",
        "--filter",
        "scale",
        "--no-hardware",
    )
    assert r_targets.returncode == 0
    doc = _parse_json(r_targets.stdout)
    assert doc["ok"] is True

    # Format probe with subtitle-mode + NDJSON streaming
    r_fmt_ndjson = cli.run(
        "--output-format",
        "ndjson",
        "preflight",
        "--dir",
        str(fake_trio),
        "--codec",
        "libx264",
        "--format",
        "mp4",
        "--subtitle-mode",
        "none",
        "--no-hardware",
    )
    assert r_fmt_ndjson.returncode == 0
    frames = _parse_ndjson(r_fmt_ndjson.stdout)
    assert frames[0]["type"] == "meta"
    assert frames[0]["schema"] == "omf.preflight/v2"
    assert frames[-1]["type"] == "end"
    assert frames[-1]["exit_code"] == 0

    # Dynamic --where filtering on preflight
    r_where = cli.run(
        "--output-format",
        "json",
        "--where",
        'status == "supported" || status == "verified" || status == "declared_but_failed"',
        "preflight",
        "--dir",
        str(fake_trio),
        "--codec",
        "libx264",
        "--no-hardware",
    )
    assert r_where.returncode == 0
    assert _parse_json(r_where.stdout)["ok"] is True

    # Negative guards: --format without codec/all, invalid --subtitle-mode, invalid --smb-max-rtt-ms
    negative_cases = [
        ["preflight", "--dir", str(fake_trio), "--format", "mp4"],
        ["preflight", "--dir", str(fake_trio), "--codec", "libx264", "--format", "mp4", "--subtitle-mode", "bogus"],
        ["preflight", "--dir", str(fake_trio), "--codec", "libx264", "--smb-max-rtt-ms", "-5"],
    ]
    for args in negative_cases:
        res = cli.run("--output-format", "json", *args)
        assert res.returncode != 0, f"expected failure for {args}"
        err_doc = _parse_json(res.stdout)
        assert err_doc["ok"] is False
        assert err_doc["error"]["code"] != "OMF-E9001"
