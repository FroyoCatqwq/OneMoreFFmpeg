"""E2E tests for expanded v1.3 TOML configuration (`onemoreffmpeg.config/v1`)."""
from __future__ import annotations

from pathlib import Path

import pytest
from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_toml_example_config_loads_cleanly(cli):
    example = Path(__file__).resolve().parents[2] / "config.example.toml"
    assert example.exists()
    data = assert_result(
        cli.run("--config", str(example), "version", "--output-format", "json", "--detail", "full"),
        "version",
        "onemoreffmpeg.version/v1",
    )
    assert data["version"]


def test_toml_v13_sections_apply_and_cli_overrides(cli, fake_trio, tmp_path):
    cache_dir = tmp_path / "toml-cache"
    cfg = tmp_path / "config.toml"
    cfg.write_text(
        f"""schema = "onemoreffmpeg.config/v1"

[output]
compact = true

[network]
http3 = false

[cache]
dir = '{cache_dir}'
enabled = true

[capabilities]
probe_timeout = "15s"
concurrency = 2

[preflight]
timeout = "10s"
max_parallel = 2
verify_play = true
subtitle_mode = "none"
subtitle_format = "srt"
chunk_size_mib = 2
no_hardware = true

[preflight.smb]
max_rtt_ms = 220
max_jitter_ms = 90
min_mbps = 4

[update]
channel = "prerelease"
refresh_completions = false
""",
        encoding="utf-8",
    )

    # Human output obeys [output].compact = true.
    compact_out = cli.run("--config", str(cfg), "version")
    assert compact_out.returncode == 0, compact_out.stderr
    assert "\n\n" not in compact_out.stdout

    # Preflight picks up verify_play=true, subtitle_mode=none, cache.dir from TOML.
    res1 = cli.run(
        "--config", str(cfg),
        "--log-level", "trace",
        "preflight", "--dir", str(fake_trio),
        "--format", "mp4", "--codecs", "libx264+aac",
        "--output-format", "json", "--detail", "full",
    )
    d1 = assert_result(res1, "preflight", "onemoreffmpeg.preflight/v1")
    assert d1["format_probes"][0]["verified"] is True
    assert d1["format_probes"][0]["verify_stages"] == ["ffprobe", "decode", "ffplay"]
    assert "exec ffplay" in res1.stderr

    # Second run hits the TOML-configured cache dir and logs cached verification stages.
    res2 = cli.run(
        "--config", str(cfg),
        "--log-level", "trace",
        "preflight", "--dir", str(fake_trio),
        "--format", "mp4", "--codecs", "libx264+aac",
        "--output-format", "json", "--detail", "full",
    )
    d2 = assert_result(res2, "preflight", "onemoreffmpeg.preflight/v1")
    assert d2["cache_hit"] is True
    assert "exec ffprobe (cached)" in res2.stderr
    assert "exec ffplay (cached)" in res2.stderr

    # CLI flags override TOML defaults (--subtitle-mode burn overrides "none").
    res3 = cli.run(
        "--config", str(cfg),
        "preflight", "--dir", str(fake_trio),
        "--format", "mp4", "--codecs", "libx264+aac",
        "--subtitle-mode", "burn",
        "--no-cache",
        "--output-format", "json", "--detail", "full",
    )
    d3 = assert_result(res3, "preflight", "onemoreffmpeg.preflight/v1")
    assert d3["format_probes"][0]["verified"] is True


def test_toml_rejects_unknown_and_invalid_v13_values(cli, tmp_path):
    bad_unknown = tmp_path / "bad-unknown.toml"
    bad_unknown.write_text(
        'schema = "onemoreffmpeg.config/v1"\n[preflight]\nallow_nonfree = true\n',
        encoding="utf-8",
    )
    assert_error(cli.run("--config", str(bad_unknown), "version", "--output-format", "json", "--detail", "full"), "OMF-E7004", 2)

    bad_val = tmp_path / "bad-val.toml"
    bad_val.write_text(
        'schema = "onemoreffmpeg.config/v1"\n[preflight]\nchunk_size_mib = 999\n',
        encoding="utf-8",
    )
    assert_error(cli.run("--config", str(bad_val), "version", "--output-format", "json", "--detail", "full"), "OMF-E7005", 2)
