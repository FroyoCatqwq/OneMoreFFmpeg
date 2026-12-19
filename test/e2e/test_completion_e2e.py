"""E2E tests for dynamic shell completions across the 5 supported shells."""
from __future__ import annotations

from pathlib import Path

import pytest
from helpers import assert_error

pytestmark = pytest.mark.e2e


def test_shell_completion_dynamic_and_install(cli, tmp_path: Path):
    # Dynamic root and subcommand completions follow live registered commands/flags.
    root_comp = cli.run("--generate-shell-completion")
    assert root_comp.returncode == 0, root_comp.stderr
    for expected in ("version:", "detect:", "capabilities:", "hardware:", "preflight:", "completion:", "one-key-install-ffmpeg:", "upgrade:", "update:"):
        assert expected in root_comp.stdout

    cap_comp = cli.run("capabilities", "--generate-shell-completion")
    assert cap_comp.returncode == 0, cap_comp.stderr
    for expected in ("common-args:", "options:", "encoders:", "pix-fmts:", "inspect:", "batch:", "formats:"):
        assert expected in cap_comp.stdout

    common_comp = cli.run("capabilities", "common-args", "-b", "--generate-shell-completion")
    assert common_comp.returncode == 0, common_comp.stderr
    assert "-bufsize:" in common_comp.stdout

    # Expanded subcommand, leaf-flag, and flag-value dynamic completions.
    for args, expected in (
        (("update", "--channel", "", "--generate-shell-completion"), ("stable:", "prerelease:")),
        (("update", "--channel=pr", "--generate-shell-completion"), ("--channel=prerelease:",)),
        (("resolve", "--variant", "", "--generate-shell-completion"), ("gpl:", "lgpl:", "nonfree:")),
        (("resolve", "--provider", "", "--generate-shell-completion"), ("official:",)),
        (("provider", "", "--generate-shell-completion"), ("list:", "add:")),
        (("provider", "add", "--mode", "", "--generate-shell-completion"), ("direct:", "directory:")),
        (("env", "", "--generate-shell-completion"), ("status:", "set:", "unset:", "rollback:")),
        (("env", "set", "--scope", "", "--generate-shell-completion"), ("user:", "system:")),
        (("journal", "", "--generate-shell-completion"), ("list:", "rollback:")),
        (("doctor", "", "--generate-shell-completion"), ("--strict:",)),
        (("capabilities", "--only", "en", "--generate-shell-completion"), ("encoders:",)),
        (("capabilities", "batch", "--list", "", "--generate-shell-completion"), ("encoders:", "encoders,decoders:")),
        (("--log-level", "", "--generate-shell-completion"), ("error:", "info:", "debug:")),
    ):
        res = cli.run(*args)
        assert res.returncode == 0, (args, res.stderr)
        for token in expected:
            assert token in res.stdout, (args, token, res.stdout)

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

    # Auto-detect + dry-run + install + idempotent + uninstall.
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
    for args in (("completion", "--output-format", "json", "--detail", "full"), ("completion", "bash", "--output-format", "json", "--detail", "full"), ("completion", "install", "--shell", "bash", "--output-format", "json", "--detail", "full")):
        assert_error(cli.run(*args), "OMF-E1001", 1)
