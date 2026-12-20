package capabilities

import (
	"context"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities/checkargs"
)

// CheckArgsOptions configures `capabilities check-args`.
type CheckArgsOptions = checkargs.Options

// CheckArgs validates one or more full or partial FFmpeg command lines
// concurrently using real FFmpeg capabilities and (by default) a fast live
// dry-run probe.
func (c *Collector) CheckArgs(
	ctx context.Context,
	opts Options,
	commands []string,
	checkOpts CheckArgsOptions,
) (model.CapabilityCheckArgsData, error) {
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	return checkargs.Run(ctx, collectorCheckArgsBackend{collector: c, opts: opts}, checkargs.Request{
		Installation:   opts.Installation,
		CommandTimeout: opts.CommandTimeout,
		Runner:         c.Runner,
		Commands:       commands,
		Options:        checkOpts,
	})
}

type collectorCheckArgsBackend struct {
	collector *Collector
	opts      Options
}

func (b collectorCheckArgsBackend) CollectList(ctx context.Context, kind string) (model.CapabilityListData, error) {
	return b.collector.CollectList(ctx, b.opts, kind)
}

func (b collectorCheckArgsBackend) CollectHelp(ctx context.Context, topic string) (model.CapabilityHelpData, error) {
	return b.collector.CollectHelp(ctx, b.opts, topic)
}

func (b collectorCheckArgsBackend) InspectExpression(ctx context.Context, args []string) (model.CapabilityInspectData, error) {
	return b.collector.InspectExpression(ctx, b.opts, args)
}

func (collectorCheckArgsBackend) NormalizeHelpTopic(topic string) string {
	return NormalizeHelpTopic(topic)
}

func (collectorCheckArgsBackend) DocsURLForTopic(topic string) string {
	return DocsURLForTopic(topic)
}

func (collectorCheckArgsBackend) DescribeVideoSize(raw string) (string, bool) {
	return describeVideoSizeValue(raw)
}

func (collectorCheckArgsBackend) FilterOptionExample(key string) (string, bool) {
	ref, ok := knownFilterOptionRefs[strings.ToLower(strings.TrimSpace(key))]
	if !ok || ref.example == "" {
		return "", false
	}
	return ref.example, true
}

func (collectorCheckArgsBackend) BuiltinFlagNames() []string {
	out := make([]string, 0, len(builtinCommonArgDefs))
	for flag := range builtinCommonArgDefs {
		out = append(out, flag)
	}
	return out
}
