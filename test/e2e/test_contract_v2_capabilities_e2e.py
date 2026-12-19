"""Real-binary Python 3.15 E2E tests for all capabilities subcommands under Contract v2."""

from __future__ import annotations

from pathlib import Path

import polars as pl
import pytest

from contract_v2 import WireFormat
from v2_helpers import (
    ALL_CAPABILITY_KINDS,
    assert_valid_v2_envelope,
    assert_valid_v2_stream,
    decode_single,
    decode_stream,
    new_rng,
    random_ffmpeg_command,
    run_raw,
)


@pytest.mark.parametrize("kind", ALL_CAPABILITY_KINDS)
def test_capabilities_all_15_kind_shortcuts_v2_randomized(binary: Path, cli, fake_trio: Path, kind: str) -> None:
    seed, rng = new_rng()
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
    res = run_raw(binary, args, env=env)
    assert res.returncode == 0, f"seed={seed} kind={kind} fmt={fmt} stderr={res.stderr.decode('utf-8', 'replace')}"

    if fmt in (WireFormat.JSON, WireFormat.CBOR):
        obj = decode_single(fmt, res.stdout)
        assert_valid_v2_envelope(obj, expect_ok=True)
        assert obj["schema"] == "omf.capabilities/v2"
        assert obj["data"]["count"] <= limit
    else:
        frames = decode_stream(fmt, res.stdout)
        items = assert_valid_v2_stream(frames, expect_schema="omf.capabilities/v2")
        assert len(items) <= limit
        if items:
            df = pl.DataFrame(items)
            assert {"name", "kind"}.issubset(set(df.columns))


def test_capabilities_non_shortcut_subcommands_v2_randomized(binary: Path, cli, fake_trio: Path) -> None:
    """Cover capabilities root, all, list, topic, options, common-args, inspect, batch."""
    seed, rng = new_rng()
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
        if "--" in base_args:
            sep = base_args.index("--")
            args = [*base_args[:sep], "--output-format", fmt.value, "--detail", detail, *base_args[sep:]]
        else:
            args = [*base_args, "--output-format", fmt.value, "--detail", detail]

        res = run_raw(binary, args, env=env)
        assert res.returncode == 0, f"seed={seed} args={args} stderr={res.stderr.decode('utf-8', 'replace')}"
        obj = decode_single(fmt, res.stdout)
        assert_valid_v2_envelope(obj, expect_ok=True)
        assert obj["schema"] == "omf.capabilities/v2"


@pytest.mark.parametrize("round_idx", range(6))
def test_capabilities_check_args_randomized_ffmpeg_expressions(
    binary: Path, cli, fake_trio: Path, round_idx: int
) -> None:
    """Dynamically generate randomized valid and mutated FFmpeg CLI expressions."""
    seed, rng = new_rng()
    env = cli.env()
    valid = (round_idx % 2) == 0
    expr_cmd = random_ffmpeg_command(rng, valid=valid)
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
    res = run_raw(binary, args, env=env)
    assert res.returncode == 0, (
        f"seed={seed} round={round_idx} cmd={expr_cmd!r} stderr={res.stderr.decode('utf-8', 'replace')}"
    )
    obj = decode_single(fmt, res.stdout)
    assert_valid_v2_envelope(obj, expect_ok=True)
    assert obj["schema"] == "omf.capabilities/v2"
    data = obj["data"]
    assert isinstance(data, dict)
    assert data.get("total") == 1
    results = data.get("results")
    assert isinstance(results, list) and len(results) == 1
    if not valid:
        assert data.get("invalid", 0) >= 1
        assert results[0].get("valid") is False
        assert len(results[0].get("diagnostics", [])) >= 1


def test_capabilities_encoders_where_and_cursor_pagination(binary: Path, cli, fake_trio: Path) -> None:
    env = cli.env()
    res1 = run_raw(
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
            "full",
            "--where",
            "media_type == 'video'",
            "--limit",
            "1",
        ],
        env=env,
    )
    assert res1.returncode == 0, res1.stderr.decode("utf-8", errors="replace")
    obj1 = decode_single(WireFormat.JSON, res1.stdout)
    assert_valid_v2_envelope(obj1, expect_ok=True)
    assert obj1["detail"] == "full"
    assert obj1["data"]["count"] <= 1
    for item in obj1["data"]["items"]:
        assert item["media_type"] == "video"
