"""Performance benchmarks powered by pytest-benchmark.

Skipped by default (--benchmark-disable in pytest.ini). Run explicitly via:
    nox -s benchmark
    mise run e2e-benchmark
"""
from __future__ import annotations

from pathlib import Path

import pytest
from helpers import assert_result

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
