package render

import (
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func emptyAs(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// CapabilitiesAll formats a full FFmpeg capability set for human reading.
func CapabilitiesAll(set model.CapabilitySet, includeRaw bool) string {
	var b strings.Builder
	version := emptyAs(set.Version.Version, "unknown")
	fmt.Fprintf(&b, "capabilities: %s (%s) commands=%d cache=%t\n",
		set.InstallationID, version, len(set.Commands), set.CacheHit)
	fmt.Fprintf(&b, "encoders=%d decoders=%d codecs=%d filters=%d hwaccels=%d protocols=%d bsfs=%d\n",
		len(set.Encoders), len(set.Decoders), len(set.Codecs), len(set.Filters),
		len(set.HWAccels), len(set.Protocols), len(set.BSFs))
	fmt.Fprintf(&b, "formats=%d muxers=%d demuxers=%d devices=%d pix_fmts=%d layouts=%d sample_fmts=%d buildconf=%d\n",
		len(set.Formats), len(set.Muxers), len(set.Demuxers), len(set.Devices),
		len(set.PixelFormats), len(set.ChannelLayouts), len(set.SampleFormats), len(set.BuildConf))
	if set.License.Summary != "" {
		fmt.Fprintf(&b, "license: %s\n", set.License.Summary)
	}
	fmt.Fprintf(&b, "docs: %s\n", appcaps.FFmpegDocsIndexURL)
	if includeRaw && strings.TrimSpace(set.Version.Raw) != "" {
		fmt.Fprintf(&b, "--- version raw ---\n%s\n", strings.TrimRight(set.Version.Raw, "\r\n"))
	}
	for _, w := range set.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

// CapabilitiesProfile formats a lightweight aggregated FFmpeg capability build profile.
func CapabilitiesProfile(profile model.CapabilityProfileData) string {
	var b strings.Builder
	version := emptyAs(profile.Version, "unknown")
	fmt.Fprintf(&b, "capabilities profile: %s (%s, status=%s, usable=%t, cache=%t)\n",
		profile.InstallationID, version, emptyAs(profile.Status, "unknown"), profile.Usable, profile.CacheHit)
	if len(profile.HWAccels) > 0 {
		fmt.Fprintf(&b, "hwaccels: %s (hw_encoders=%t, hw_decoders=%t, hw_filters=%t)\n",
			strings.Join(profile.HWAccels, ", "), profile.HasHWEncoders, profile.HasHWDecoders, profile.HasHWFilters)
	} else {
		fmt.Fprintf(&b, "hwaccels: none (hw_encoders=%t, hw_decoders=%t, hw_filters=%t)\n",
			profile.HasHWEncoders, profile.HasHWDecoders, profile.HasHWFilters)
	}
	for _, k := range profile.Kinds {
		if k.HardwareCount > 0 {
			fmt.Fprintf(&b, "  %-16s count=%-5d hw=%d\n", k.Kind, k.Count, k.HardwareCount)
		} else {
			fmt.Fprintf(&b, "  %-16s count=%d\n", k.Kind, k.Count)
		}
	}
	for _, w := range profile.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

// CapabilitiesList formats a single FFmpeg capability list for human reading.
func CapabilitiesList(list model.CapabilityListData, includeRaw bool) string {
	return capabilitiesListWithCount(list, includeRaw, "")
}

func capabilitiesListWithCount(list model.CapabilityListData, includeRaw bool, countOverride string) string {
	var b strings.Builder
	countText := countOverride
	if countText == "" {
		countText = fmt.Sprintf("%d", len(list.Entries))
		switch {
		case list.UnfilteredTotal > 0 && (list.UnfilteredTotal > len(list.Entries) || list.Match != "" || list.FlagsFilter != ""):
			countText = fmt.Sprintf("%d/%d", len(list.Entries), list.UnfilteredTotal)
		case list.TotalEntries > 0 && list.TotalEntries != len(list.Entries):
			countText = fmt.Sprintf("%d/%d", len(list.Entries), list.TotalEntries)
		}
	}
	fmt.Fprintf(&b, "%s: %s entries (installation=%s, cache=%t)\n",
		list.Kind, countText, list.InstallationID, list.CacheHit)
	if docsURL := emptyAs(list.DocsURL, appcaps.DocsURLForKind(list.Kind)); docsURL != "" {
		fmt.Fprintf(&b, "docs: %s\n", docsURL)
	}
	for _, hint := range list.MatchHints {
		fmt.Fprintf(&b, "hint: %s\n", hint)
	}
	if appcaps.HasNativeTable(list.Kind) {
		var rendered string
		if includeRaw {
			rendered = appcaps.FormatNativeTableRaw(list)
		} else {
			rendered = appcaps.FormatNativeTableExplained(list)
		}
		if rendered != "" {
			b.WriteString(rendered + "\n")
			for _, w := range list.Warnings {
				fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
			}
			return b.String()
		}
	}
	for _, entry := range list.Entries {
		if includeRaw && strings.TrimSpace(entry.Raw) != "" {
			b.WriteString(entry.Raw + "\n")
			continue
		}
		switch {
		case entry.Flags != "" && entry.Description != "":
			fmt.Fprintf(&b, "  %-24s [%s]  %s\n", entry.Name, entry.Flags, entry.Description)
		case entry.Flags != "":
			fmt.Fprintf(&b, "  %-24s [%s]\n", entry.Name, entry.Flags)
		case entry.Description != "":
			fmt.Fprintf(&b, "  %-24s %s\n", entry.Name, entry.Description)
		default:
			fmt.Fprintf(&b, "  %s\n", entry.Name)
		}
	}
	for _, w := range list.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

func shouldShowHelpSections(help model.CapabilityHelpData) bool {
	if help.Query != "" {
		return true
	}
	seen := ""
	for _, opt := range help.Options {
		sec := strings.TrimSpace(opt.Section)
		if sec == "" {
			continue
		}
		if seen == "" {
			seen = sec
		} else if sec != seen {
			return true
		}
		if !strings.HasSuffix(sec, "AVOptions") {
			return true
		}
	}
	return false
}

// CapabilitiesHelp formats FFmpeg help-topic output for human reading.
func CapabilitiesHelp(help model.CapabilityHelpData, includeRaw bool) string {
	var b strings.Builder
	docsURL := emptyAs(help.DocsURL, appcaps.DocsURLForTopic(help.Topic))
	if includeRaw {
		if strings.TrimSpace(help.Raw) != "" {
			b.WriteString(help.Raw)
			if !strings.HasSuffix(help.Raw, "\n") {
				b.WriteByte('\n')
			}
			if docsURL != "" {
				fmt.Fprintf(&b, "docs: %s (index: %s)\n", docsURL, appcaps.FFmpegDocsIndexURL)
			}
			return b.String()
		}
	}
	status := "found"
	if !help.Found {
		status = "not found"
	}
	fmt.Fprintf(&b, "help %s: %s (installation=%s, cache=%t)\n",
		help.Topic, status, help.InstallationID, help.CacheHit)
	if docsURL != "" {
		if docsURL != appcaps.FFmpegDocsIndexURL {
			fmt.Fprintf(&b, "docs: %s (index: %s)\n", docsURL, appcaps.FFmpegDocsIndexURL)
		} else {
			fmt.Fprintf(&b, "docs: %s\n", docsURL)
		}
	}
	if help.Summary != "" {
		fmt.Fprintf(&b, "%s\n", help.Summary)
	}
	for _, line := range help.Capabilities {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	if len(help.Options) > 0 {
		if help.TotalOptions > 0 && help.Match != "" {
			fmt.Fprintf(&b, "options (%d/%d, match=%q):\n", len(help.Options), help.TotalOptions, help.Match)
		} else {
			fmt.Fprintf(&b, "options (%d):\n", len(help.Options))
		}
		showSections := shouldShowHelpSections(help)
		lastSection := ""
		for _, opt := range help.Options {
			if showSections && opt.Section != "" && opt.Section != lastSection {
				fmt.Fprintf(&b, "  [%s]\n", opt.Section)
				lastSection = opt.Section
			}
			switch {
			case opt.Type != "" && opt.Flags != "":
				fmt.Fprintf(&b, "  %-20s %-12s [%s]  %s\n", opt.Name, opt.Type, opt.Flags, opt.Description)
			case opt.Type != "":
				fmt.Fprintf(&b, "  %-20s %-12s %s\n", opt.Name, opt.Type, opt.Description)
			case opt.Flags != "":
				fmt.Fprintf(&b, "  %-20s [%s]  %s\n", opt.Name, opt.Flags, opt.Description)
			default:
				fmt.Fprintf(&b, "  %-20s %s\n", opt.Name, opt.Description)
			}
			for _, val := range opt.Values {
				valToken := ""
				if val.Value != "" {
					valToken = "= " + val.Value
				}
				switch {
				case valToken != "" && val.Flags != "" && val.Description != "":
					fmt.Fprintf(&b, "      %-16s %-12s [%s]  %s\n", val.Name, valToken, val.Flags, val.Description)
				case valToken != "" && val.Flags != "":
					fmt.Fprintf(&b, "      %-16s %-12s [%s]\n", val.Name, valToken, val.Flags)
				case valToken != "" && val.Description != "":
					fmt.Fprintf(&b, "      %-16s %-12s %s\n", val.Name, valToken, val.Description)
				case valToken != "":
					fmt.Fprintf(&b, "      %-16s %s\n", val.Name, valToken)
				case val.Flags != "" && val.Description != "":
					fmt.Fprintf(&b, "      %-16s              [%s]  %s\n", val.Name, val.Flags, val.Description)
				case val.Flags != "":
					fmt.Fprintf(&b, "      %-16s              [%s]\n", val.Name, val.Flags)
				case val.Description != "":
					fmt.Fprintf(&b, "      %-16s %s\n", val.Name, val.Description)
				default:
					fmt.Fprintf(&b, "      %s\n", val.Name)
				}
			}
		}
	} else if help.Found && help.Match != "" {
		fmt.Fprintf(&b, "options (0/%d, match=%q)\n", help.TotalOptions, help.Match)
	} else if help.Found && !includeRaw {
		b.WriteString("hint: pass --raw to display full FFmpeg help output\n")
	}
	for _, w := range help.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
