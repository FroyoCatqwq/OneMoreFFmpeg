"""Pytest fixtures for OneMoreFFmpeg E2E tests."""
from __future__ import annotations

import os
import platform as py_platform
import sys
from pathlib import Path

from faker import Faker
import pytest

from fake_ffmpeg import build_fake_trio
from runner import CLIRunner, CLIResult

ROOT = Path(__file__).resolve().parents[2]

__all__ = ["CLIResult", "CLIRunner", "ROOT"]


def pytest_configure(config):
    for marker in (
        "smoke: fast smoke checks across core CLI modules",
        "regression: deterministic regression checks",
        "e2e: end-to-end CLI tests",
        "snapshot: syrupy structural snapshot regression tests",
        "benchmark: pytest-benchmark performance checks",
        "ndjson: v1.4 NDJSON streaming protocol contract tests",
    ):
        config.addinivalue_line("markers", marker)


@pytest.fixture
def fake_data() -> Faker:
    """Deterministic seeded Faker instance for reproducible synthetic test data."""
    gen = Faker()
    gen.seed_instance(20261217)
    return gen


@pytest.fixture(scope="session")
def binary() -> Path:
    value = os.environ.get("OMF_BINARY")
    if value:
        path = Path(value).resolve()
    elif os.name == "nt":
        path = ROOT / "dist" / "one-more-ffmpeg-windows-amd64.exe"
    else:
        arch = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(
            py_platform.machine().lower(), "amd64"
        )
        os_name = "darwin" if sys.platform == "darwin" else "linux"
        path = ROOT / "dist" / f"one-more-ffmpeg-{os_name}-{arch}"
    assert path.exists(), f"build the CLI first: {path}"
    return path


@pytest.fixture
def cli(binary: Path, tmp_path: Path) -> CLIRunner:
    home = tmp_path / "data-root"
    home.mkdir()
    return CLIRunner(binary, home)


@pytest.fixture(scope="session")
def fake_trio(tmp_path_factory, worker_id: str) -> Path:
    directory = tmp_path_factory.mktemp(f"fake-trio-{worker_id}")
    return build_fake_trio(directory)
