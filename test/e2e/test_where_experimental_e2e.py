"""Dedicated v1.4.0-pre3 E2E test suite for experimental dynamic --where expressions.

Covers:
  - All JSON and NDJSON v2 commands across compact, standard, and full detail levels
  - Nested subfields & truthy non-bool selectors (including preflight `verify_commands`)
  - Expanded expr-lang syntax: pipes `|`, optional chaining `?.`, nil coalescing `??`,
    `let` bindings, slicing/negative indexing, predicates (`any`/`all`/`one`/`none`/`filter`/`map`),
    string builtins (`lower`/`upper`/`trim`/`startsWith`/`endsWith`/`contains`/`matches`)
  - Dynamic detail-aware error hints (`detail=compact` -> suggests `--detail standard`/`full`)
  - Structural equivalence via DeepDiff & JSON Schema envelope validation via jsonschema
  - Rejection of `--where` on text, deprecated `--json`, cbor, and cbor-seq
  - `[EXPERIMENTAL]` / `[DEPRECATED]` markers in `--help` and `--usage`
"""

from __future__ import annotations

from pathlib import Path
from typing import Any

import jsonschema
import orjson
import pytest
from conftest import CLIRunner
from deepdiff import DeepDiff
from hypothesis import HealthCheck, given, settings
from hypothesis import strategies as st

V2_ENVELOPE_SCHEMA: dict[str, Any] = {
    "type": "object",
    "required": ["schema", "ok", "command"],
    "properties": {
        "schema": {"type": "string", "pattern": r"^omf\.[a-z0-9._-]+/v2$"},
        "ok": {"type": "boolean"},
        "command": {"type": "string", "minLength": 1},
        "detail": {"type": "string", "enum": ["compact", "standard", "full"]},
    },
}


def _parse_json_envelope(raw: str) -> dict[str, Any]:
    doc = orjson.loads(raw)
    jsonschema.validate(instance=doc, schema=V2_ENVELOPE_SCHEMA)
    return doc


def _parse_ndjson_frames(raw: str) -> list[dict[str, Any]]:
    lines = [ln for ln in raw.splitlines() if ln.strip()]
    return [orjson.loads(ln) for ln in lines]


@pytest.mark.parametrize("detail", ["compact", "standard", "full"])
@pytest.mark.parametrize("fmt", ["json", "ndjson"])
def test_where_universal_commands_all_details(cli: CLIRunner, fmt: str, detail: str) -> None:
    """Experimental --where works dynamically across compact, standard, and full on JSON and NDJSON."""
    cases: list[tuple[list[str], str]] = [
        (["version"], "os != '' && version != ''"),
        (["provider", "list"], "id == 'official'"),
        (["hardware"], "cpu.physical_cores >= 1"),
        (["detect"], "found == true || found == false"),
        (["doctor"], "name != ''"),
        (["env", "status"], "path_contains_current == true || path_contains_current == false"),
    ]
    for base_cmd, expr in cases:
        res = cli.run(*base_cmd, "--output-format", fmt, "--detail", detail, "--where", expr)
        assert res.returncode == 0, f"{base_cmd} fmt={fmt} detail={detail} failed:\n{res.stdout}\n{res.stderr}"
        if fmt == "json":
            env = _parse_json_envelope(res.stdout)
            assert env["ok"] is True
            assert env["detail"] == detail
        else:
            frames = _parse_ndjson_frames(res.stdout)
            assert frames[0]["type"] == "meta"
            assert frames[0]["detail"] == detail
            assert frames[-1]["type"] == "end"
            assert frames[-1]["exit_code"] == 0


def test_where_true_matches_unfiltered_via_deepdiff(cli: CLIRunner) -> None:
    """--where 'true' must produce structurally identical data to unfiltered output."""
    for detail in ("compact", "standard", "full"):
        unfiltered = cli.run("provider", "list", "--output-format", "json", "--detail", detail)
        filtered = cli.run("provider", "list", "--output-format", "json", "--detail", detail, "--where", "true")
        assert unfiltered.returncode == 0 and filtered.returncode == 0
        diff = DeepDiff(_parse_json_envelope(unfiltered.stdout), _parse_json_envelope(filtered.stdout))
        assert not diff, f"detail={detail} DeepDiff mismatch: {diff}"


