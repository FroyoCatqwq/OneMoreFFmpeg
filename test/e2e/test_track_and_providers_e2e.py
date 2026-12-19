"""E2E tests for martin-riedl provider, multi-archive install, and daily/stable track mutual exclusion."""
from __future__ import annotations

import hashlib
import json
import os
import sys
import zipfile
from pathlib import Path

import pytest
from helpers import assert_error, assert_result

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


def _host_target() -> str:
    if sys.platform == "win32":
        return "win64"
    if sys.platform == "darwin":
        return "macos-arm64"
    import platform
    return "linuxarm64" if platform.machine().lower() in ("aarch64", "arm64") else "linux64"


def _write_single_bin_zip(dest: Path, src_bin: Path) -> str:
    with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED) as zf:
        zf.write(src_bin, arcname=src_bin.name)
    return hashlib.sha256(dest.read_bytes()).hexdigest()


def _write_trio_zip(dest: Path, fake_trio: Path, marker: str) -> str:
    ext = ".exe" if os.name == "nt" else ""
    with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED) as zf:
        for tool in ("ffmpeg", "ffprobe", "ffplay"):
            src = fake_trio / f"{tool}{ext}"
            zf.write(src, arcname=f"ffmpeg-build/bin/{src.name}")
        zf.writestr(f"ffmpeg-build/README-{marker}.txt", f"marker={marker}\n")
    return hashlib.sha256(dest.read_bytes()).hexdigest()


def test_provider_list_and_completions_include_martin_riedl_and_track(cli):
    data = assert_result(
        cli.run("provider", "list", "--output-format", "json", "--detail", "full"),
        "provider.list",
        "onemoreffmpeg.provider-list/v1",
    )
    ids = [p["id"] for p in data["providers"]]
    assert "official" in ids
    assert "martin-riedl" in ids
    mr = next(p for p in data["providers"] if p["id"] == "martin-riedl")
    assert set(mr["channels"]) == {"daily", "stable"}
    assert mr["linkages"] == ["static"]

    # Dynamic shell completion surfaces martin-riedl, --track values, and macos-arm64.
    r_prov = cli.run("resolve", "--provider", "", "--generate-shell-completion")
    assert r_prov.returncode == 0
    assert "martin-riedl:" in r_prov.stdout

    r_track = cli.run("resolve", "--track", "", "--generate-shell-completion")
    assert r_track.returncode == 0
    assert "daily:" in r_track.stdout
    assert "stable:" in r_track.stdout

    r_target = cli.run("resolve", "--target", "", "--generate-shell-completion")
    assert r_target.returncode == 0
    assert "macos-arm64:" in r_target.stdout


def test_offline_multi_archive_martin_riedl_install(cli, fake_trio: Path, tmp_path: Path):
    ext = ".exe" if os.name == "nt" else ""
    archives_dir = tmp_path / "archives"
    archives_dir.mkdir()

    ffmpeg_zip = archives_dir / "ffmpeg.zip"
    ffprobe_zip = archives_dir / "ffprobe.zip"
    ffplay_zip = archives_dir / "ffplay.zip"
    sha_ffmpeg = _write_single_bin_zip(ffmpeg_zip, fake_trio / f"ffmpeg{ext}")
    sha_ffprobe = _write_single_bin_zip(ffprobe_zip, fake_trio / f"ffprobe{ext}")
    sha_ffplay = _write_single_bin_zip(ffplay_zip, fake_trio / f"ffplay{ext}")

    release = {
        "schema": "onemoreffmpeg.release/v1",
        "provider": "martin-riedl",
        "repository": "ffmpeg.martin-riedl.de",
        "channel": "stable",
        "release_tag": "9.1",
        "release_id": "1795207104_9.1",
        "published_at": "2026-11-20T20:38:24Z",
        "asset_name": "ffmpeg.zip",
        "asset_url": "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffmpeg.zip",
        "asset_sha256": sha_ffmpeg,
        "companion_assets": [
            {
                "name": "ffprobe",
                "asset_name": "ffprobe.zip",
                "asset_url": "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffprobe.zip",
                "asset_sha256": sha_ffprobe,
            },
            {
                "name": "ffplay",
                "asset_name": "ffplay.zip",
                "asset_url": "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffplay.zip",
                "asset_sha256": sha_ffplay,
                "optional": True,
            },
        ],
        "variant": "gpl",
        "linkage": "static",
        "target": _host_target(),
        "license_hint": "gpl",
        "redistributable": True,
    }
    release_file = tmp_path / "release-mr.json"
    release_file.write_text(json.dumps(release), encoding="utf-8")

    data = assert_result(
        cli.run(
            "install",
            "--release",
            str(release_file),
            "--artifact",
            str(ffmpeg_zip),
            "--no-env",
            "--apply",
            "--output-format", "json", "--detail", "full",
        ),
        "install",
        "onemoreffmpeg.install/v1",
    )
    assert data["channel"] == "stable"
    assert data["binaries"]["ffmpeg_sha256"]
    assert data["binaries"]["ffprobe_sha256"]
    assert data["binaries"]["ffplay_sha256"]
    root_bin = Path(data["root_dir"]) / "bin"
    assert (root_bin / f"ffmpeg{ext}").is_file()
    assert (root_bin / f"ffprobe{ext}").is_file()
    assert (root_bin / f"ffplay{ext}").is_file()


