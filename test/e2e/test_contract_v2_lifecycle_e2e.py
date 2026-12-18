"""Real-binary Python 3.15 E2E tests for provider, env, journal, lifecycle, and completion under Contract v2."""

from __future__ import annotations

import secrets
from pathlib import Path

import pytest

from contract_v2 import WireFormat
from v2_helpers import (
    ALL_COMPLETION_SUBCOMMANDS,
    assert_valid_v2_envelope,
    decode_single,
    decode_stream,
    new_rng,
    run_raw,
)


def test_provider_env_journal_subcommands_v2_randomized(binary: Path, cli) -> None:
    seed, rng = new_rng()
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
        res = run_raw(binary, args, env=env)
        assert res.returncode == 0, f"seed={seed} args={args} stderr={res.stderr.decode('utf-8', 'replace')}"
        obj = decode_single(fmt, res.stdout)
        assert_valid_v2_envelope(obj, expect_ok=True)
        assert obj["schema"] == expected_schema


def test_lifecycle_and_error_paths_emit_valid_v2_error_envelopes(binary: Path, cli) -> None:
    """Cover resolve, download, install, uninstall, upgrade, one-key-*, update, env/journal rollback."""
    seed, rng = new_rng()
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
        res = run_raw(binary, args, env=env)
        assert res.returncode != 0, f"seed={seed} expected error for {args}"
        if fmt in (WireFormat.JSON, WireFormat.CBOR):
            obj = decode_single(fmt, res.stdout)
            assert_valid_v2_envelope(obj, expect_ok=False)
        else:
            frames = decode_stream(fmt, res.stdout)
            assert len(frames) == 1
            assert frames[0]["type"] == "error"
            assert frames[0]["schema"] == "omf.error/v2"
            assert frames[0]["error"]["code"].startswith("OMF-E")


@pytest.mark.parametrize("sub", ALL_COMPLETION_SUBCOMMANDS)
def test_completion_all_subcommands_reject_v2_structured_output_cleanly(binary: Path, cli, sub: str) -> None:
    """Completion commands print plain text and must refuse --output-format with omf.error/v2."""
    env = cli.env()
    fmt = WireFormat.CBOR if (hash(sub) % 2 == 0) else WireFormat.JSON
    res = run_raw(binary, ["completion", sub, "--output-format", fmt.value], env=env)
    assert res.returncode != 0, f"completion {sub} unexpectedly succeeded under {fmt}"
    obj = decode_single(fmt, res.stdout)
    assert_valid_v2_envelope(obj, expect_ok=False)
    assert obj["error"]["code"] == "OMF-E1001"
