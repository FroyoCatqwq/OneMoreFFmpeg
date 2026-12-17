package capabilities

type commonArgAliasSpec struct {
	canonical  string
	aliases    []string
	searchKeys []string
}

// commonArgAliasTable maps FFmpeg shorthand, stream-specific, and legacy aliases
// observed in `ffmpeg -h` / `ffmpeg -h long` / `ffmpeg -h full`.
var commonArgAliasTable = map[string]commonArgAliasSpec{
	"-s": {
		aliases:    []string{"-video_size"},
		searchKeys: []string{"-s"},
	},
	"-aq": {
		canonical:  "-q:a",
		aliases:    []string{"-q:a", "-qscale:a"},
		searchKeys: []string{"-aq", "-q:a"},
	},
	"-vq": {
		canonical:  "-q:v",
		aliases:    []string{"-q:v", "-qscale:v"},
		searchKeys: []string{"-vq", "-q:v"},
	},
	"-vsync": {
		canonical:  "-fps_mode",
		aliases:    []string{"-fps_mode"},
		searchKeys: []string{"-vsync"},
	},
	"-nostats": {
		aliases:    []string{"-stats"},
		searchKeys: []string{"-nostats"},
	},
	"-nostdin": {
		aliases:    []string{"-stdin"},
		searchKeys: []string{"-nostdin"},
	},
	"-vcodec": {
		canonical:  "-c:v",
		aliases:    []string{"-c:v", "-codec:v"},
		searchKeys: []string{"-vcodec", "-c", "-codec"},
	},
	"-acodec": {
		canonical:  "-c:a",
		aliases:    []string{"-c:a", "-codec:a"},
		searchKeys: []string{"-acodec", "-c", "-codec"},
	},
	"-scodec": {
		canonical:  "-c:s",
		aliases:    []string{"-c:s", "-codec:s"},
		searchKeys: []string{"-scodec", "-c", "-codec"},
	},
	"-dcodec": {
		canonical:  "-c:d",
		aliases:    []string{"-c:d", "-codec:d"},
		searchKeys: []string{"-dcodec", "-c", "-codec"},
	},
	"-c": {
		aliases:    []string{"-codec", "-vcodec", "-acodec", "-scodec", "-dcodec"},
		searchKeys: []string{"-c", "-codec"},
	},
	"-codec": {
		aliases:    []string{"-c", "-vcodec", "-acodec", "-scodec", "-dcodec"},
		searchKeys: []string{"-codec", "-c"},
	},
	"-vf": {
		canonical:  "-filter:v",
		aliases:    []string{"-filter:v"},
		searchKeys: []string{"-vf", "-filter"},
	},
	"-af": {
		canonical:  "-filter:a",
		aliases:    []string{"-filter:a"},
		searchKeys: []string{"-af", "-filter"},
	},
	"-filter": {
		aliases:    []string{"-vf", "-af"},
		searchKeys: []string{"-filter"},
	},
	"-lavfi": {
		canonical:  "-filter_complex",
		aliases:    []string{"-filter_complex"},
		searchKeys: []string{"-lavfi", "-filter_complex"},
	},
	"-filter_complex": {
		aliases:    []string{"-lavfi"},
		searchKeys: []string{"-filter_complex", "-lavfi"},
	},
	"-vb": {
		canonical:  "-b:v",
		aliases:    []string{"-b:v", "-b"},
		searchKeys: []string{"-b"},
	},
	"-ab": {
		canonical:  "-b:a",
		aliases:    []string{"-b:a", "-b"},
		searchKeys: []string{"-ab", "-b"},
	},
	"-b": {
		aliases:    []string{"-b:v", "-vb", "-b:a", "-ab"},
		searchKeys: []string{"-b"},
	},
	"-vframes": {
		canonical:  "-frames:v",
		aliases:    []string{"-frames:v"},
		searchKeys: []string{"-vframes", "-frames"},
	},
	"-aframes": {
		canonical:  "-frames:a",
		aliases:    []string{"-frames:a"},
		searchKeys: []string{"-aframes", "-frames"},
	},
	"-dframes": {
		canonical:  "-frames:d",
		aliases:    []string{"-frames:d"},
		searchKeys: []string{"-dframes", "-frames"},
	},
	"-frames": {
		aliases:    []string{"-vframes", "-aframes", "-dframes"},
		searchKeys: []string{"-frames"},
	},
	"-qscale": {
		aliases:    []string{"-q"},
		searchKeys: []string{"-qscale", "-q"},
	},
	"-q": {
		aliases:    []string{"-qscale"},
		searchKeys: []string{"-q", "-qscale"},
	},
	"-v": {
		aliases:    []string{"-loglevel"},
		searchKeys: []string{"-v", "-loglevel"},
	},
	"-loglevel": {
		aliases:    []string{"-v"},
		searchKeys: []string{"-loglevel", "-v"},
	},
	"-L": {
		aliases:    []string{"-license"},
		searchKeys: []string{"-L", "-license"},
	},
	"-license": {
		aliases:    []string{"-L"},
		searchKeys: []string{"-license", "-L"},
	},
	"-ch_layout": {
		aliases:    []string{"-channel_layout"},
		searchKeys: []string{"-ch_layout", "-channel_layout"},
	},
	"-channel_layout": {
		aliases:    []string{"-ch_layout"},
		searchKeys: []string{"-channel_layout", "-ch_layout"},
	},
	"-re": {
		aliases:    []string{"-readrate"},
		searchKeys: []string{"-re", "-readrate"},
	},
	"-h": {
		aliases:    []string{"-?", "-help", "--help"},
		searchKeys: []string{"-h", "-?", "-help", "--help"},
	},
	"-?": {
		aliases:    []string{"-h", "-help", "--help"},
		searchKeys: []string{"-?", "-h", "-help", "--help"},
	},
	"-help": {
		aliases:    []string{"-h", "-?", "--help"},
		searchKeys: []string{"-help", "--help", "-h"},
	},
	"--help": {
		aliases:    []string{"-h", "-?", "-help"},
		searchKeys: []string{"--help", "-help", "-h"},
	},
}

