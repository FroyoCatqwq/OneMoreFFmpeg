"""E2E tests for the `hardware` command."""
from __future__ import annotations

import pytest
from helpers import assert_result

pytestmark = pytest.mark.e2e


def test_hardware_json_and_human_modes(cli):
    data = assert_result(
        cli.run("hardware", "--output-format", "json", "--detail", "full"),
        "hardware",
        "onemoreffmpeg.hardware/v1",
    )
    assert "experimental" not in data
    assert data["collected_at"]
    assert data["host"]["os"] in ("windows", "linux", "darwin")
    assert data["host"]["arch"]
    assert data["cpu"]["logical_cores"] >= 1
    assert data["cpu"]["physical_cores"] >= 1
    assert isinstance(data["cpu"]["simd"], list)
    assert data["memory"]["total_mib"] > 0
    assert isinstance(data["gpus"], list)
    seen_bus: set[str] = set()
    for gpu in data["gpus"]:
        assert gpu["kind"] in ("discrete", "integrated", "unknown")
        assert gpu["name"]
        assert gpu["vendor"]
        bus = str(gpu.get("bus_info", "")).lower()
        if bus.startswith(("pci:", "luid:")):
            assert bus not in seen_bus, f"duplicate GPU bus_info detected: {bus}"
            seen_bus.add(bus)
    assert isinstance(data["runtimes"], list)
    assert isinstance(data["candidate_backends"], list)
    assert isinstance(data.get("warnings", []), list)

    # --no-runtime-probe skips dynamic library loading and leaves runtimes empty.
    no_rt = assert_result(
        cli.run("hardware", "--no-runtime-probe", "--output-format", "json", "--detail", "full"),
        "hardware",
        "onemoreffmpeg.hardware/v1",
    )
    assert no_rt.get("runtimes", []) == []

    # --include-virtual succeeds and permits kind == "virtual".
    with_virt = assert_result(
        cli.run("hardware", "--include-virtual", "--output-format", "json", "--detail", "full"),
        "hardware",
        "onemoreffmpeg.hardware/v1",
    )
    assert len(with_virt["gpus"]) >= len(data["gpus"])

    # Human mode prints hardware profile and core sections cleanly (graduated in v1.3.0).
    human = cli.run("hardware")
    assert human.returncode == 0, human.stderr
    assert "[experimental]" not in human.stdout
    assert "hardware profile" in human.stdout
    assert "cpu:" in human.stdout
    assert "backends:" in human.stdout
