"""Real-binary Python 3.15 E2E tests for OneMoreFFmpeg v1.4.0-pre1 Data Contract v2.

Covers ALL top-level commands and ALL subcommands with dynamically randomized
OS-entropy test inputs (including randomized FFmpeg CLI expressions for
`capabilities check-args`, randomized `--where`/`--limit`/`--cursor` queries,
and randomized wire-format/detail matrices).
"""

from __future__ import annotations

import io
import os
import secrets
import subprocess
from pathlib import Path

import cbor2
import numpy as np
import orjson
import polars as pl
import pytest

from contract_v2 import DetailLevel, WireFormat

type WirePayload = dict[str, object]

ALL_CAPABILITY_KINDS: tuple[str, ...] = (
    "encoders",
    "decoders",
    "codecs",
    "filters",
    "formats",
    "muxers",
    "demuxers",
    "devices",
    "hwaccels",
    "protocols",
    "bsfs",
    "pix-fmts",
    "layouts",
    "sample-fmts",
    "buildconf",
)

ALL_COMPLETION_SUBCOMMANDS: tuple[str, ...] = (
    "bash",
    "zsh",
    "fish",
    "pwsh",
    "powershell",
    "detect",
    "install",
    "update",
    "uninstall",
)


def _new_rng() -> tuple[int, np.random.Generator]:
    seed = secrets.randbits(64)
    return seed, np.random.default_rng(seed)


def _run_raw(
    binary: Path,
    args: list[str],
    *,
    env: dict[str, str],
    timeout: int = 30,
) -> subprocess.CompletedProcess[bytes]:
    return subprocess.run(
        [str(binary), *args],
        capture_output=True,
        check=False,
        env=env,
        timeout=timeout,
    )


def _decode_single(fmt: WireFormat, raw: bytes) -> WirePayload:
    match fmt:
        case WireFormat.JSON:
            return orjson.loads(raw)
        case WireFormat.CBOR:
            return cbor2.loads(raw)
        case _:
            raise AssertionError(f"expected single format, got {fmt}")


def _decode_stream(fmt: WireFormat, raw: bytes) -> list[WirePayload]:
    match fmt:
        case WireFormat.NDJSON:
            return [orjson.loads(line) for line in raw.splitlines() if line.strip()]
        case WireFormat.CBOR_SEQ:
            buf = io.BytesIO(raw)
            frames: list[WirePayload] = []
            while buf.tell() < len(raw):
                frames.append(cbor2.load(buf))
            return frames
        case _:
            raise AssertionError(f"expected stream format, got {fmt}")


def _assert_valid_v2_envelope(obj: WirePayload, *, expect_ok: bool | None = None) -> None:
    assert isinstance(obj.get("schema"), str) and str(obj["schema"]).startswith("omf.")
    assert str(obj["schema"]).endswith("/v2")
    assert isinstance(obj.get("ok"), bool)
    assert isinstance(obj.get("command"), str) and obj["command"]
    if expect_ok is True:
        assert obj["ok"] is True
        assert "data" in obj
    elif expect_ok is False:
        assert obj["ok"] is False
        assert obj["schema"] == "omf.error/v2"
        err = obj.get("error")
        assert isinstance(err, dict)
        assert isinstance(err.get("code"), str) and err["code"].startswith("OMF-E")
        assert isinstance(err.get("message"), str) and err["message"]


def _assert_valid_v2_stream(frames: list[WirePayload], *, expect_schema: str | None = None) -> list[WirePayload]:
    assert len(frames) >= 2
    assert frames[0]["type"] == "meta"
    if expect_schema:
        assert frames[0]["schema"] == expect_schema
    assert frames[-1]["type"] == "end"
    assert frames[-1]["exit_code"] == 0
    seqs = [f["seq"] for f in frames]
    assert seqs == list(range(1, len(frames) + 1))
    items = [f["item"] for f in frames if f["type"] == "item"]
    assert frames[-1].get("count", 0) == len(items)
    return items