func applyCommonArgAliases(q *CommonArgQuery) {
	if q == nil {
		return
	}
	// Stream-specific shorthands derived from base + :spec first.
	switch q.BaseFlag {
	case "-c", "-codec":
		other := "-codec"
		if q.BaseFlag == "-codec" {
			other = "-c"
		}
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, other+":v", "-vcodec")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, other+":a", "-acodec")
		case "s":
			q.Aliases = appendUniqueStr(q.Aliases, other+":s", "-scodec")
		case "d":
			q.Aliases = appendUniqueStr(q.Aliases, other+":d", "-dcodec")
		default:
			if q.StreamSpecifier == "" {
				q.Aliases = appendUniqueStr(q.Aliases, other, "-vcodec", "-acodec", "-scodec", "-dcodec")
			} else {
				q.Aliases = appendUniqueStr(q.Aliases, other+":"+q.StreamSpecifier)
			}
		}
		q.SearchKeys = appendUniqueStr(q.SearchKeys, q.BaseFlag, other)
		return
	case "-filter":
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, "-vf")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-filter", "-vf")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, "-af")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-filter", "-af")
		default:
			if q.StreamSpecifier == "" {
				q.Aliases = appendUniqueStr(q.Aliases, "-vf", "-af")
			}
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-filter")
		}
		return
	case "-b":
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, "-vb")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-b")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, "-ab")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-b", "-ab")
		default:
			q.Aliases = appendUniqueStr(q.Aliases, "-b:v", "-vb", "-b:a", "-ab")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-b")
		}
		return
	case "-frames":
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, "-vframes")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-frames", "-vframes")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, "-aframes")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-frames", "-aframes")
		case "d":
			q.Aliases = appendUniqueStr(q.Aliases, "-dframes")
			q.SearchKeys = appendUniqueStr(q.Aliases, "-dframes")
		default:
			q.Aliases = appendUniqueStr(q.Aliases, "-vframes", "-aframes", "-dframes")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-frames")
		}
		return
	}

	if spec, ok := commonArgAliasTable[q.Flag]; ok {
		q.Aliases = appendUniqueStr(q.Aliases, spec.aliases...)
		q.SearchKeys = appendUniqueStr(q.SearchKeys, spec.searchKeys...)
		return
	}
	if spec, ok := commonArgAliasTable[q.BaseFlag]; ok {
		q.Aliases = appendUniqueStr(q.Aliases, spec.aliases...)
		q.SearchKeys = appendUniqueStr(q.SearchKeys, spec.searchKeys...)
	}
}