def test_daily_and_stable_tracks_switch_mutually_exclusively(cli, fake_trio: Path, tmp_path: Path):
    target = _host_target()
    daily_zip = tmp_path / "ffmpeg-daily.zip"
    stable_zip = tmp_path / "ffmpeg-stable.zip"
    daily_sha = _write_trio_zip(daily_zip, fake_trio, "daily")
    stable_sha = _write_trio_zip(stable_zip, fake_trio, "stable")

    daily_rel = {
        "schema": "onemoreffmpeg.release/v1",
        "provider": "official",
        "repository": "FFmpeg-Builds/FFmpeg-Builds",
        "channel": "daily",
        "release_tag": "latest",
        "release_id": "1001",
        "published_at": "2026-12-17T00:00:00Z",
        "asset_name": daily_zip.name,
        "asset_url": f"https://example.invalid/{daily_zip.name}",
        "asset_sha256": daily_sha,
        "variant": "gpl",
        "linkage": "static",
        "target": target,
        "license_hint": "gpl",
        "redistributable": True,
    }
    stable_rel = dict(
        daily_rel,
        channel="stable",
        release_tag="n9.1",
        release_id="1002",
        asset_name=stable_zip.name,
        asset_url=f"https://example.invalid/{stable_zip.name}",
        asset_sha256=stable_sha,
    )
    daily_file = tmp_path / "daily.json"
    stable_file = tmp_path / "stable.json"
    daily_file.write_text(json.dumps(daily_rel), encoding="utf-8")
    stable_file.write_text(json.dumps(stable_rel), encoding="utf-8")

    # 1. Install daily.
    d_inst = assert_result(
        cli.run("one-install", "--release", str(daily_file), "--artifact", str(daily_zip), "--no-env", "--output-format", "json", "--detail", "full"),
        "one-key-install-ffmpeg",
        "onemoreffmpeg.install/v1",
    )
    assert d_inst["channel"] == "daily"
    assert Path(d_inst["root_dir"]).is_dir()

    # 2. Attempting one-install or install with the opposing track fails fast
    # BEFORE downloading/installing (both offline --release and online --track).
    assert_error(
        cli.run("one-install", "--track", "stable", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )
    assert_error(
        cli.run("one-install", "--release", str(stable_file), "--artifact", str(stable_zip), "--no-env", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )
    assert_error(
        cli.run("install", "--release", str(stable_file), "--artifact", str(stable_zip), "--no-env", "--apply", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )
    assert Path(d_inst["root_dir"]).is_dir()

    # 3. Attempting upgrade --save-old across daily -> stable is forbidden.
    assert_error(
        cli.run(
            "upgrade",
            "--release",
            str(stable_file),
            "--artifact",
            str(stable_zip),
            "--save-old",
            "--no-env",
            "--output-format", "json", "--detail", "full",
        ),
        "OMF-E7001",
        2,
    )
    assert Path(d_inst["root_dir"]).is_dir()

    # 4. Switch daily -> stable via upgrade; daily directory is removed automatically.
    up_stable = assert_result(
        cli.run(
            "upgrade",
            "--release",
            str(stable_file),
            "--artifact",
            str(stable_zip),
            "--no-env",
            "--output-format", "json", "--detail", "full",
        ),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    assert up_stable["track_switched"] is True
    assert up_stable["previous_channel"] == "daily"
    assert up_stable["new_channel"] == "stable"
    assert up_stable["old_removed"] is True
    assert not Path(d_inst["root_dir"]).exists()
    assert Path(up_stable["new_root_dir"]).is_dir()

    # 5. Attempting one-install with daily while stable is installed fails fast too.
    assert_error(
        cli.run("one-install", "--track", "daily", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )
    assert_error(
        cli.run("one-install", "--release", str(daily_file), "--artifact", str(daily_zip), "--no-env", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )

    # 6. Switch stable -> daily via human-mode upgrade; emits upfront switch notice
    # on stderr and removes stable directory automatically.
    back_res = cli.run(
        "upgrade",
        "--release",
        str(daily_file),
        "--artifact",
        str(daily_zip),
        "--no-env",
    )
    assert back_res.returncode == 0, back_res.stderr
    assert "switching track: stable -> daily" in back_res.stderr
    assert "track:    stable -> daily" in back_res.stdout
    assert not Path(up_stable["new_root_dir"]).exists()


def test_install_and_upgrade_reject_foreign_target_and_scope_completions(cli, tmp_path: Path):
    host = _host_target()
    foreign = "macos-arm64" if host != "macos-arm64" else "linux64"

    # CLI flags reject foreign targets immediately before any network resolution.
    for args in (
        ("one-install", "--track", "stable", "--provider", "martin-riedl", "--target", foreign, "--allow-nonfree", "--output-format", "json", "--detail", "full"),
        ("install", "--target", foreign, "--output-format", "json", "--detail", "full"),
        ("upgrade", "--target", foreign, "--output-format", "json", "--detail", "full"),
    ):
        assert_error(cli.run(*args), "OMF-E3003", 1)

    # Offline release JSON with foreign target is also rejected.
    foreign_rel = {
        "schema": "onemoreffmpeg.release/v1",
        "provider": "martin-riedl",
        "repository": "ffmpeg.martin-riedl.de",
        "channel": "stable",
        "release_tag": "9.1",
        "release_id": "1795207104_9.1",
        "published_at": "2026-11-20T20:38:24Z",
        "asset_name": "ffmpeg.zip",
        "asset_url": "https://example.invalid/ffmpeg.zip",
        "asset_sha256": "a" * 64,
        "variant": "gpl",
        "linkage": "static",
        "target": foreign,
        "license_hint": "gpl",
        "redistributable": True,
    }
    rel_file = tmp_path / "foreign.json"
    rel_file.write_text(json.dumps(foreign_rel), encoding="utf-8")
    assert_error(cli.run("one-install", "--release", str(rel_file), "--output-format", "json", "--detail", "full"), "OMF-E3003", 1)
    assert_error(cli.run("install", "--release", str(rel_file), "--output-format", "json", "--detail", "full"), "OMF-E3003", 1)

    # Host-scoped completion on install/one-install/upgrade suggests only current host target.
    for cmd in ("one-install", "install", "upgrade"):
        r = cli.run(cmd, "--target", "", "--generate-shell-completion")
        assert r.returncode == 0
        assert f"{host}:" in r.stdout
        assert f"{foreign}:" not in r.stdout

    # resolve and download keep cross-platform target completions.
    for cmd in ("resolve", "download"):
        r = cli.run(cmd, "--target", "", "--generate-shell-completion")
        assert r.returncode == 0
        assert f"{host}:" in r.stdout
        assert f"{foreign}:" in r.stdout
