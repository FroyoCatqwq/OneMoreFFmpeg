"""Shared Hypothesis + Faker strategies and live CLI tree helpers for dynamic PBT E2E."""
from __future__ import annotations

import re
from pathlib import Path

from faker import Faker
from hypothesis import strategies as st

_IDENT_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
_RESERVED_IDENTS = {
    "in", "not", "and", "or", "true", "false", "nil", "let", "if", "else",
    "matches", "contains", "startswith", "endswith",
}


def walk_command_nodes(node: dict, prefix: list[str] | None = None) -> list[tuple[list[str], dict]]:
    prefix = prefix or []
    nodes: list[tuple[list[str], dict]] = []
    for sub in node.get("subcommands", []):
        if sub.get("hidden") or sub["name"] in ("help", "completion"):
            continue
        cur = [*prefix, sub["name"]]
        nodes.append((cur, sub))
        nodes.extend(walk_command_nodes(sub, cur))
    return nodes


def is_volatile_field(key: str) -> bool:
    """Exclude per-invocation timestamps/durations/live memory that vary across runs."""
    k = key.lower()
    if k in {"timestamp", "time", "now", "uptime", "request_id", "trace_id", "pid"}:
        return True
    if k.endswith(("_at", "_timestamp", "_ms", "_ns", "_us", "_sec", "_secs", "_seconds", "_percent", "_pct")):
        return True
    if k.startswith(("duration", "elapsed", "latency", "uptime", "available_", "free_", "used_", "usage_", "load_")):
        return True
    return False


def _is_safe_ident(name: str) -> bool:
    return bool(_IDENT_RE.match(name)) and name.lower() not in _RESERVED_IDENTS


def _safe_str_literal(val: str) -> str:
    return val.replace("\\", "").replace("'", "")


def introspect_where_atoms(samples: list[dict], fake_data: Faker) -> list[str]:
    """Dynamically derive atomic --where predicates from live JSON payloads."""
    atoms: list[str] = []
    seen: set[str] = set()

    def add(expr: str) -> None:
        if expr not in seen:
            seen.add(expr)
            atoms.append(expr)

    def visit(obj: dict, prefix: str = "", depth: int = 0) -> None:
        if depth > 2:
            return
        for k, v in obj.items():
            if is_volatile_field(k) or not _is_safe_ident(k):
                continue
            path = f"{prefix}.{k}" if prefix else k
            if isinstance(v, bool):
                add(f"{path} == true")
                add(f"{path} == false")
                add(path)
                add(f"!{path}")
            elif isinstance(v, str) and len(v) < 64 and not any(c in v for c in ("'", "\\", "\n", "\r", "`")):
                sv = _safe_str_literal(v)
                rand_tok = _safe_str_literal(fake_data.slug())
                add(f"{path} == '{sv}'")
                add(f"{path} != '{rand_tok}'")
                add(f"({path} | len()) >= 0")
                add(f"({path} | lower()) == '{sv.lower()}'")
                add(f"{path} in ['{sv}', '{rand_tok}']")
                if len(sv) >= 3:
                    add(f"{path} contains '{sv[:3]}'")
                    add(f"{path} startsWith '{sv[:2]}'")
                    add(f"{path} endsWith '{sv[-2:]}'")
            elif isinstance(v, (int, float)) and not isinstance(v, bool):
                add(f"{path} == {v}")
                add(f"{path} >= {v - 1}")
                add(f"{path} <= {v + 1}")
            elif isinstance(v, list) and all(
                isinstance(x, str) and len(x) < 48 and "'" not in x and "\\" not in x for x in v
            ):
                add(f"len({path}) >= 0")
                if v:
                    add(f"'{_safe_str_literal(v[0])}' in {path}")
            elif isinstance(v, dict):
                visit(v, path, depth + 1)

    for sample in samples[:6]:
        visit(sample)
    return atoms


def where_ast_strategy(atoms: list[str]) -> st.SearchStrategy[str]:
    """Recursive Hypothesis strategy generating arbitrary boolean --where ASTs."""
    return st.recursive(
        st.sampled_from(atoms),
        lambda children: st.one_of(
            st.tuples(children, children).map(lambda ab: f"({ab[0]}) && ({ab[1]})"),
            st.tuples(children, children).map(lambda ab: f"({ab[0]}) || ({ab[1]})"),
            children.map(lambda a: f"!({a})"),
            children.map(lambda a: f"({a})"),
        ),
        max_leaves=4,
    )


