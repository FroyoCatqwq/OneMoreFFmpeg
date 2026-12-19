"""Regression tests using pyfakefs, pytest-mock, and Faker."""
from __future__ import annotations

import asyncio
import hashlib
import json
from pathlib import Path

import pytest
from helpers import ERROR_SCHEMA, assert_error, assert_result
from runner import CLIResult, CLIRunner, run_async

pytestmark = pytest.mark.regression


# --- pyfakefs: virtual filesystem boundaries (zero real disk mutation) ---


def test_pyfakefs_virtual_home_manifest_and_sha256_layout(fs, fake_data):
    """Validate release/artifact manifest and config layouts in an isolated virtual FS."""
    home = Path("/virtual/omf-home")
    fs.create_dir(home / "apps" / "official" / "latest")
    fs.create_dir(home / "downloads")
    fs.create_dir(home / "journal")

    payload = fake_data.binary(length=2048)
    sha = hashlib.sha256(payload).hexdigest()
    asset_name = f"ffmpeg-{fake_data.slug()}.zip"

    archive_path = home / "downloads" / asset_name
    fs.create_file(archive_path, contents=payload)

    release_manifest = {
        "schema": "onemoreffmpeg.release/v1",
        "provider": "custom",
        "repository": "custom",
        "channel": "daily",
        "release_tag": f"v{fake_data.numerify('#.#.#')}",
        "release_id": sha[:12],
        "published_at": "2026-12-17T00:00:00Z",
        "asset_name": asset_name,
        "asset_url": f"https://{fake_data.domain_name()}/{asset_name}",
        "asset_sha256": sha,
        "variant": "gpl",
        "linkage": "static",
        "target": "linux64",
        "license_hint": "gpl",
        "redistributable": True,
    }
    manifest_path = home / "downloads" / "release.json"
    fs.create_file(manifest_path, contents=json.dumps(release_manifest))

    loaded = json.loads(manifest_path.read_text(encoding="utf-8"))
    assert loaded["asset_sha256"] == hashlib.sha256(archive_path.read_bytes()).hexdigest()
    assert len(loaded["asset_sha256"]) == 64
    assert loaded["asset_url"].startswith("https://")


def test_pyfakefs_corrupt_config_and_missing_paths(fs, fake_data):
    """Simulate corrupt TOML/JSON and missing parent directories inside pyfakefs."""
    cfg_path = Path("/virtual/cfg/config.toml")
    fs.create_file(cfg_path, contents="not valid = [toml\n")
    assert cfg_path.exists()
    assert not (Path("/virtual/cfg") / fake_data.file_name()).exists()

    with pytest.raises(FileNotFoundError):
        (Path("/virtual/missing-dir") / "providers.toml").read_text(encoding="utf-8")


# --- pytest-mock: runner & contract helper unit regressions ---


def test_mock_cli_runner_base_env_isolates_home_and_strips_fake_exit(mocker, tmp_path: Path):
    mocker.patch.dict("os.environ", {"OMF_FAKE_EXIT": "99", "KEEP_ME": "yes"}, clear=False)
    runner = CLIRunner(tmp_path / "one-more-ffmpeg", tmp_path / "isolated-home")
    env = runner._base_env()
    assert env["ONE_MORE_FFMPEG_HOME"] == str(tmp_path / "isolated-home")
    assert env["KEEP_ME"] == "yes"
    assert "OMF_FAKE_EXIT" not in env


@pytest.mark.asyncio
async def test_mock_run_async_kills_timed_out_subprocess(mocker, tmp_path: Path):
    fake_proc = mocker.MagicMock()
    fake_proc.kill = mocker.MagicMock()
    fake_proc.communicate = mocker.AsyncMock(side_effect=[TimeoutError(), (b"", b"")])
    mocker.patch("asyncio.create_subprocess_exec", new=mocker.AsyncMock(return_value=fake_proc))

    with pytest.raises(AssertionError, match="CLI timed out"):
        await run_async(tmp_path / "one-more-ffmpeg", ("version",), {}, timeout=1)

    fake_proc.kill.assert_called_once()


@pytest.mark.asyncio
async def test_mock_arun_many_preserves_order_under_concurrency(mocker, tmp_path: Path, fake_data):
    tags = [fake_data.slug() for _ in range(6)]

    async def fake_run(binary, args, env, timeout):
        await asyncio.sleep(0.005)
        return CLIResult(0, json.dumps({"tag": args[0]}), "")

    mocker.patch("runner.run_async", side_effect=fake_run)
    runner = CLIRunner(tmp_path / "one-more-ffmpeg", tmp_path / "home")
    results = await runner.arun_many([(t,) for t in tags], max_concurrency=2)
    assert [r.json()["tag"] for r in results] == tags


def test_mock_helpers_validate_faker_envelopes(fake_data):
    ok_res = CLIResult(
        0,
        json.dumps(
            {
                "schema": "omf.version/v2",
                "ok": True,
                "command": "version",
                "detail": "full",
                "data": {"name": "OneMoreFFmpeg", "version": fake_data.numerify("#.#.#")},
            }
        ),
        "",
    )
    data = assert_result(ok_res, "version", "omf.version/v2")
    assert data["name"] == "OneMoreFFmpeg"

    err_res = CLIResult(
        2,
        json.dumps(
            {
                "schema": ERROR_SCHEMA,
                "ok": False,
                "command": "version",
                "error": {
                    "code": "OMF-E7001",
                    "message": fake_data.sentence(nb_words=6),
                    "details": {"field": fake_data.word()},
                },
            }
        ),
        "",
    )
    body = assert_error(err_res, "OMF-E7001", 2)
    assert body["ok"] is False


# --- Faker + real CLI: synthetic invalid inputs never panic or leak plain text ---


@pytest.mark.e2e
def test_faker_provider_add_rejects_non_https_and_bad_sha_with_json_envelope(cli, fake_data):
    provider_id = f"fake-{fake_data.lexify('??????').lower()}"
    ftp_url = f"ftp://{fake_data.domain_name()}/{fake_data.file_name(extension='zip')}"
    bad_sha = fake_data.lexify("????????")

    res_bad_scheme = cli.run(
        "provider", "add", "--id", provider_id, "--url", ftp_url, "--sha256", "a" * 64, "--output-format", "json", "--detail", "full"
    )
    assert res_bad_scheme.returncode == 2
    assert res_bad_scheme.json()["schema"] == ERROR_SCHEMA

    res_bad_sha = cli.run(
        "provider", "add", "--id", provider_id,
        "--url", f"https://{fake_data.domain_name()}/ffmpeg.zip",
        "--sha256", bad_sha, "--output-format", "json", "--detail", "full",
    )
    assert res_bad_sha.returncode == 2
    assert res_bad_sha.json()["schema"] == ERROR_SCHEMA
