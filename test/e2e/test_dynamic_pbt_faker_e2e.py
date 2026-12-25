"""Dynamic 100% CLI command & flag tree introspection E2E tests."""
from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

import pytest
from conftest import ROOT
from dirty_equals import IsPartialDict, IsStr
from faker import Faker
from pbt_strategies import safe_flag_value, walk_command_nodes

pytestmark = [pytest.mark.e2e]


@pytest.fixture(scope="module")
def live_cli_tree() -> dict:
    """Dynamically extract the live CLI command tree from Go source via omf-docgen."""
    env = os.environ.copy()
    env.setdefault("GOAMD64", "v2")
    env.setdefault("GOEXPERIMENT", "simd")
    proc = subprocess.run(
        ["go", "run", "./cmd/omf-docgen", "-mode", "cli-tree"],
        cwd=str(ROOT),
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=True,
    )
    return json.loads(proc.stdout)


def test_dynamic_all_commands_and_all_flags_coverage(
    cli, live_cli_tree, fake_trio, fake_data: Faker, tmp_path: Path
):
    """Introspect the entire live CLI tree and verify 100% coverage of all visible
    commands and all declared flags (root + subcommands)."""
    nodes = walk_command_nodes(live_cli_tree)
    assert len(nodes) >= 15, f"expected rich command tree, got {len(nodes)}"

    root_help = cli.run("--help")
    assert root_help.returncode == 0, root_help.stderr
    root_flags = live_cli_tree.get("flags", [])
    root_flag_names = {f["name"] for f in root_flags}
    assert "config" not in root_flag_names, "removed --config flag still present in CLI tree"

    all_flag_keys: set[str] = set()
    covered_flags: set[str] = set()
    all_cmd_keys: set[str] = set()
    covered_cmds: set[str] = set()

    for f in root_flags:
        fname = f["name"]
        all_flag_keys.add(f"ROOT::{fname}")
        assert f"--{fname}" in root_help.stdout, f"root --help missing --{fname}"
        val = safe_flag_value("ROOT", fname, f.get("type", "string"), fake_trio, tmp_path, fake_data)
        args = ["version", "--output-format", "json"]
        if fname != "output-format":
            if f.get("type") == "bool":
                args.append(f"--{fname}={val}")
            elif val is not None:
                args.extend([f"--{fname}", val])
        res = cli.run(*args)
        assert "flag provided but not defined" not in res.stderr
        if res.returncode != 0 and res.stdout.strip().startswith("{"):
            err_env = json.loads(res.stdout)
            assert err_env.get("error", {}).get("code") != "OMF-E9001", err_env
        covered_flags.add(f"ROOT::{fname}")

    for cmd_path, node in nodes:
        cmd_key = " ".join(cmd_path)
        all_cmd_keys.add(cmd_key)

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
        assert err_env == IsPartialDict(
            schema="omf.error/v2",
            error=IsPartialDict(code=IsStr(regex=r"^OMF-E(?!9001)\d{4}$")),
        )

        cmd_flags = node.get("flags", [])
        for f in cmd_flags:
            fname = f["name"]
            all_flag_keys.add(f"{cmd_key}::{fname}")
            assert f"--{fname}" in res.stdout, f"{cmd_key} --help missing --{fname}"

        if cmd_key == "serve":
            for f in cmd_flags:
                fname = f["name"]
                ftype = f.get("type", "string")
                if ftype in {"bool", "int", "int64", "float64"}:
                    bad = cli.run("serve", "--output-format", "json", f"--{fname}=invalid_typed_val")
                    assert bad.returncode != 0
                    assert json.loads(bad.stdout)["error"]["code"] != "OMF-E9001"
                covered_flags.add(f"{cmd_key}::{fname}")
            covered_cmds.add(cmd_key)
            continue

        run_args = [*cmd_path, "--output-format", "json"]
        if cmd_path[0] in {"resolve", "download", "install", "upgrade", "one-key-install-ffmpeg", "update"}:
            run_args.extend(["--proxy", "http://127.0.0.1:1"])
        if cmd_path[0] == "client" and len(cmd_path) > 1:
            run_args = ["client", "--endpoint", "http://127.0.0.1:1", "--timeout", "50ms", *cmd_path[1:], "--output-format", "json"]

        for f in cmd_flags:
            fname = f["name"]
            ftype = f.get("type", "string")
            val = safe_flag_value(cmd_key, fname, ftype, fake_trio, tmp_path, fake_data)
            if ftype == "bool":
                run_args.append(f"--{fname}={val}")
            elif val is not None:
                run_args.extend([f"--{fname}", val])
            covered_flags.add(f"{cmd_key}::{fname}")

        if cmd_key == "capabilities list":
            run_args.append("encoders")
        elif cmd_key == "capabilities inspect":
            run_args.append("encoder=libx264")
        elif cmd_key == "client call":
            run_args.append("omf.ping")
        elif cmd_key == "client exec":
            run_args.extend(["--", "version"])

        exec_res = cli.run(*run_args)
        assert "flag provided but not defined" not in exec_res.stderr, f"{cmd_key} rejected own flags: {exec_res.stderr}"
        assert "flag provided but not defined" not in exec_res.stdout, f"{cmd_key} rejected own flags: {exec_res.stdout}"
        if exec_res.stdout.strip().startswith("{"):
            parsed = json.loads(exec_res.stdout)
            if parsed.get("error"):
                assert parsed["error"]["code"] != "OMF-E9001", f"{cmd_key} returned OMF-E9001: {parsed}"
        covered_cmds.add(cmd_key)

    assert covered_cmds == all_cmd_keys, f"uncovered commands: {all_cmd_keys - covered_cmds}"
    assert covered_flags == all_flag_keys, f"uncovered flags: {all_flag_keys - covered_flags}"
