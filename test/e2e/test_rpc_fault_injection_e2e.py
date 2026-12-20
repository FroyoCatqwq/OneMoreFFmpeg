"""E2E network fault-injection tests: high latency, sudden disconnects, and UDP packet loss."""
from __future__ import annotations

import asyncio
import json
import platform
import socket
import threading
from pathlib import Path
from urllib.parse import urlparse

import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import parse_json, run_cli, running_rpc_server

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


class _FaultProxyThread:
    """Background asyncio TCP/UDP fault-injection proxy for real-binary CLI E2E testing."""

    def __init__(
        self,
        upstream_host: str,
        upstream_port: int,
        *,
        tcp_delay_s: float = 0.0,
        tcp_drop_after_bytes: int = 0,
        udp_blackhole: bool = False,
    ) -> None:
        self.upstream_host = upstream_host
        self.upstream_port = upstream_port
        self.tcp_delay_s = tcp_delay_s
        self.tcp_drop_after_bytes = tcp_drop_after_bytes
        self.udp_blackhole = udp_blackhole
        self.port = 0
        self._ready = threading.Event()
        self._stop_event: asyncio.Event | None = None
        self._loop: asyncio.AbstractEventLoop | None = None
        self._thread = threading.Thread(target=self._run, daemon=True)
        self._udp_sock: socket.socket | None = None

    def start(self) -> int:
        self._thread.start()
        assert self._ready.wait(timeout=5.0), "fault proxy did not start"
        return self.port

    def stop(self) -> None:
        if self._loop and self._stop_event:
            self._loop.call_soon_threadsafe(self._stop_event.set)
        if self._udp_sock:
            try:
                self._udp_sock.close()
            except OSError:
                pass
        self._thread.join(timeout=5.0)

    def _run(self) -> None:
        asyncio.run(self._serve())

    async def _serve(self) -> None:
        self._loop = asyncio.get_running_loop()
        self._stop_event = asyncio.Event()

        if self.udp_blackhole:
            # Bind a UDP socket first so TCP and UDP share the exact same port;
            # every incoming UDP datagram is intentionally dropped (100% packet loss).
            for _ in range(64):
                usock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
                usock.bind(("127.0.0.1", 0))
                usock.setblocking(False)
                candidate_port = usock.getsockname()[1]
                try:
                    server = await asyncio.start_server(self._handle_client, "127.0.0.1", candidate_port)
                    self._udp_sock = usock
                    self.port = candidate_port
                    break
                except OSError:
                    usock.close()
            else:
                raise RuntimeError("failed to bind dual-stack fault proxy port")
        else:
            server = await asyncio.start_server(self._handle_client, "127.0.0.1", 0)
            self.port = server.sockets[0].getsockname()[1]

        self._ready.set()
        try:
            async with server:
                await self._stop_event.wait()
        finally:
            if self._udp_sock:
                self._udp_sock.close()

    async def _handle_client(self, reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
        try:
            if self.tcp_delay_s > 0:
                await asyncio.sleep(self.tcp_delay_s)
            up_reader, up_writer = await asyncio.open_connection(self.upstream_host, self.upstream_port)
        except OSError:
            writer.close()
            return

        async def c2s() -> None:
            try:
                while chunk := await reader.read(16384):
                    up_writer.write(chunk)
                    await up_writer.drain()
            except OSError:
                pass
            finally:
                try:
                    up_writer.write_eof()
                except OSError:
                    pass

        async def s2c() -> None:
            forwarded = 0
            try:
                if self.tcp_delay_s > 0:
                    await asyncio.sleep(self.tcp_delay_s)
                while chunk := await up_reader.read(16384):
                    if self.tcp_drop_after_bytes > 0 and forwarded + len(chunk) >= self.tcp_drop_after_bytes:
                        remain = max(0, self.tcp_drop_after_bytes - forwarded)
                        if remain > 0:
                            writer.write(chunk[:remain])
                            await writer.drain()
                        writer.close()
                        up_writer.close()
                        return
                    writer.write(chunk)
                    await writer.drain()
                    forwarded += len(chunk)
            except OSError:
                pass
            finally:
                writer.close()

        await asyncio.gather(c2s(), s2c(), return_exceptions=True)
        up_writer.close()


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_cli_client_high_latency_timeout_and_recovery_e2e(cli, tmp_path: Path) -> None:
    """Verify CLI client fails fast on tight timeout under 500ms RTT and succeeds with adequate timeout."""
    with running_rpc_server(cli._binary, tmp_path, ready_name="lat-ready.json") as (info, _proc, env):
        parsed = urlparse(info["endpoint"])
        proxy = _FaultProxyThread(parsed.hostname or "127.0.0.1", parsed.port or 0, tcp_delay_s=0.25)
        proxy_port = proxy.start()
        try:
            proxy_ep = f"http://127.0.0.1:{proxy_port}"
            r_fast = run_cli(
                cli._binary,
                ["--output-format", "json", "client", "--endpoint", proxy_ep, "--timeout", "120ms", "ping"],
                env=env,
            )
            assert r_fast.returncode != 0

            r_ok = run_cli(
                cli._binary,
                ["--detail", "compact", "client", "--endpoint", proxy_ep, "--timeout", "10s", "--rpc-codec", "cbor", "exec", "--", "version"],
                env=env,
            )
            assert r_ok.returncode == 0, r_ok.stderr
            assert parse_json(r_ok.stdout) == IsPartialDict(ok=True, schema="omf.version/v2")
        finally:
            proxy.stop()


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_cli_client_sudden_disconnect_mid_stream_e2e(cli, fake_trio: Path, tmp_path: Path) -> None:
    """Verify abrupt mid-stream socket truncation fails cleanly on CLI client without harming server."""
    with running_rpc_server(cli._binary, tmp_path, ready_name="drop-ready.json") as (info, _proc, env):
        parsed = urlparse(info["endpoint"])
        proxy = _FaultProxyThread(parsed.hostname or "127.0.0.1", parsed.port or 0, tcp_drop_after_bytes=120)
        proxy_port = proxy.start()
        try:
            r_drop = run_cli(
                cli._binary,
                [
                    "client",
                    "--endpoint",
                    f"http://127.0.0.1:{proxy_port}",
                    "--timeout",
                    "5s",
                    "exec",
                    "--stream",
                    "--",
                    "capabilities",
                    "encoders",
                    "--dir",
                    str(fake_trio),
                ],
                env=env,
            )
            assert r_drop.returncode != 0
        finally:
            proxy.stop()

        # Server remains completely healthy after abrupt client/proxy drop.
        r_health = run_cli(
            cli._binary,
            ["--output-format", "json", "client", "--endpoint", info["endpoint"], "ping"],
            env=env,
        )
        assert r_health.returncode == 0, r_health.stderr
        assert json.loads(r_health.stdout)["ok"] is True


@pytest.mark.skipif(platform.system() == "Darwin", reason="serve is client-only on macOS")
def test_cli_client_udp_blackhole_packet_loss_falls_back_h3_to_h2_e2e(cli, tmp_path: Path) -> None:
    """Verify real CLI binary falls back from HTTP/3 to HTTP/2 when 100% of UDP packets are dropped."""
    ca_path = tmp_path / "server-ca.pem"
    with running_rpc_server(
        cli._binary,
        tmp_path,
        listen="https://127.0.0.1:0",
        insecure_http=False,
        extra_args=["--tls-self-signed", "--tls-ca-out", str(ca_path)],
        ready_name="bh-ready.json",
    ) as (info, _proc, env):
        parsed = urlparse(info["endpoint"])
        proxy = _FaultProxyThread(parsed.hostname or "127.0.0.1", parsed.port or 0, udp_blackhole=True)
        proxy_port = proxy.start()
        try:
            proxy_ep = f"https://127.0.0.1:{proxy_port}"
            r_ping = run_cli(
                cli._binary,
                ["--output-format", "json", "client", "--endpoint", proxy_ep, "--tls-ca", str(ca_path), "--rpc-codec", "cbor", "ping"],
                env=env,
            )
            assert r_ping.returncode == 0, r_ping.stderr
            assert json.loads(r_ping.stdout) == IsPartialDict(ok=True, http_protocol="h2", protocol="omf.rpc/v2")

            r_stream = run_cli(
                cli._binary,
                ["--detail", "compact", "client", "--endpoint", proxy_ep, "--tls-ca", str(ca_path), "exec", "--stream", "--", "version"],
                env=env,
            )
            assert r_stream.returncode == 0, r_stream.stderr
            frames = [json.loads(line) for line in r_stream.stdout.splitlines() if line.strip()]
            assert frames[0]["type"] == "meta"
            assert frames[-1]["type"] == "end"
        finally:
            proxy.stop()
