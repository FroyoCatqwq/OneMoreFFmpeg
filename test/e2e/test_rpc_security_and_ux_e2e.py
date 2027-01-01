"""E2E tests for RPC security hardening, CBOR CallRaw decoding, experimental typed NDJSON,
flag naming isolation (--rpc-codec / --output-file), completion, and PowerShell-friendly params UX."""
from __future__ import annotations

import json
import platform
import struct
import subprocess
from pathlib import Path

import httpx
import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import (
    CONNECT_SVC,
    CONNECT_UNARY_HEADERS,
    run_cli,
    running_rpc_server,
)

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_security_injection_and_dangerous_commands_blocked_e2e(cli, fake_trio: Path, tmp_path: Path) -> None:
    """Verify remote RPC blocks dangerous/mutating commands, flag bypasses, SSRF inputs, and unsafe check-args probes."""
    pwn_file = tmp_path / "pwned-should-not-exist.txt"

    with running_rpc_server(cli._binary, tmp_path, ready_name="sec-e2e-ready.json") as (info, _proc, env):
        base_url = info["endpoint"]
        with httpx.Client(base_url=base_url, timeout=15.0, trust_env=False) as hc:
            blocked_exec_args = [
                ["install", "--apply"],
                ["one-install"],
                ["uninstall", "--purge", "--apply"],
                ["upgrade"],
                ["update", "--apply"],
                ["download", "--url", "https://example.invalid/ffmpeg.zip"],
                ["env", "set", "--apply"],
                ["provider", "add", "--id", "evil"],
                ["completion", "install"],
                ["serve", "--listen", "http://127.0.0.1:0", "--insecure-http"],
                ["--quiet", "serve"],
                ["--no-cache", "client", "ping"],
                ["version", "--output-file", str(pwn_file)],
                ["version", "-output-file", str(pwn_file)],
                ["version", "--output", str(pwn_file)],
                ["version", "--cache-dir", str(tmp_path / "evil-cache")],
                ["version", "--proxy", "http://127.0.0.1:1"],
                ["detect", "--scan", "--roots", "/"],
                ["version", "--help"],
                ["preflight", "--input", "http://169.254.169.254/latest/meta-data/"],
                ["preflight", "--input", "file:///etc/passwd"],
                ["detect", "--dir", "--generate-shell-completion"],
                ["sh", "-c", "id"],
            ]
            for args in blocked_exec_args:
                resp = hc.post(f"{CONNECT_SVC}/Exec", json={"args": args}, headers=CONNECT_UNARY_HEADERS)
                assert resp.status_code >= 400, f"expected HTTP 4xx rejection for args={args}, got {resp.status_code} {resp.text}"

            # SSRF scheme in typed Preflight procedure must be rejected.
            pf_ssrf = hc.post(
                f"{CONNECT_SVC}/Preflight",
                json={"input": "http://169.254.169.254/latest/meta-data/"},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert pf_ssrf.status_code >= 400

            # Unsafe FFmpeg side-effect flags in check-args over RPC must be blocked without touching disk.
            ca_resp = hc.post(
                f"{CONNECT_SVC}/Exec",
                json={
                    "args": [
                        "capabilities",
                        "check-args",
                        "--dir",
                        str(fake_trio),
                        f"ffmpeg -report -i in.mp4 -progress {pwn_file} -c:v libx264 out.mp4",
                    ],
                    "detail": "full",
                },
                headers=CONNECT_UNARY_HEADERS,
            )
            assert ca_resp.status_code == 200
            ca_body = ca_resp.json()
            assert ca_body["payload"]["ok"] is True
            result0 = ca_body["payload"]["data"]["results"][0]
            assert result0["valid"] is False
            assert any(d["code"] == "unsafe_probe_option" for d in result0["diagnostics"]), result0

            # Shell metacharacters must never execute commands; handled safely as plain strings.
            meta_resp = hc.post(
                f"{CONNECT_SVC}/CapabilitiesList",
                json={"kind": "encoders", "dir": str(fake_trio), "where": "name == '$(whoami);id|calc'"},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert meta_resp.status_code == 200
            assert meta_resp.json()["exit_code"] == 0
            assert meta_resp.json()["payload"]["data"]["count"] == 0

            # Typed RPC experimental output_format=ndjson works cleanly on Doctor / Version / CapabilitiesList.
            for proc_path, payload in [
                (f"{CONNECT_SVC}/Version", {"detail": "compact", "output_format": "ndjson"}),
                (f"{CONNECT_SVC}/Doctor", {"detail": "compact", "output_format": "ndjson"}),
                (f"{CONNECT_SVC}/CapabilitiesList", {"kind": "encoders", "dir": str(fake_trio), "output_format": "ndjson", "limit": 2}),
            ]:
                nd_resp = hc.post(proc_path, json=payload, headers=CONNECT_UNARY_HEADERS)
                assert nd_resp.status_code == 200, nd_resp.text
                nd_json = nd_resp.json()
                assert nd_json == IsPartialDict(exit_code=0, format="ndjson")
                assert nd_json["frames"][0]["type"] == "meta"
                assert nd_json["frames"][-1]["type"] == "end"

        # CLI client call with --rpc-codec cbor + --params-file (UTF-8 BOM) & --params - (stdin)
        # must return decoded JSON payload object (never base64).
        params_file = tmp_path / "doctor_bom.json"
        params_file.write_bytes(b"\xef\xbb\xbf" + json.dumps({"detail": "compact"}).encode("utf-8"))

        r_file = run_cli(
            cli._binary,
            [
                "client",
                "--endpoint",
                base_url,
                "--rpc-codec",
                "cbor",
                "call",
                "/omf.v2.Service/Doctor",
                "--params-file",
                str(params_file),
            ],
            env=env,
        )
        assert r_file.returncode == 0, r_file.stderr
        parsed_file = json.loads(r_file.stdout)
        assert isinstance(parsed_file["payload"], dict), f"expected dict payload under CBOR, got: {parsed_file}"
        assert parsed_file["payload"]["schema"] == "omf.doctor/v2"

        r_stdin = subprocess.run(
            [
                str(cli._binary),
                "client",
                "--endpoint",
                base_url,
                "--rpc-codec",
                "cbor",
                "call",
                "/omf.v2.Service/Doctor",
                "--params",
                "-",
            ],
            input=json.dumps({"detail": "compact", "output_format": "ndjson"}),
            capture_output=True,
            text=True,
            env=env,
            timeout=15,
            check=False,
        )
        assert r_stdin.returncode == 0, r_stdin.stderr
        parsed_stdin = json.loads(r_stdin.stdout)
        assert parsed_stdin["format"] == "ndjson"
        assert isinstance(parsed_stdin["frames"][0], dict)

        # CBOR CallRaw parity for CapabilitiesOptions and CapabilitiesProfile returns decoded JSON dict payload (never base64).
        for proc_name, payload_obj in (
            ("/omf.v2.Service/CapabilitiesOptions", {"scope": "long", "dir": str(fake_trio), "no_cache": True}),
            ("/omf.v2.Service/CapabilitiesProfile", {"dir": str(fake_trio), "no_cache": True}),
        ):
            pf_file = tmp_path / f"{proc_name.rsplit('/', 1)[-1]}.json"
            pf_file.write_text(json.dumps(payload_obj), encoding="utf-8")
            r_cbor = run_cli(
                cli._binary,
                ["client", "--endpoint", base_url, "--rpc-codec", "cbor", "call", proc_name, "--params-file", str(pf_file)],
                env=env,
            )
            assert r_cbor.returncode == 0, f"{proc_name}: {r_cbor.stderr}"
            parsed_cbor = json.loads(r_cbor.stdout)
            assert parsed_cbor["exit_code"] == 0, parsed_cbor
            assert isinstance(parsed_cbor["payload"], dict), f"expected dict payload for {proc_name} over CBOR, got: {parsed_cbor}"
            assert parsed_cbor["payload"]["ok"] is True

        # CapabilitiesCheckArgs accepts >1024 B (<=4096 B) commands over both JSON and CBOR, and rejects >4096 B.
        long_cmd = "ffmpeg -i in.mkv -vf " + ("scale=320:240," * 85) + "scale=160:120 -c:v libx264 out.mkv"
        assert 1200 < len(long_cmd) < 4096
        with httpx.Client(base_url=base_url, timeout=15.0, trust_env=False) as hc_long:
            r_long_json = hc_long.post(
                f"{CONNECT_SVC}/CapabilitiesCheckArgs",
                json={"commands": [long_cmd], "dir": str(fake_trio), "static_only": True, "no_cache": True},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert r_long_json.status_code == 200, r_long_json.text
            assert r_long_json.json()["exit_code"] == 0

            too_long_cmd = "ffmpeg -i in.mkv -vf " + ("scale=320:240," * 320) + "scale=160:120 out.mkv"
            assert len(too_long_cmd) > 4096
            r_too_long = hc_long.post(
                f"{CONNECT_SVC}/CapabilitiesCheckArgs",
                json={"commands": [too_long_cmd], "dir": str(fake_trio), "static_only": True},
                headers=CONNECT_UNARY_HEADERS,
            )
            assert r_too_long.status_code == 400, r_too_long.text

        long_cbor_file = tmp_path / "long_check_args.json"
        long_cbor_file.write_text(
            json.dumps({"commands": [long_cmd], "dir": str(fake_trio), "static_only": True, "no_cache": True}),
            encoding="utf-8",
        )
        r_long_cbor = run_cli(
            cli._binary,
            ["client", "--endpoint", base_url, "--rpc-codec", "cbor", "call", "CapabilitiesCheckArgs", "--params-file", str(long_cbor_file)],
            env=env,
        )
        assert r_long_cbor.returncode == 0, r_long_cbor.stderr
        parsed_long_cbor = json.loads(r_long_cbor.stdout)
        assert parsed_long_cbor["exit_code"] == 0
        assert isinstance(parsed_long_cbor["payload"], dict)

        # Local-only --where and --output-file must be rejected on client and serve.
        for bad_cli in [
            ["--where", "healthy == true", "client", "--endpoint", base_url, "call", "/omf.v2.Service/Doctor"],
            ["--where", "version != ''", "client", "--endpoint", base_url, "exec", "--", "version"],
            ["--output-file", str(pwn_file), "client", "--endpoint", base_url, "ping"],
            ["--where", "ok == true", "serve", "--listen", "http://127.0.0.1:0", "--insecure-http"],
        ]:
            r_bad = run_cli(cli._binary, bad_cli, env=env)
            assert r_bad.returncode != 0, f"expected rejection for {bad_cli}"
            assert "local-only" in r_bad.stderr

    assert not pwn_file.exists(), "security test must never create pwn_file on disk"


def test_rpc_completion_isolation_and_preflight_codec_preserved_e2e(cli) -> None:
    """Verify --rpc-codec completes json/cbor/ndjson while preflight --codec still completes FFmpeg encoders."""
    r_rpc = cli.run("client", "--rpc-codec", "", "--generate-shell-completion")
    assert r_rpc.returncode == 0, r_rpc.stderr
    assert "json:" in r_rpc.stdout and "cbor:" in r_rpc.stdout and "ndjson:" in r_rpc.stdout
    assert "h264_nvenc:" not in r_rpc.stdout and "aac:" not in r_rpc.stdout

    r_call_flags = cli.run("client", "call", "--", "--generate-shell-completion")
    assert r_call_flags.returncode == 0, r_call_flags.stderr
    assert "--rpc-codec:" in r_call_flags.stdout
    assert "--disable-http1:" in r_call_flags.stdout
    assert "--params-file:" in r_call_flags.stdout
    assert "--where:" not in r_call_flags.stdout
    assert "--output-file:" not in r_call_flags.stdout

    r_call_procs = cli.run("client", "call", "", "--generate-shell-completion")
    assert r_call_procs.returncode == 0, r_call_procs.stderr
    assert "/omf.v2.Service/Doctor:" in r_call_procs.stdout

    r_pf = cli.run("preflight", "--codec", "h264_", "--generate-shell-completion")
    assert r_pf.returncode == 0, r_pf.stderr
    assert "h264_nvenc:" in r_pf.stdout


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_header_target_auth_order_and_smuggling_e2e(cli, fake_trio: Path, tmp_path: Path) -> None:
    """Verify /healthz ignores bad X-OMF-Default-* headers, 401 runs before 400, and Connect unary,
    Connect server-stream, and raw NDJSON reject smuggling/UNC/scheme/conflicting headers."""
    token = "e2e-sec-header-tok"
    with running_rpc_server(
        cli._binary,
        tmp_path,
        extra_args=["--auth-token", token],
        ready_name="sec-hdr-ready.json",
    ) as (info, _proc, _env):
        base_url = info["endpoint"]
        auth_hdr = {"Authorization": f"Bearer {token}"}
        with httpx.Client(base_url=base_url, timeout=15.0, trust_env=False) as hc:
            # 1. /healthz stays 200 and ignores malformed/conflicting default-target headers.
            hz = hc.get(
                "/healthz",
                headers={"X-OMF-Default-FFmpeg": "http://evil.example/ff", "X-OMF-Default-Dir": "/conflict"},
            )
            assert hz.status_code == 200, hz.text

            # 2. Unauthenticated bad headers return 401 BEFORE 400 on Connect unary and raw NDJSON.
            for accept in ("application/json", "application/x-ndjson"):
                r_unauth = hc.post(
                    f"{CONNECT_SVC}/Ping",
                    json={},
                    headers={
                        "Content-Type": "application/json",
                        "Accept": accept,
                        "X-OMF-Default-FFmpeg": "http://evil.example/ff",
                        "X-OMF-Default-Dir": "/conflict",
                    },
                )
                assert r_unauth.status_code == 401, f"accept={accept}: {r_unauth.status_code} {r_unauth.text}"

            # 3. Authenticated smuggling/malformed headers fail across Connect unary, Connect stream, and raw NDJSON.
            bad_header_sets = [
                {"X-OMF-Default-FFmpeg": str(fake_trio / "ffmpeg"), "X-OMF-Default-Dir": str(fake_trio)},
                {"X-OMF-Default-Dir": "--usage"},
                {"X-OMF-Default-Installation-Id": "--generate-shell-completion"},
                {"X-OMF-Default-Dir": "--"},
                {"X-OMF-Default-FFmpeg": r"\\evil\share\ffmpeg.exe"},
                {"X-OMF-Default-Dir": r"/\evil\share\ffmpeg"},
                {"X-OMF-Default-FFmpeg": r"\/evil/share/ffmpeg"},
                {"X-OMF-Default-FFmpeg": "http://evil.example/ffmpeg"},
                {"X-OMF-Default-Dir": "file:///etc/passwd"},
            ]
            empty_frame = struct.pack(">BI", 0, 2) + b"{}"
            for bad in bad_header_sets:
                r_unary = hc.post(
                    f"{CONNECT_SVC}/CapabilitiesList",
                    json={"kind": "encoders"},
                    headers={**CONNECT_UNARY_HEADERS, **auth_hdr, **bad},
                )
                assert r_unary.status_code == 400, f"unary bad={bad}: {r_unary.status_code} {r_unary.text}"

                r_stream = hc.post(
                    f"{CONNECT_SVC}/PreflightStream",
                    content=empty_frame,
                    headers={
                        "Content-Type": "application/connect+json",
                        "Connect-Protocol-Version": "1",
                        **auth_hdr,
                        **bad,
                    },
                )
                assert "invalid_argument" in r_stream.text, f"stream bad={bad}: {r_stream.status_code} {r_stream.text}"

                r_nd = hc.post(
                    f"{CONNECT_SVC}/ExecStream",
                    json={"args": ["capabilities", "encoders"]},
                    headers={
                        "Content-Type": "application/json",
                        "Accept": "application/x-ndjson",
                        **auth_hdr,
                        **bad,
                    },
                )
                assert r_nd.status_code == 400, f"ndjson bad={bad}: {r_nd.status_code} {r_nd.text}"
                assert "invalid_argument" in r_nd.text

            # Duplicate conflicting values of the same header also return 400.
            r_dup = hc.post(
                f"{CONNECT_SVC}/Ping",
                json={},
                headers=[
                    ("Authorization", f"Bearer {token}"),
                    ("Content-Type", "application/json"),
                    ("X-OMF-Default-Dir", "/opt/a"),
                    ("X-OMF-Default-Dir", "/opt/b"),
                ],
            )
            assert r_dup.status_code == 400, r_dup.text