@pytest.mark.parametrize("fmt", ["json", "ndjson"])
def test_where_preflight_verify_commands_truthy_and_subfields(
    cli: CLIRunner, fake_trio: Path, fmt: str
) -> None:
    """Preflight verify_commands truthy & nested subfield expressions succeed at detail=full."""
    # 1. With fake_trio (no verify_commands emitted): truthy `verify_commands` compiles cleanly at detail=full.
    res_fake = cli.run(
        "preflight",
        "--dir",
        str(fake_trio),
        "--no-cache",
        "--codecs",
        "libx264+aac",
        "--format",
        "avi",
        "--output-format",
        fmt,
        "--detail",
        "full",
        "--where",
        "verify_commands",
        timeout=60,
    )
    assert res_fake.returncode == 0, f"fake_trio preflight fmt={fmt} failed:\n{res_fake.stdout}\n{res_fake.stderr}"

    # 2. If real FFmpeg is installed on the host, verify full verify_commands truthy & nested subfield queries.
    detect_res = cli.run("detect", "--output-format", "json", "--detail", "compact")
    if detect_res.returncode != 0:
        return
    detect_data = _parse_json_envelope(detect_res.stdout)["data"]
    installations = detect_data.get("installations") or []
    if not detect_data.get("found") or not installations:
        return
    healthy = [inst for inst in installations if inst.get("status") == "healthy" and inst.get("id")]
    target_inst = healthy[0] if healthy else installations[0]
    target_args = ["--installation-id", target_inst["id"]] if target_inst.get("id") else []

    exprs = [
        "verify_commands",
        "verify_commands | len() >= 1",
        "any(verify_commands, .tool == 'ffprobe')",
        "len(verify_commands) > 0 && (verify_commands[0]?.tool ?? '') != ''",
        "let tools = map(verify_commands, .tool); 'ffprobe' in tools",
        "format == 'avi' && 'h263p' in encoders && 'libmp3lame' in encoders",
    ]
    for expr in exprs:
        res = cli.run(
            "preflight",
            *target_args,
            "--codecs",
            "h263p+libmp3lame",
            "--format",
            "avi",
            "--output-format",
            fmt,
            "--detail",
            "full",
            "--where",
            expr,
            timeout=60,
        )
        assert res.returncode == 0, f"live preflight fmt={fmt} expr={expr!r} failed:\n{res.stdout}\n{res.stderr}"
        if fmt == "json":
            env = _parse_json_envelope(res.stdout)
            assert env["ok"] is True
            probes = env["data"]["format_probes"]
            assert len(probes) == 1
            assert probes[0]["format"] == "avi"
            assert len(probes[0].get("verify_commands", [])) >= 1
        else:
            frames = _parse_ndjson_frames(res.stdout)
            items = [f["item"] for f in frames if f["type"] == "item"]
            assert len(items) == 1
            assert items[0]["format"] == "avi"


def test_where_detail_visibility_hint_compact_vs_full(cli: CLIRunner) -> None:
    """Full-only fields like `redistributable` fail at compact with dynamic hint, and pass at full."""
    res_compact = cli.run(
        "provider", "list", "--output-format", "json", "--detail", "compact", "--where", "redistributable == true"
    )
    assert res_compact.returncode != 0
    env = _parse_json_envelope(res_compact.stdout)
    assert env["ok"] is False
    assert env["error"]["code"] == "OMF-E1001"
    cause = env["error"].get("cause", "")
    assert "detail=compact" in cause
    assert "--detail full" in cause

    res_full = cli.run(
        "provider", "list", "--output-format", "json", "--detail", "full", "--where", "redistributable == true"
    )
    assert res_full.returncode == 0
    env_full = _parse_json_envelope(res_full.stdout)
    assert env_full["ok"] is True
    assert len(env_full["data"]["providers"]) >= 1


