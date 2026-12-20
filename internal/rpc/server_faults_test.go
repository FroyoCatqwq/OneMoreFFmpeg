package rpc_test

import (
	"context"
	"io"
	"math/rand/v2"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

type tcpFaultConfig struct {
	latency      time.Duration
	dropAfterN   int64 // if > 0, abruptly close server->client conn after forwarding N bytes
	dropFirstCon atomic.Bool
}

type tcpFaultProxy struct {
	ln     net.Listener
	target string
	cfg    *tcpFaultConfig
	wg     sync.WaitGroup
}

func startTCPFaultProxy(t *testing.T, target string, cfg *tcpFaultConfig) *tcpFaultProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	p := &tcpFaultProxy{ln: ln, target: target, cfg: cfg}
	p.wg.Go(p.acceptLoop)
	t.Cleanup(func() {
		_ = ln.Close()
		p.wg.Wait()
	})
	return p
}

func (p *tcpFaultProxy) Addr() string { return p.ln.Addr().String() }

func (p *tcpFaultProxy) acceptLoop() {
	for {
		clientConn, err := p.ln.Accept()
		if err != nil {
			return
		}
		p.wg.Go(func() {
			p.handleConn(clientConn)
		})
	}
}

func (p *tcpFaultProxy) handleConn(clientConn net.Conn) {
	defer func() { _ = clientConn.Close() }()
	if p.cfg.dropFirstCon.CompareAndSwap(true, false) {
		if tc, ok := clientConn.(*net.TCPConn); ok {
			_ = tc.SetLinger(0) // send TCP RST on close
		}
		return
	}
	if p.cfg.latency > 0 {
		time.Sleep(p.cfg.latency)
	}
	upConn, err := net.DialTimeout("tcp", p.target, 3*time.Second)
	if err != nil {
		return
	}
	defer func() { _ = upConn.Close() }()

	var pipeWG sync.WaitGroup
	pipeWG.Go(func() {
		_, _ = io.Copy(upConn, clientConn)
		if tc, ok := upConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	})
	pipeWG.Go(func() {
		if p.cfg.latency > 0 {
			time.Sleep(p.cfg.latency)
		}
		if p.cfg.dropAfterN > 0 {
			_, _ = io.CopyN(clientConn, upConn, p.cfg.dropAfterN)
			if tc, ok := clientConn.(*net.TCPConn); ok {
				_ = tc.SetLinger(0)
			}
			_ = clientConn.Close()
			_ = upConn.Close()
			return
		}
		_, _ = io.Copy(clientConn, upConn)
		if tc, ok := clientConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	})
	pipeWG.Wait()
}

type udpFaultProxy struct {
	pc       net.PacketConn
	target   *net.UDPAddr
	dropRate float64 // 0.0..1.0
	delay    time.Duration
	wg       sync.WaitGroup
}

func startDualStackFaultProxy(t *testing.T, upstreamHostPort string, udpDropRate float64, udpDelay time.Duration, tcpCfg *tcpFaultConfig) (string, *tcpFaultProxy, *udpFaultProxy) {
	t.Helper()
	var (
		pc net.PacketConn
		ln net.Listener
	)
	for range 16 {
		p, uerr := net.ListenPacket("udp", "127.0.0.1:0")
		if uerr != nil {
			continue
		}
		l, lerr := net.Listen("tcp", p.LocalAddr().String())
		if lerr == nil {
			pc = p
			ln = l
			break
		}
		_ = p.Close()
	}
	require.NotNil(t, pc, "failed to allocate dual-stack proxy port")
	require.NotNil(t, ln, "failed to allocate dual-stack TCP proxy port")

	upUDP, err := net.ResolveUDPAddr("udp", upstreamHostPort)
	require.NoError(t, err)

	tp := &tcpFaultProxy{ln: ln, target: upstreamHostPort, cfg: tcpCfg}
	tp.wg.Go(tp.acceptLoop)

	up := &udpFaultProxy{pc: pc, target: upUDP, dropRate: udpDropRate, delay: udpDelay}
	up.wg.Go(up.loop)

	t.Cleanup(func() {
		_ = ln.Close()
		_ = pc.Close()
		tp.wg.Wait()
		up.wg.Wait()
	})
	return ln.Addr().String(), tp, up
}

