"""Pytest fixtures for OneMoreFFmpeg E2E tests."""
from __future__ import annotations

import os
from pathlib import Path

import pytest

from fake_ffmpeg import build_fake_trio
from runner import CLIRunner, CLIResult

ROOT = Path(__file__).resolve().parents[2]

__all__ = ["CLIResult", "CLIRunner", "ROOT"]


def pytest_configure(config):
    config.addinivalue_line("markers", "e2e: end-to-end CLI tests")


@pytest.fixture(scope="session")
def binary() -> Path:
    value = os.environ.get("OMF_BINARY")
    if value:
        path = Path(value).resolve()
    elif os.name == "nt":
        path = ROOT / "dist" / "one-more-ffmpeg-windows-amd64.exe"
    else:
        path = ROOT / "dist" / "one-more-ffmpeg-linux-amd64"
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
