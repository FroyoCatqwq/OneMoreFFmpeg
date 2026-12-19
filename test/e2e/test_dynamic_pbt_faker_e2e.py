"""Dynamic CLI introspection & Hypothesis + Faker property-based E2E tests.

Zero hardcoded command lists or static --where expressions:
1. Introspects the live CLI command/subcommand/flag tree via `cmd/omf-docgen -mode cli-tree`.
2. Introspects real JSON outputs from the compiled binary to dynamically synthesize
   valid and mutated `--where` AST expressions using Hypothesis + Faker.
3. Verifies JSON == NDJSON equivalence, Boolean set-algebra invariants, CBOR
   round-trip fidelity, and clean structured error envelopes under Faker chaos.
"""
from __future__ import annotations

import json
import subprocess
from pathlib import Path

import cbor2
import pytest
from faker import Faker
from hypothesis import HealthCheck, given, settings, strategies as st

from conftest import ROOT

pytestmark = [pytest.mark.e2e]


@pytest.fixture(scope="module")
def live_cli_tree() -> dict:
    """Dynamically extract the live CLI command tree from Go source via omf-docgen."""
    proc = subprocess.run(
        ["go", "run", "./cmd/omf-docgen", "-mode", "cli-tree"],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=True,
    )
    return json.loads(proc.stdout)


def _walk_command_paths(node: dict, prefix: list[str] | None = None) -> list[list[str]]:
    prefix = prefix or []
    paths: list[list[str]] = []
    for sub in node.get("subcommands", []):
        if sub.get("hidden") or sub["name"] in ("help", "completion"):
            continue
        cur = [*prefix, sub["name"]]
        paths.append(cur)
        paths.extend(_walk_command_paths(sub, cur))
    return paths


def test_dynamic_cli_tree_help_and_usage(cli, live_cli_tree, fake_data: Faker):
    """Every visible command/subcommand discovered dynamically must answer --help cleanly
    and reject Faker-synthesized unknown flags with structured omf.error/v2."""
    paths = _walk_command_paths(live_cli_tree)
    assert len(paths) >= 15, f"expected rich command tree, got {len(paths)}"

    for cmd_path in paths:
        res = cli.run(*cmd_path, "--help")
        assert res.returncode == 0, f"{cmd_path} --help failed: {res.stderr}"
        assert res.stdout.strip(), f"{cmd_path} --help returned empty output"

        if len(cmd_path) == 1:
            u_res = cli.run(cmd_path[0], "--usage")
            assert u_res.returncode == 0, f"{cmd_path[0]} --usage failed: {u_res.stderr}"
            assert u_res.stdout.strip()

        bogus_flag = f"--omf-fake-{fake_data.slug()}-{fake_data.random_int(100, 999)}"
        err_res = cli.run(*cmd_path, "--output-format", "json", bogus_flag)
        assert err_res.returncode != 0, f"{cmd_path} unexpectedly accepted {bogus_flag}"
        err_env = json.loads(err_res.stdout)
        assert err_env["schema"] == "omf.error/v2"
        assert err_env["error"]["code"] != "OMF-E9001", f"{cmd_path} returned internal error: {err_env}"

    # Global flags must not include removed --config.
    root_flags = {f["name"] for f in live_cli_tree.get("flags", [])}
    assert "config" not in root_flags, "removed --config flag still present in CLI tree"


def _is_volatile_field(key: str) -> bool:
    """Exclude per-invocation timestamps/durations that can change across separate CLI runs."""
    k = key.lower()
    if k in {"timestamp", "time", "now", "uptime", "request_id", "trace_id", "pid"}:
        return True
    if k.endswith(("_at", "_timestamp", "_ms", "_ns", "_us", "_sec", "_secs", "_seconds")):
        return True
    if k.startswith(("duration", "elapsed", "latency", "uptime")):
        return True
    return False