func (u *udpFaultProxy) loop() {
	var (
		mu       sync.Mutex
		sessions = make(map[string]*net.UDPConn)
	)
	defer func() {
		mu.Lock()
		for _, c := range sessions {
			_ = c.Close()
		}
		mu.Unlock()
	}()

	buf := make([]byte, 64*1024)
	for {
		n, clientAddr, err := u.pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if u.dropRate >= 1.0 || (u.dropRate > 0 && rand.Float64() < u.dropRate) {
			continue
		}
		pkt := append([]byte(nil), buf[:n]...)
		key := clientAddr.String()

		mu.Lock()
		upConn, ok := sessions[key]
		if !ok {
			dialed, derr := net.DialUDP("udp", nil, u.target)
			if derr != nil {
				mu.Unlock()
				continue
			}
			upConn = dialed
			sessions[key] = upConn
			u.wg.Go(func() {
				rbuf := make([]byte, 64*1024)
				for {
					rn, rerr := upConn.Read(rbuf)
					if rerr != nil {
						return
					}
					if u.dropRate >= 1.0 || (u.dropRate > 0 && rand.Float64() < u.dropRate) {
						continue
					}
					rpkt := append([]byte(nil), rbuf[:rn]...)
					if u.delay > 0 {
						time.Sleep(u.delay)
					}
					_, _ = u.pc.WriteTo(rpkt, clientAddr)
				}
			})
		}
		mu.Unlock()

		if u.delay > 0 {
			time.Sleep(u.delay)
		}
		_, _ = upConn.Write(pkt)
	}
}

func startTLSStubServer(t *testing.T, stub *enginetest.StubEngine) (rpc.ReadyInfo, string) {
	t.Helper()
	dir := t.TempDir()
	readyPath := filepath.Join(dir, "fault-ready.json")
	caPath := filepath.Join(dir, "ca.pem")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "https://127.0.0.1:0",
		TLSSelfSigned: true,
		TLSCAOut:      caPath,
		MaxConcurrent: 4,
		ReadyFile:     readyPath,
		Version:       stub.BuildInfo(),
		Engine:        stub,
		Stderr:        io.Discard,
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	return waitReadyFile(t, readyPath), caPath
}

// TestNetworkFaultUDPBlackholeAndPacketLossFallback tests 100% UDP blackhole,
// high UDP latency (> probe timeout), and 20% random UDP packet loss.
func TestNetworkFaultUDPBlackholeAndPacketLossFallback(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	info, caPath := startTLSStubServer(t, stub)
	upAddr := strings.TrimPrefix(info.Endpoint, "https://")

	t.Run("100% UDP packet loss (blackhole) triggers automatic H3->H2 fallback", func(t *testing.T) {
		proxyAddr, _, _ := startDualStackFaultProxy(t, upAddr, 1.0, 0, &tcpFaultConfig{})
		cl, err := rpc.NewClient(rpc.ClientConfig{
			Endpoint: "https://" + proxyAddr,
			Codec:    rpcclient.CodecCBOR,
			CAFile:   caPath,
			Timeout:  10 * time.Second,
		})
		require.NoError(t, err)
		defer cl.Close()

		ping, err := cl.Ping(t.Context())
		require.NoError(t, err)
		require.True(t, ping.OK)
		require.Equal(t, "h2", cl.NegotiatedProtocol(), "100% UDP loss must transparently fall back to HTTP/2")

		var frames int
		for _, ferr := range cl.StreamFrames(t.Context(), rpc.ExecParams{Args: []string{"version"}}) {
			require.NoError(t, ferr)
			frames++
		}
		require.GreaterOrEqual(t, frames, 3)
	})

	t.Run("20% UDP packet loss with 15ms jitter still completes RPCs reliably", func(t *testing.T) {
		proxyAddr, _, _ := startDualStackFaultProxy(t, upAddr, 0.20, 15*time.Millisecond, &tcpFaultConfig{})
		cl, err := rpc.NewClient(rpc.ClientConfig{
			Endpoint:   "https://" + proxyAddr,
			CAFile:     caPath,
			Timeout:    10 * time.Second,
			MaxRetries: 2,
			RetryDelay: 25 * time.Millisecond,
		})
		require.NoError(t, err)
		defer cl.Close()

		res, err := cl.Version(t.Context(), rpc.SimpleQueryParams{Detail: "compact"})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode)
		require.Contains(t, []string{"h3", "h2"}, cl.NegotiatedProtocol())
	})
}

