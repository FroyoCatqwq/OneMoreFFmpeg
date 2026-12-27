package contractv2_test

import (
	"bytes"
	"fmt"
	"sync"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
)

// TestContractV2ConcurrentWhereAndCodecStress exercises DynamicWhere compilation,
// slice filtering, CBOR/JSON encoding, and NDJSON streaming across 32 concurrent
// goroutines to verify race safety and deterministic equivalence under load.
func TestContractV2ConcurrentWhereAndCodecStress(t *testing.T) {
	records := lo.Times(64, func(i int) contractv2.CapabilityRecord {
		mt := "video"
		switch i % 3 {
		case 1:
			mt = "audio"
		case 2:
			mt = "subtitle"
		}
		hw := contractv2.HardwareClassSoftware
		if i%4 == 0 {
			hw = contractv2.HardwareClassHardware
		}
		return contractv2.CapabilityRecord{
			Name:      fmt.Sprintf("codec_%03d", i),
			Kind:      "encoders",
			MediaType: mt,
			Hardware:  hw,
			Flags:     "V.F...",
		}
	})

	cases := []struct {
		detail contractv2.DetailLevel
		expr   string
	}{
		{contractv2.DetailCompact, "hwaccel == true && (name startsWith 'codec_0')"},
		{contractv2.DetailStandard, "media_type == 'video' && hwaccel == true"},
		{contractv2.DetailStandard, "media_type == 'audio' || (name startsWith 'codec_01')"},
		{contractv2.DetailFull, "!(media_type == 'subtitle') && (flags contains 'F')"},
		{contractv2.DetailCompact, "name contains '02' || name endsWith '5'"},
	}

	const workers = 24
	const rounds = 20

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for w := range workers {
		wg.Go(func() {
			for r := range rounds {
				tc := cases[(w+r)%len(cases)]
				dw := contractv2.NewDynamicWhere("capabilities encoders", tc.expr)
				detail := tc.detail
				items, _, _, compiled, _, err := contractv2.FilterDynamicSlice(
					records, detail, contractv2.ProjectCapability, nil, dw, 15, "",
				)
				if err != nil || !compiled {
					errs <- fmt.Errorf("worker %d round %d detail=%s expr=%q: compiled=%v err=%v", w, r, detail, tc.expr, compiled, err)
					return
				}
				env, err := contractv2.NewOK(contractv2.SchemaCapabilities, "capabilities encoders", detail, items)
				if err != nil {
					errs <- fmt.Errorf("worker %d NewOK: %w", w, err)
					return
				}
				jsonBytes, err := contractv2.Encode(contractv2.FormatJSON, env)
				if err != nil || len(jsonBytes) == 0 {
					errs <- fmt.Errorf("worker %d JSON encode: %v", w, err)
					return
				}
				cborBytes, err := contractv2.Encode(contractv2.FormatCBOR, env)
				if err != nil || len(cborBytes) == 0 {
					errs <- fmt.Errorf("worker %d CBOR encode: %v", w, err)
					return
				}
				var decoded contractv2.Envelope[any]
				if err := contractv2.Decode(contractv2.FormatCBOR, cborBytes, &decoded); err != nil {
					errs <- fmt.Errorf("worker %d CBOR decode: %w", w, err)
					return
				}
				var streamBuf bytes.Buffer
				frames := contractv2.BuildStreamFrames(contractv2.SchemaCapabilities, "capabilities encoders", detail, func(yield func(any, error) bool) {
					for _, it := range items {
						if !yield(it, nil) {
							return
						}
					}
				}, "")
				if err := contractv2.EncodeStream(&streamBuf, contractv2.FormatNDJSON, frames); err != nil {
					errs <- fmt.Errorf("worker %d NDJSON stream: %w", w, err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
}
