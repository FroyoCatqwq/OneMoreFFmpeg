"""Async/sync subprocess CLI runner helpers for E2E tests."""
from __future__ import annotations

import asyncio
import json
import os
from dataclasses import dataclass
from pathlib import Path

import anyio


@dataclass
class CLIResult:
    returncode: int
    stdout: str
    stderr: str

    def json(self):
        return json.loads(self.stdout)

    def data(self):
        return self.json()["data"]


async def run_async(binary: Path, args: tuple[str, ...], env: dict[str, str], timeout: int) -> CLIResult:
    process = await asyncio.create_subprocess_exec(
        str(binary),
        *args,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
        env=env,
    )
    try:
        stdout, stderr = await asyncio.wait_for(process.communicate(), timeout=timeout)
    except TimeoutError:
        process.kill()
        await process.communicate()
        raise AssertionError(f"CLI timed out: {args}") from None
    return CLIResult(process.returncode, stdout.decode("utf-8", "replace"), stderr.decode("utf-8", "replace"))


class CLIRunner:
    """Isolated per-test CLI runner backed by a dedicated ONE_MORE_FFMPEG_HOME."""

    def __init__(self, binary: Path, data_root: Path):
        self._binary = binary
        self.data_root = data_root

    def _base_env(self) -> dict[str, str]:
        env = dict(os.environ)
        env["ONE_MORE_FFMPEG_HOME"] = str(self.data_root)
        env.pop("OMF_FAKE_EXIT", None)
        return env

    def env(self, **extra: str) -> dict[str, str]:
        env = self._base_env()
        env.update(extra)
        return env

    def run(self, *args: str, env: dict[str, str] | None = None, timeout: int = 40) -> CLIResult:
        return asyncio.run(run_async(self._binary, args, env or self._base_env(), timeout))

    async def arun(self, *args: str, env: dict[str, str] | None = None, timeout: int = 40) -> CLIResult:
        return await run_async(self._binary, args, env or self._base_env(), timeout)

    async def arun_many(
        self,
        invocations: list[tuple[str, ...]],
        *,
        env: dict[str, str] | None = None,
        timeout: int = 40,
        max_concurrency: int = 4,
    ) -> list[CLIResult]:
        """Run multiple CLI invocations concurrently using AnyIO structured concurrency."""
        results: list[CLIResult | None] = [None] * len(invocations)
        limiter = anyio.CapacityLimiter(max(1, max_concurrency))
        effective_env = env or self._base_env()

        async def _worker(idx: int, cmd_args: tuple[str, ...]) -> None:
            async with limiter:
                results[idx] = await run_async(self._binary, cmd_args, effective_env, timeout)

        async with anyio.create_task_group() as tg:
            for idx, cmd_args in enumerate(invocations):
                tg.start_soon(_worker, idx, cmd_args)
        return [r for r in results if r is not None]
