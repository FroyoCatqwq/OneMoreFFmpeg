"""E2E tests for the experimental `hardware` command."""
from __future__ import annotations

import pytest

from helpers import assert_result

pytestmark = pytest.mark.e2e


def test_hardware_json_and_human_modes(cli):
    data = assert_result(
        cli.run("hardware", "--json"),
        "hardware",
        "onemoreffmpeg.hardware/v1",
    )
    assert data["experimental"] is True
    assert data["collected_at"]
    assert data["host"]["os"] in ("windows", "linux", "darwin")
    assert data["host"]["arch"]
    assert data["cpu"]["logical_cores"] >= 1
    assert data["cpu"]["physical_cores"] >= 1
    assert isinstance(data["cpu"]["simd"], list)
    assert data["memory"]["total_mb"] > 0
    assert isinstance(data["gpus"], list)
    for gpu in data["gpus"]:
        assert gpu["kind"] in ("discrete", "integrated", "unknown")
        assert gpu["name"]
        assert gpu["vendor"]
    assert isinstance(data["runtimes"], list)
    assert isinstance(data["candidate_backends"], list)
    assert isinstance(data["warnings"], list)

    # --no-runtime-probe skips dynamic library loading and leaves runtimes empty.
    no_rt = assert_result(
        cli.run("hardware", "--no-runtime-probe", "--json"),
        "hardware",
        "onemoreffmpeg.hardware/v1",
    )
    assert no_rt["runtimes"] == []

    # --include-virtual succeeds and permits kind == "virtual".
    with_virt = assert_result(
        cli.run("hardware", "--include-virtual", "--json"),
        "hardware",
        "onemoreffmpeg.hardware/v1",
    )
    assert len(with_virt["gpus"]) >= len(data["gpus"])

    # Human mode prints [experimental] banner and core sections cleanly.
    human = cli.run("hardware")
    assert human.returncode == 0, human.stderr
    assert "[experimental] hardware profile" in human.stdout
    assert "cpu:" in human.stdout
    assert "backends:" in human.stdout