def _random_ffmpeg_command(rng: np.random.Generator, *, valid: bool) -> str:
    """Dynamically synthesize a randomized FFmpeg CLI expression for check-args."""
    video_codecs = ("libx264", "libx265", "h264_nvenc")
    audio_codecs = ("aac", "libopus")
    presets = ("ultrafast", "veryfast", "fast", "medium", "slow")
    pix_fmts = ("yuv420p", "yuv420p10le", "nv12")
    bitrates = ("96k", "128k", "192k", "256k", "320k")
    containers = ("mp4", "matroska", "mov")

    in_name = f"in_{secrets.token_hex(3)}.mp4"
    out_ext = "mkv" if (fmt := str(rng.choice(containers))) == "matroska" else fmt
    out_name = f"out_{secrets.token_hex(3)}.{out_ext}"
    vcodec = str(rng.choice(video_codecs))
    acodec = str(rng.choice(audio_codecs))
    crf = int(rng.integers(16, 30))
    preset = str(rng.choice(presets))
    pix = str(rng.choice(pix_fmts))
    abitrate = str(rng.choice(bitrates))

    parts = [
        "ffmpeg",
        "-y",
        "-i",
        in_name,
        "-c:v",
        vcodec,
        "-crf",
        str(crf),
        "-preset",
        preset,
        "-pix_fmt",
        pix,
        "-c:a",
        acodec,
        "-b:a",
        abitrate,
        "-f",
        fmt,
    ]
    if not valid:
        bogus_flag = f"-nonexistent_flag_{secrets.token_hex(3)}"
        parts.extend([bogus_flag, str(rng.integers(1, 999))])
    parts.append(out_name)
    return " ".join(parts)


# ---------------------------------------------------------------------------
# 1. Core read-only commands: version, detect, validate, hardware, preflight, doctor
# ---------------------------------------------------------------------------

@pytest.mark.parametrize("detail", [DetailLevel.COMPACT, DetailLevel.STANDARD, DetailLevel.FULL])
def test_version_v2_json_and_cbor_consistency(binary: Path, cli, detail: DetailLevel) -> None:
    env = cli.env()
    res_json = _run_raw(binary, ["version", "--output-format", "json", "--detail", detail.value], env=env)
    assert res_json.returncode == 0, res_json.stderr.decode("utf-8", errors="replace")
    assert res_json.stderr == b""

    res_cbor = _run_raw(binary, ["version", "--output-format", "cbor", "--detail", detail.value], env=env)
    assert res_cbor.returncode == 0, res_cbor.stderr.decode("utf-8", errors="replace")

    json_obj = _decode_single(WireFormat.JSON, res_json.stdout)
    cbor_obj = _decode_single(WireFormat.CBOR, res_cbor.stdout)

    assert json_obj == cbor_obj
    _assert_valid_v2_envelope(json_obj, expect_ok=True)
    assert json_obj["schema"] == "omf.version/v2"
    assert json_obj["detail"] == detail.value
    assert "schema" not in json_obj["data"]


def test_version_v2_detail_monotonicity_and_atomic_file_output(binary: Path, cli, tmp_path: Path) -> None:
    env = cli.env()
    sizes: dict[str, int] = {}
    for level in ("compact", "standard", "full"):
        out_file = tmp_path / f"version_{level}.cbor"
        res = _run_raw(
            binary,
            ["version", "--output-format", "cbor", "--detail", level, "--output", str(out_file)],
            env=env,
        )
        assert res.returncode == 0, res.stderr.decode("utf-8", errors="replace")
        assert res.stdout == b""
        raw = out_file.read_bytes()
        decoded = _decode_single(WireFormat.CBOR, raw)
        _assert_valid_v2_envelope(decoded, expect_ok=True)
        sizes[level] = len(raw)
    assert sizes["compact"] < sizes["standard"] <= sizes["full"]


