"""E2E tests for RPC security hardening, CBOR CallRaw decoding, experimental typed NDJSON,
flag naming isolation (--rpc-codec / --output-file), completion, and PowerShell-friendly params UX."""
from __future__ import annotations

import json
import platform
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
