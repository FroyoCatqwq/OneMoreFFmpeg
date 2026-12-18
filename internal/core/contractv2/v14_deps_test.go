package contractv2_test

import (
	"bytes"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/fxamacker/cbor/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestV14CoreDependenciesReady(t *testing.T) {
	t.Parallel()

	// 1. Verify fxamacker/cbor/v2 Core Deterministic Encoding + CBOR Sequence.
	em, err := cbor.CoreDetEncOptions().EncMode()
	if err != nil {
		t.Fatalf("cbor CoreDetEncOptions: %v", err)
	}
	var buf bytes.Buffer
	enc := em.NewEncoder(&buf)
	for _, seq := range []int{1, 2} {
		if err := enc.Encode(map[string]any{"schema": "omf.event/v2", "seq": seq}); err != nil {
			t.Fatalf("cbor encode seq %d: %v", seq, err)
		}
	}
	dec := cbor.NewDecoder(&buf)
	for want := 1; want <= 2; want++ {
		var got map[string]any
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("cbor decode seq %d: %v", want, err)
		}
		if got["schema"] != "omf.event/v2" {
			t.Fatalf("unexpected schema: %v", got["schema"])
		}
	}

	// 2. Verify modelcontextprotocol/go-sdk server initialization.
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "one-more-ffmpeg",
		Version: "1.4.0-dev",
	}, nil)
	if srv == nil {
		t.Fatal("mcp.NewServer returned nil")
	}

	// 3. Verify expr-lang/expr compilation & evaluation for v1.4 query filters.
	env := map[string]any{"codec": "libx265", "hwaccel": true}
	program, err := expr.Compile(`codec == "libx265" && hwaccel`, expr.Env(env))
	if err != nil {
		t.Fatalf("expr.Compile: %v", err)
	}
	out, err := expr.Run(program, env)
	if err != nil {
		t.Fatalf("expr.Run: %v", err)
	}
	if ok, _ := out.(bool); !ok {
		t.Fatalf("expected true, got %v", out)
	}
}
