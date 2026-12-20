"""Sustained real-binary E2E stress tests with psutil resource monitoring and pytest-repeat."""
from __future__ import annotations

import asyncio
import json
import platform
import time
from pathlib import Path

import httpx
import psutil
import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import running_rpc_server

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
@pytest.mark.repeat(2)
def test_live_rpc_server_sustained_burst_and_resource_stability(cli, fake_trio: Path, tmp_path: Path) -> None:
    """Fire 72 concurrent mixed requests against the real compiled binary while monitoring
    RSS memory growth and child process cleanup via psutil."""
    with running_rpc_server(cli._binary, tmp_path, max_concurrent=8, ready_name="stress-ready.json") as (info, proc, _env):
        endpoint = info["endpoint"]
        ps_proc = psutil.Process(proc.pid)
        rss_before = ps_proc.memory_info().rss

        async def run_stress() -> None:
            async with httpx.AsyncClient(base_url=endpoint, timeout=20.0, trust_env=False) as ac:
                async def task(i: int) -> None:
                    kind = i % 4
                    if kind == 0:
                        r = await ac.post(
                            "/rpc",
                            json={
                                "jsonrpc": "2.0",
                                "id": i,
                                "method": "omf.exec",
                                "params": {
                                    "args": ["capabilities", "encoders", "--dir", str(fake_trio)],
                                    "detail": "compact",
                                    "limit": 5,
                                },
                            },
                        )
                        assert r.status_code == 200
                        assert r.json() == IsPartialDict(id=i, result=IsPartialDict(exit_code=0))
                    elif kind == 1:
                        r = await ac.post(
                            "/rpc",
                            json=[
                                {"jsonrpc": "2.0", "id": f"s-{i}-1", "method": "omf.ping"},
                                {"jsonrpc": "2.0", "method": "omf.ping"},
                                {"jsonrpc": "2.0", "id": f"s-{i}-2", "method": "omf.version", "params": {"detail": "compact"}},
                            ],
                        )
                        assert r.status_code == 200
                        assert len(r.json()) == 2
                    elif kind == 2:
                        async with ac.stream(
                            "POST",
                            "/stream",
                            json={"args": ["capabilities", "formats", "--dir", str(fake_trio)], "limit": 4},
                        ) as sr:
                            assert sr.status_code == 200
                            lines = [json.loads(line) async for line in sr.aiter_lines() if line.strip()]
                            assert lines[0]["type"] == "meta"
                            assert lines[-1] == IsPartialDict(type="end", exit_code=0)
                    else:
                        r = await ac.get("/healthz")
                        assert r.status_code == 200
                        assert r.json() == IsPartialDict(ok=True, status="ready")

                await asyncio.gather(*(task(i) for i in range(72)))

                # Early stream aborts under load must not leak slots or crash server.
                for _ in range(6):
                    async with ac.stream("POST", "/stream", json={"args": ["version"], "detail": "full"}) as sr:
                        assert sr.status_code == 200
                        async for line in sr.aiter_lines():
                            if line.strip():
                                break

                health = await ac.get("/healthz")
                assert health.status_code == 200
                assert health.json()["ok"] is True

        asyncio.run(run_stress())

        # Give OS a short moment to reap any short-lived child processes (fake ffmpeg probes).
        deadline = time.monotonic() + 3.0
        while time.monotonic() < deadline and ps_proc.children(recursive=True):
            time.sleep(0.05)

        assert ps_proc.children(recursive=True) == [], "leaked child processes after RPC stress burst"
        rss_after = ps_proc.memory_info().rss
        rss_growth_mib = (rss_after - rss_before) / (1024 * 1024)
        assert rss_growth_mib < 120.0, f"excessive RSS growth under stress: +{rss_growth_mib:.1f} MiB"