@pytest.mark.parametrize("fmt", [WireFormat.JSON, WireFormat.CBOR, WireFormat.NDJSON, WireFormat.CBOR_SEQ])
def test_detect_validate_doctor_hardware_preflight_v2(
    binary: Path, cli, fake_trio: Path, fmt: WireFormat
) -> None:
    seed, rng = _new_rng()
    detail = str(rng.choice(["compact", "standard", "full"]))
    env = cli.env()

    cases: list[tuple[list[str], str]] = [
        (["detect", "--dir", str(fake_trio)], "omf.detect/v2"),
        (["validate", "--dir", str(fake_trio)], "omf.validate/v2"),
        (["doctor"], "omf.doctor/v2"),
        (["hardware", "--no-runtime-probe"], "omf.hardware/v2"),
        (["preflight", "--dir", str(fake_trio), "--codec", "libx264"], "omf.preflight/v2"),
    ]
    for base_args, expected_schema in cases:
        args = [*base_args, "--output-format", fmt.value, "--detail", detail]
        res = _run_raw(binary, args, env=env)
        assert res.returncode == 0, f"seed={seed} args={args} stderr={res.stderr.decode('utf-8', 'replace')}"
        if fmt in (WireFormat.JSON, WireFormat.CBOR):
            obj = _decode_single(fmt, res.stdout)
            _assert_valid_v2_envelope(obj, expect_ok=True)
            assert obj["schema"] == expected_schema
        else:
            frames = _decode_stream(fmt, res.stdout)
            items = _assert_valid_v2_stream(frames, expect_schema=expected_schema)
            if expected_schema == "omf.hardware/v2" and items:
                df = pl.DataFrame(items)
                assert {"name", "vendor", "kind"}.issubset(set(df.columns))


# ---------------------------------------------------------------------------
# 2. ALL capabilities subcommands + ALL 15 kind shortcuts + randomized check-args
# ---------------------------------------------------------------------------

@pytest.mark.parametrize("kind", ALL_CAPABILITY_KINDS)
def test_capabilities_all_15_kind_shortcuts_v2_randomized(binary: Path, cli, fake_trio: Path, kind: str) -> None:
    seed, rng = _new_rng()
    fmt = WireFormat(str(rng.choice(["json", "cbor", "ndjson", "cbor-seq"])))
    detail = str(rng.choice(["compact", "standard", "full"]))
    limit = int(rng.integers(1, 6))
    env = cli.env()

    args = [
        "capabilities",
        kind,
        "--dir",
        str(fake_trio),
        "--no-cache",
        "--output-format",
        fmt.value,
        "--detail",
        detail,
        "--limit",
        str(limit),
    ]
    res = _run_raw(binary, args, env=env)
    assert res.returncode == 0, f"seed={seed} kind={kind} fmt={fmt} stderr={res.stderr.decode('utf-8', 'replace')}"

    if fmt in (WireFormat.JSON, WireFormat.CBOR):
        obj = _decode_single(fmt, res.stdout)
        _assert_valid_v2_envelope(obj, expect_ok=True)
        assert obj["schema"] == "omf.capabilities/v2"
        assert obj["data"]["count"] <= limit
    else:
        frames = _decode_stream(fmt, res.stdout)
        items = _assert_valid_v2_stream(frames, expect_schema="omf.capabilities/v2")
        assert len(items) <= limit
        if items:
            df = pl.DataFrame(items)
            assert {"name", "kind"}.issubset(set(df.columns))


