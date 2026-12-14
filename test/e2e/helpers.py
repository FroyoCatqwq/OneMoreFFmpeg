"""Shared black-box JSON contract assertion helpers for E2E test modules."""
from __future__ import annotations

RESULT_SCHEMA = "onemoreffmpeg.result/v1"
ERROR_SCHEMA = "onemoreffmpeg.error/v1"


def assert_result(result, command: str, schema: str) -> dict:
    """Every --json call must emit exactly one parseable result envelope."""
    assert result.returncode == 0, (result.stdout, result.stderr)
    body = result.json()
    assert body["schema"] == RESULT_SCHEMA
    assert body["ok"] is True
    assert body["command"] == command
    assert body["data"]["schema"] == schema
    assert set(body) == {"schema", "ok", "command", "data"}, body
    return body["data"]


def assert_error(result, code: str, exit_code: int) -> dict:
    assert result.returncode == exit_code, (result.stdout, result.stderr)
    body = result.json()
    assert body["schema"] == ERROR_SCHEMA
    assert body["ok"] is False
    assert body["code"] == code
    assert isinstance(body["message"], str) and body["message"]
    assert isinstance(body["details"], dict)
    return body
