"""Shared black-box v2 JSON contract assertion helpers with Pydantic v2 validation."""
from __future__ import annotations

import platform as _platform
import sys as _sys
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field

ERROR_SCHEMA = "omf.error/v2"

_V1_TO_V2_SCHEMA = {
    "onemoreffmpeg.version/v1": "omf.version/v2",
    "onemoreffmpeg.detect/v1": "omf.detect/v2",
    "onemoreffmpeg.validate/v1": "omf.validate/v2",
    "onemoreffmpeg.capabilities/v1": "omf.capabilities/v2",
    "onemoreffmpeg.capability-list/v1": "omf.capabilities/v2",
    "onemoreffmpeg.capability-help/v1": "omf.capabilities/v2",
    "onemoreffmpeg.capability-inspect/v1": "omf.capabilities/v2",
    "onemoreffmpeg.capability-batch/v1": "omf.capabilities/v2",
    "onemoreffmpeg.capability-check-args/v1": "omf.capabilities/v2",
    "onemoreffmpeg.hardware/v1": "omf.hardware/v2",
    "onemoreffmpeg.preflight/v1": "omf.preflight/v2",
    "onemoreffmpeg.provider-list/v1": "omf.provider/v2",
    "onemoreffmpeg.provider-add/v1": "omf.provider/v2",
    "onemoreffmpeg.provider-remove/v1": "omf.provider/v2",
    "onemoreffmpeg.release/v1": "omf.envelope/v2",
    "onemoreffmpeg.download/v1": "omf.envelope/v2",
    "onemoreffmpeg.install/v1": "omf.install/v2",
    "onemoreffmpeg.uninstall/v1": "omf.uninstall/v2",
    "onemoreffmpeg.upgrade/v1": "omf.upgrade/v2",
    "onemoreffmpeg.env-status/v1": "omf.env/v2",
    "onemoreffmpeg.env-set/v1": "omf.env/v2",
    "onemoreffmpeg.env-unset/v1": "omf.env/v2",
    "onemoreffmpeg.env-rollback/v1": "omf.env/v2",
    "onemoreffmpeg.doctor/v1": "omf.doctor/v2",
    "onemoreffmpeg.journal-list/v1": "omf.journal/v2",
    "onemoreffmpeg.journal-rollback/v1": "omf.journal/v2",
    "onemoreffmpeg.update/v1": "omf.update/v2",
}


class ResultEnvelope(BaseModel):
    model_config = ConfigDict(extra="allow")

    schema_: str = Field(alias="schema", pattern=r"^omf\.[a-z0-9._-]+/v2$")
    ok: Literal[True]
    command: str
    detail: str | None = None
    data: dict[str, Any]


class ErrorPayload(BaseModel):
    model_config = ConfigDict(extra="allow")

    code: str = Field(pattern=r"^OMF-[EW][0-9]{4}$")
    message: str = Field(min_length=1)
    details: dict[str, Any] = Field(default_factory=dict)
    cause: str | None = None


class ErrorEnvelope(BaseModel):
    model_config = ConfigDict(extra="allow")

    schema_: Literal["omf.error/v2"] = Field(alias="schema")
    ok: Literal[False]
    command: str | None = None
    error: ErrorPayload


def host_target() -> str:
    """Return the canonical FFmpeg install target for the current host platform."""
    if _sys.platform == "win32":
        return "win64"
    if _sys.platform == "darwin":
        return "macos-arm64"
    return "linuxarm64" if _platform.machine().lower() in ("aarch64", "arm64") else "linux64"


def assert_result(result, command: str, schema: str | None = None) -> dict:
    """Every --output-format json call must emit exactly one parseable v2 result envelope."""
    assert result.returncode == 0, (result.stdout, result.stderr)
    body = result.json()
    envelope = ResultEnvelope.model_validate(body)
    assert envelope.command == command
    if schema is not None:
        want = _V1_TO_V2_SCHEMA.get(schema, schema)
        assert envelope.schema_ in (want, "omf.envelope/v2"), (envelope.schema_, want)
    return envelope.data


def assert_error(result, code: str, exit_code: int) -> dict:
    assert result.returncode == exit_code, (result.stdout, result.stderr)
    body = result.json()
    envelope = ErrorEnvelope.model_validate(body)
    assert envelope.error.code == code
    return {
        "schema": envelope.schema_,
        "ok": False,
        "command": envelope.command,
        "code": envelope.error.code,
        "message": envelope.error.message,
        "details": envelope.error.details,
        "cause": envelope.error.cause,
        "error": envelope.error.model_dump(),
    }
