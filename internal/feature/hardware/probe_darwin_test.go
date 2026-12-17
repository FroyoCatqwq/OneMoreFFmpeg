package hardware

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestParseDarwinDisplaysJSONAppleSilicon(t *testing.T) {
	t.Parallel()
	raw := []byte(`{
		"SPDisplaysDataType": [
			{
				"_name": "Apple M3 Pro",
				"sppci_model": "Apple M3 Pro",
				"spdisplays_vendor": "sppci_vendor_Apple",
				"sppci_bus": "spdisplays_builtin",
				"sppci_cores": "18",
				"spdisplays_mtlgfw": "spdisplays_metal3"
			}
		]
	}`)
	gpus := ParseDarwinDisplaysJSON(raw, 36864)
	require.Len(t, gpus, 1)
	require.Equal(t, "Apple M3 Pro", gpus[0].Name)
	require.Equal(t, "apple", gpus[0].Vendor)
	require.Equal(t, "integrated", gpus[0].Kind)
	require.Equal(t, uint64(36864), gpus[0].SharedMemMB)
	require.Equal(t, "metal3", gpus[0].DriverVersion)

	backends := deriveCandidateBackends("darwin", gpus, []model.RuntimeProbe{
		{Name: "videotoolbox", Available: true},
	})
	require.Equal(t, []string{"videotoolbox"}, backends)
}

func TestParseDarwinDisplaysJSONParavirtualStillUsesVideoToolboxRuntime(t *testing.T) {
	t.Parallel()
	raw := []byte(`{
		"SPDisplaysDataType": [
			{
				"_name": "Apple Paravirtual device",
				"sppci_model": "Apple Paravirtual device",
				"spdisplays_vendor": "sppci_vendor_Apple"
			}
		]
	}`)
	gpus := ParseDarwinDisplaysJSON(raw, 16384)
	require.Len(t, gpus, 1)
	require.Equal(t, "virtual", gpus[0].Kind)

	backends := deriveCandidateBackends("darwin", filterVirtualGPUs(gpus), []model.RuntimeProbe{
		{Name: "videotoolbox", Available: true},
	})
	require.Equal(t, []string{"videotoolbox"}, backends)
}
