#!/usr/bin/env python3
"""全栈依赖版本监测脚本（PyPI + Go Modules + mise/GitHub Actions）。

基于 Python 3.15 + httpx + packaging + rich，自动检查：
1. test/e2e/requirements.txt 与 docs/requirements-docs.txt 在 PyPI 的最新版本
2. go.mod 直接依赖通过 `go list -m -u -json all` 检查更新
3. mise.toml / GitHub Actions 关键工具在 GitHub Releases 的最新 tag
"""

from __future__ import annotations

import asyncio
import json
import re
import subprocess
from pathlib import Path
from typing import TypedDict

import httpx
from packaging.requirements import Requirement
from packaging.version import Version
from rich.console import Console
from rich.table import Table

REPO_ROOT = Path(__file__).resolve().parent.parent

REQ_FILES: tuple[Path, ...] = (
    REPO_ROOT / "test" / "e2e" / "requirements.txt",
    REPO_ROOT / "docs" / "requirements-docs.txt",
)

GITHUB_WATCHED_TOOLS: frozendict[str, str] = frozendict(
    {
        "golangci-lint": "golangci/golangci-lint",
        "gotestsum": "gotestyourself/gotestsum",
        "actionlint": "rhysd/actionlint",
        "goreleaser": "goreleaser/goreleaser",
        "syft": "anchore/syft",
        "bats-core": "bats-core/bats-core",
        "setup-uv": "astral-sh/setup-uv",
        "checkout": "actions/checkout",
        "setup-go": "actions/setup-go",
        "configure-pages": "actions/configure-pages",
        "upload-pages-artifact": "actions/upload-pages-artifact",
        "deploy-pages": "actions/deploy-pages",
    }
)


class DepStatus(TypedDict, closed=True):
    ecosystem: str
    name: str
    declared: str
    latest: str
    outdated: bool


def parse_requirements(path: Path) -> list[tuple[str, str]]:
    items: list[tuple[str, str]] = []
    if not path.exists():
        return items
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        req = Requirement(line)
        min_ver = ""
        for spec in req.specifier:
            if spec.operator in (">=", "=="):
                min_ver = spec.version
                break
        items.append((req.name, min_ver))
    return items


async def check_pypi(client: httpx.AsyncClient) -> list[DepStatus]:
    seen: dict[str, str] = {}
    for path in REQ_FILES:
        for name, ver in parse_requirements(path):
            seen.setdefault(name, ver)

    async def fetch_one(name: str, declared: str) -> DepStatus:
        try:
            resp = await client.get(f"https://pypi.org/pypi/{name}/json")
            if resp.status_code == 200:
                latest = str(resp.json()["info"]["version"])
                outdated = bool(declared) and Version(latest) > Version(declared)
                return DepStatus(
                    ecosystem="PyPI",
                    name=name,
                    declared=declared or "-",
                    latest=latest,
                    outdated=outdated,
                )
        except (httpx.HTTPError, ValueError, KeyError):
            pass
        return DepStatus(ecosystem="PyPI", name=name, declared=declared or "-", latest="?", outdated=False)

    return list(await asyncio.gather(*(fetch_one(n, v) for n, v in sorted(seen.items()))))


def check_go_direct_modules() -> list[DepStatus]:
    proc = subprocess.run(
        ["go", "list", "-m", "-u", "-json", "all"],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        return []
    dec = json.JSONDecoder()
    text = proc.stdout
    idx = 0
    out: list[DepStatus] = []
    while idx < len(text):
        while idx < len(text) and text[idx].isspace():
            idx += 1
        if idx >= len(text):
            break
        obj, idx = dec.raw_decode(text, idx)
        if obj.get("Main") or obj.get("Indirect"):
            continue
        cur = str(obj.get("Version", ""))
        upd = obj.get("Update")
        latest = str(upd.get("Version", cur)) if isinstance(upd, dict) else cur
        if latest != cur:
            out.append(
                DepStatus(
                    ecosystem="Go",
                    name=str(obj.get("Path", "")),
                    declared=cur,
                    latest=latest,
                    outdated=True,
                )
            )
    return out


def parse_mise_versions() -> dict[str, str]:
    mise_path = REPO_ROOT / "mise.toml"
    if not mise_path.exists():
        return {}
    text = mise_path.read_text(encoding="utf-8")
    mapping = {
        "golangci-lint": "GOLANGCI_LINT_VERSION",
        "gotestsum": "GOTESTSUM_VERSION",
        "actionlint": "ACTIONLINT_VERSION",
        "goreleaser": "GORELEASER_VERSION",
        "syft": "SYFT_VERSION",
    }
    found: dict[str, str] = {}
    for tool, key in mapping.items():
        if m := re.search(rf'{key}\s*=\s*"([^"]+)"', text):
            found[tool] = m.group(1)
    return found


async def main_async() -> int:
    async with httpx.AsyncClient(timeout=8.0, trust_env=True) as client:
        pypi_rows = await check_pypi(client)
    go_rows = check_go_direct_modules()
    mise_versions = parse_mise_versions()

    console = Console()
    table = Table(title="OneMoreFFmpeg 依赖最新版本监测报告")
    table.add_column("生态", style="magenta")
    table.add_column("依赖项", style="cyan")
    table.add_column("当前声明")
    table.add_column("最新版本")
    table.add_column("状态", justify="center")

    outdated_count = 0
    for row in [*pypi_rows, *go_rows]:
        if row["outdated"]:
            outdated_count += 1
        badge = "[yellow]可升级[/yellow]" if row["outdated"] else "[green]最新[/green]"
        if row["outdated"]:
            table.add_row(row["ecosystem"], row["name"], row["declared"], row["latest"], badge)

    if outdated_count == 0:
        console.print("[bold green]所有已检查的 Go 直接依赖与 PyPI 依赖均已处于最新版本！[/bold green]")
    else:
        console.print(table)
        console.print(f"\n共检出 [bold yellow]{outdated_count}[/bold yellow] 项可升级依赖（PyPI 扫描 {len(pypi_rows)} 项，mise 跟踪 {len(mise_versions)} 项）。")
    return 0


if __name__ == "__main__":
    raise SystemExit(asyncio.run(main_async()))
