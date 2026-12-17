"""Nox test automation sessions for OneMoreFFmpeg.

Organizes smoke, regression, e2e, robot, benchmark, Go unit/lint, and opt-in
testcontainers-go suites under one reproducible entrypoint.

Usage:
    uv run --python 3.15 --with-requirements test/e2e/requirements.txt nox -l
    uv run --python 3.15 --with-requirements test/e2e/requirements.txt nox -s smoke
    uv run --python 3.15 --with-requirements test/e2e/requirements.txt nox -s regression
    uv run --python 3.15 --with-requirements test/e2e/requirements.txt nox -s e2e
    uv run --python 3.15 --with-requirements test/e2e/requirements.txt nox -s robot
    uv run --python 3.15 --with-requirements test/e2e/requirements.txt nox -s benchmark
"""
from __future__ import annotations

import os
from pathlib import Path
import shutil

import nox

ROOT = Path(__file__).resolve().parent
DIST = ROOT / "dist"
BINARY_NAME = "one-more-ffmpeg-windows-amd64.exe" if os.name == "nt" else "one-more-ffmpeg-linux-amd64"
DEFAULT_BINARY = DIST / BINARY_NAME

nox.options.default_venv_backend = "none"
nox.options.sessions = ["smoke", "regression", "robot"]


def _ensure_binary(session: nox.Session) -> str:
    env_bin = os.environ.get("OMF_BINARY")
    if env_bin and Path(env_bin).exists():
        return str(Path(env_bin).resolve())
    if not DEFAULT_BINARY.exists():
        DIST.mkdir(parents=True, exist_ok=True)
        session.run(
            "go", "build", "-trimpath", "-o", str(DEFAULT_BINARY), "./cmd/one-more-ffmpeg",
            external=True,
        )
    return str(DEFAULT_BINARY.resolve())


@nox.session(python=False)
def smoke(session: nox.Session) -> None:
    """Fast smoke tests across all core CLI modules."""
    binary = _ensure_binary(session)
    session.run(
        "pytest", "-c", "test/e2e/pytest.ini", "-m", "smoke", "-v", "test/e2e",
        env={"OMF_BINARY": binary},
        external=True,
    )


@nox.session(python=False)
def regression(session: nox.Session) -> None:
    """Deterministic regression tests (pyfakefs, pytest-mock, Faker, syrupy snapshots, NDJSON spec)."""
    binary = _ensure_binary(session)
    session.run(
        "pytest", "-c", "test/e2e/pytest.ini", "-m", "regression or snapshot", "-v", "test/e2e",
        env={"OMF_BINARY": binary},
        external=True,
    )


@nox.session(python=False)
def e2e(session: nox.Session) -> None:
    """Full parallel E2E pytest suite (excluding benchmarks)."""
    binary = _ensure_binary(session)
    workers = str(min(8, max(2, os.cpu_count() or 4)))
    session.run(
        "pytest", "-c", "test/e2e/pytest.ini", "-n", workers, "-m", "not benchmark", "--timeout=180",
        "test/e2e",
        env={"OMF_BINARY": binary},
        external=True,
    )


@nox.session(python=False)
def robot(session: nox.Session) -> None:
    """Robot Framework smoke and module-level CLI acceptance suite."""
    binary = _ensure_binary(session)
    session.run(
        "robot", "--outputdir", "test/e2e/results/robot", "test/e2e/robot",
        env={"OMF_BINARY": binary},
        external=True,
    )


@nox.session(python=False)
def benchmark(session: nox.Session) -> None:
    """Run pytest-benchmark performance checks."""
    binary = _ensure_binary(session)
    session.run(
        "pytest", "-c", "test/e2e/pytest.ini",
        "--benchmark-enable", "--benchmark-only", "-v",
        "test/e2e/test_benchmarks.py",
        env={"OMF_BINARY": binary},
        external=True,
    )


@nox.session(python=False)
def go_test(session: nox.Session) -> None:
    """Run Go unit, testscript, and contract tests via gotestsum (or go test fallback)."""
    if shutil.which("gotestsum"):
        session.run(
            "gotestsum", "--format", "pkgname-and-test-fails",
            "--", "-count=1", "./...",
            external=True,
        )
    else:
        session.run("go", "test", "-count=1", "./...", external=True)


@nox.session(python=False)
def go_lint(session: nox.Session) -> None:
    """Run Go static analysis (go vet + golangci-lint)."""
    session.run("go", "vet", "./...", external=True)
    session.run("golangci-lint", "run", "./...", external=True)


@nox.session(python=False)
def containers(session: nox.Session) -> None:
    """Opt-in testcontainers-go download fault-injection suite (requires Docker)."""
    with session.chdir(ROOT / "test" / "containers"):
        session.run("go", "test", "-tags=containers", "-v", "./...", external=True)
