// Package rpcclient is the zero-internal-dependency public Go client SDK for
// OneMoreFFmpeg's Connect-RPC v2 server (`one-more-ffmpeg serve`) and health /
// endpoint discovery (`GET /healthz`).
//
// # Build & CPU Baseline Requirements
//
// On amd64 targets, importing pkg/rpcclient requires building with GOAMD64=v2
// (x86-64-v2 + AVX runtime baseline, enforced at compile time and package init).
// Unlike the main one-more-ffmpeg binary (which also requires GOEXPERIMENT=simd),
// pkg/rpcclient compiles and passes tests both with and without GOEXPERIMENT=simd.
// On arm64 targets, standard GOARM64=v8.0 applies with no extra build flags.
//
// # Pagination & Metadata Decoding
//
// Data Contract v2 emits pagination cursors on the top-level envelope ("cursor")
// and on paginated capability list views ("next_cursor"). Prefer
// DecodeDataWithMeta[T] over DecodeData[T] whenever inspecting paginated lists,
// detail levels, or top-level warnings.
//
// # Proxy Policy
//
// By default, network transports use SmartProxyFromEnvironment, which connects
// directly to loopback, RFC 1918 private LANs, IPv6 ULA, link-local addresses,
// Tailscale CGNAT (100.64.0.0/10), and .local / .ts.net hosts while honoring
// standard HTTP_PROXY / HTTPS_PROXY / NO_PROXY environment variables for public
// hosts. Override Config.Proxy or TransportOptions.Proxy (e.g. NoProxy) to
// customize routing.
//
// # Per-Request & Client-Wide Default Target Headers
//
// Connect-RPC v2 servers advertising the "rpc-header-target" feature accept
// mutually exclusive X-OMF-Default-FFmpeg, X-OMF-Default-Dir, or
// X-OMF-Default-Installation-Id request headers (precedence: explicit payload
// fields > HTTP request header > server --default-* / OMF_DEFAULT_*). Set a
// client-wide default via Config.DefaultTarget or override individual calls
// via WithDefaultTarget(ctx, target) and WithRequestID(ctx, id). Call and
// CallRaw cover all 17 unary Connect-RPC procedures (including
// CapabilitiesOptions and CapabilitiesProfile) across both JSON and CBOR codecs.
//
// # MCP Streamable HTTP vs Connect-RPC Isolation
//
// Pure read-only MCP Streamable HTTP servers (`one-more-ffmpeg mcp serve --listen`)
// intentionally disable /omf.v2.Service/* (returning 404). Use ProbeHealthz or
// NewFromReadyFile (checking errors.Is(err, ErrMCPOnlyEndpoint) / PingResult.IsMCPOnly())
// before invoking Connect-RPC procedures.
package rpcclient