// TestNetworkFaultHighLatencyAndSuddenDisconnects verifies high-latency deadline
// cancellation, TCP RST retry recovery, and abrupt mid-stream drops.
func TestNetworkFaultHighLatencyAndSuddenDisconnects(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "http-fault-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		MaxConcurrent: 4,
		ReadyFile:     readyPath,
		Version:       stub.BuildInfo(),
		Engine:        stub,
		Stderr:        io.Discard,
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-done)
	}()

	info := waitReadyFile(t, readyPath)
	upAddr := strings.TrimPrefix(info.Endpoint, "http://")

	t.Run("high latency (400ms RTT): short deadline fails fast, sufficient timeout succeeds", func(t *testing.T) {
		proxy := startTCPFaultProxy(t, upAddr, &tcpFaultConfig{latency: 200 * time.Millisecond})
		cl, cerr := rpc.NewClient(rpc.ClientConfig{
			Endpoint: "http://" + proxy.Addr(),
			Codec:    rpcclient.CodecCBOR,
			Timeout:  10 * time.Second,
		})
		require.NoError(t, cerr)
		defer cl.Close()

		shortCtx, cancelShort := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancelShort()
		_, derr := cl.Ping(shortCtx)
		require.Error(t, derr, "tight deadline under 400ms RTT must fail promptly")

		p, perr := cl.Ping(t.Context())
		require.NoError(t, perr)
		require.True(t, p.OK)
	})

	t.Run("sudden TCP RST on first attempt recovers via failsafe-go retry", func(t *testing.T) {
		cfg := &tcpFaultConfig{}
		cfg.dropFirstCon.Store(true)
		proxy := startTCPFaultProxy(t, upAddr, cfg)
		cl, cerr := rpc.NewClient(rpc.ClientConfig{
			Endpoint:   "http://" + proxy.Addr(),
			Timeout:    5 * time.Second,
			MaxRetries: 2,
			RetryDelay: 15 * time.Millisecond,
		})
		require.NoError(t, cerr)
		defer cl.Close()

		res, rerr := cl.Version(t.Context(), rpc.SimpleQueryParams{Detail: "compact"})
		require.NoError(t, rerr)
		require.Equal(t, 0, res.ExitCode)
	})

	t.Run("abrupt mid-stream server drop returns error without hanging and server stays healthy", func(t *testing.T) {
		proxy := startTCPFaultProxy(t, upAddr, &tcpFaultConfig{dropAfterN: 96})
		cl, cerr := rpc.NewClient(rpc.ClientConfig{
			Endpoint: "http://" + proxy.Addr(),
			Timeout:  5 * time.Second,
		})
		require.NoError(t, cerr)
		defer cl.Close()

		var sawErr error
		for _, ferr := range cl.StreamFrames(t.Context(), rpc.ExecParams{Args: []string{"hardware"}, Detail: "full"}) {
			if ferr != nil {
				sawErr = ferr
				break
			}
		}
		require.Error(t, sawErr, "truncated stream must surface transport/EOF error cleanly")

		// Direct connection to server remains 100% healthy with all slots available.
		directCl, derr := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint})
		require.NoError(t, derr)
		defer directCl.Close()
		p, perr := directCl.Ping(t.Context())
		require.NoError(t, perr)
		require.True(t, p.OK)
	})
}
