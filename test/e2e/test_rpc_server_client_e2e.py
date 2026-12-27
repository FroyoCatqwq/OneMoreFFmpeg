"""E2E tests for Local IPC, Plaintext HTTP, and TLS 1.3 HTTP/3->H2->H1.1 Connect-RPC v2 parity."""
from __future__ import annotations

import json
import os
import platform
import ssl
import subprocess
from pathlib import Path

import cbor2
import httpx
import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import (
    CONNECT_CBOR_STREAM_HEADERS,
    CONNECT_CBOR_UNARY_HEADERS,
    CONNECT_SVC,
    CONNECT_UNARY_HEADERS,
    decode_connect_cbor_stream_frames,
    encode_connect_cbor_envelope,
    parse_json,
    run_cli,
    running_rpc_server,
    stop_server,
    wait_ready_file,
)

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
        assert local_info["protocol"] == "omf.rpc/v2"
        assert http_info["transport"] == "http"

        r_ping = run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", local_info["endpoint"], "ping"],
            env=env,
        )
        assert r_ping.returncode == 0, r_ping.stderr
        assert json.loads(r_ping.stdout) == IsPartialDict(ok=True, transport=expected_local_transport, protocol="omf.rpc/v2")

        r_methods = run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", http_info["endpoint"], "methods"],
            env=env,
        )
        assert r_methods.returncode == 0, r_methods.stderr
        method_names = {m["name"] for m in json.loads(r_methods.stdout)["methods"]}
        assert {"omf.ping", "omf.methods", "omf.exec", "omf.exec.stream", "omf.version", "omf.hardware"}.issubset(method_names)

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

        for codec in ("json", "cbor", "ndjson"):
            r_http_exec = run_cli(
                omf_bin,
                ["--detail", "full", "client", "--endpoint", http_info["endpoint"], "--rpc-codec", codec, "exec", "--", "version"],
                env=env,
            )
            assert r_http_exec.returncode == 0, r_http_exec.stderr
            assert parse_json(r_http_exec.stdout) == direct_env

        # Plaintext HTTP default negotiates h2c; forcing --disable-http2 emits OMF-W1009 deprecation warning.
        r_h2c_ping = run_cli(
            omf_bin,
            ["--output-format", "json", "client", "--endpoint", http_info["endpoint"], "--rpc-codec", "ndjson", "ping"],
            env=env,
        )
        assert r_h2c_ping.returncode == 0, r_h2c_ping.stderr
        h2c_ping_data = json.loads(r_h2c_ping.stdout)
        assert h2c_ping_data == IsPartialDict(ok=True, http_protocol="h2c")
        assert "ndjson" in h2c_ping_data["codecs"]
        assert "http/1.1" in h2c_ping_data["deprecated_protocols"]

        r_stream = run_cli(
            omf_bin,
            ["--detail", "standard", "client", "--endpoint", http_info["endpoint"], "--rpc-codec", "ndjson", "exec", "--stream", "--", "version"],
            env=env,
        )
        assert r_stream.returncode == 0, r_stream.stderr
        frames = [json.loads(line) for line in r_stream.stdout.splitlines() if line.strip()]
        assert frames[0]["type"] == "meta"
        assert frames[-1]["type"] == "end"

        with httpx.Client(base_url=http_info["endpoint"], timeout=10.0, trust_env=False) as hc:
            preflight = hc.options(f"{CONNECT_SVC}/Ping")
            assert preflight.status_code == 204
            assert preflight.headers.get("access-control-allow-origin") == "*"

            hz = hc.get("/healthz")
            assert hz.status_code == 200
            assert hz.json() == IsPartialDict(ok=True, status="ready", protocol="omf.rpc/v2")
            assert hz.headers.get("deprecation") == "true"
            assert hz.headers.get("x-omf-deprecated-protocol") == "http/1.1"
            assert "OMF-W1009" in hz.headers.get("warning", "")

            # Direct raw NDJSON streaming via Accept: application/x-ndjson
            raw_nd = hc.post(
                f"{CONNECT_SVC}/Version",
                json={"detail": "compact"},
                headers={"Content-Type": "application/json", "Accept": "application/x-ndjson"},
            )
            assert raw_nd.status_code == 200, raw_nd.text
            assert "application/x-ndjson" in raw_nd.headers.get("content-type", "")
            raw_nd_frames = [json.loads(line) for line in raw_nd.text.splitlines() if line.strip()]
            assert raw_nd_frames[0]["type"] == "meta"
            assert raw_nd_frames[-1]["type"] == "end"

            ver = hc.post(f"{CONNECT_SVC}/Version", json={"detail": "compact"}, headers=CONNECT_UNARY_HEADERS)
            assert ver.status_code == 200
            assert ver.json() == IsPartialDict(exit_code=0, format="json")

            # Direct CBOR consumer (cbor2): ExecResult.payload must be a native CBOR map (dict), never bytes.
            ver_cbor = hc.post(
                f"{CONNECT_SVC}/Version",
                content=cbor2.dumps({"detail": "compact"}),
                headers=CONNECT_CBOR_UNARY_HEADERS,
            )
            assert ver_cbor.status_code == 200
            ver_cbor_decoded = cbor2.loads(ver_cbor.content)
            assert isinstance(ver_cbor_decoded, dict)
            assert ver_cbor_decoded["exit_code"] == 0
            assert ver_cbor_decoded["format"] == "json"
            assert "frames" not in ver_cbor_decoded
            assert not isinstance(ver_cbor_decoded["payload"], (bytes, bytearray))
            assert isinstance(ver_cbor_decoded["payload"], dict)
            assert ver_cbor_decoded["payload"] == IsPartialDict(ok=True, schema="omf.version/v2")

            # Direct CBOR consumer for unary output_format=ndjson: ExecResult.frames is list[dict].
            doc_nd_cbor = hc.post(
                f"{CONNECT_SVC}/Doctor",
                content=cbor2.dumps({"detail": "compact", "output_format": "ndjson"}),
                headers=CONNECT_CBOR_UNARY_HEADERS,
            )
            assert doc_nd_cbor.status_code == 200
            doc_nd_decoded = cbor2.loads(doc_nd_cbor.content)
            assert "payload" not in doc_nd_decoded
            assert doc_nd_decoded["format"] == "ndjson"
            assert isinstance(doc_nd_decoded["frames"], list) and len(doc_nd_decoded["frames"]) >= 2
            assert all(isinstance(f, dict) for f in doc_nd_decoded["frames"])
            assert doc_nd_decoded["frames"][0]["type"] == "meta"
            assert doc_nd_decoded["frames"][-1]["type"] == "end"

            # Direct CBOR consumer for Connect server-streaming: each StreamFrameMessage.frame is a native dict.
            stream_cbor = hc.post(
                f"{CONNECT_SVC}/ExecStream",
                content=encode_connect_cbor_envelope({"args": ["version"], "detail": "compact"}),
                headers=CONNECT_CBOR_STREAM_HEADERS,
            )
            assert stream_cbor.status_code == 200
            cbor_frames = decode_connect_cbor_stream_frames(stream_cbor.content)
            assert len(cbor_frames) >= 3
            assert cbor_frames[0]["type"] == "meta"
            assert cbor_frames[-1]["type"] == "end"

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


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_tls13_http3_cbor_and_protocol_fallback_e2e(cli, tmp_path: Path) -> None:
    """Verify real TLS 1.3 HTTP/3, CBOR wire codec, and HTTP/2 + HTTP/1.1 fallbacks via CLI."""
    ca_path = tmp_path / "server-ca.pem"
    with running_rpc_server(
        cli._binary,
        tmp_path,
        listen="https://127.0.0.1:0",
        insecure_http=False,
        extra_args=["--tls-self-signed", "--tls-ca-out", str(ca_path)],
        ready_name="tls-ready.json",
    ) as (info, _proc, env):
        assert info["transport"] == "https"
        assert "h3" in info["protocols"]
        assert "h2" in info["protocols"]
        assert ca_path.exists()

        # Default HTTPS client negotiates HTTP/3 with CBOR codec.
        r_h3 = run_cli(
            cli._binary,
            ["--output-format", "json", "client", "--endpoint", info["endpoint"], "--tls-ca", str(ca_path), "--rpc-codec", "cbor", "ping"],
            env=env,
        )
        assert r_h3.returncode == 0, r_h3.stderr
        assert json.loads(r_h3.stdout) == IsPartialDict(ok=True, http_protocol="h3")

        # --disable-http3 falls back cleanly to HTTP/2 over TLS 1.3.
        r_h2 = run_cli(
            cli._binary,
            ["--output-format", "json", "client", "--endpoint", info["endpoint"], "--tls-ca", str(ca_path), "--disable-http3", "ping"],
            env=env,
        )
        assert r_h2.returncode == 0, r_h2.stderr
        assert json.loads(r_h2.stdout) == IsPartialDict(ok=True, http_protocol="h2")

        # --disable-http3 --disable-http2 falls back cleanly to HTTP/1.1 over TLS 1.3.
        r_h1 = run_cli(
            cli._binary,
            [
                "--output-format",
                "json",
                "client",
                "--endpoint",
                info["endpoint"],
                "--tls-ca",
                str(ca_path),
                "--disable-http3",
                "--disable-http2",
                "ping",
            ],
            env=env,
        )
        assert r_h1.returncode == 0, r_h1.stderr
        assert json.loads(r_h1.stdout) == IsPartialDict(ok=True, http_protocol="http/1.1")
        assert "OMF-W1009" in r_h1.stderr

        # Direct CBOR unary + streaming verification over TLS 1.3 confirms native CBOR maps (dict, not bytes).
        tls_ctx = ssl.create_default_context(cafile=str(ca_path))
        with httpx.Client(base_url=info["endpoint"], verify=tls_ctx, timeout=10.0, trust_env=False) as tls_hc:
            tls_ver = tls_hc.post(
                f"{CONNECT_SVC}/Version",
                content=cbor2.dumps({"detail": "full"}),
                headers=CONNECT_CBOR_UNARY_HEADERS,
            )
            assert tls_ver.status_code == 200
            tls_decoded = cbor2.loads(tls_ver.content)
            assert isinstance(tls_decoded["payload"], dict)
            assert tls_decoded["payload"] == IsPartialDict(ok=True, schema="omf.version/v2")

            tls_stream = tls_hc.post(
                f"{CONNECT_SVC}/ExecStream",
                content=encode_connect_cbor_envelope({"args": ["version"], "detail": "compact"}),
                headers=CONNECT_CBOR_STREAM_HEADERS,
            )
            assert tls_stream.status_code == 200
            tls_frames = decode_connect_cbor_stream_frames(tls_stream.content)
            assert tls_frames[0]["type"] == "meta"
            assert tls_frames[-1]["type"] == "end"


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_strict_quic_h2c_and_disable_http1_e2e(cli, tmp_path: Path) -> None:
    """Verify strict quic:///h3://, strict h2c://, and --disable-http1 reject deprecated HTTP/1.1."""
    # 1. Legacy h2c:// alias normalizes endpoint to http:// (with http_url) while still enforcing strict h2c.
    with running_rpc_server(
        cli._binary,
        tmp_path,
        listen="h2c://127.0.0.1:0",
        insecure_http=True,
        ready_name="strict-h2c-ready.json",
    ) as (h2c_info, _proc, env):
        assert h2c_info["endpoint"].startswith("http://")
        assert h2c_info.get("http_url") == h2c_info["endpoint"]
        assert h2c_info["protocols"] == ["h2c"]
        assert not h2c_info.get("deprecated_protocols")

        r_ok = run_cli(
            cli._binary,
            ["--output-format", "json", "client", "--endpoint", h2c_info["endpoint"], "--rpc-codec", "ndjson", "ping"],
            env=env,
        )
        assert r_ok.returncode == 0, r_ok.stderr
        assert json.loads(r_ok.stdout) == IsPartialDict(ok=True, http_protocol="h2c")

        plain_ep = h2c_info["endpoint"]
        r_h1_fail = run_cli(
            cli._binary,
            ["client", "--endpoint", plain_ep, "--disable-http2", "ping"],
            env=env,
        )
        assert r_h1_fail.returncode != 0, "expected HTTP/1.1 client to fail against strict h2c:// server"

    # 2. Strict quic:// server exposes quic:// endpoint + https:// http_url, accepts quic:// and deprecated h3:// alias, and rejects TCP-only clients.
    ca_path = tmp_path / "strict-quic-ca.pem"
    with running_rpc_server(
        cli._binary,
        tmp_path,
        listen="quic://127.0.0.1:0",
        insecure_http=False,
        extra_args=["--tls-self-signed", "--tls-ca-out", str(ca_path)],
        ready_name="strict-quic-ready.json",
    ) as (q_info, _proc, env):
        assert q_info["endpoint"].startswith("quic://")
        assert q_info.get("http_url", "").startswith("https://")
        assert q_info["protocols"] == ["h3"]
        assert not q_info.get("deprecated_protocols")

        for scheme in ("quic://", "h3://"):
            ep = q_info["endpoint"].replace("quic://", scheme, 1)
            r_q = run_cli(
                cli._binary,
                ["--output-format", "json", "client", "--endpoint", ep, "--tls-ca", str(ca_path), "--rpc-codec", "ndjson", "ping"],
                env=env,
            )
            assert r_q.returncode == 0, f"{scheme}: {r_q.stderr}"
            if scheme == "h3://":
                assert "OMF-W1010" in r_q.stderr
            assert json.loads(r_q.stdout) == IsPartialDict(ok=True, http_protocol="h3")

        https_ep = q_info["endpoint"].replace("quic://", "https://", 1)
        r_tcp_fail = run_cli(
            cli._binary,
            ["client", "--endpoint", https_ep, "--tls-ca", str(ca_path), "--disable-http3", "ping"],
            env=env,
        )
        assert r_tcp_fail.returncode != 0, "expected TCP-only client to fail against strict quic:// server"


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_bearer_auth_all_17_procedures_and_raw_ndjson_e2e(cli, fake_trio: Path, tmp_path: Path) -> None:
    """Verify --auth-token / OMF_RPC_TOKEN enforcement, X-Request-Id, and all 17 Connect-RPC v2 procedures."""
    token = "omf-e2e-bearer-token-v142"
    with running_rpc_server(
        cli._binary,
        tmp_path,
        listen="http://127.0.0.1:0",
        insecure_http=True,
        extra_args=["--auth-token", token],
        ready_name="auth-ready.json",
    ) as (info, _proc, env):
        assert info.get("auth_required") is True
        ep = info["endpoint"]

        # 1. Missing token is rejected by CLI client and direct HTTP (401); /healthz stays unauthenticated.
        r_unauth = run_cli(cli._binary, ["client", "--endpoint", ep, "ping"], env=env)
        assert r_unauth.returncode != 0, "expected unauthenticated client ping to fail"

        with httpx.Client(base_url=ep, timeout=10.0, trust_env=False) as hc:
            hz = hc.get("/healthz", headers={"X-Request-Id": "e2e-req-123"})
            assert hz.status_code == 200
            assert hz.json().get("auth_required") is True
            assert hz.headers.get("x-request-id") == "e2e-req-123"

            raw_unauth = hc.post(
                f"{CONNECT_SVC}/Validate",
                json={"dir": str(fake_trio)},
                headers={"Content-Type": "application/json", "Accept": "application/x-ndjson"},
            )
            assert raw_unauth.status_code == 401
            assert "unauthenticated" in raw_unauth.text

            raw_ok = hc.post(
                f"{CONNECT_SVC}/CapabilitiesCheckArgs",
                json={"commands": ["ffmpeg -i in.mp4 -c:v libx264 out.mp4"], "static_only": True, "dir": str(fake_trio)},
                headers={
                    "Authorization": f"Bearer {token}",
                    "Content-Type": "application/json",
                    "Accept": "application/x-ndjson",
                },
            )
            assert raw_ok.status_code == 200, raw_ok.text
            frames = [json.loads(line) for line in raw_ok.text.splitlines() if line.strip()]
            assert frames[0]["type"] == "meta" and frames[-1]["type"] == "end"

        # 2. Authenticated CLI client via OMF_RPC_TOKEN negotiates h2c, lists all 17 methods, and invokes new typed procedures.
        auth_env = env.copy()
        auth_env["OMF_RPC_TOKEN"] = token
        r_ping = run_cli(cli._binary, ["--output-format", "json", "client", "--endpoint", ep, "ping"], env=auth_env)
        assert r_ping.returncode == 0, r_ping.stderr
        assert json.loads(r_ping.stdout) == IsPartialDict(ok=True, auth_required=True, http_protocol="h2c")

        r_methods = run_cli(cli._binary, ["--output-format", "json", "client", "--endpoint", ep, "methods"], env=auth_env)
        assert r_methods.returncode == 0, r_methods.stderr
        methods = json.loads(r_methods.stdout)["methods"]
        assert len(methods) == 19
        method_names = {m["name"] for m in methods}
        assert {
            "omf.validate",
            "omf.capabilities.topic",
            "omf.capabilities.options",
            "omf.capabilities.profile",
            "omf.capabilities.common_args",
            "omf.capabilities.inspect",
            "omf.capabilities.batch",
            "omf.capabilities.check_args",
        }.issubset(method_names)

        for proc, payload in [
            ("/omf.v2.Service/Validate", {"dir": str(fake_trio), "detail": "compact"}),
            ("/omf.v2.Service/CapabilitiesTopic", {"topic": "long", "dir": str(fake_trio)}),
            ("/omf.v2.Service/CapabilitiesOptions", {"scope": "long", "dir": str(fake_trio)}),
            ("/omf.v2.Service/CapabilitiesProfile", {"dir": str(fake_trio), "detail": "standard"}),
            ("/omf.v2.Service/CapabilitiesCommonArgs", {"arg": "-crf", "dir": str(fake_trio)}),
            ("/omf.v2.Service/CapabilitiesInspect", {"args": ["-c:v", "libx264"], "dir": str(fake_trio)}),
            ("/omf.v2.Service/CapabilitiesBatch", {"lists": ["encoders"], "dir": str(fake_trio)}),
            ("/omf.v2.Service/CapabilitiesCheckArgs", {"commands": ["ffmpeg -i in.mp4 -c:v libx264 out.mp4"], "static_only": True, "dir": str(fake_trio)}),
        ]:
            r_call = subprocess.run(
                [str(cli._binary), "client", "--endpoint", ep, "--rpc-codec", "ndjson", "call", proc, "--params", "-"],
                input=json.dumps(payload),
                capture_output=True,
                text=True,
                encoding="utf-8",
                env=auth_env,
                timeout=20,
                check=False,
            )
            assert r_call.returncode == 0, f"{proc} failed: {r_call.stderr}\n{r_call.stdout}"
            body = json.loads(r_call.stdout)
            assert body["exit_code"] == 0, f"{proc}: {body}"
