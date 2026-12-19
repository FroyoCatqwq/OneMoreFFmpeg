from __future__ import annotations

import hashlib
import json
import zipfile
from pathlib import Path

import pytest
from helpers import host_target

pytestmark = pytest.mark.e2e


def release_for(archive: Path) -> dict:
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    return {
        "schema": "onemoreffmpeg.release/v1",
        "provider": "custom",
        "repository": "custom",
        "channel": "daily",
        "release_tag": "latest",
        "release_id": "441698707",
        "published_at": "2026-11-11T13:00:32Z",
        "asset_name": archive.name,
        "asset_url": "https://example.invalid/" + archive.name,
        "asset_sha256": digest,
        "variant": "gpl",
        "linkage": "static",
        "target": host_target(),
        "license_hint": "gpl",
        "redistributable": True,
    }


def write_release(directory: Path, release: dict) -> Path:
    path = directory / "release.json"
    path.write_text(json.dumps(release), encoding="utf-8")
    return path


def test_version_and_envelope(cli):
    result = cli.run("version", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0
    data = result.data()
    assert result.json()["schema"] == "omf.version/v2"
    assert data["name"] == "OneMoreFFmpeg"
    assert data["os"] in ("windows", "linux", "darwin")


def test_unknown_command_is_usage_error(cli):
    result = cli.run("definitely-not-a-command", "--output-format", "json", "--detail", "full")
    assert result.returncode == 2
    assert result.json()["error"]["code"] == "OMF-E7001"


def test_provider_list_is_offline(cli):
    result = cli.run("provider", "list", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0
    providers = result.data()["providers"]
    assert isinstance(providers, list)  # no built-in providers; may be empty


def test_provider_add_dry_run_and_list(cli):
    result = cli.run("provider", "add", "--id", "e2e-local",
                     "--url", "https://example.invalid/ffmpeg.zip",
                     "--sha256", "a" * 64, "--dry-run", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0
    assert result.data()["status"] == "dry-run"
    assert not (cli.data_root / "providers.toml").exists()


def test_env_status_and_doctor(cli):
    status = cli.run("env", "status", "--output-format", "json", "--detail", "full")
    assert status.returncode == 0
    assert status.json()["schema"] == "omf.env/v2"
    assert status.data()["current_type"] == "missing"

    report = cli.run("doctor", "--output-format", "json", "--detail", "full")
    assert report.returncode == 0
    assert report.json()["schema"] == "omf.doctor/v2"
    assert {item["name"] for item in report.data()["checks"]} >= {"current_exists", "no_pending_journal"}


def test_detect_validate_and_capabilities(cli, fake_trio: Path):
    detected = cli.run("detect", "--dir", str(fake_trio), "--no-path", "--no-env", "--no-common", "--output-format", "json", "--detail", "full")
    assert detected.returncode == 0
    assert detected.data()["installations"]

    validated = cli.run("validate", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full")
    assert validated.returncode == 0
    assert validated.data()["status"] == "healthy"

    capabilities = cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full")
    assert capabilities.returncode == 0
    data = capabilities.data()
    assert data["schema"] == "onemoreffmpeg.capabilities/v1"
    assert len(data["commands"]) == 19
    assert data["decoders"]


def test_install_uninstall_and_env_dry_run(cli, fake_trio: Path, tmp_path: Path):
    archive = tmp_path / "ffmpeg-fake.zip"
    with zipfile.ZipFile(archive, "w") as writer:
        for executable in sorted(fake_trio.iterdir()):
            if executable.is_file() and not executable.name.endswith(".go"):
                writer.write(executable, "ffmpeg-build/bin/" + executable.name)
        writer.writestr("LICENSE.txt", "GPL-3.0-only\n")
    release = release_for(archive)
    release_path = write_release(tmp_path, release)

    preview = cli.run("install", "--release", str(release_path), "--output-format", "json", "--detail", "full")
    assert preview.returncode == 0
    assert preview.data()["dry_run"] is True
    assert not Path(preview.data()["root_dir"]).exists()

    applied = cli.run("install", "--release", str(release_path),
                      "--artifact", str(archive), "--apply", "--no-env", "--emit-trio-lock", "--output-format", "json", "--detail", "full")
    assert applied.returncode == 0, applied.stdout
    root = Path(applied.data()["root_dir"])
    assert (root / "install.json").exists()
    assert (root / "LICENSE.txt").exists()
    assert (root / "ffmpeg-trio.lock").exists()
    assert applied.data()["current_pointer"] in ("symlink", "directory_junction", "pointer_file")

    after = cli.run("env", "status", "--output-format", "json", "--detail", "full")
    assert after.returncode == 0
    assert after.data()["current_type"] != "missing"

    dry = cli.run("env", "set", "--output-format", "json", "--detail", "full")
    assert dry.returncode == 0
    assert dry.data()["dry_run"] is True
    assert dry.data()["applied"] is False

    removed = cli.run("uninstall", "--root", str(root), "--apply", "--output-format", "json", "--detail", "full")
    assert removed.returncode == 0, removed.stdout
    assert removed.data()["applied"] is True
    assert not root.exists()

    journal_id = removed.data()["journal_id"]
    listed = cli.run("journal", "list", "--output-format", "json", "--detail", "full")
    assert listed.returncode == 0
    assert journal_id in [item["id"] for item in listed.data()["records"]]

    rolled = cli.run("journal", "rollback", "--journal", journal_id, "--apply", "--output-format", "json", "--detail", "full")
    assert rolled.returncode == 0, rolled.stdout
    assert rolled.data()["applied"] is True
    assert root.exists()


def test_invalid_release_is_rejected(cli, tmp_path: Path):
    dummy = tmp_path / "missing.zip"
    dummy.write_bytes(b"not a real archive")
    release = release_for(dummy)
    release["asset_sha256"] = "bad"
    path = write_release(tmp_path, release)
    result = cli.run("download", "--release", str(path), "--dir", str(tmp_path / "downloads"), "--output-format", "json", "--detail", "full")
    assert result.returncode == 2
    assert result.json()["error"]["code"] == "OMF-E7003"


def test_capabilities_only_runs_one_kind(cli, fake_trio: Path):
    result = cli.run("capabilities", "--dir", str(fake_trio), "--only", "encoders", "--no-cache", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0, result.stdout
    data = result.data()
    assert result.json()["schema"] == "omf.capabilities/v2"
    assert data["kind"] == "encoders"
    assert data["items"]
    assert "muxers" not in data


def test_in_detail_usage(cli):
    result = cli.run("--in-detail-usage")
    assert result.returncode == 0
    assert "OneMoreFFmpeg - detailed usage" in result.stdout
    assert "provider add" in result.stdout
    assert "journal rollback" in result.stdout


def test_doctor_default_unhealthy_exits_zero(cli):
    result = cli.run("doctor", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0
    assert result.data()["healthy"] is False


def test_doctor_strict_unhealthy_exits_nonzero(cli):
    result = cli.run("doctor", "--strict", "--output-format", "json", "--detail", "full")
    assert result.returncode == 1
    body = result.json()
    assert body["error"]["code"] == "OMF-E6006"
    assert body["error"]["details"]["report"]["healthy"] is False


def test_env_system_consent_dry_run(cli):
    result = cli.run("env", "set", "--system", "--authorize-system", "--output-format", "json", "--detail", "full")
    assert result.returncode == 0, result.stdout
    assert result.data()["dry_run"] is True
    assert result.data()["applied"] is False


def test_env_system_requires_authorization(cli):
    result = cli.run("env", "set", "--system", "--output-format", "json", "--detail", "full")
    if result.returncode != 0:
        # Non-elevated processes must be refused with guidance.
        assert result.returncode == 2
        assert result.json()["error"]["code"] == "OMF-E6003"
    else:
        # Elevated (root/Administrator) processes are pre-authorized.
        assert result.data()["dry_run"] is True


def test_install_releases_transaction_lock(cli, fake_trio: Path, tmp_path: Path):
    archive = tmp_path / "ffmpeg-lock.zip"
    with zipfile.ZipFile(archive, "w") as writer:
        for executable in sorted(fake_trio.iterdir()):
            if executable.is_file() and not executable.name.endswith(".go"):
                writer.write(executable, "ffmpeg-build/bin/" + executable.name)
        writer.writestr("LICENSE.txt", "GPL-3.0-only\n")
    release_path = write_release(tmp_path, release_for(archive))

    applied = cli.run("install", "--release", str(release_path),
                      "--artifact", str(archive), "--apply", "--no-env", "--output-format", "json", "--detail", "full")
    assert applied.returncode == 0, applied.stdout
    first_journal = applied.data()["journal_id"]
    # The lock file is intentionally kept (its identity is the OS lock's
    # identity). What matters is that the lock is released: a second write
    # command must acquire it and reach its own business logic (idempotent reuse
    # of the same asset SHA-256 with a fresh journal_id), never E6009 lock
    # contention.
    second = cli.run("install", "--release", str(release_path),
                     "--artifact", str(archive), "--apply", "--no-env", "--output-format", "json", "--detail", "full")
    assert second.returncode == 0, second.stdout
    assert second.data()["journal_id"] and second.data()["journal_id"] != first_journal


def test_per_command_help_and_usage(cli):
    # Global --usage returns full overview.
    global_usage = cli.run("--usage")
    assert global_usage.returncode == 0
    assert "DISCOVERY, CAPABILITIES & PREFLIGHT" in global_usage.stdout
    assert "PROVIDERS, DOWNLOAD & LIFECYCLE" in global_usage.stdout

    # Scoped --usage / --in-detail-usage prints only the targeted top-level command.
    for args, want, forbid in (
        (("capabilities", "--usage"), "detailed usage: capabilities", "PROVIDERS, DOWNLOAD & LIFECYCLE"),
        (("--usage", "download"), "detailed usage: download", "DISCOVERY, CAPABILITIES & PREFLIGHT"),
        (("one-install", "--in-detail-usage"), "detailed usage: one-key-install-ffmpeg", "DISCOVERY, CAPABILITIES & PREFLIGHT"),
        (("--help", "capabilities"), "one-more-ffmpeg capabilities", "one-key-uninstall-ffmpeg"),
        (("--help", "one-install"), "one-more-ffmpeg one-key-install-ffmpeg", "one-key-uninstall-ffmpeg"),
        (("download", "--help"), "one-more-ffmpeg download", "one-key-uninstall-ffmpeg"),
    ):
        res = cli.run(*args)
        assert res.returncode == 0, (args, res.stderr)
        assert want in res.stdout, (args, res.stdout)
        assert forbid not in res.stdout, (args, res.stdout)

    # --json rejects --usage just like --help.
    err = cli.run("capabilities", "--usage", "--output-format", "json", "--detail", "full")
    assert err.returncode == 1
    assert err.json()["error"]["code"] == "OMF-E1001"
