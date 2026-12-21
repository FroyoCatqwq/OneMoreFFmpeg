#!/usr/bin/env python3
"""Cross-platform hyperfine 2.0.0 CLI benchmark suite for OneMoreFFmpeg.

Runs every top-level command (plus cold/warm cache, --where, Connect-RPC v2,
and MCP stdio) in an isolated temporary ONE_MORE_FFMPEG_HOME without modifying
the host PATH or real user data directory.
"""

from __future__ import annotations

import argparse
import json
import os
import platform
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def run_cmd(args: list[str], env: dict[str, str], check: bool = True) -> subprocess.CompletedProcess[str]:
    proc = subprocess.run(
        args,
        env=env,
        text=True,
        capture_output=True,
    )
    if check and proc.returncode != 0:
        raise RuntimeError(
            f"Command failed (rc={proc.returncode}): {args}\nstdout: {proc.stdout[:500]}\nstderr: {proc.stderr[:500]}"
        )
    return proc


def build_mcp_probe_script(path: Path) -> None:
    code = r'''import json, subprocess, sys

binary = sys.argv[1]
proc = subprocess.Popen(
    [binary, "mcp", "serve"],
    stdin=subprocess.PIPE,
    stdout=subprocess.PIPE,
    stderr=subprocess.DEVNULL,
    text=True,
)
assert proc.stdin and proc.stdout

def send(obj):
    proc.stdin.write(json.dumps(obj) + "\n")
    proc.stdin.flush()

def recv():
    line = proc.stdout.readline()
    if not line:
        raise RuntimeError("EOF from mcp serve")
    return json.loads(line)

send({
    "jsonrpc": "2.0",
    "id": 1,
    "method": "initialize",
    "params": {
        "protocolVersion": "2024-11-05",
        "capabilities": {},
        "clientInfo": {"name": "omf-bench", "version": "1.0"},
    },
})
r1 = recv()
assert "result" in r1, r1

send({"jsonrpc": "2.0", "method": "notifications/initialized"})
send({"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": {}})
r2 = recv()
assert len(r2["result"]["tools"]) >= 7, r2

send({
    "jsonrpc": "2.0",
    "id": 3,
    "method": "tools/call",
    "params": {"name": "ffmpeg_detect", "arguments": {}},
})
r3 = recv()
assert not r3["result"].get("isError"), r3

proc.stdin.close()
proc.wait(timeout=5)
'''
    path.write_text(code, encoding="utf-8", newline="\n")


def quote_for_shell_none(cmd_args: list[str]) -> str:
    parts = []
    for a in cmd_args:
        if any(ch in a for ch in (" ", '"', "'", "\\", "(", ")", "=", "|", "{", "}", ":")):
            escaped = a.replace("\\", "\\\\").replace('"', '\\"')
            parts.append(f'"{escaped}"')
        else:
            parts.append(a)
    return " ".join(parts)


