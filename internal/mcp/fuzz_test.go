package mcp

import "testing"

// FuzzMCPToolInputValidation fuzzes MCP input validation and batch spec parsing
// to guarantee zero panics and bounded rejection on arbitrary inputs.
func FuzzMCPToolInputValidation(f *testing.F) {
	seeds := []string{
		"",
		"-crf",
		"encoders,decoders",
		"list:encoders",
		"topic:encoder=libx264",
		"inspect:-c:v libx264 -vf scale=640:-2",
		"http://169.254.169.254/latest",
		`\\10.0.0.1\share\video.mp4`,
		"bad\ncontrol\x00char",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(_ *testing.T, s string) {
		_ = validateControlFree("fuzz", s, maxMCPParamStrLen)
		_ = validateLocalInputPath(s)
		_, _ = validateAndBuildMCPBatchSpecs(CapabilitiesBatchInput{
			Queries:     []string{s},
			Match:       s,
			TargetInput: TargetInput{Dir: s},
		})
	})
}
