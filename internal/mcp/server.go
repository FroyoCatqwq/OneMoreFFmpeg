// Package mcp implements the read-only Model Context Protocol (MCP) stdio and
// Streamable HTTP server for OneMoreFFmpeg backed directly by
// internal/engine.Service.
//
// It intentionally exposes only read-only discovery, hardware inspection,
// diagnostics, FFmpeg capability lookup, argument validation, and short-chain
// preflight probing. Mutating lifecycle commands (install, uninstall, upgrade,
// env writes, journal rollbacks, provider edits) are never registered.
package mcp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultRequestTimeout = 60 * time.Second

	serverInstructions = "OneMoreFFmpeg read-only MCP server exposing 14 strictly read-only tools and 3 read-only diagnostic resources (omf://server/info, omf://hardware/profile, omf://doctor/status) for CLI version/SIMD info, FFmpeg installation discovery & real-time trio validation, host hardware/GPU profiling, environment diagnostics, lightweight capability build profiling, capability listing/options/topic/common-args/inspect/batch lookup, sandboxed command validation (with optional decode round-trip verification), and short-chain preflight probing. All tools and resources are strictly read-only and never install, uninstall, modify PATH/environment, or write outside temporary probe directories. Tool outputs use OneMoreFFmpeg Data Contract v2 (omf.*/v2) and default to detail='compact' to conserve context tokens; pass detail='standard' or 'full', or use match/flags/where/limit/cursor to narrow large lists."
)

// Config configures a read-only OneMoreFFmpeg MCP server instance.
type Config struct {
	Engine         engine.Service
	Version        buildinfo.Info
	RequestTimeout time.Duration
	DefaultTarget  engine.DefaultTarget
	Logger         *slog.Logger
	MaxLineLength  int
}

// Server wraps an MCP SDK server wired to a shared engine.Service instance so
// repeated tool calls reuse the in-process L1 otter cache across requests.
type Server struct {
	sdk            *sdkmcp.Server
	eng            engine.Service
	requestTimeout time.Duration
	defaultTarget  engine.DefaultTarget
	maxLineLength  int
}

// NewServer constructs a read-only MCP server with all 14 read-only FFmpeg tools
// registered.
func NewServer(cfg Config) (*Server, error) {
	if err := cfg.DefaultTarget.Validate(); err != nil {
		return nil, err
	}
	eng := cfg.Engine
	if eng == nil {
		eng = engine.Default(cfg.Version)
	}
	version := cfg.Version.Version
	if version == "" {
		version = eng.BuildInfo().Version
	}
	if version == "" {
		version = "dev"
	}
	reqTimeout := cfg.RequestTimeout
	if reqTimeout <= 0 {
		reqTimeout = defaultRequestTimeout
	}

	opts := &sdkmcp.ServerOptions{
		Instructions: serverInstructions,
		Logger:       cfg.Logger,
		Capabilities: &sdkmcp.ServerCapabilities{
			Tools:     &sdkmcp.ToolCapabilities{},
			Resources: &sdkmcp.ResourceCapabilities{},
		},
	}
	impl := &sdkmcp.Implementation{
		Name:        "one-more-ffmpeg",
		Title:       "OneMoreFFmpeg Read-Only MCP Server",
		Description: "Read-only FFmpeg discovery, hardware profiling, capability inspection, command validation, and preflight probing.",
		Version:     version,
	}

	srv := &Server{
		sdk:            sdkmcp.NewServer(impl, opts),
		eng:            eng,
		requestTimeout: reqTimeout,
		defaultTarget:  cfg.DefaultTarget.Normalize(),
		maxLineLength:  cfg.MaxLineLength,
	}
	srv.registerCoreTools()
	srv.registerCapabilitiesTools()
	srv.registerCapabilitiesExtendedTools()
	srv.registerPreflightTools()
	srv.registerReadOnlyResources()
	return srv, nil
}

// MCPServer returns the underlying MCP SDK server (useful for custom transports
// and in-memory transport tests).
func (s *Server) MCPServer() *sdkmcp.Server {
	return s.sdk
}

// Run serves MCP requests over the supplied transport until the client disconnects
// or ctx is canceled.
func (s *Server) Run(ctx context.Context, transport sdkmcp.Transport) error {
	err := s.sdk.Run(ctx, transport)
	if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// RunStdio serves MCP JSON-RPC 2.0 NDJSON over process stdin/stdout.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.Run(ctx, &sdkmcp.StdioTransport{
		MaxLineLength: s.maxLineLength,
	})
}

// RunIO serves MCP JSON-RPC 2.0 NDJSON over explicit reader/writer streams
// without taking ownership of closing the underlying process streams when
// wrapped with nop closers.
func (s *Server) RunIO(ctx context.Context, r io.ReadCloser, w io.WriteCloser) error {
	return s.Run(ctx, &sdkmcp.IOTransport{
		Reader:        r,
		Writer:        w,
		MaxLineLength: s.maxLineLength,
	})
}

func (s *Server) withRequestTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.requestTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, s.requestTimeout)
}