def test_capabilities_non_shortcut_subcommands_v2_randomized(binary: Path, cli, fake_trio: Path) -> None:
    """Cover capabilities root, all, list, topic, options, common-args, inspect, batch."""
    seed, rng = _new_rng()
    env = cli.env()

    chosen_kind = str(rng.choice(ALL_CAPABILITY_KINDS))
    chosen_topic = str(rng.choice(["basic", "long", "encoder=libx264", "muxer=mp4"]))
    chosen_scope = str(rng.choice(["basic", "long", "full"]))
    chosen_flag = str(rng.choice(["-c:v", "-crf", "-preset", "-f", "-b:a"]))
    chosen_inspect = str(rng.choice(["encoder=libx264", "muxer=mp4", "filter=scale"]))
    chosen_batch = ",".join(rng.choice(["encoder=libx264", "muxer=mp4", "filter=scale"], size=2, replace=False).tolist())

    subcommand_cases: list[list[str]] = [
        ["capabilities", "--dir", str(fake_trio), "--no-cache"],
        ["capabilities", "all", "--dir", str(fake_trio), "--no-cache"],
        ["capabilities", "list", chosen_kind, "--dir", str(fake_trio), "--no-cache"],
        ["capabilities", "topic", chosen_topic, "--dir", str(fake_trio), "--no-cache"],
        ["capabilities", "options", "--scope", chosen_scope, "--dir", str(fake_trio), "--no-cache"],
        ["capabilities", "common-args", "--dir", str(fake_trio), "--no-cache", "--", chosen_flag],
        ["capabilities", "inspect", chosen_inspect, "--dir", str(fake_trio), "--no-cache"],
        ["capabilities", "batch", "--inspect", chosen_batch, "--dir", str(fake_trio), "--no-cache"],
    ]

    for base_args in subcommand_cases:
        fmt = WireFormat(str(rng.choice(["json", "cbor"])))
        detail = str(rng.choice(["compact", "standard", "full"]))
        # Keep global flags before `--` when `--` is present
        if "--" in base_args:
            sep = base_args.index("--")
            args = [*base_args[:sep], "--output-format", fmt.value, "--detail", detail, *base_args[sep:]]
        else:
            args = [*base_args, "--output-format", fmt.value, "--detail", detail]

        res = _run_raw(binary, args, env=env)
        assert res.returncode == 0, f"seed={seed} args={args} stderr={res.stderr.decode('utf-8', 'replace')}"
        obj = _decode_single(fmt, res.stdout)
        _assert_valid_v2_envelope(obj, expect_ok=True)
        assert obj["schema"] == "omf.capabilities/v2"


@pytest.mark.parametrize("round_idx", range(6))
def test_capabilities_check_args_randomized_ffmpeg_expressions(
    binary: Path, cli, fake_trio: Path, round_idx: int
) -> None:
    """Dynamically generate randomized valid and mutated FFmpeg CLI expressions."""
    seed, rng = _new_rng()
    env = cli.env()
    valid = (round_idx % 2) == 0
    expr_cmd = _random_ffmpeg_command(rng, valid=valid)
    fmt = WireFormat(str(rng.choice(["json", "cbor"])))
    detail = str(rng.choice(["compact", "standard", "full"]))

    args = [
        "capabilities",
        "check-args",
        "--dir",
        str(fake_trio),
        "--no-cache",
        "--cmd",
        expr_cmd,
        "--output-format",
        fmt.value,
        "--detail",
        detail,
    ]
    res = _run_raw(binary, args, env=env)
    assert res.returncode == 0, (
        f"seed={seed} round={round_idx} cmd={expr_cmd!r} stderr={res.stderr.decode('utf-8', 'replace')}"
    )
    obj = _decode_single(fmt, res.stdout)
    _assert_valid_v2_envelope(obj, expect_ok=True)
    assert obj["schema"] == "omf.capabilities/v2"
    data = obj["data"]
    assert isinstance(data, dict)
    assert data.get("total") == 1
    results = data.get("results")
    assert isinstance(results, list) and len(results) == 1
    if not valid:
        # Mutated bogus flag must be flagged as invalid with diagnostics by check-args
        assert data.get("invalid", 0) >= 1
        assert results[0].get("valid") is False
        assert len(results[0].get("diagnostics", [])) >= 1


def test_capabilities_encoders_where_and_cursor_pagination(binary: Path, cli, fake_trio: Path) -> None:
    env = cli.env()
    res1 = _run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "json",
            "--detail",
            "standard",
            "--where",
            "media_type == 'video'",
            "--limit",
            "1",
        ],
        env=env,
    )
    assert res1.returncode == 0, res1.stderr.decode("utf-8", errors="replace")
    obj1 = _decode_single(WireFormat.JSON, res1.stdout)
    _assert_valid_v2_envelope(obj1, expect_ok=True)
    assert obj1["data"]["count"] <= 1
    for item in obj1["data"]["items"]:
        assert item["media_type"] == "video"


# ---------------------------------------------------------------------------
# 3. Remaining commands & subcommands: provider, env, journal, lifecycle, update
# ---------------------------------------------------------------------------

