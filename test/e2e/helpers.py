"""Shared black-box JSON contract assertion helpers with Pydantic v2 validation."""
from __future__ import annotations

import platform as _platform
import sys as _sys
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field

RESULT_SCHEMA = "onemoreffmpeg.result/v1"
ERROR_SCHEMA = "onemoreffmpeg.error/v1"


class ResultEnvelope(BaseModel):
    model_config = ConfigDict(extra="forbid")

    schema_: Literal["onemoreffmpeg.result/v1"] = Field(alias="schema")
    ok: Literal[True]
    command: str
    data: dict[str, Any]


class ErrorEnvelope(BaseModel):
    model_config = ConfigDict(extra="forbid")

    schema_: Literal["onemoreffmpeg.error/v1"] = Field(alias="schema")
    ok: Literal[False]
    code: str = Field(pattern=r"^OMF-[EW][0-9]{4}$")
    message: str = Field(min_length=1)
    details: dict[str, Any]
    cause: str | None = None


def host_target() -> str:
    """Return the canonical FFmpeg install target for the current host platform."""
    if _sys.platform == "win32":
        return "win64"
    if _sys.platform == "darwin":
        return "macos-arm64"
    return "linuxarm64" if _platform.machine().lower() in ("aarch64", "arm64") else "linux64"


def assert_result(result, command: str, schema: str) -> dict:
    """Every --json call must emit exactly one parseable result envelope."""
    assert result.returncode == 0, (result.stdout, result.stderr)
    body = result.json()
    envelope = ResultEnvelope.model_validate(body)
    assert envelope.command == command
    assert envelope.data.get("schema") == schema
    return envelope.data


def assert_error(result, code: str, exit_code: int) -> dict:
    assert result.returncode == exit_code, (result.stdout, result.stderr)
    body = result.json()
    envelope = ErrorEnvelope.model_validate(body)
    assert envelope.code == code
    return body
