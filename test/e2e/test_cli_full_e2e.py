"""Phase 7 expanded e2e coverage.

These tests exercise every frozen result.command, assert the full JSON envelope
shape, verify capability parsing field-by-field against the fake FFmpeg, and
lock the "stdout is JSON-only" contract. They are intentionally black-box: all
interaction goes through the built CLI binary.
"""
from __future__ import annotations

import json
from pathlib import Path

import pytest

pytestmark = pytest.mark.e2e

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


# --------------------------------------------------------------------------
# Envelope + JSON-only contract
# --------------------------------------------------------------------------

def test_all_help_under_json_is_refused_as_error_envelope(cli):
    for args in (
        ("--json",),                 # root, no subcommand
        ("provider", "--json"),      # parent group, no subcommand
        ("env", "--json"),
        ("journal", "--json"),
        ("--json", "--help"),
        ("version", "--json", "--help"),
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
    result = cli.run("version", "--json")
    assert result.returncode == 0
    assert result.stderr.strip() == "", result.stderr
    assert result.stdout.count('"schema"') >= 2  # envelope + data schema


# --------------------------------------------------------------------------
# version / detect / validate — full field assertions
# --------------------------------------------------------------------------

def test_version_envelope_is_complete(cli):
    data = assert_result(cli.run("version", "--json"), "version", "onemoreffmpeg.version/v1")
    assert data["name"] == "OneMoreFFmpeg"
    assert data["version"]
    assert data["go_version"].startswith("go1.")
    assert data["os"] in ("windows", "linux")
    assert data["arch"] in ("amd64", "arm64")


def test_detect_field_shape(cli, fake_trio: Path):
    data = assert_result(
        cli.run("detect", "--dir", str(fake_trio), "--no-path", "--no-env", "--no-common", "--json"),
        "detect", "onemoreffmpeg.detect/v1",
    )
    assert data["installations"]
    inst = data["installations"][0]
    assert inst["id"] and inst["fingerprint"]
    assert inst["ffmpeg"] or inst["ffprobe"] or inst["ffplay"]
    assert isinstance(inst["sources"], list)
    assert inst["status"] in ("healthy", "degraded", "unknown")


def test_validate_missing_dir_is_error(cli, tmp_path: Path):
    result = cli.run("validate", "--dir", str(tmp_path / "does-not-exist"), "--json")
    assert result.returncode != 0
    body = result.json()
    assert body["schema"] == ERROR_SCHEMA
    assert body["code"] in {"OMF-E1001", "OMF-E3001", "OMF-E3002", "OMF-E3004", "OMF-E3008", "OMF-E7003"}


# --------------------------------------------------------------------------
# capabilities — field-by-field against the fake FFmpeg
# --------------------------------------------------------------------------

ALL_KINDS = [
    "formats", "muxers", "demuxers", "devices", "decoders", "encoders", "codecs",
    "filters", "hwaccels", "protocols", "bsfs",
    "pixel_formats", "channel_layouts", "sample_formats", "buildconf",
]
EXPECTED_ENTRIES = {
    "decoders": "h264", "encoders": "h264", "codecs": "h264",
    "formats": "mp4", "muxers": "mp4", "demuxers": "mp4", "devices": "mp4",
    "filters": "scale", "hwaccels": "cuda", "protocols": "file",
    "bsfs": "h264_mp4toannexb", "pixel_formats": "yuv420p",
    "buildconf": "--enable-gpl",
}


def test_capabilities_full_fields(cli, fake_trio: Path):
    data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capabilities/v1",
    )
    assert len(data["commands"]) == 19
    for key in ("-L", "-license", "-version", "-formats", "-muxers", "-decoders", "-filters", "-hwaccels", "-buildconf", "-h full"):
        assert key in data["commands"], key
        assert data["commands"][key]["ok"] is True
        assert len(data["commands"][key]["stdout_sha256"]) == 64
        if key == "-buildconf":
            assert "-hide_banner" not in data["commands"][key]["command_line"]
        else:
            assert "-hide_banner" in data["commands"][key]["command_line"]

    assert data["version"]["version"] == "9.9.9", data["version"]
    assert "raw" not in data["version"]
    assert "GPL" in data["license"]["summary"]
    assert data["help"]["full"]["found"] is True

    for kind in ALL_KINDS:
        assert isinstance(data[kind], list), kind
    for kind, name in EXPECTED_ENTRIES.items():
        names = [entry["name"] for entry in data[kind]]
        assert name in names, (kind, names)
        assert all("raw" not in entry for entry in data[kind])
    assert any(entry["name"] in ("mono", "stereo") for entry in data["channel_layouts"])
    assert {entry["name"] for entry in data["sample_formats"]} >= {"u8", "s16"}
    assert isinstance(data["warnings"], list)

    raw_data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--raw", "--json"),
        "capabilities", "onemoreffmpeg.capabilities/v1",
    )
    assert raw_data["version"].get("raw")
    assert all("raw" in entry for entry in raw_data["decoders"])

    help_data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--help-topic", "encoder=libx264", "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert help_data["topic"] == "encoder=libx264"
    assert help_data["found"] is True
    assert "raw" not in help_data
    assert "encoders" not in help_data
    assert any(opt["name"] == "-preset" for opt in help_data["options"])

    # `topic formats` extracts AVFormatContext common format options from -h full.
    fmt_overview = assert_result(
        cli.run("capabilities", "topic", "formats", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert fmt_overview["topic"] == "formats"
    assert fmt_overview["found"] is True
    assert fmt_overview["docs_url"] == "https://ffmpeg.org/ffmpeg-formats.html#Format-Options"
    assert any(opt["name"] == "-probesize" for opt in fmt_overview["options"])

    # `--help-topic format=mp4` merges muxer=mp4 + demuxer=mp4.
    fmt_mp4 = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--help-topic", "format=mp4", "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert fmt_mp4["topic"] == "format=mp4"
    assert fmt_mp4["found"] is True
    assert fmt_mp4["docs_url"] == "https://ffmpeg.org/ffmpeg-formats.html#mp4"
    opt_names = {opt["name"] for opt in fmt_mp4["options"]}
    assert "-brand" in opt_names and "-ignore_editlist" in opt_names

    # Missing format returns found=False without failing.
    fmt_missing = assert_result(
        cli.run("capabilities", "topic", "formats=missing", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert fmt_missing["topic"] == "format=missing"
    assert fmt_missing["found"] is False


@pytest.mark.parametrize("kind", ALL_KINDS)
def test_capabilities_only_each_kind(cli, fake_trio: Path, kind: str):
    data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--only", kind, "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-list/v1",
    )
    assert data["kind"] == kind
    assert data["entries"]
    assert "commands" not in data
    for entry in data["entries"]:
        assert entry["name"]
    if kind in EXPECTED_ENTRIES:
        assert EXPECTED_ENTRIES[kind] in [entry["name"] for entry in data["entries"]]
    if kind == "buildconf":
        assert "-hide_banner" not in data["command_line"]
        by_name = {entry["name"]: entry for entry in data["entries"]}
        assert "-ldl'" not in by_name
        assert by_name["--extra-libs"]["description"] == "-lgomp -ldl"
        assert by_name["--cross-prefix"]["description"] == "x86_64-ffbuild-linux-gnu-"
        raw_res = cli.run("capabilities", "buildconf", "--raw", "--dir", str(fake_trio), "--no-cache")
        assert raw_res.returncode == 0, raw_res.stderr
        assert raw_res.stdout.count("--pkg-config=pkg-config") == 1
        assert raw_res.stdout.count("--cross-prefix=x86_64-ffbuild-linux-gnu-") == 1
        assert raw_res.stdout.count("--extra-libs='-lgomp -ldl'") == 1
    else:
        assert "-hide_banner" in data["command_line"]


def test_capabilities_only_rejects_help_topic(cli, fake_trio: Path):
    result = cli.run("capabilities", "--dir", str(fake_trio), "--only", "encoders",
                     "--help-topic", "full", "--json")
    assert_error(result, "OMF-E1001", 1)


def test_capabilities_cache_then_refresh(cli, fake_trio: Path):
    first = cli.run("capabilities", "--dir", str(fake_trio), "--json")
    data = assert_result(first, "capabilities", "onemoreffmpeg.capabilities/v1")
    assert data.get("cache_hit", False) is False
    cache_files = list((cli.data_root / "cache").rglob("*.json"))
    assert cache_files, "capabilities run must write a cache entry"

    second = cli.run("capabilities", "--dir", str(fake_trio), "--json")
    cached = assert_result(second, "capabilities", "onemoreffmpeg.capabilities/v1")
    assert cached["cache_hit"] is True

    refreshed = cli.run("capabilities", "--dir", str(fake_trio), "--refresh", "--json")
    assert assert_result(refreshed, "capabilities", "onemoreffmpeg.capabilities/v1").get("cache_hit", False) is False


def test_capabilities_no_cache_writes_nothing(cli, fake_trio: Path):
    cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--json")
    cache_dir = cli.data_root / "cache"
    assert not cache_dir.exists() or not list(cache_dir.rglob("*.json"))


def test_capabilities_common_args_queries(cli, fake_trio: Path):
    # -bufsize misses -h long and resolves from -h full AVCodecContext AVOptions (and caches).
    buf = assert_result(
        cli.run("capabilities", "common-args", "-bufsize", "--dir", str(fake_trio), "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert buf["found"] is True
    assert buf["topic"] == "common-args=-bufsize"
    assert buf["query"] == "-bufsize"
    assert buf["docs_url"] == "https://ffmpeg.org/ffmpeg-codecs.html#Codec-Options"
    assert buf["options"][0]["section"] == "AVCodecContext AVOptions"
    assert buf["options"][0]["name"] == "-bufsize"

    # Cached human output on second invocation includes section and docs link.
    buf_human = cli.run("capabilities", "common-args", "-bufsize", "--dir", str(fake_trio))
    assert buf_human.returncode == 0, buf_human.stderr
    assert "[AVCodecContext AVOptions]" in buf_human.stdout
    assert "cache=true" in buf_human.stdout

    # -crf resolves encoder AVOptions across -h full.
    crf = assert_result(
        cli.run("capabilities", "common-args", "-crf", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert crf["found"] is True
    assert any(opt["section"] == "libx264 AVOptions" and opt["name"] == "-crf" for opt in crf["options"])

    # -c:v decomposes stream specifier and aliases without needing `--`.
    cv = assert_result(
        cli.run("capabilities", "common-args", "-c:v", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert cv["found"] is True
    assert cv["query"] == "-c:v"
    assert cv["normalized_arg"] == "-c"
    assert cv["stream_specifier"] == "v"
    assert cv["stream_target"] == "video streams"
    assert "-vcodec" in cv["aliases"]

    # -b:v bridges Video options and AVCodecContext while excluding bare filter `b`.
    bv = assert_result(
        cli.run("capabilities", "common-args", "-b:v", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert bv["found"] is True
    assert all(opt.get("section") != "bandpass AVOptions" for opt in bv["options"])

    # -ac excludes bare filter `avectorscope` `ac`.
    ac = assert_result(
        cli.run("capabilities", "common-args", "-ac", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert ac["found"] is True
    assert all(opt.get("section") != "avectorscope AVOptions" for opt in ac["options"])

    # -c queries FFmpeg's -c option rather than failing as root --config.
    c_only = assert_result(
        cli.run("capabilities", "common-args", "-c", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert c_only["found"] is True
    assert c_only["query"] == "-c"

    # --help-topic restricts lookup scope and sets anchored docs URL.
    scoped = assert_result(
        cli.run("capabilities", "common-args", "-crf", "--help-topic", "encoder=libx264",
                "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert scoped["found"] is True
    assert scoped["docs_url"] == "https://ffmpeg.org/ffmpeg-codecs.html#libx264"
    assert len(scoped["options"]) == 1

    # Root --help-topic common-args=-<arg> works equivalently.
    via_root = assert_result(
        cli.run("capabilities", "--help-topic", "common-args=-bufsize", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert via_root["found"] is True
    assert via_root["topic"] == "common-args=-bufsize"

    # Multi-arg bracket syntax [-bufsize|-crf] and [-c:v|-b:v|-ac] work seamlessly.
    multi = assert_result(
        cli.run("capabilities", "common-args", "[-bufsize|-crf]", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert multi["found"] is True
    assert multi["topic"] == "common-args=[-bufsize|-crf]"
    assert multi["query"] == "[-bufsize|-crf]"
    assert multi["queries"] == ["-bufsize", "-crf"]
    opt_names = {opt["name"] for opt in multi["options"]}
    assert {"-bufsize", "-crf"} <= opt_names

    via_root_multi = assert_result(
        cli.run("capabilities", "--help-topic", "common-args=[-bufsize|-crf]", "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert via_root_multi["found"] is True
    assert via_root_multi["queries"] == ["-bufsize", "-crf"]


def test_capabilities_common_args_validation_errors(cli, fake_trio: Path):
    for bad_args, code in (
        (("capabilities", "common-args", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "common-args", "bufsize", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "common-args", "-vf", "yadif", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "common-args", "-vf yadif", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "common-args", "[]", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "common-args", "[-vf yadif|-crf]", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "common-args", "[bufsize|-crf]", "--dir", str(fake_trio), "--json"), "OMF-E7001"),
        (("capabilities", "--help-topic", "common-args", "--dir", str(fake_trio), "--json"), "OMF-E2005"),
    ):
        assert_error(cli.run(*bad_args), code, 2)


def test_capabilities_experimental_inspect_and_batch(cli, fake_trio: Path):
    # Experimental inspect: compound filter chain with misplaced filter option hint.
    insp = assert_result(
        cli.run("capabilities", "inspect", "-vf", "yadif,crop=640:480,round=down",
                "--dir", str(fake_trio), "--no-cache", "--json"),
        "capabilities", "onemoreffmpeg.capability-inspect/v1",
    )
    assert insp["experimental"] is True
    assert insp["found"] is False
    filters = insp["items"][0]["filters"]
    assert [f["name"] for f in filters] == ["yadif", "crop", "round"]
    assert filters[0]["found"] is True
    assert filters[1]["found"] is True
    assert [p["option"]["name"] for p in filters[1]["params"]] == ["out_w", "out_h"]
    assert filters[2]["found"] is False
    assert "fps" in filters[2]["hint"]

    # Experimental inspect: full compound pipeline with filter + codec + format + bsf + pix_fmt.
    full = assert_result(
        cli.run("capabilities", "inspect",
                "-vf", "yadif,fps=15:round=down",
                "-c:v", "libx264", "-f", "mp4", "-bsf:v", "h264_mp4toannexb", "-pix_fmt", "yuv420p",
                "--dir", str(fake_trio), "--json"),
        "capabilities", "onemoreffmpeg.capability-inspect/v1",
    )
    assert full["found"] is True
    assert len(full["items"]) == 5
    assert "enum: down = 2" in full["items"][0]["filters"][1]["params"][1]["note"]
    assert full["items"][1]["component_topic"] == "encoder=libx264"
    assert full["items"][2]["component_topic"] == "format=mp4"
    assert full["items"][3]["component_topic"] == "bsf=h264_mp4toannexb"
    assert full["items"][4]["list_kind"] == "pixel_formats"

    # Experimental batch: shorthand multi-list + multi-topic + common-args + flag --inspect.
    batch = assert_result(
        cli.run("capabilities", "batch",
                "encoders,decoders",
                "encoder=libx264,decoder=wmv3",
                "topic:formats,format=mp4",
                "[-bufsize|-crf]",
                "--inspect", "-vf yadif,crop=640:480",
                "--dir", str(fake_trio), "--json"),
        "capabilities", "onemoreffmpeg.capability-batch/v1",
    )
    assert batch["experimental"] is True
    assert batch["total"] == 8
    assert batch["succeeded"] == 8
    assert batch["failed"] == 0
    assert batch["items"][0]["kind"] == "inspect"
    assert batch["items"][1]["kind"] == "list"
    assert batch["items"][3]["kind"] == "topic"

    # Human outputs render cleanly.
    human = cli.run("capabilities", "batch", "encoders,decoders", "encoder=libx264,decoder=wmv3", "--dir", str(fake_trio))
    assert human.returncode == 0, human.stderr
    assert "[experimental] batch: 4 queries" in human.stdout
    assert "=== [1/4] list:encoders" in human.stdout

    # Validation errors on empty inspect / batch.
    assert_error(cli.run("capabilities", "inspect", "--dir", str(fake_trio), "--json"), "OMF-E7001", 2)
    assert_error(cli.run("capabilities", "batch", "--dir", str(fake_trio), "--json"), "OMF-E7001", 2)


def test_shell_completion_dynamic_and_install(cli, tmp_path: Path):
    # Dynamic root and subcommand completions follow live registered commands/flags.
    root_comp = cli.run("--generate-shell-completion")
    assert root_comp.returncode == 0, root_comp.stderr
    for expected in ("version:", "detect:", "capabilities:", "completion:", "one-key-install-ffmpeg:"):
        assert expected in root_comp.stdout

    cap_comp = cli.run("capabilities", "--generate-shell-completion")
    assert cap_comp.returncode == 0, cap_comp.stderr
    for expected in ("common-args:", "options:", "encoders:", "pix-fmts:", "inspect:", "batch:"):
        assert expected in cap_comp.stdout

    common_comp = cli.run("capabilities", "common-args", "-b", "--generate-shell-completion")
    assert common_comp.returncode == 0, common_comp.stderr
    assert "-bufsize:" in common_comp.stdout

    # All 5 supported shells render dynamic completion scripts.
    for shell in ("bash", "zsh", "fish", "pwsh", "powershell"):
        res = cli.run("completion", shell)
        assert res.returncode == 0, (shell, res.stderr)
        assert "--generate-shell-completion" in res.stdout

    # Unsupported shells (including cmd) are strictly rejected.
    for bad in ("cmd", "nushell", "elvish"):
        res = cli.run("completion", bad)
        assert res.returncode == 2, (bad, res.stdout, res.stderr)
        assert "OMF-E7005" in res.stderr
        res_install = cli.run("completion", "install", "--shell", bad)
        assert res_install.returncode == 2, (bad, res_install.stdout, res_install.stderr)
        assert "OMF-E7005" in res_install.stderr

    # Auto-detect (via $SHELL=zsh on Unix or --shell fallback) + dry-run + install + idempotent + uninstall.
    target = tmp_path / "custom_rc"
    dry = cli.run("completion", "install", "--shell", "bash", "--path", str(target), "--dry-run")
    assert dry.returncode == 0, dry.stderr
    assert not target.exists()

    installed = cli.run("completion", "install", "--shell", "bash", "--path", str(target))
    assert installed.returncode == 0, installed.stderr
    content1 = target.read_text(encoding="utf-8")
    assert "# >>> OneMoreFFmpeg completion >>>" in content1
    assert "one-more-ffmpeg completion bash" in content1

    again = cli.run("completion", "install", "--shell", "bash", "--path", str(target))
    assert again.returncode == 0, again.stderr
    assert target.read_text(encoding="utf-8") == content1

    uninstalled = cli.run("completion", "uninstall", "--shell", "bash", "--path", str(target))
    assert uninstalled.returncode == 0, uninstalled.stderr
    assert "# >>> OneMoreFFmpeg completion >>>" not in target.read_text(encoding="utf-8")

    # --json is refused with OMF-E1001 on completion commands.
    for args in (("completion", "--json"), ("completion", "bash", "--json"), ("completion", "install", "--shell", "bash", "--json")):
        assert_error(cli.run(*args), "OMF-E1001", 1)


# --------------------------------------------------------------------------
# provider / resolve / download / release — argument guards
# --------------------------------------------------------------------------

def test_provider_add_apply(cli):
    data = assert_result(
        cli.run("provider", "add", "--id", "e2e-applied", "--url", "https://example.invalid/x.zip",
                "--sha256", "a" * 64, "--apply", "--json"),
        "provider.add", "onemoreffmpeg.provider-add/v1",
    )
    assert data["status"] == "added"
    assert (cli.data_root / "providers.toml").exists()
    listed = assert_result(cli.run("provider", "list", "--json"),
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
    result = cli.run("download", "--release", str(release), "--provider", "custom", "--json")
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
    result = cli.run("install", "--release", str(release), "--json")
    # Either schema validation or the new length guard must refuse it safely.
    assert result.returncode == 2
    assert result.json()["schema"] == ERROR_SCHEMA


# --------------------------------------------------------------------------
# env / uninstall / journal / doctor envelopes
# --------------------------------------------------------------------------

def test_env_unset_envelope(cli):
    unset = assert_result(cli.run("env", "unset", "--json"), "env.unset", "onemoreffmpeg.env-set/v1")
    assert unset["dry_run"] is True


def test_env_rollback_requires_journal(cli):
    assert_error(cli.run("env", "rollback", "--json"), "OMF-E6005", 1)


def test_env_rollback_missing_journal_is_runtime_error(cli):
    assert_error(cli.run("env", "rollback", "--journal", "nonexistent-id", "--json"),
                 "OMF-E6005", 1)


def test_uninstall_without_current_is_usage_error(cli):
    result = cli.run("uninstall", "--json")
    assert result.returncode in (1, 2)
    assert result.json()["schema"] == ERROR_SCHEMA


def test_journal_list_empty_is_valid(cli):
    data = assert_result(cli.run("journal", "list", "--json"),
                         "journal.list", "onemoreffmpeg.journal-list/v1")
    assert isinstance(data["records"], list)


def test_doctor_envelope_fields(cli):
    data = assert_result(cli.run("doctor", "--json"), "doctor", "onemoreffmpeg.doctor/v1")
    assert isinstance(data["healthy"], bool)
    assert data["checks"]
    for check in data["checks"]:
        assert check["name"]
        assert isinstance(check["ok"], bool)


# --------------------------------------------------------------------------
# upgrade (--save-old / delete old) & uninstall --installation-id / --purge
# --------------------------------------------------------------------------

def test_upgrade_save_old_delete_old_and_uninstall_by_detect_id(cli, fake_trio: Path, tmp_path: Path):
    import hashlib
    import os
    import zipfile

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
            "target": "win64" if os.name == "nt" else "linux64",
            "license_hint": "gpl",
            "redistributable": True,
        }), encoding="utf-8")
        return rel, archive

    rel1, arch1 = make_release("v1")
    rel2, arch2 = make_release("v2")
    rel3, arch3 = make_release("v3")

    # 1. Install v1
    inst1 = assert_result(
        cli.run("one-key-install-ffmpeg", "--no-env", "--release", str(rel1), "--artifact", str(arch1), "--json"),
        "one-key-install-ffmpeg",
        "onemoreffmpeg.install/v1",
    )
    root1 = Path(inst1["root_dir"])
    assert root1.is_dir()

    # 2. Upgrade v1 -> v2 with --save-old (keeps v1)
    up2 = assert_result(
        cli.run("upgrade", "--save-old", "--no-env", "--release", str(rel2), "--artifact", str(arch2), "--json"),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    root2 = Path(up2["new_root_dir"])
    assert up2["applied"] is True
    assert up2["save_old"] is True
    assert up2["old_removed"] is False
    assert root1.is_dir()
    assert root2.is_dir()

    # 3. `detect` finds v1, and `uninstall --installation-id <detect-id> --purge --apply` removes v1
    det = assert_result(cli.run("detect", "--no-path", "--no-env", "--json"), "detect", "onemoreffmpeg.detect/v1")
    v1_detect_id = None
    for item in det["installations"]:
        if Path(item["root_dir"]).parent.resolve() == root1.resolve():
            v1_detect_id = item["id"]
            break
    assert v1_detect_id, f"expected detect to find v1 at {root1}, got {det['installations']}"

    un1 = assert_result(
        cli.run("uninstall", "--installation-id", v1_detect_id, "--purge", "--apply", "--json"),
        "uninstall",
        "onemoreffmpeg.uninstall/v1",
    )
    assert un1["applied"] is True
    assert un1["purged"] is True
    assert not root1.exists()
    assert root2.is_dir()

    # 4. Direct `upgrade` v2 -> v3 deletes v2 automatically
    up3 = assert_result(
        cli.run("upgrade", "--no-env", "--release", str(rel3), "--artifact", str(arch3), "--json"),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    root3 = Path(up3["new_root_dir"])
    assert up3["applied"] is True
    assert up3["save_old"] is False
    assert up3["old_removed"] is True
    assert not root2.exists()
    assert root3.is_dir()

    # 5. Re-running upgrade on v3 reports already up to date
    up_same = assert_result(
        cli.run("upgrade", "--no-env", "--release", str(rel3), "--artifact", str(arch3), "--json"),
        "upgrade",
        "onemoreffmpeg.upgrade/v1",
    )
    assert up_same["up_to_date"] is True
    assert up_same["applied"] is False
    assert root3.is_dir()
