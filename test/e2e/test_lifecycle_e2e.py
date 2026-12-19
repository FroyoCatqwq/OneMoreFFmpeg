"""E2E tests for provider, download/install guards, upgrade, and uninstall lifecycle."""
from __future__ import annotations

import hashlib
import json
import os
import zipfile
from pathlib import Path

import pytest
from helpers import ERROR_SCHEMA, assert_error, assert_result, host_target

pytestmark = pytest.mark.e2e


def test_provider_add_apply(cli):
    data = assert_result(
        cli.run("provider", "add", "--id", "e2e-applied", "--url", "https://example.invalid/x.zip",
                "--sha256", "a" * 64, "--apply", "--output-format", "json", "--detail", "full"),
        "provider.add", "onemoreffmpeg.provider-add/v1",
    )
    assert data["status"] == "added"
    assert (cli.data_root / "providers.toml").exists()
    listed = assert_result(cli.run("provider", "list", "--output-format", "json", "--detail", "full"),
                           "provider.list", "onemoreffmpeg.provider-list/v1")
    assert "e2e-applied" in {p["id"] for p in listed["providers"]}


def test_download_rejects_offline_release_with_provider_flag(cli, tmp_path: Path):
    release = tmp_path / "release.json"
    release.write_text(json.dumps({
        "schema": "onemoreffmpeg.release/v1", "provider": "custom",
        "repository": "custom", "channel": "daily",
        "release_tag": "latest", "release_id": "1", "published_at": "2026-01-01T00:00:00Z",
        "asset_name": "x.zip", "asset_url": "https://example.invalid/x.zip",
        "asset_sha256": "a" * 64, "variant": "gpl", "linkage": "static",
        "target": "win64", "license_hint": "gpl", "redistributable": True,
    }), encoding="utf-8")
    result = cli.run("download", "--release", str(release), "--provider", "custom", "--output-format", "json", "--detail", "full")
    assert_error(result, "OMF-E1001", 1)


def test_install_rejects_short_sha(cli, tmp_path: Path):
    release = tmp_path / "release.json"
    release.write_text(json.dumps({
        "schema": "onemoreffmpeg.release/v1", "provider": "custom",
        "repository": "custom", "channel": "daily",
        "release_tag": "latest", "release_id": "1", "published_at": "2026-01-01T00:00:00Z",
        "asset_name": "x.zip", "asset_url": "https://example.invalid/x.zip",
        "asset_sha256": "abcd", "variant": "gpl", "linkage": "static",
        "target": "win64", "license_hint": "gpl", "redistributable": True,
    }), encoding="utf-8")
    result = cli.run("install", "--release", str(release), "--output-format", "json", "--detail", "full")
    assert result.returncode == 2
    assert result.json()["schema"] == ERROR_SCHEMA


def test_upgrade_save_old_delete_old_and_uninstall_by_detect_id(cli, fake_trio: Path, tmp_path: Path):
    def make_release(marker: str):
        archive = tmp_path / f"ffmpeg-{marker}.zip"
        ext = ".exe" if os.name == "nt" else ""
        with zipfile.ZipFile(archive, "w") as zf:
            for tool in ("ffmpeg", "ffprobe", "ffplay"):
                zf.write(fake_trio / (tool + ext), f"ffmpeg-build/bin/{tool}{ext}")
            zf.writestr(f"ffmpeg-build/README-{marker}.txt", f"marker={marker}\n")
        sha = hashlib.sha256(archive.read_bytes()).hexdigest()
        rel = tmp_path / f"release-{marker}.json"
        rel.write_text(json.dumps({
            "schema": "onemoreffmpeg.release/v1",
            "provider": "official",
            "repository": "FFmpeg-Builds/FFmpeg-Builds",
            "channel": "daily",
            "release_tag": "latest",
            "release_id": sha[:12],
            "published_at": "2026-12-13T00:00:00Z",
            "asset_name": archive.name,
            "asset_url": f"https://example.invalid/{archive.name}",
            "asset_sha256": sha,
            "variant": "gpl",
            "linkage": "static",
            "target": host_target(),
            "license_hint": "gpl",
            "redistributable": True,
        }), encoding="utf-8")
        return rel, archive

    rel1, arch1 = make_release("v1")
    rel2, arch2 = make_release("v2")
    rel3, arch3 = make_release("v3")

    inst1 = assert_result(
        cli.run("one-key-install-ffmpeg", "--no-env", "--release", str(rel1), "--artifact", str(arch1), "--output-format", "json", "--detail", "full"),
        "one-key-install-ffmpeg",
        "onemoreffmpeg.install/v1",
    )
    root1 = Path(inst1["root_dir"])
    assert root1.is_dir()

    up2 = assert_result(
        cli.run("upgrade", "--save-old", "--no-env", "--release", str(rel2), "--artifact", str(arch2), "--output-format", "json", "--detail", "full"),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    root2 = Path(up2["new_root_dir"])
    assert up2["applied"] is True
    assert up2["save_old"] is True
    assert up2["old_removed"] is False
    assert root1.is_dir()
    assert root2.is_dir()

    det = assert_result(cli.run("detect", "--no-path", "--no-env", "--output-format", "json", "--detail", "full"), "detect", "onemoreffmpeg.detect/v1")
    v1_detect_id = None
    for item in det["installations"]:
        if Path(item["root_dir"]).parent.resolve() == root1.resolve():
            v1_detect_id = item["id"]
            break
    assert v1_detect_id, f"expected detect to find v1 at {root1}, got {det['installations']}"

    un1 = assert_result(
        cli.run("uninstall", "--installation-id", v1_detect_id, "--purge", "--apply", "--output-format", "json", "--detail", "full"),
        "uninstall",
        "onemoreffmpeg.uninstall/v1",
    )
    assert un1["applied"] is True
    assert un1["purged"] is True
    assert not root1.exists()
    assert root2.is_dir()

    up3 = assert_result(
        cli.run("upgrade", "--no-env", "--release", str(rel3), "--artifact", str(arch3), "--output-format", "json", "--detail", "full"),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    root3 = Path(up3["new_root_dir"])
    assert up3["applied"] is True
    assert up3["save_old"] is False
    assert up3["old_removed"] is True
    assert not root2.exists()
    assert root3.is_dir()

    up_same = assert_result(
        cli.run("upgrade", "--no-env", "--release", str(rel3), "--artifact", str(arch3), "--output-format", "json", "--detail", "full"),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    assert up_same["up_to_date"] is True
    assert up_same["applied"] is False
    assert root3.is_dir()
