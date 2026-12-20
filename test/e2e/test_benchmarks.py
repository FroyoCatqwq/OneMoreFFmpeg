"""Performance benchmarks powered by pytest-benchmark.

Skipped by default (--benchmark-disable in pytest.ini). Run explicitly via:
    nox -s benchmark
    mise run e2e-benchmark
"""
from __future__ import annotations

from pathlib import Path

import httpx
import pytest
from helpers import assert_result
from rpc_e2e_helpers import CONNECT_SVC, CONNECT_UNARY_HEADERS, running_rpc_server

pytestmark = [pytest.mark.benchmark, pytest.mark.e2e]


def test_bench_cli_version_json(benchmark, cli):
    def _run():
        res = cli.run("version", "--output-format", "json", "--detail", "full")
        assert_result(res, "version", "onemoreffmpeg.version/v1")
        return res

    benchmark.pedantic(_run, rounds=5, warmup_rounds=1)


def test_bench_provider_list_json(benchmark, cli):
    def _run():
        res = cli.run("provider", "list", "--output-format", "json", "--detail", "full")
        assert_result(res, "provider.list", "onemoreffmpeg.provider-list/v1")
        return res

    benchmark.pedantic(_run, rounds=5, warmup_rounds=1)


def test_bench_capabilities_formats_warm_cache(benchmark, cli, fake_trio: Path):
    env = cli.env(
        OMF_FAKE_STDOUT_FORMATS=(
            "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n"
            "  E matroska        Matroska\n"
            " D  matroska,webm   Matroska / WebM\n"
            " DE mp4             MP4 (MPEG-4 Part 14)\n"
        )
    )
    # Prime cache before measuring warm path.
    assert_result(
        cli.run("capabilities", "formats", "--dir", str(fake_trio), "--match", "mkv", "--output-format", "json", "--detail", "full", env=env),
        "capabilities",
        "onemoreffmpeg.capability-list/v1",
    )

    def _run():
        res = cli.run("capabilities", "formats", "--dir", str(fake_trio), "--match", "mkv", "--output-format", "json", "--detail", "full", env=env)
        assert_result(res, "capabilities", "onemoreffmpeg.capability-list/v1")
        return res

    benchmark.pedantic(_run, rounds=5, warmup_rounds=1)


def test_bench_completion_fish_generation(benchmark, cli):
    def _run():
        res = cli.run("completion", "fish")
        assert res.returncode == 0
        return res

    benchmark.pedantic(_run, rounds=5, warmup_rounds=1)


def test_bench_capabilities_all_warm_zstd_cache(benchmark, cli, fake_trio: Path):
    # Prime full capability zstd disk cache before measuring warm CLI read path.
    primed = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"),
        "capabilities",
        "onemoreffmpeg.capabilities/v1",
    )
    assert primed.get("cache_hit", False) is False
    assert list((cli.data_root / "cache").rglob("*.json.zst"))

    def _run():
        res = cli.run("capabilities", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full")
        data = assert_result(res, "capabilities", "onemoreffmpeg.capabilities/v1")
        assert data["cache_hit"] is True
        return res

    benchmark.pedantic(_run, rounds=5, warmup_rounds=1)


def test_bench_rpc_capabilities_warm_l1_cache(benchmark, binary: Path, fake_trio: Path, tmp_path: Path):
    with running_rpc_server(binary, tmp_path) as (info, _proc, _env):
        endpoint = info["endpoint"]
        with httpx.Client(base_url=endpoint, timeout=15.0, trust_env=False) as hc:
            payload = {"kind": "encoders", "dir": str(fake_trio), "detail": "full"}
            # Prime both zstd disk cache and in-process L1 otter cache.
            prime = hc.post(f"{CONNECT_SVC}/CapabilitiesList", json=payload, headers=CONNECT_UNARY_HEADERS)
            assert prime.status_code == 200, prime.text
            assert prime.json()["exit_code"] == 0

            def _run():
                resp = hc.post(f"{CONNECT_SVC}/CapabilitiesList", json=payload, headers=CONNECT_UNARY_HEADERS)
                assert resp.status_code == 200, resp.text
                body = resp.json()
                assert body["exit_code"] == 0
                assert body["payload"]["data"]["cache_hit"] is True
                return body

            benchmark.pedantic(_run, rounds=20, warmup_rounds=3)
