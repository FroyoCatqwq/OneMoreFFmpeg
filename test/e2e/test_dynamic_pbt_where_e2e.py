"""Dynamic Hypothesis + Faker recursive --where AST & chaos E2E tests."""
from __future__ import annotations

import json
from pathlib import Path

import cbor2
import pytest
from dirty_equals import IsPartialDict
from faker import Faker
from hypothesis import HealthCheck, given, settings
from hypothesis import strategies as st
from pbt_strategies import (
    introspect_where_atoms,
    malformed_where_strategy,
    where_ast_strategy,
)

pytestmark = [pytest.mark.e2e]


def _run_doc_where_laws(cli, cmd_args: list[str], atoms: list[str]) -> None:
    @settings(max_examples=8, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
    @given(expr=where_ast_strategy(atoms))
    def check_doc_laws(expr: str):
        r_json = cli.run(*cmd_args, "--output-format", "json", "--detail", "full", "--where", expr)
        assert r_json.returncode == 0, f"expr={expr!r} failed: {r_json.stdout}"
        matched_json = json.loads(r_json.stdout)["data"] is not None

        r_ndjson = cli.run(*cmd_args, "--output-format", "ndjson", "--detail", "full", "--where", expr)
        assert r_ndjson.returncode == 0, r_ndjson.stdout
        matched_ndjson = any(
            json.loads(line).get("type") == "item"
            for line in r_ndjson.stdout.splitlines()
            if line.strip()
        )
        assert matched_json == matched_ndjson, f"json != ndjson for {cmd_args} --where {expr!r}"

        r_neg = cli.run(*cmd_args, "--output-format", "json", "--detail", "full", "--where", f"!({expr})")
        assert r_neg.returncode == 0, r_neg.stdout
        matched_neg = json.loads(r_neg.stdout)["data"] is not None
        assert matched_json != matched_neg, f"complement law failed for {cmd_args} --where {expr!r}"

    check_doc_laws()


def test_dynamic_hardware_and_version_document_where_with_faker(cli, fake_data: Faker):
    """Dynamically introspect live `version`, `hardware`, `env status`, and `doctor` JSON
    outputs and verify recursive random --where AST complement gating and JSON == NDJSON parity."""
    for cmd_args in (["version"], ["hardware", "--no-runtime-probe"], ["env", "status"], ["doctor"]):
        base = cli.run(*cmd_args, "--output-format", "json", "--detail", "full")
        assert base.returncode == 0, base.stderr
        data = json.loads(base.stdout)["data"]

        atoms = introspect_where_atoms([data], fake_data)
        assert len(atoms) >= 2, f"no predicates extracted for {cmd_args}"
        _run_doc_where_laws(cli, cmd_args, atoms)


def test_dynamic_where_ast_json_ndjson_and_set_algebra_with_faker(cli, fake_trio, fake_data: Faker):
    """Dynamically introspect `capabilities encoders` and `provider list` JSON fields and
    verify recursive random --where AST invariants (AND, OR, pagination parity)."""
    targets = [
        (["capabilities", "encoders", "--dir", str(fake_trio)], "items", "name"),
        (["provider", "list"], "providers", "id"),
    ]

    for base_cmd, slice_field, key_field in targets:
        base_res = cli.run(*base_cmd, "--output-format", "json", "--detail", "standard")
        assert base_res.returncode == 0, base_res.stderr
        items = json.loads(base_res.stdout)["data"][slice_field]
        assert len(items) > 0

        atoms = introspect_where_atoms(items, fake_data)
        assert len(atoms) >= 4

        def eval_cli(
            fmt: str,
            expr: str,
            limit: int = 0,
            _base_cmd: list[str] = base_cmd,
            _slice_field: str = slice_field,
            _key_field: str = key_field,
        ) -> list[str]:
            args = [*_base_cmd, "--output-format", fmt, "--detail", "standard", "--where", expr]
            if limit > 0:
                args.extend(["--limit", str(limit)])
            r = cli.run(*args)
            assert r.returncode == 0, f"cmd={_base_cmd} expr={expr!r} failed: {r.stdout} {r.stderr}"
            if fmt == "json":
                return [str(it[_key_field]) for it in json.loads(r.stdout)["data"][_slice_field]]
            keys = []
            for line in r.stdout.splitlines():
                if not line.strip():
                    continue
                frame = json.loads(line)
                if frame.get("type") == "item":
                    keys.append(str(frame["item"][_key_field]))
            return keys

        @settings(max_examples=8, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
        @given(
            expr_a=where_ast_strategy(atoms),
            expr_b=where_ast_strategy(atoms),
            limit=st.integers(min_value=1, max_value=3),
        )
        def check_laws(expr_a: str, expr_b: str, limit: int):
            expr_and = f"({expr_a}) && ({expr_b})"
            res_a = eval_cli("json", expr_a)
            res_b = eval_cli("json", expr_b)
            res_and_json = eval_cli("json", expr_and)
            res_and_ndjson = eval_cli("ndjson", expr_and)

            assert res_and_json == res_and_ndjson, f"json != ndjson for {expr_and!r}"
            expected_inter = [x for x in res_a if x in set(res_b)]
            assert res_and_json == expected_inter, f"AND law failed for {expr_and!r}"

            expr_or = f"({expr_a}) || ({expr_b})"
            j_page = eval_cli("json", expr_or, limit=limit)
            nd_page = eval_cli("ndjson", expr_or, limit=limit)
            assert j_page == nd_page, f"paginated mismatch for {expr_or!r} limit={limit}"
            assert len(j_page) <= limit

        check_laws()


def test_dynamic_faker_chaos_never_panics_or_returns_e9001(cli, fake_trio, fake_data: Faker, tmp_path: Path):
    """Feed Hypothesis/Faker-synthesized chaotic inputs into --where, --proxy,
    unsupported --output-format + --where combinations, and CBOR round-trip."""
    @settings(max_examples=12, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
    @given(bad_expr=malformed_where_strategy())
    def check_malformed(bad_expr: str):
        r = cli.run(
            "provider", "list",
            "--output-format", "json", "--detail", "standard",
            "--where", bad_expr,
        )
        assert r.returncode != 0
        assert json.loads(r.stdout) == IsPartialDict(
            schema="omf.error/v2",
            error=IsPartialDict(code="OMF-E1001"),
        )

    check_malformed()

    bad_proxy = f"ftp://{fake_data.domain_name()}:{fake_data.port_number()}"
    r_proxy = cli.run("--proxy", bad_proxy, "version", "--output-format", "json")
    assert r_proxy.returncode == 2
    assert json.loads(r_proxy.stdout) == IsPartialDict(error=IsPartialDict(code="OMF-E7005"))

    cbor_out = tmp_path / f"{fake_data.slug()}.cbor"
    r_cbor = cli.run("hardware", "--no-runtime-probe", "--output-format", "cbor", "--detail", "standard", "--output-file", str(cbor_out))
    assert r_cbor.returncode == 0, r_cbor.stderr
    assert cbor2.loads(cbor_out.read_bytes()) == IsPartialDict(schema="omf.hardware/v2", ok=True)

    ver_data = json.loads(cli.run("version", "--output-format", "json", "--detail", "full").stdout)["data"]
    dyn_expr = introspect_where_atoms([ver_data], fake_data)[0]
    r_bad = cli.run("version", "--output-format", "text", "--where", dyn_expr)
    assert r_bad.returncode != 0, "--where unexpectedly succeeded on --output-format text"

    # Experimental --where now supports cbor and cbor-seq in addition to json/ndjson.
    cbor_where_out = tmp_path / f"{fake_data.slug()}_where.cbor"
    r_cbor_where = cli.run("version", "--output-format", "cbor", "--detail", "full", "--where", dyn_expr, "--output-file", str(cbor_where_out))
    assert r_cbor_where.returncode == 0, r_cbor_where.stderr
    assert cbor2.loads(cbor_where_out.read_bytes()) == IsPartialDict(schema="omf.version/v2", ok=True)
