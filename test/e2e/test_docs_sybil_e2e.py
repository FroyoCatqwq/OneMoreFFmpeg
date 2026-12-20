"""Sybil-powered Markdown CLI example verification across OneMoreFFmpeg Chinese docs."""
from __future__ import annotations

import shlex
from pathlib import Path

from sybil import Sybil
from sybil.parsers.markdown import CodeBlockParser

REPO_ROOT = Path(__file__).resolve().parents[2]
DOCS_ROOT = REPO_ROOT / "docs"

# Safe, read-only top-level subcommands that can be verified offline without mutating host state.
SAFE_READONLY_SUBCOMMANDS = {
    "version",
    "provider",
    "hardware",
    "env",
    "completion",
    "help",
}
UNSAFE_TOKENS = {
    "install",
    "uninstall",
    "upgrade",
    "download",
    "resolve",
    "one-install",
    "one-key-install-ffmpeg",
    "one-key-uninstall-ffmpeg",
    "update",
    "set",
    "unset",
    "add",
    "remove",
    "rollback",
    "prune",
    "--output",
    "--output-file",
    "-o",
    ">",
    ">>",
    "|",
    "&&",
    ";",
    "$",
    "`",
    "<",
}


def extract_safe_cli_invocations(block: str) -> list[list[str]]:
    """Extract safe, standalone `one-more-ffmpeg ...` invocations from a Markdown code block."""
    invocations: list[list[str]] = []
    for raw_line in block.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        if not line.startswith("one-more-ffmpeg "):
            continue
        # Strip trailing pipe to jq/head/etc. only if the left side is self-contained.
        if "|" in line:
            left = line.split("|", 1)[0].strip()
            if not left.startswith("one-more-ffmpeg "):
                continue
            line = left
        if any(tok in line for tok in ("$", "`", ">", "<", "&&", ";", "\\")):
            continue
        try:
            tokens = shlex.split(line, comments=True)
        except ValueError:
            continue
        if len(tokens) < 2 or tokens[0] != "one-more-ffmpeg":
            continue
        args = tokens[1:]
        if any(a in UNSAFE_TOKENS for a in args):
            continue
        first = args[0]
        if first in ("--help", "-h", "--usage", "--in-detail-usage") or first in SAFE_READONLY_SUBCOMMANDS:
            # Skip `env` mutations and `provider` mutations; keep `env status` / `provider list` / `--help`.
            if first == "env" and (len(args) < 2 or args[1] not in ("status", "--help", "-h")):
                continue
            if first == "provider" and (len(args) < 2 or args[1] not in ("list", "--help", "-h")):
                continue
            if first == "completion" and (len(args) < 2 or args[1] not in ("bash", "zsh", "fish", "powershell", "--help", "-h")):
                continue
            invocations.append(args)
    return invocations


def test_sybil_parses_and_validates_chinese_docs_cli_examples(cli):
    """Parse all docs/**/*.md with Sybil and execute safe read-only CLI examples."""
    sybil = Sybil(
        parsers=[
            CodeBlockParser(language="bash"),
            CodeBlockParser(language="sh"),
            CodeBlockParser(language="powershell"),
        ],
    )

    total_docs = 0
    total_blocks = 0
    executed: list[tuple[str, list[str]]] = []
    failures: list[str] = []

    for md_path in sorted(DOCS_ROOT.rglob("*.md")):
        total_docs += 1
        doc = sybil.parse(md_path)
        for example in doc.examples():
            total_blocks += 1
            for args in extract_safe_cli_invocations(str(example.parsed)):
                rel = md_path.relative_to(REPO_ROOT).as_posix()
                executed.append((rel, args))
                res = cli.run(*args)
                if res.returncode != 0:
                    failures.append(
                        f"{rel}: one-more-ffmpeg {' '.join(args)} -> rc={res.returncode}\n"
                        f"  stderr={res.stderr.strip()[:200]}\n  stdout={res.stdout.strip()[:200]}"
                    )

    print(f"\n[Sybil] scanned={total_docs} docs, parsed={total_blocks} blocks, executed={len(executed)} live CLI examples, failures={len(failures)}")
    assert total_docs >= 30, f"expected >=30 docs scanned, got {total_docs}"
    assert total_blocks > 0, "expected Sybil to parse fenced code blocks"
    assert len(executed) > 0, "expected at least one safe CLI example executed from docs"
    assert not failures, f"{len(failures)} doc CLI example(s) failed:\n" + "\n".join(failures[:10])
