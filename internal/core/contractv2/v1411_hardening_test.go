package contractv2

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV1411WhereMetaAndFilterEnvCoverage(t *testing.T) {
	t.Parallel()

	// 1. WhereCommandKey resolves capabilities profile.
	assert.Equal(t, "capabilities profile", WhereCommandKey("capabilities", model.CapabilityProfileData{}))

	// 2. WhereFieldGuide covers capabilities profile, check-args decode fields, and list attributes.
	profGuide, ok := WhereFieldGuide("capabilities profile")
	require.True(t, ok)
	assert.Contains(t, profGuide.DocFields, "usable")
	assert.Contains(t, profGuide.DocFields, "counts")
	assert.Contains(t, profGuide.DocFields, "has_hw_encoders")

	checkGuide, ok := WhereFieldGuide("capabilities check-args")
	require.True(t, ok)
	assert.Contains(t, checkGuide.Fields, "decode_status")
	assert.Contains(t, checkGuide.Fields, "decode_duration_ms")

	listGuide, ok := WhereFieldGuide("capabilities encoders")
	require.True(t, ok)
	assert.Contains(t, listGuide.Fields, "attributes")

	// 3. CapabilityView.FilterEnv exposes structured attributes.
	view := CapabilityView{
		Name:       "yuv420p",
		Kind:       "pixel_formats",
		Attributes: &model.CapabilityAttributes{Components: 3, BitsPerPixel: 12},
	}
	env := view.FilterEnv()
	attrs, exists := env["attributes"]
	require.True(t, exists)
	require.NotNil(t, attrs)
}

func TestV1411BoundedNDJSONLineReaderRejectsOversizedFrames(t *testing.T) {
	t.Parallel()

	// Multi-chunk valid line within limit succeeds.
	valid := `{"type":"meta","seq":1,"schema":"omf.version/v2","command":"version","detail":"` + strings.Repeat("a", 8192) + `"}` + "\n"
	br := bufio.NewReaderSize(strings.NewReader(valid), 1024)
	got, err := readBoundedNDJSONLine(br, 32*1024)
	require.NoError(t, err)
	assert.Equal(t, []byte(valid), got)

	// Unterminated huge payload exceeding limit fails cleanly.
	huge := bytes.Repeat([]byte("x"), 64*1024)
	brHuge := bufio.NewReaderSize(bytes.NewReader(huge), 1024)
	_, err = readBoundedNDJSONLine(brHuge, 4096)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds maximum size")
}
