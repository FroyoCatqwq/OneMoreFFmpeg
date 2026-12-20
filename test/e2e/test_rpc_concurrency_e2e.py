"""High-concurrency mixed burst, disconnect, and Hypothesis + Faker chaos E2E tests for RPC."""
from __future__ import annotations

import asyncio
import json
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
from rpc_e2e_helpers import parse_json, run_cli, running_rpc_server

pytestmark = [pytest.mark.e2e, pytest.mark.regression]

_FAKER = Faker()


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_rpc_high_concurrency_mixed_burst_and_disconnects(cli, tmp_path: Path) -> None:
    """Verify high-concurrency mixed bursts, abrupt TCP disconnects, and stream aborts."""
    with running_rpc_server(cli._binary, tmp_path, max_concurrent=4, ready_name="conc-ready.json") as (info, _proc, env):
        endpoint = info["endpoint"]
        parsed = urlparse(endpoint)
        host, port = parsed.hostname or "127.0.0.1", parsed.port or 0

        for payload in (
            b"POST /rpc HTTP/1.1\r\nHost: localhost\r\n",
            b"POST /rpc HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: 4096\r\n\r\n{\"jsonrpc\":",
        ):
            with socket.create_connection((host, port), timeout=3.0) as s:
                s.sendall(payload)

        async def run_burst() -> None:
            async with httpx.AsyncClient(base_url=endpoint, timeout=15.0, trust_env=False) as ac:
                async def worker(idx: int) -> None:
                    mode = idx % 4
                    if mode == 0:
                        r = await ac.post(
                            "/rpc",
                            json={"jsonrpc": "2.0", "id": idx, "method": "omf.version", "params": {"detail": "compact"}},
                        )
                        assert r.status_code == 200
                        assert r.json() == IsPartialDict(result=IsPartialDict(exit_code=0))
                    elif mode == 1:
                        r = await ac.post(
                            "/rpc",
                            json=[
                                {"jsonrpc": "2.0", "id": f"b-{idx}-1", "method": "omf.ping"},
                                {"jsonrpc": "2.0", "method": "omf.ping"},
                                {"jsonrpc": "2.0", "id": f"b-{idx}-2", "method": "omf.methods"},
                            ],
                        )
                        assert r.status_code == 200
                        assert len(r.json()) == 2
                    elif mode == 2:
                        async with ac.stream("POST", "/stream", json={"args": ["version"], "detail": "compact"}) as sr:
                            assert sr.status_code == 200
                            lines = [json.loads(line) async for line in sr.aiter_lines() if line.strip()]
                            assert lines[0]["type"] == "meta"
                            assert lines[-1]["type"] == "end"
                    else:
                        r = await ac.get("/healthz")
                        assert r.status_code == 200
                        assert r.json()["ok"] is True

                await asyncio.gather(*(worker(i) for i in range(24)))

                async with ac.stream("POST", "/stream", json={"args": ["version"], "detail": "full"}) as sr:
                    assert sr.status_code == 200
                    async for line in sr.aiter_lines():
                        if line.strip():
                            assert json.loads(line)["type"] == "meta"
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
    """Dynamically fuzz the live HTTP JSON-RPC 2.0 server with Hypothesis + Faker."""
    with running_rpc_server(cli._binary, tmp_path, max_concurrent=8, ready_name="chaos-ready.json") as (info, _proc, _env):
        with httpx.Client(base_url=info["endpoint"], timeout=10.0, trust_env=False) as hc:
            base_ver = hc.post(
                "/rpc",
                json={"jsonrpc": "2.0", "id": 1, "method": "omf.version", "params": {"detail": "full"}},
            ).json()["result"]["payload"]
            os_val = base_ver["data"]["os"]
            arch_val = base_ver["data"]["arch"]

            @settings(max_examples=15, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
            @given(
                detail=st.sampled_from(["compact", "standard", "full"]),
                use_complement=st.booleans(),
                req_id=st.one_of(st.integers(min_value=1, max_value=10**9), st.text(min_size=1, max_size=12)),
                chaos_mode=st.sampled_from(["valid_where", "unknown_method", "bad_json", "blocked_cmd"]),
            )
            def check_rpc(detail: str, use_complement: bool, req_id: int | str, chaos_mode: str) -> None:
                if chaos_mode == "valid_where":
                    expr = f"os == '{os_val}' && arch == '{arch_val}'"
                    if use_complement:
                        expr = f"!({expr})"
                    resp = hc.post(
                        "/rpc",
                        json={
                            "jsonrpc": "2.0",
                            "id": req_id,
                            "method": "omf.version",
                            "params": {"detail": detail, "where": expr},
                        },
                    )
                    assert resp.status_code == 200
                    payload = resp.json()["result"]["payload"]
                    if use_complement:
                        assert payload["data"] is None
                    else:
                        assert payload["data"]["os"] == os_val
                elif chaos_mode == "unknown_method":
                    fake_method = f"omf.{_FAKER.word()}.{_FAKER.lexify('??????')}"
                    resp = hc.post("/rpc", json={"jsonrpc": "2.0", "id": req_id, "method": fake_method})
                    assert resp.status_code == 200
                    assert resp.json()["error"]["code"] == -32601
                elif chaos_mode == "bad_json":
                    garbage = "{" + _FAKER.sentence()
                    resp = hc.post("/rpc", content=garbage.encode("utf-8"), headers={"Content-Type": "application/json"})
                    assert resp.json()["error"]["code"] == -32700
                else:
                    blocked = _FAKER.random_element(["serve", "client"])
                    resp = hc.post(
                        "/rpc",
                        json={"jsonrpc": "2.0", "id": req_id, "method": "omf.exec", "params": {"args": [blocked]}},
                    )
                    assert resp.json()["error"]["code"] == -32602

            check_rpc()
            assert hc.get("/healthz").json()["ok"] is True
