package contractv2_test

import (
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV146CapabilityHardwareClassAndExplainedAttributesProjection(t *testing.T) {
	t.Parallel()

	// 1. Filters with CUDA/OpenCL/hwupload classify as hardware; CPU filters as software.
	filterList := model.CapabilityListData{
		Kind: "filters",
		Entries: []model.CapabilityEntry{
			{Name: "scale", Description: "(Video -> Video) Scale input"},
			{Name: "scale_cuda", Description: "(Video -> Video) CUDA scale"},
			{Name: "tonemap_opencl", Description: "(Video -> Video) OpenCL tonemap"},
			{Name: "hwupload", Description: "(Video -> Video) Upload frames"},
		},
	}
	view, _, err := contractv2.ProjectCapabilityList(filterList, contractv2.DetailStandard, nil, 0, "")
	require.NoError(t, err)
	require.Len(t, view.Items, 4)
	assert.Equal(t, contractv2.HardwareClassSoftware, view.Items[0].Hardware)
	require.NotNil(t, view.Items[0].HWAccel)
	assert.False(t, *view.Items[0].HWAccel)
	for _, idx := range []int{1, 2, 3} {
		assert.Equal(t, contractv2.HardwareClassHardware, view.Items[idx].Hardware, view.Items[idx].Name)
		require.NotNil(t, view.Items[idx].HWAccel)
		assert.True(t, *view.Items[idx].HWAccel, view.Items[idx].Name)
	}

	// 2. pixel_formats, sample_formats, channel_layouts expose explained + attributes in standard/full, omitted in compact.
	layoutList := model.CapabilityListData{
		Kind: "channel_layouts",
		Entries: []model.CapabilityEntry{
			{Name: "stereo", Description: "FL+FR"},
			{Name: "5.1", Description: "FL+FR+FC+LFE+BL+BR"},
		},
	}
	compactView, _, err := contractv2.ProjectCapabilityList(layoutList, contractv2.DetailCompact, nil, 0, "")
	require.NoError(t, err)
	assert.Empty(t, compactView.Items[0].Explained)
	assert.Nil(t, compactView.Items[0].Attributes)
	assert.Nil(t, compactView.Items[0].HWAccel)

	stdView, _, err := contractv2.ProjectCapabilityList(layoutList, contractv2.DetailStandard, nil, 0, "")
	require.NoError(t, err)
	assert.Equal(t, contractv2.HardwareClassNone, stdView.Items[1].Hardware)
	assert.Contains(t, stdView.Items[1].Explained, "6 ch")
	require.NotNil(t, stdView.Items[1].Attributes)
	assert.Equal(t, 6, stdView.Items[1].Attributes.ChannelCount)
	assert.Equal(t, []string{"FL", "FR", "FC", "LFE", "BL", "BR"}, stdView.Items[1].Attributes.Channels)

	// 3. Dynamic --where can query structured attributes & hardware class directly.
	env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   "capabilities layouts",
		Data:      layoutList,
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
		Where:     "attributes.channel_count >= 6",
	})
	require.NoError(t, err)
	projected, ok := env.Data.(contractv2.CapabilityListView)
	require.True(t, ok)
	require.Len(t, projected.Items, 1)
	assert.Equal(t, "5.1", projected.Items[0].Name)
}

func TestV146DetectAndValidateUsableFieldAcrossDetailLevels(t *testing.T) {
	t.Parallel()

	detectSrc := model.DetectData{
		Schema: model.DetectSchema,
		Installations: []model.Installation{
			{ID: "inst-healthy", Status: "healthy", FFmpeg: "/a/ffmpeg"},
			{ID: "inst-degraded", Status: "degraded", FFmpeg: "/b/ffmpeg"},
			{ID: "inst-unusable", Status: "unusable", FFmpeg: "/c/ffmpeg"},
			{ID: "inst-unknown", Status: "unknown", FFmpeg: "/d/ffmpeg"},
		},
	}

	for _, lvl := range []contractv2.DetailLevel{contractv2.DetailCompact, contractv2.DetailStandard, contractv2.DetailFull} {
		dv := contractv2.ProjectDetect(detectSrc, lvl)
		require.Len(t, dv.Installations, 4)
		assert.True(t, dv.Installations[0].Usable, "healthy must be usable (%s)", lvl)
		assert.True(t, dv.Installations[1].Usable, "degraded must be usable (%s)", lvl)
		assert.False(t, dv.Installations[2].Usable, "unusable must not be usable (%s)", lvl)
		assert.False(t, dv.Installations[3].Usable, "unknown must not be usable (%s)", lvl)
	}

	// Dynamic --where "usable == true" returns both healthy and degraded installations.
	env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   "detect",
		Data:      detectSrc,
		Format:    contractv2.FormatJSON,
		Detail:    "compact",
		DetailSet: true,
		Where:     "usable == true",
	})
	require.NoError(t, err)
	dv, ok := env.Data.(contractv2.DetectView)
	require.True(t, ok)
	require.Equal(t, 2, dv.Count)
	assert.Equal(t, "inst-healthy", dv.Installations[0].ID)
	assert.Equal(t, "inst-degraded", dv.Installations[1].ID)

	// ValidateView mirrors Usable consistently.
	valDegraded := contractv2.ProjectValidate(model.ValidateData{
		InstallationID: "inst-degraded",
		Status:         "degraded",
	}, contractv2.DetailCompact)
	assert.True(t, valDegraded.Usable)

	valUnusable := contractv2.ProjectValidate(model.ValidateData{
		InstallationID: "inst-unusable",
		Status:         "unusable",
	}, contractv2.DetailCompact)
	assert.False(t, valUnusable.Usable)
}