def run_hyperfine_group(
    hyperfine_bin: str,
    group_name: str,
    cases: list[tuple[str, list[str]]],
    env: dict[str, str],
    warmup: int,
    runs: int,
    tmp_dir: Path,
) -> list[dict]:
    results = []
    for idx, (label, cmd_args) in enumerate(cases):
        out_json = tmp_dir / f"hf_{group_name}_{idx}.json"
        cmd_str = quote_for_shell_none(cmd_args)
        hf_args = [
            hyperfine_bin,
            "--shell=none",
            "--warmup",
            str(warmup),
            "--runs",
            str(runs),
            "--command-name",
            label,
            "--export-json",
            str(out_json),
            cmd_str,
        ]
        proc = subprocess.run(hf_args, env=env, text=True, capture_output=True)
        if proc.returncode != 0:
            test_proc = subprocess.run(cmd_args, env=env, text=True, capture_output=True)
            print(
                f"[FAIL] {group_name} / {label}: hf_rc={proc.returncode} cmd_rc={test_proc.returncode}\n"
                f"  hf_stderr={proc.stderr.strip()[:300]}\n"
                f"  cmd_stderr={test_proc.stderr.strip()[:300]}\n"
                f"  cmd_stdout={test_proc.stdout.strip()[:200]}",
                file=sys.stderr,
                flush=True,
            )
            results.append({
                "group": group_name,
                "name": label,
                "error": f"cmd_rc={test_proc.returncode}",
                "mean_ms": None,
            })
            continue

        data = json.loads(out_json.read_text(encoding="utf-8"))
        r = data["results"][0]
        if "summary" in r and "time_wall_clock" in r["summary"]:
            w = r["summary"]["time_wall_clock"]
        else:
            w = r
        entry = {
            "group": group_name,
            "name": label,
            "mean_ms": round(w["mean"] * 1000.0, 2),
            "stddev_ms": round((w.get("stddev") or 0.0) * 1000.0, 2),
            "median_ms": round(w["median"] * 1000.0, 2),
            "min_ms": round(w["min"] * 1000.0, 2),
            "max_ms": round(w["max"] * 1000.0, 2),
            "runs": runs,
            "warmup": warmup,
        }
        print(
            f"[OK] {group_name:10s} | {label:44s} | mean={entry['mean_ms']:8.2f} ms +- {entry['stddev_ms']:6.2f} ms (med={entry['median_ms']:8.2f} ms)",
            flush=True,
        )
        results.append(entry)
    return results


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--bin", required=True, help="Path to one-more-ffmpeg binary")
    parser.add_argument("--out", required=True, help="Output JSON report path")
    parser.add_argument("--proxy", default=os.environ.get("HTTPS_PROXY", ""), help="Optional HTTP proxy")
    parser.add_argument("--skip-online", action="store_true", help="Skip online commands")
    parser.add_argument("--work-dir", default="", help="Optional persistent work dir to reuse setup across invocations")
    parser.add_argument("--groups", default="all", help="Comma-separated groups: all or subset of core,probe,caps,lifecycle,online,rpc,mcp")
    args = parser.parse_args()

    selected = set(g.strip() for g in args.groups.split(",") if g.strip())
    want_all = "all" in selected

    binary = str(Path(args.bin).resolve())
    hyperfine_bin = shutil.which("hyperfine")
    if not hyperfine_bin:
        print("ERROR: hyperfine not found on PATH", file=sys.stderr)
        return 2

    hf_ver = run_cmd([hyperfine_bin, "--version"], env=os.environ.copy()).stdout.strip()
    print(f"Using {hf_ver} ({hyperfine_bin}) on {platform.system()} {platform.release()} ({platform.machine()})", flush=True)

    temp_ctx = None
    if args.work_dir:
        tmp_root = Path(args.work_dir).resolve()
        tmp_root.mkdir(parents=True, exist_ok=True)
    else:
        temp_ctx = tempfile.TemporaryDirectory(prefix="omf-hf-bench-")
        tmp_root = Path(temp_ctx.name)

    try:
        omf_home = tmp_root / "home"
        dl_dir = tmp_root / "dl"
        out_dir = tmp_root / "out"
        omf_home.mkdir(exist_ok=True)
        dl_dir.mkdir(exist_ok=True)
        out_dir.mkdir(exist_ok=True)

        env = os.environ.copy()
        env["ONE_MORE_FFMPEG_HOME"] = str(omf_home)
        if args.proxy:
            env["HTTPS_PROXY"] = args.proxy
            env["HTTP_PROXY"] = args.proxy

        meta_path = tmp_root / "setup_meta.json"
        release_json_path = tmp_root / "release.json"
        if meta_path.exists() and release_json_path.exists():
            meta = json.loads(meta_path.read_text(encoding="utf-8"))
            artifact_path = meta["artifact_path"]
            t_resolve = meta["setup_s"]["resolve"]
            t_download = meta["setup_s"]["download"]
            t_install = meta["setup_s"]["install"]
            print(f"Reusing existing setup in {tmp_root}", flush=True)
        else:
            print("=== Setup: resolve -> download -> install isolated FFmpeg trio ===", flush=True)
            t0 = time.perf_counter()
            res_proc = run_cmd([binary, "resolve", "--output-format", "json"], env=env)
            t_resolve = time.perf_counter() - t0
            release_json_path.write_text(res_proc.stdout, encoding="utf-8")

            t0 = time.perf_counter()
            dl_proc = run_cmd(
                [binary, "download", "--release", str(release_json_path), "--dir", str(dl_dir), "--output-format", "json"],
                env=env,
            )
            t_download = time.perf_counter() - t0
            dl_payload = json.loads(dl_proc.stdout)
            dl_data = dl_payload.get("data", {})
            artifact_obj = dl_data.get("artifact") if isinstance(dl_data.get("artifact"), dict) else {}
            artifact_path = (
                artifact_obj.get("path")
                or dl_data.get("artifact_path")
                or dl_data.get("archive_path")
                or dl_data.get("path")
                or dl_data.get("file")
                or str(
                    next(
                        p
                        for p in dl_dir.rglob("*")
                        if p.is_file() and p.suffix.lower() in (".zip", ".xz", ".gz", ".7z", ".tar")
                    )
                )
            )

            t0 = time.perf_counter()
            run_cmd(
                [
                    binary,
                    "install",
                    "--release",
                    str(release_json_path),
                    "--artifact",
                    artifact_path,
                    "--apply",
                    "--no-env",
                    "--output-format",
                    "json",
                ],
                env=env,
            )
            t_install = time.perf_counter() - t0
            print(
                f"Setup done: resolve={t_resolve:.2f}s, download={t_download:.2f}s, install={t_install:.2f}s",
                flush=True,
            )
            # Warm capability & hardware caches once
            run_cmd([binary, "capabilities", "list", "encoders", "--output-format", "json"], env=env)
            run_cmd([binary, "hardware", "--output-format", "json"], env=env)
            meta_path.write_text(
                json.dumps(
                    {
                        "artifact_path": artifact_path,
                        "setup_s": {
                            "resolve": round(t_resolve, 3),
                            "download": round(t_download, 3),
                            "install": round(t_install, 3),
                        },
                    },
                    indent=2,
                ),
                encoding="utf-8",
            )

        serve_proc = None
        rpc_ready = False
        rpc_endpoint = ""
        if want_all or "rpc" in selected:
            if os.name == "nt":
                rpc_endpoint = f"pipe://omf-bench-{os.getpid()}"
            else:
                rpc_endpoint = f"unix://{tmp_root / 'omf-bench.sock'}"

            serve_proc = subprocess.Popen(
                [binary, "serve", "--listen", rpc_endpoint, "--quiet"],
                env=env,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            for _ in range(50):
                ping = subprocess.run(
                    [binary, "client", "--endpoint", rpc_endpoint, "ping", "--output-format", "json"],
                    env=env,
                    capture_output=True,
                    text=True,
                )
                if ping.returncode == 0:
                    rpc_ready = True
                    break
                time.sleep(0.1)
            if not rpc_ready:
                print("WARNING: Connect-RPC server did not become ready", file=sys.stderr, flush=True)

        mcp_probe = tmp_root / "mcp_probe.py"
        build_mcp_probe_script(mcp_probe)

        shell_name = "powershell" if os.name == "nt" else "bash"
        cbor_out = str(out_dir / "ver.cbor")

        all_results: list[dict] = []
        try:
            if want_all or "core" in selected:
                group_a = [
                    ("version (text)", [binary, "version"]),
                    ("version (json)", [binary, "version", "--output-format", "json"]),
                    ("version (cbor -> file)", [binary, "version", "--output-format", "cbor", "--output-file", cbor_out]),
                    ("help (--help)", [binary, "--help"]),
                    ("help (--in-detail-usage)", [binary, "--in-detail-usage"]),
                    (f"completion ({shell_name})", [binary, "completion", shell_name]),
                    ("provider list", [binary, "provider", "list", "--output-format", "json"]),
                    ("journal list", [binary, "journal", "list", "--output-format", "json"]),
                    ("env status", [binary, "env", "status", "--output-format", "json"]),
                    ("env set (dry-run)", [binary, "env", "set", "--output-format", "json"]),
                    ("env unset (dry-run)", [binary, "env", "unset", "--output-format", "json"]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "core", group_a, env, warmup=2, runs=10, tmp_dir=tmp_root))

            if want_all or "probe" in selected:
                group_b = [
                    ("detect (json)", [binary, "detect", "--output-format", "json"]),
                    ("validate (json)", [binary, "validate", "--output-format", "json"]),
                    ("doctor (json)", [binary, "doctor", "--output-format", "json"]),
                    ("hardware (compact)", [binary, "hardware", "--output-format", "json"]),
                    ("hardware (full)", [binary, "hardware", "--detail", "full", "--output-format", "json"]),
                    ("hardware (--no-cache)", [binary, "hardware", "--no-cache", "--output-format", "json"]),
                    ("hardware (--where)", [binary, "hardware", "--output-format", "json", "--where", 'host.os != ""']),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "probe", group_b, env, warmup=2, runs=8, tmp_dir=tmp_root))

            if want_all or "caps" in selected:
                group_c_warm = [
                    ("capabilities list encoders (warm)", [binary, "capabilities", "list", "encoders", "--output-format", "json"]),
                    ("capabilities list encoders (--where)", [binary, "capabilities", "list", "encoders", "--output-format", "json", "--where", 'name contains "264"']),
                    ("capabilities topic libx264", [binary, "capabilities", "topic", "encoder=libx264", "--output-format", "json"]),
                    ("capabilities common-args -crf", [binary, "capabilities", "common-args", "-crf", "--output-format", "json"]),
                    ("capabilities check-args", [binary, "capabilities", "check-args", "--output-format", "json", "--", "-c:v", "libx264", "-crf", "23"]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "caps_warm", group_c_warm, env, warmup=2, runs=8, tmp_dir=tmp_root))

                group_c_cold = [
                    ("capabilities list encoders (--no-cache)", [binary, "capabilities", "list", "encoders", "--no-cache", "--output-format", "json"]),
                    ("preflight (libx264+aac+scale)", [binary, "preflight", "--encoder", "libx264", "--encoder", "aac", "--filter", "scale", "--output-format", "json"]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "caps_cold", group_c_cold, env, warmup=1, runs=5, tmp_dir=tmp_root))

            if want_all or "lifecycle" in selected:
                group_d_local = [
                    ("download (cached SHA-256 verify)", [binary, "download", "--release", str(release_json_path), "--dir", str(dl_dir), "--output-format", "json"]),
                    ("install (dry-run offline)", [binary, "install", "--release", str(release_json_path), "--artifact", artifact_path, "--no-env", "--output-format", "json"]),
                    ("uninstall (dry-run)", [binary, "uninstall", "--output-format", "json"]),
                    ("one-uninstall (dry-run)", [binary, "one-uninstall", "--dry-run", "--output-format", "json"]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "lifecycle", group_d_local, env, warmup=1, runs=5, tmp_dir=tmp_root))

            if (want_all or "online" in selected) and not args.skip_online:
                group_d_online = [
                    ("resolve (online)", [binary, "resolve", "--output-format", "json"]),
                    ("upgrade (dry-run online)", [binary, "upgrade", "--dry-run", "--output-format", "json"]),
                    ("one-install (dry-run online)", [binary, "one-install", "--dry-run", "--output-format", "json"]),
                    ("update (dry-run online)", [binary, "update", "--output-format", "json"]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "online", group_d_online, env, warmup=1, runs=3, tmp_dir=tmp_root))

            if (want_all or "rpc" in selected) and rpc_ready:
                caps_params_file = tmp_root / "caps_params.json"
                caps_params_file.write_text(
                    json.dumps({"category": "encoders", "where": 'name contains "264"'}),
                    encoding="utf-8",
                )
                group_rpc = [
                    ("client ping (json)", [binary, "client", "--endpoint", rpc_endpoint, "ping", "--output-format", "json"]),
                    ("client ping (cbor)", [binary, "client", "--endpoint", rpc_endpoint, "--rpc-codec", "cbor", "ping", "--output-format", "json"]),
                    ("client methods", [binary, "client", "--endpoint", rpc_endpoint, "methods", "--output-format", "json"]),
                    ("client call Hardware (cbor)", [binary, "client", "--endpoint", rpc_endpoint, "--rpc-codec", "cbor", "call", "Hardware", "--output-format", "json"]),
                    ("client call Detect (json)", [binary, "client", "--endpoint", rpc_endpoint, "call", "Detect", "--output-format", "json"]),
                    ("client call CapabilitiesList (cbor+where)", [binary, "client", "--endpoint", rpc_endpoint, "--rpc-codec", "cbor", "call", "--params-file", str(caps_params_file), "CapabilitiesList", "--output-format", "json"]),
                    ("client exec -- version", [binary, "client", "--endpoint", rpc_endpoint, "exec", "--output-format", "json", "--", "version"]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "rpc", group_rpc, env, warmup=2, runs=8, tmp_dir=tmp_root))

            if want_all or "mcp" in selected:
                group_mcp = [
                    ("mcp serve (init+list+detect)", [sys.executable, str(mcp_probe), binary]),
                ]
                all_results.extend(run_hyperfine_group(hyperfine_bin, "mcp", group_mcp, env, warmup=1, runs=5, tmp_dir=tmp_root))

        finally:
            if serve_proc is not None:
                serve_proc.terminate()
                try:
                    serve_proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    serve_proc.kill()

        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        existing_results: list[dict] = []
        if not want_all and out_path.exists():
            old_report = json.loads(out_path.read_text(encoding="utf-8"))
            new_names = {r["name"] for r in all_results}
            existing_results = [r for r in old_report.get("results", []) if r["name"] not in new_names]
        merged = existing_results + all_results
        report = {
            "platform": platform.system(),
            "release": platform.release(),
            "machine": platform.machine(),
            "hyperfine": hf_ver,
            "binary": binary,
            "setup_s": {
                "resolve": round(t_resolve, 3),
                "download": round(t_download, 3),
                "install": round(t_install, 3),
            },
            "results": merged,
        }
        out_path.write_text(json.dumps(report, indent=2, ensure_ascii=False), encoding="utf-8")
        print(f"Saved report ({len(merged)} items) to {out_path}", flush=True)
    finally:
        if temp_ctx is not None:
            temp_ctx.cleanup()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
