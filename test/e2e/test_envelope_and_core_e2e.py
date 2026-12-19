"""E2E tests for JSON/plain-text envelopes and core inspection commands."""
from __future__ import annotations

from pathlib import Path

import pytest
from helpers import ERROR_SCHEMA, assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_all_help_under_json_is_refused_as_error_envelope(cli):
    for args in (
        ("--output-format", "json", "--detail", "full",),                 # root, no subcommand
        ("provider", "--output-format", "json", "--detail", "full"),      # parent group, no subcommand
        ("env", "--output-format", "json", "--detail", "full"),
        ("journal", "--output-format", "json", "--detail", "full"),
        ("--output-format", "json", "--detail", "full", "--help"),
        ("version", "--output-format", "json", "--detail", "full", "--help"),
    ):
        result = cli.run(*args)
        body = assert_error(result, "OMF-E1001", 1)
        assert "plain text" in body["message"]


def test_plain_help_never_emits_json(cli):
    result = cli.run("provider")
    assert result.returncode == 0
    body = result.stdout.strip()
    assert body and not body.startswith("{"), "plain help must be text"


def test_stderr_has_no_json_envelope(cli):
    result = cli.run("version", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0
    assert result.stderr.strip() == "", result.stderr
    assert result.stdout.count('"schema"') == 1  # single v2 envelope schema


def test_version_envelope_is_complete(cli):
    data = assert_result(cli.run("version", "--output-format", "json", "--detail", "full"), "version", "onemoreffmpeg.version/v1")
    assert data["name"] == "OneMoreFFmpeg"
    assert data["version"]
    assert data["go_version"].startswith("go1.")
    assert data["os"] in ("windows", "linux", "darwin")
    assert data["arch"] in ("amd64", "arm64")


def test_detect_field_shape(cli, fake_trio: Path):
    data = assert_result(
        cli.run("detect", "--dir", str(fake_trio), "--no-path", "--no-env", "--no-common", "--output-format", "json", "--detail", "full"),
        "detect", "onemoreffmpeg.detect/v1",
    )
    assert data["installations"]
    inst = data["installations"][0]
    assert inst["id"] and inst["fingerprint"]
    assert inst["ffmpeg"] or inst["ffprobe"] or inst["ffplay"]
    assert isinstance(inst["sources"], list)
    assert inst["status"] in ("healthy", "degraded", "unknown")


def test_validate_missing_dir_is_error(cli, tmp_path: Path):
    result = cli.run("validate", "--dir", str(tmp_path / "does-not-exist"), "--output-format", "json", "--detail", "full")
    assert result.returncode != 0
    body = result.json()
    assert body["schema"] == ERROR_SCHEMA
    assert body["error"]["code"] in {"OMF-E1001", "OMF-E3001", "OMF-E3002", "OMF-E3004", "OMF-E3008", "OMF-E7003"}


def test_env_unset_envelope(cli):
    unset = assert_result(cli.run("env", "unset", "--output-format", "json", "--detail", "full"), "env.unset", "onemoreffmpeg.env-set/v1")
    assert unset["dry_run"] is True


def test_env_rollback_requires_journal(cli):
    assert_error(cli.run("env", "rollback", "--output-format", "json", "--detail", "full"), "OMF-E6005", 1)


def test_env_rollback_missing_journal_is_runtime_error(cli):
    assert_error(cli.run("env", "rollback", "--journal", "nonexistent-id", "--output-format", "json", "--detail", "full"),
                 "OMF-E6005", 1)


def test_uninstall_without_current_is_usage_error(cli):
    result = cli.run("uninstall", "--output-format", "json", "--detail", "full")
    assert result.returncode in (1, 2)
    assert result.json()["schema"] == ERROR_SCHEMA


def test_journal_list_empty_is_valid(cli):
    data = assert_result(cli.run("journal", "list", "--output-format", "json", "--detail", "full"),
                         "journal.list", "onemoreffmpeg.journal-list/v1")
    assert isinstance(data["records"], list)


def test_doctor_envelope_fields(cli):
    data = assert_result(cli.run("doctor", "--output-format", "json", "--detail", "full"), "doctor", "onemoreffmpeg.doctor/v1")
    assert isinstance(data["healthy"], bool)
    assert data["checks"]
    for check in data["checks"]:
        assert check["name"]
        assert isinstance(check["ok"], bool)