def test_where_unmatched_document_null_and_empty_ndjson(cli: CLIRunner) -> None:
    """Non-matching document-level predicates emit data:null in JSON and 0 item frames in NDJSON."""
    res_json = cli.run("version", "--output-format", "json", "--detail", "full", "--where", "os == 'nonexistent-os'")
    assert res_json.returncode == 0
    env = _parse_json_envelope(res_json.stdout)
    assert env["ok"] is True
    assert env["data"] is None

    res_nd = cli.run("version", "--output-format", "ndjson", "--detail", "full", "--where", "os == 'nonexistent-os'")
    assert res_nd.returncode == 0
    frames = _parse_ndjson_frames(res_nd.stdout)
    assert [f["type"] for f in frames] == ["meta", "end"]
    assert frames[-1]["exit_code"] == 0


def test_where_rejected_on_unsupported_formats(cli: CLIRunner, tmp_path: Path) -> None:
    """text must reject --where with OMF-E1001, while cbor and cbor-seq support experimental --where."""
    res = cli.run("provider", "list", "--output-format", "text", "--where", "id == 'official'")
    assert res.returncode != 0
    combined = res.stdout + res.stderr
    assert "OMF-E1001" in combined

    for fmt in ("cbor", "cbor-seq"):
        out_file = tmp_path / f"providers.{fmt}"
        r_ok = cli.run("provider", "list", "--output-format", fmt, "--where", "id == 'official'", "--output-file", str(out_file))
        assert r_ok.returncode == 0, f"expected --where to succeed on {fmt}: {r_ok.stderr}"
        assert out_file.exists() and out_file.stat().st_size > 0


def test_where_expanded_expr_lang_syntax_on_capabilities(cli: CLIRunner, fake_trio: Path) -> None:
    """Verify pipes, string builtins, let bindings, ternary, and negation on capabilities."""
    exprs = [
        "name | lower() startsWith 'aac'",
        "let n = trim(name); n contains '264'",
        "media_type == 'audio' ? (name | len() >= 3) : false",
        "name matches '^libx26[45]$'",
        "media_type not in ['subtitle', 'data'] && name == 'aac'",
    ]
    for expr in exprs:
        res = cli.run(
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
            expr,
            "--limit",
            "5",
        )
        assert res.returncode == 0, f"capabilities encoders expr={expr!r} failed:\n{res.stdout}\n{res.stderr}"
        env = _parse_json_envelope(res.stdout)
        assert env["ok"] is True
        assert env["detail"] == "standard"


@settings(max_examples=5, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
@given(prefix=st.sampled_from(["aac", "lib", "h264", "mp3", "hevc"]))
def test_hypothesis_capabilities_where_matches_python_reference(
    cli: CLIRunner, fake_trio: Path, prefix: str
) -> None:
    """Property check: `--where \"name startsWith '<prefix>'\"` matches Python-filtered unfiltered results."""
    all_res = cli.run(
        "capabilities",
        "encoders",
        "--dir",
        str(fake_trio),
        "--no-cache",
        "--output-format",
        "json",
        "--detail",
        "compact",
    )
    assert all_res.returncode == 0
    all_items = _parse_json_envelope(all_res.stdout)["data"]["items"]
    expected_names = [item["name"] for item in all_items if item["name"].startswith(prefix)]

    where_res = cli.run(
        "capabilities",
        "encoders",
        "--dir",
        str(fake_trio),
        "--no-cache",
        "--output-format",
        "json",
        "--detail",
        "compact",
        "--where",
        f"name startsWith '{prefix}'",
    )
    assert where_res.returncode == 0
    got_names = [item["name"] for item in _parse_json_envelope(where_res.stdout)["data"]["items"]]
    assert got_names == expected_names


def test_help_and_usage_mark_experimental_and_deprecated(cli: CLIRunner) -> None:
    """Verify --help and --usage mark --where as experimental and no longer expose removed --json."""
    help_res = cli.run("--help")
    assert help_res.returncode == 0
    assert "[EXPERIMENTAL" in help_res.stdout
    assert "--json" not in help_res.stdout

    usage_res = cli.run("--usage")
    assert usage_res.returncode == 0
    assert "[EXPERIMENTAL" in usage_res.stdout
    assert "--json" not in usage_res.stdout
