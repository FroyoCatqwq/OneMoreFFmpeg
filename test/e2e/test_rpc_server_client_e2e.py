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

        for codec in ("json", "cbor"):
            r_http_exec = run_cli(
                omf_bin,
                ["--detail", "full", "client", "--endpoint", http_info["endpoint"], "--rpc-codec", codec, "exec", "--", "version"],
                env=env,
            )
            assert r_http_exec.returncode == 0, r_http_exec.stderr
            assert parse_json(r_http_exec.stdout) == direct_env

        r_stream = run_cli(
            omf_bin,
            ["--detail", "standard", "client", "--endpoint", http_info["endpoint"], "--rpc-codec", "cbor", "exec", "--stream", "--", "version"],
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
