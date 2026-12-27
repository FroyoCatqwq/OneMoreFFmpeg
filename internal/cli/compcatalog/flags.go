package compcatalog

// FlagsForCommand returns completion candidates for the `--flags` filter
// option tailored to the active capabilities subcommand.
func FlagsForCommand(cmdName string) [][2]string {
	switch cmdName {
	case "filters":
		return [][2]string{
			{"Video", "video filters (I/O includes Video)"},
			{"Audio", "audio filters (I/O includes Audio)"},
			{"Hardware", "hardware-accelerated filters (_cuda, _vaapi, _vulkan, _opencl, hwupload, ...)"},
			{"Software", "CPU/software filters"},
			{"Source", "source filters (|->V, |->A)"},
			{"Sink", "sink filters (V->|, A->|)"},
			{"Dynamic", "dynamic I/O filters (N)"},
			{"V->V", "video-to-video filters"},
			{"A->A", "audio-to-audio filters"},
			{"Timeline", "filters with timeline editing support (T)"},
			{"Slice", "filters with slice threading (S)"},
			{"Command", "filters supporting runtime commands (C)"},
			{"Video,Timeline", "video filters with timeline support"},
			{"Video,Hardware", "hardware-accelerated video filters"},
		}
	case "pix-fmts", "pixel-formats", "pixel_formats":
		return [][2]string{
			{"I", "supported input pixel formats"},
			{"O", "supported output pixel formats"},
			{"IO", "supported input and output pixel formats"},
			{"H", "hardware accelerated pixel formats"},
			{"hardware", "hardware accelerated pixel formats"},
			{"8-8-8", "3-component 8-bit pixel formats (e.g. yuv420p, rgb24)"},
			{"10-10-10", "3-component 10-bit pixel formats (e.g. yuv420p10le, p010le)"},
			{"8-8-8-8", "4-component 8-bit pixel formats (e.g. rgba, yuva420p)"},
			{"10bit", "pixel formats with 10-bit components"},
			{"I,O,8-8-8", "input+output 8-8-8 pixel formats"},
		}
	case "encoders", "decoders":
		return [][2]string{
			{"Video", "video encoders/decoders"},
			{"Audio", "audio encoders/decoders"},
			{"Subtitle", "subtitle encoders/decoders"},
			{"Hardware", "hardware-accelerated encoders/decoders (NVENC, QSV, AMF, VAAPI, VideoToolbox, Vulkan, ...)"},
			{"Software", "CPU/software encoders/decoders"},
			{"Frame", "frame-level multithreading (F)"},
			{"Slice", "slice-level multithreading (S)"},
			{"Experimental", "experimental codecs (X)"},
			{"Video,Hardware", "hardware-accelerated video encoders/decoders"},
			{"Video,Software", "CPU/software video encoders/decoders"},
			{"Video,Frame", "video codecs with frame-level multithreading"},
		}
	case "codecs":
		return [][2]string{
			{"Encoding", "codecs with encoding support (E)"},
			{"Decoding", "codecs with decoding support (D)"},
			{"Video", "video codecs (V)"},
			{"Audio", "audio codecs (A)"},
			{"Subtitle", "subtitle codecs (S)"},
			{"Lossy", "lossy compression (L)"},
			{"Lossless", "lossless compression (S)"},
			{"Encoding,Video,Lossless", "lossless video encoders"},
		}
	case "formats", "muxers", "demuxers", "devices":
		return [][2]string{
			{"Muxing", "muxing supported (E)"},
			{"Demuxing", "demuxing supported (D)"},
			{"DE", "both demuxing and muxing supported"},
			{"Device", "capture/playback device (d)"},
		}
	case "protocols":
		return [][2]string{
			{"Input", "input protocols (I)"},
			{"Output", "output protocols (O)"},
			{"IO", "input and output protocols"},
		}
	case "sample-fmts", "sample-formats", "sample_formats":
		return [][2]string{
			{"planar", "planar sample formats (s16p, fltp, ...)"},
			{"interleaved", "interleaved sample formats (s16, flt, ...)"},
			{"float", "32-bit IEEE float sample formats"},
			{"signed", "signed integer sample formats"},
			{"unsigned", "unsigned integer sample formats"},
			{"16bit", "16-bit sample formats"},
			{"32bit", "32-bit sample formats"},
		}
	case "layouts", "channel-layouts", "channel_layouts":
		return [][2]string{
			{"LFE", "layouts containing LFE subwoofer channel"},
			{"2ch", "2-channel layouts"},
			{"6ch", "6-channel (5.1) layouts"},
			{"8ch", "8-channel (7.1) layouts"},
		}
	default:
		return [][2]string{
			{"Video", "video capability entries"},
			{"Audio", "audio capability entries"},
			{"hardware", "hardware accelerated entries"},
			{"Timeline", "timeline-capable filters"},
			{"8-8-8", "8-8-8 bit-depth pixel formats"},
		}
	}
}
