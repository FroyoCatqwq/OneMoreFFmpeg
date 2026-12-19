#!/usr/bin/env python3
"""GitHub 镜像节点测速与筛选工具（基于 Python 3.15 + httpx + tenacity + rich）。

示范并落地多项 Python 3.15 新特性：
- PEP 686: 默认 UTF-8 编码
- PEP 810: 显式 lazy import（延迟加载非启动必需模块）
- PEP 814: 内置不可变 frozendict
- PEP 728: TypedDict(closed=True) 严格契约类型
- PEP 798: 推导式解包 [*... for ...]
- re.prefixmatch(): 语义明确的前缀正则匹配
"""

from __future__ import annotations

import re
import time
from typing import TypedDict
lazy import argparse
lazy import asyncio
lazy import json

import httpx
from rich.console import Console
from rich.table import Table
from tenacity import retry, retry_if_exception_type, stop_after_attempt, wait_exponential

# PEP 814: 内置不可变 frozendict，保存动态镜像目录来源（不写死任何镜像节点）
MIRROR_DIRECTORIES: frozendict[str, str] = frozendict(
    {
        "hiwiki": "https://git.hiwiki.org/zh-CN/mirrors",
        "akams": "https://api.akams.cn/github",
    }
)

HIWIKI_KEYS_RE = re.compile(r"proxyNodeKeys\s*:\s*(\[[^\]]+\])")
HTTPS_PREFIX = re.compile(r"^https://[A-Za-z0-9.-]+")


# PEP 728: closed=True 严格锁定结果字段，杜绝拼写错误或多余键
class ProbeRecord(TypedDict, closed=True):
    name: str
    url: str
    ok: bool
    status: int
    latency_ms: float


async def discover_mirrors(client: httpx.AsyncClient) -> dict[str, str]:
    """实时拉取社区镜像目录并合并去重，不在代码里写死节点列表。"""
    discovered: dict[str, str] = {}

    try:
        r = await client.get(MIRROR_DIRECTORIES["hiwiki"], follow_redirects=True)
        if r.status_code == 200 and (m := HIWIKI_KEYS_RE.search(r.text)):
            for host in json.loads(m.group(1)):
                host = str(host).strip().rstrip("/")
                if host:
                    url = host if "://" in host else f"https://{host}"
                    if HTTPS_PREFIX.prefixmatch(url):
                        discovered[url.removeprefix("https://")] = url
    except (httpx.HTTPError, ValueError):
        pass

    try:
        r = await client.get(MIRROR_DIRECTORIES["akams"], follow_redirects=True)
        if r.status_code == 200:
            payload = r.json()
            raw_items: list[str] = []
            if isinstance(payload, list):
                raw_items = [str(x) for x in payload]
            elif isinstance(payload, dict):
                raw_items.extend(str(x) for x in payload.get("mirrors", []))
                for entry in payload.get("data", []):
                    if isinstance(entry, dict):
                        val = entry.get("url") or entry.get("host") or entry.get("server")
                        if val:
                            raw_items.append(str(val))
            for raw in raw_items:
                item = raw.strip().rstrip("/")
                if item:
                    url = item if "://" in item else f"https://{item}"
                    if HTTPS_PREFIX.prefixmatch(url):
                        discovered[url.removeprefix("https://")] = url
    except (httpx.HTTPError, ValueError):
        pass

    return discovered


@retry(
    stop=stop_after_attempt(2),
    wait=wait_exponential(multiplier=0.2, min=0.2, max=0.6),
    retry=retry_if_exception_type(httpx.TransportError),
    reraise=True,
)
async def _head_once(client: httpx.AsyncClient, url: str) -> httpx.Response:
    return await client.head(url + "/", follow_redirects=False)


async def probe_one(
    sem: asyncio.Semaphore, client: httpx.AsyncClient, name: str, url: str
) -> ProbeRecord:
    if not HTTPS_PREFIX.prefixmatch(url):
        return ProbeRecord(name=name, url=url, ok=False, status=0, latency_ms=99999.0)
    async with sem:
        start = time.perf_counter()
        try:
            resp = await _head_once(client, url)
            elapsed_ms = round((time.perf_counter() - start) * 1000.0, 1)
            ok = (200 <= resp.status_code < 400) or resp.status_code == 405
            return ProbeRecord(
                name=name,
                url=url,
                ok=ok,
                status=resp.status_code,
                latency_ms=elapsed_ms,
            )
        except httpx.HTTPError:
            elapsed_ms = round((time.perf_counter() - start) * 1000.0, 1)
            return ProbeRecord(name=name, url=url, ok=False, status=0, latency_ms=elapsed_ms)


async def probe_all(timeout: float, top_n: int = 10) -> tuple[int, list[ProbeRecord]]:
    async with httpx.AsyncClient(timeout=timeout, http2=False, trust_env=True) as client:
        pool = await discover_mirrors(client)
        sem = asyncio.Semaphore(20)
        tasks = [probe_one(sem, client, name, url) for name, url in pool.items()]
        records = list(await asyncio.gather(*tasks))
    records.sort(key=lambda r: (not r["ok"], r["latency_ms"]))
    return len(pool), records[:top_n]


def build_cli_flags(records: list[ProbeRecord], top_n: int = 3) -> list[str]:
    """使用 PEP 798 推导式解包生成 --github-mirror 推荐参数。"""
    winners = [r["url"] for r in records if r["ok"]][:top_n]
    if not winners:
        return ["--github-mirror", "auto"]
    pairs = [["--github-mirror", ",".join(winners)]]
    return [*pair for pair in pairs]


def main() -> int:
    parser = argparse.ArgumentParser(description="并发测速内置 GitHub 镜像源并推荐最快节点")
    parser.add_argument("--timeout", type=float, default=2.5, help="单节点探测超时（秒）")
    parser.add_argument("--top", type=int, default=10, help="展示最快的前 N 个节点")
    parser.add_argument("--json", action="store_true", dest="as_json", help="输出 JSON 格式结果")
    args = parser.parse_args()

    total_discovered, records = asyncio.run(probe_all(args.timeout, args.top))
    if args.as_json:
        print(
            json.dumps(
                {
                    "discovered": total_discovered,
                    "top_mirrors": records,
                    "recommended_flags": build_cli_flags(records),
                },
                ensure_ascii=False,
                indent=2,
            )
        )
        return 0

    console = Console()
    table = Table(title=f"OneMoreFFmpeg 动态镜像池实时测速（共发现 {total_discovered} 节点，展示最快 {len(records)} 个）")
    table.add_column("节点", style="cyan")
    table.add_column("状态", justify="center")
    table.add_column("HTTP", justify="right")
    table.add_column("延迟 (ms)", justify="right")

    for r in records:
        status_label = "[green]可用[/green]" if r["ok"] else "[red]超时/不可用[/red]"
        table.add_row(r["name"], status_label, str(r["status"] or "-"), f"{r['latency_ms']:.1f}")

    console.print(table)
    flags = " ".join(build_cli_flags(records))
    console.print(f"\n推荐参数：[bold green]one-more-ffmpeg {flags} download ...[/bold green]")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