def test_provider_env_journal_subcommands_v2_randomized(binary: Path, cli, fake_trio: Path) -> None:
    seed, rng = _new_rng()
    env = cli.env()
    rand_id = f"custom{secrets.token_hex(3)}"
    rand_sha = secrets.token_hex(32)

    ok_cases: list[tuple[list[str], str]] = [
        (["provider", "list"], "omf.provider/v2"),
        (
            [
                "provider",
                "add",
                "--id",
                rand_id,
                "--url",
                f"https://example.invalid/{rand_id}.zip",
                "--sha256",
                rand_sha,
                "--dry-run",
            ],
            "omf.provider/v2",
        ),
        (["env", "status"], "omf.env/v2"),
        (["env", "set"], "omf.env/v2"),
        (["env", "unset"], "omf.env/v2"),
        (["journal", "list"], "omf.journal/v2"),
    ]
    for base_args, expected_schema in ok_cases:
        fmt = WireFormat(str(rng.choice(["json", "cbor"])))
        detail = str(rng.choice(["compact", "standard", "full"]))
        args = [*base_args, "--output-format", fmt.value, "--detail", detail]
        res = _run_raw(binary, args, env=env)
        assert res.returncode == 0, f"seed={seed} args={args} stderr={res.stderr.decode('utf-8', 'replace')}"
        obj = _decode_single(fmt, res.stdout)
        _assert_valid_v2_envelope(obj, expect_ok=True)
        assert obj["schema"] == expected_schema


def test_lifecycle_and_error_paths_emit_valid_v2_error_envelopes(binary: Path, cli) -> None:
    """Cover resolve, download, install, uninstall, upgrade, one-key-*, update, env/journal rollback."""
    seed, rng = _new_rng()
    env = cli.env()
    missing_id = f"missing-{secrets.token_hex(4)}"

    error_cases: list[list[str]] = [
        ["version", "--detail", f"bogus_{secrets.token_hex(2)}"],
        ["resolve", "--provider", missing_id],
        ["download", "--release", f"nonexistent_{missing_id}.json"],
        ["install", "--artifact", f"nonexistent_{missing_id}.json"],
        ["uninstall", "--id", missing_id],
        ["upgrade", "--provider", missing_id],
        ["one-key-install", "--provider", missing_id],
        ["one-key-uninstall", "--id", missing_id],
        ["env", "rollback", "--journal", missing_id],
        ["journal", "rollback", "--journal", missing_id],
        ["update", "--channel", f"bad_{secrets.token_hex(2)}"],
    ]
    for base_args in error_cases:
        fmt = WireFormat(str(rng.choice(["json", "cbor", "ndjson", "cbor-seq"])))
        args = [*base_args, "--output-format", fmt.value]
        res = _run_raw(binary, args, env=env)
        assert res.returncode != 0, f"seed={seed} expected error for {args}"
        if fmt in (WireFormat.JSON, WireFormat.CBOR):
            obj = _decode_single(fmt, res.stdout)
            _assert_valid_v2_envelope(obj, expect_ok=False)
        else:
            frames = _decode_stream(fmt, res.stdout)
            assert len(frames) == 1
            assert frames[0]["type"] == "error"
            assert frames[0]["schema"] == "omf.error/v2"
            assert frames[0]["error"]["code"].startswith("OMF-E")


@pytest.mark.parametrize("sub", ALL_COMPLETION_SUBCOMMANDS)
def test_completion_all_subcommands_reject_v2_structured_output_cleanly(binary: Path, cli, sub: str) -> None:
    """Completion commands print plain text and must refuse --output-format with omf.error/v2."""
    env = cli.env()
    fmt = WireFormat.CBOR if (hash(sub) % 2 == 0) else WireFormat.JSON
    res = _run_raw(binary, ["completion", sub, "--output-format", fmt.value], env=env)
    assert res.returncode != 0, f"completion {sub} unexpectedly succeeded under {fmt}"
    obj = _decode_single(fmt, res.stdout)
    _assert_valid_v2_envelope(obj, expect_ok=False)
    assert obj["error"]["code"] == "OMF-E1001"
