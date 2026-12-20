"""High-concurrency mixed burst, disconnect, and Hypothesis + Faker chaos E2E tests for Connect-RPC v2."""
from __future__ import annotations

import asyncio
import platform
import socket
from pathlib import Path
from urllib.parse import urlparse

import httpx
import pytest
from dirty_equals import IsPartialDict
from faker import Faker
from hypothesis import HealthCheck, given, settings
from hypothesis import strategies as st
from rpc_e2e_helpers import (
    CONNECT_STREAM_HEADERS,
    CONNECT_SVC,
    CONNECT_UNARY_HEADERS,
    decode_connect_stream_frames,
    encode_connect_envelope,
    parse_json,
    run_cli,
    running_rpc_server,
)

pytestmark = [pytest.mark.e2e, pytest.mark.regression]

_FAKER = Faker()


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_high_concurrency_mixed_burst_and_disconnects(cli, tmp_path: Path) -> None:
    """Verify high-concurrency mixed Connect-RPC bursts, abrupt TCP disconnects, and stream aborts."""
    with running_rpc_server(cli._binary, tmp_path, max_concurrent=4, ready_name="conc-ready.json") as (info, _proc, env):
        endpoint = info["endpoint"]
        parsed = urlparse(endpoint)
        host, port = parsed.hostname or "127.0.0.1", parsed.port or 0

        for payload in (
            f"POST {CONNECT_SVC}/Ping HTTP/1.1\r\nHost: localhost\r\n".encode(),
            f"POST {CONNECT_SVC}/Ping HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: 4096\r\n\r\n{{".encode(),
        ):
            with socket.create_connection((host, port), timeout=3.0) as s:
                s.sendall(payload)

        async def run_burst() -> None:
            async with httpx.AsyncClient(base_url=endpoint, timeout=15.0, trust_env=False) as ac:
                async def worker(idx: int) -> None:
                    mode = idx % 4
                    if mode == 0:
                        r = await ac.post(f"{CONNECT_SVC}/Version", json={"detail": "compact"}, headers=CONNECT_UNARY_HEADERS)
                        assert r.status_code == 200
                        assert r.json() == IsPartialDict(exit_code=0)
                    elif mode == 1:
                        r = await ac.post(f"{CONNECT_SVC}/Methods", json={}, headers=CONNECT_UNARY_HEADERS)
                        assert r.status_code == 200
                        assert len(r.json()["methods"]) >= 11
                    elif mode == 2:
                        body = encode_connect_envelope({"args": ["version"], "detail": "compact"})
                        r = await ac.post(f"{CONNECT_SVC}/ExecStream", content=body, headers=CONNECT_STREAM_HEADERS)
                        assert r.status_code == 200
                        frames = decode_connect_stream_frames(r.content)
                        assert frames[0]["type"] == "meta"
                        assert frames[-1]["type"] == "end"
                    else:
                        r = await ac.get("/healthz")
                        assert r.status_code == 200
                        assert r.json()["ok"] is True

                await asyncio.gather(*(worker(i) for i in range(24)))

                body = encode_connect_envelope({"args": ["version"], "detail": "full"})
                async with ac.stream("POST", f"{CONNECT_SVC}/ExecStream", content=body, headers=CONNECT_STREAM_HEADERS) as sr:
                    assert sr.status_code == 200
                    async for chunk in sr.aiter_bytes():
                        if chunk:
                            break

        asyncio.run(run_burst())

        r_after = run_cli(
            cli._binary,
            ["--detail", "compact", "client", "--endpoint", endpoint, "exec", "--", "version"],
            env=env,
        )
        assert r_after.returncode == 0, r_after.stderr
        assert parse_json(r_after.stdout)["ok"] is True


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_dynamic_rpc_hypothesis_faker_parity_and_chaos(cli, tmp_path: Path) -> None:
    """Dynamically fuzz the live Connect-RPC v2 server with Hypothesis + Faker."""
    with running_rpc_server(cli._binary, tmp_path, max_concurrent=8, ready_name="chaos-ready.json") as (info, _proc, _env):
        with httpx.Client(base_url=info["endpoint"], timeout=10.0, trust_env=False) as hc:
            base_ver = hc.post(
                f"{CONNECT_SVC}/Version",
                json={"detail": "full"},
                headers=CONNECT_UNARY_HEADERS,
            ).json()["payload"]
            os_val = base_ver["data"]["os"]
            arch_val = base_ver["data"]["arch"]

            @settings(max_examples=15, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
            @given(
                detail=st.sampled_from(["compact", "standard", "full"]),
                use_complement=st.booleans(),
                chaos_mode=st.sampled_from(["valid_where", "unknown_method", "bad_json", "blocked_cmd"]),
            )
            def check_rpc(detail: str, use_complement: bool, chaos_mode: str) -> None:
                if chaos_mode == "valid_where":
                    expr = f"os == '{os_val}' && arch == '{arch_val}'"
                    if use_complement:
                        expr = f"!({expr})"
                    resp = hc.post(
                        f"{CONNECT_SVC}/Version",
                        json={"detail": detail, "where": expr},
                        headers=CONNECT_UNARY_HEADERS,
                    )
                    assert resp.status_code == 200
                    payload = resp.json()["payload"]
                    if use_complement:
                        assert payload["data"] is None
                    else:
                        assert payload["data"]["os"] == os_val
                elif chaos_mode == "unknown_method":
                    fake_proc = f"{CONNECT_SVC}/Unknown{_FAKER.lexify('??????')}"
                    resp = hc.post(fake_proc, json={}, headers=CONNECT_UNARY_HEADERS)
                    assert resp.status_code in (404, 501)
                    if resp.headers.get("content-type", "").startswith("application/json"):
                        assert resp.json()["code"] == "unimplemented"
                elif chaos_mode == "bad_json":
                    garbage = "{" + _FAKER.sentence()
                    resp = hc.post(f"{CONNECT_SVC}/Ping", content=garbage.encode("utf-8"), headers=CONNECT_UNARY_HEADERS)
                    assert resp.status_code >= 400
                else:
                    blocked = _FAKER.random_element(["serve", "client"])
                    resp = hc.post(f"{CONNECT_SVC}/Exec", json={"args": [blocked]}, headers=CONNECT_UNARY_HEADERS)
                    assert resp.status_code == 400
                    assert resp.json()["code"] == "invalid_argument"

            check_rpc()
            assert hc.get("/healthz").json()["ok"] is True