def malformed_where_strategy() -> st.SearchStrategy[str]:
    """Hypothesis strategy synthesizing random malformed --where expressions."""
    ident = st.from_regex(r"[a-z][a-z0-9_]{2,8}", fullmatch=True)
    num = st.integers(min_value=1, max_value=999)
    op = st.sampled_from(["&&", "||", "==", "!=", ">="])
    return st.one_of(
        st.tuples(ident, ident).map(lambda ab: f"{ab[0]} == '{ab[1]}"),
        st.tuples(ident, num).map(lambda an: f"(({an[0]} == {an[1]}"),
        st.tuples(ident, op).map(lambda ao: f"{ao[0]} {ao[1]}"),
        st.tuples(ident, num).map(lambda an: f"omf_unknown_{an[0]}_{an[1]} == {an[1]}"),
        st.tuples(ident, ident, num).map(lambda abn: f"omf_nofunc_{abn[0]}({abn[1]}, {abn[2]})"),
        ident.map(lambda a: f"&& || {a}"),
        ident.map(lambda a: f"({a}) && ()"),
    )


def safe_flag_value(
    cmd_key: str,
    flag_name: str,
    flag_type: str,
    fake_trio: Path,
    tmp_path: Path,
    fake_data: Faker,
) -> str | None:
    """Return a safe, isolated value for any CLI flag so every command/flag can be tested."""
    if flag_type == "bool":
        if flag_name in {
            "apply", "system", "authorize-system", "scan", "recursive",
            "include-removable", "include-network", "verify-play", "in-detail-usage",
            "purge", "recover", "force",
        }:
            return "false"
        if flag_name in {
            "no-path", "no-env", "no-common", "no-managed", "dry-run", "no-runtime-probe",
            "no-hardware", "static-only", "insecure-http",
        }:
            return "true"
        return "false"
    if flag_type in {"int", "int64"}:
        if flag_name == "max-bytes":
            return "4096"
        if flag_name in {"concurrency", "max-concurrent", "chunk-size-mib"}:
            return "2"
        return "1"
    if flag_type == "float64":
        return "10.0"

    mapping = {
        "output-format": "json",
        "detail": "standard",
        "log-level": "info",
        "proxy": "http://127.0.0.1:1",
        "output": str(tmp_path / f"out_{fake_data.slug()}.json"),
        "output-file": str(tmp_path / f"out_{fake_data.slug()}.json"),
        "dir": str(tmp_path / "dl") if cmd_key == "download" else str(fake_trio),
        "cache-dir": str(tmp_path / "cache"),
        "root": str(tmp_path / "root"),
        "ready-file": str(tmp_path / "ready.json"),
        "journal": str(tmp_path / "missing-journal.json"),
        "probe-timeout": "2s",
        "timeout": "50ms" if cmd_key.startswith("client") else "2s",
        "request-timeout": "2s",
        "idle-timeout": "2s",
        "max-depth": "1",
        "max-files": "10",
        "listen": "127.0.0.1:0",
        "endpoint": "http://127.0.0.1:1",
        "params": "{}",
        "help-topic": "long",
        "topic": "long",
        "scope": "all",
        "format": "mp4",
        "codec": "libx264",
        "codecs": "libx264",
        "decoder": "h264",
        "hwaccel": "cuda",
        "filter": "scale",
        "media-type": "video",
        "status": "ok",
        "tag": "playback",
        "subtitle-mode": "auto",
        "probe-subtitle": "auto",
        "provider": "gyan",
        "track": "release",
        "target": "windows-amd64",
        "variant": "essentials",
        "linkage": "static",
        "release-line": "latest",
        "channel": "stable",
        "id": f"custom-{fake_data.slug()}",
        "name": f"Custom {fake_data.word()}",
        "url": "https://127.0.0.1:1/ffmpeg.zip",
        "sha256": "a" * 64,
        "mode": "direct",
        "list": "encoders",
        "options": "all",
        "common-args": "long",
        "inspect": "encoder=libx264",
        "cmd": "ffmpeg -version",
    }
    if flag_name in mapping:
        return mapping[flag_name]
    if flag_name in {
        "where", "cursor", "github-mirror", "installation-id", "ffmpeg", "roots",
        "artifact", "release", "release-tag", "checksums-url", "license-hint",
        "input", "subtitle-format", "only", "flags", "match",
        "default-ffmpeg", "default-dir", "default-installation-id",
    }:
        return None
    return fake_data.slug()