def test_dynamic_hardware_and_version_document_where_with_faker(cli, fake_data: Faker):
    """Dynamically introspect live `hardware` and `version` JSON outputs and verify
    document-level --where complement gating and JSON == NDJSON equivalence."""
    for cmd_args in (["version"], ["hardware"]):
        base = cli.run(*cmd_args, "--output-format", "json", "--detail", "full")
        assert base.returncode == 0, base.stderr
        data = json.loads(base.stdout)["data"]

        preds: list[str] = []
        for k, v in data.items():
            if _is_volatile_field(k):
                continue
            if isinstance(v, str) and "'" not in v and "\\" not in v and len(v) < 64:
                preds.append(f"{k} == '{v}'")
                preds.append(f"{k} != '{fake_data.slug()}'")
            elif isinstance(v, bool):
                preds.append(f"{k} == {str(v).lower()}")
            elif isinstance(v, dict):
                for nk, nv in v.items():
                    if _is_volatile_field(nk):
                        continue
                    if isinstance(nv, str) and "'" not in nv and "\\" not in nv and len(nv) < 64:
                        preds.append(f"{k}.{nk} == '{nv}'")
                    elif isinstance(nv, (int, float)) and not isinstance(nv, bool):
                        preds.append(f"{k}.{nk} >= 0")

        assert len(preds) >= 2, f"no predicates extracted for {cmd_args}"

        @settings(max_examples=8, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
        @given(pred=st.sampled_from(preds))
        def check_doc_laws(pred: str):
            r_json = cli.run(*cmd_args, "--output-format", "json", "--detail", "full", "--where", pred)
            assert r_json.returncode == 0, r_json.stdout
            matched_json = json.loads(r_json.stdout)["data"] is not None

            r_ndjson = cli.run(*cmd_args, "--output-format", "ndjson", "--detail", "full", "--where", pred)
            assert r_ndjson.returncode == 0, r_ndjson.stdout
            matched_ndjson = any(
                json.loads(line).get("type") == "item"
                for line in r_ndjson.stdout.splitlines()
                if line.strip()
            )
            assert matched_json == matched_ndjson, f"json != ndjson for {cmd_args} --where {pred!r}"

            r_neg = cli.run(*cmd_args, "--output-format", "json", "--detail", "full", "--where", f"!({pred})")
            assert r_neg.returncode == 0, r_neg.stdout
            matched_neg = json.loads(r_neg.stdout)["data"] is not None
            assert matched_json != matched_neg, f"complement law failed for {cmd_args} --where {pred!r}"

        check_doc_laws()


def test_dynamic_where_ast_json_ndjson_and_set_algebra_with_faker(cli, fake_trio, fake_data: Faker):
    """Dynamically introspect capabilities encoders JSON fields and verify --where invariants."""
    base_res = cli.run(
        "capabilities", "encoders",
        "--dir", str(fake_trio), "--no-cache",
        "--output-format", "json", "--detail", "standard",
    )
    assert base_res.returncode == 0, base_res.stderr
    base_env = json.loads(base_res.stdout)
    items = base_env["data"]["items"]
    assert len(items) > 0

    # Dynamically derive atomic predicates from observed fields + Faker negative literals.
    sample = items[0]
    predicates: list[str] = []
    for key, val in sample.items():
        if isinstance(val, bool):
            predicates.extend([f"{key} == true", f"{key} == false"])
        elif isinstance(val, str):
            safe_val = val.replace("'", "")
            fake_word = fake_data.word().replace("'", "")
            predicates.append(f"{key} == '{safe_val}'")
            predicates.append(f"{key} != '{fake_word}'")
            if len(safe_val) >= 3:
                predicates.append(f"{key} contains '{safe_val[:3]}'")

    assert len(predicates) >= 4

    def eval_cli(fmt: str, expr: str) -> list[str]:
        r = cli.run(
            "capabilities", "encoders",
            "--dir", str(fake_trio), "--no-cache",
            "--output-format", fmt, "--detail", "standard",
            "--where", expr,
        )
        assert r.returncode == 0, f"expr={expr!r} failed: {r.stdout} {r.stderr}"
        if fmt == "json":
            return [it["name"] for it in json.loads(r.stdout)["data"]["items"]]
        names = []
        for line in r.stdout.splitlines():
            if not line.strip():
                continue
            frame = json.loads(line)
            if frame.get("type") == "item":
                names.append(frame["item"]["name"])
        return names

    @settings(max_examples=12, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
    @given(
        p_a=st.sampled_from(predicates),
        p_b=st.sampled_from(predicates),
    )
    def check_laws(p_a: str, p_b: str):
        expr_and = f"({p_a}) && ({p_b})"
        res_a = eval_cli("json", p_a)
        res_b = eval_cli("json", p_b)
        res_and_json = eval_cli("json", expr_and)
        res_and_ndjson = eval_cli("ndjson", expr_and)

        assert res_and_json == res_and_ndjson, f"json != ndjson for {expr_and!r}"
        expected_inter = [x for x in res_a if x in set(res_b)]
        assert res_and_json == expected_inter, f"AND law failed for {expr_and!r}"

    check_laws()


def test_dynamic_faker_chaos_never_panics_or_returns_e9001(cli, fake_trio, fake_data: Faker, tmp_path: Path):
    """Feed Faker-synthesized chaotic inputs into --where, --proxy, and --output-format cbor."""
    # 1. Chaotic malformed --where expressions must always return OMF-E1001.
    chaotic_wheres = [
        f"{fake_data.slug()} == '{fake_data.word()}",          # unclosed quote
        f"({fake_data.word()} &&",                             # unbalanced parens
        f"{fake_data.user_name().replace('-', '_')}_nonexistent == 42",  # unknown field
        f"{fake_data.word()}(name, {fake_data.random_int()})", # unknown function
    ]
    for bad_expr in chaotic_wheres:
        r = cli.run(
            "capabilities", "encoders",
            "--dir", str(fake_trio), "--no-cache",
            "--output-format", "json", "--detail", "standard",
            "--where", bad_expr,
        )
        assert r.returncode != 0
        err = json.loads(r.stdout)
        assert err["schema"] == "omf.error/v2"
        assert err["error"]["code"] == "OMF-E1001", f"got {err} for {bad_expr!r}"

    # 2. Invalid proxy URLs synthesized with Faker must return OMF-E7005 cleanly.
    bad_proxy = f"ftp://{fake_data.domain_name()}:{fake_data.port_number()}"
    r_proxy = cli.run("--proxy", bad_proxy, "version", "--output-format", "json")
    assert r_proxy.returncode == 2
    err_proxy = json.loads(r_proxy.stdout)
    assert err_proxy["error"]["code"] == "OMF-E7005"

    # 3. CBOR atomic file output round-trip on hardware command.
    cbor_out = tmp_path / f"{fake_data.slug()}.cbor"
    r_cbor = cli.run("hardware", "--output-format", "cbor", "--detail", "standard", "--output", str(cbor_out))
    assert r_cbor.returncode == 0, r_cbor.stderr
    decoded = cbor2.loads(cbor_out.read_bytes())
    assert decoded["schema"] == "omf.hardware/v2"
    assert decoded["ok"] is True


def test_dynamic_where_pagination_pipes_and_unsupported_formats(cli, fake_trio, fake_data: Faker):
    """Verify --where + --limit pagination parity (json == ndjson), expr-lang pipes,
    and strict rejection of --where on unsupported output formats (text/cbor/cbor-seq)."""
    # 1. --where + --limit pagination parity between JSON and NDJSON.
    r_json = cli.run(
        "capabilities", "encoders", "--dir", str(fake_trio), "--no-cache",
        "--output-format", "json", "--detail", "standard",
        "--where", "media_type == 'video'", "--limit", "1",
    )
    assert r_json.returncode == 0, r_json.stdout
    j_env = json.loads(r_json.stdout)
    j_names = [it["name"] for it in j_env["data"]["items"]]
    assert len(j_names) <= 1

    r_ndjson = cli.run(
        "capabilities", "encoders", "--dir", str(fake_trio), "--no-cache",
        "--output-format", "ndjson", "--detail", "standard",
        "--where", "media_type == 'video'", "--limit", "1",
    )
    assert r_ndjson.returncode == 0, r_ndjson.stdout
    nd_names = [
        json.loads(line)["item"]["name"]
        for line in r_ndjson.stdout.splitlines()
        if line.strip() and json.loads(line).get("type") == "item"
    ]
    assert j_names == nd_names, f"paginated --where mismatch: json={j_names} ndjson={nd_names}"

    # 2. expr-lang pipe syntax + Faker Unicode literal safety.
    unicode_fake = Faker("zh_CN")
    unicode_fake.seed_instance(20261219)
    zh_token = unicode_fake.city().replace("'", "")
    r_pipe = cli.run(
        "capabilities", "encoders", "--dir", str(fake_trio), "--no-cache",
        "--output-format", "json", "--detail", "standard",
        "--where", f"name != '{zh_token}' && (name | len() > 0)",
    )
    assert r_pipe.returncode == 0, r_pipe.stdout
    assert len(json.loads(r_pipe.stdout)["data"]["items"]) > 0

    # 3. Unsupported output formats with --where must fail cleanly (never silently ignore --where).
    for bad_fmt in ("text", "cbor", "cbor-seq"):
        r_bad = cli.run(
            "hardware", "--output-format", bad_fmt, "--where", "cpu.physical_cores >= 1",
        )
        assert r_bad.returncode != 0, f"--where unexpectedly succeeded on --output-format {bad_fmt}"

