"""e2e for the v1.1 self-update command.

The default `--check` path is exercised with a real GitHub API (marker-gated
so CI is not network-dependent); the atomic replacement itself is covered by
Go unit tests with a local HTTP server.
"""
from __future__ import annotations

import os

import pytest

pytestmark = pytest.mark.e2e


def test_update_help_is_plain_text(cli):
    r = cli.run("update", "--help")
    assert r.returncode == 0
    assert "self-update" in r.stdout.lower() or "update" in r.stdout.lower()
    assert "CHANGELOG.md" in r.stdout
    assert "https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases" in r.stdout


def test_update_json_help_is_refused(cli):
    r = cli.run("update", "--output-format", "json", "--detail", "full", "--help")
    assert r.returncode == 1
    assert r.json()["error"]["code"] == "OMF-E1001"


def test_apply_and_check_mutually_exclusive(cli):
    r = cli.run("update", "--apply", "--check", "--output-format", "json", "--detail", "full")
    assert r.returncode == 1
    assert r.json()["error"]["code"] == "OMF-E1001"


def test_update_prerelease_and_channel_validation(cli):
    r_help = cli.run("update", "--help")
    assert r_help.returncode == 0
    assert "--prerelease" in r_help.stdout
    assert "--channel" in r_help.stdout

    r_conflict = cli.run("update", "--prerelease", "--channel", "stable", "--output-format", "json", "--detail", "full")
    assert r_conflict.returncode == 1
    assert r_conflict.json()["error"]["code"] == "OMF-E1001"

    r_recover = cli.run("update", "--recover", "--prerelease", "--output-format", "json", "--detail", "full")
    assert r_recover.returncode == 1
    assert r_recover.json()["error"]["code"] == "OMF-E1001"

    r_bad = cli.run("update", "--channel", "nightly", "--output-format", "json", "--detail", "full")
    assert r_bad.returncode == 2
    assert r_bad.json()["error"]["code"] == "OMF-E7005"


@pytest.mark.skipif(os.environ.get("OMF_E2E_NETWORK") != "1",
                    reason="set OMF_E2E_NETWORK=1 for real GitHub API check")
def test_update_check_real_github(cli):
    r = cli.run("update", "--output-format", "json", "--detail", "full", timeout=90)
    assert r.returncode == 0, r.stdout
    data = r.data()
    assert data["schema"] == "onemoreffmpeg.update/v1"
    assert data["applied"] is False  # default dry-run never replaces the binary
    assert isinstance(data["update_available"], bool)
