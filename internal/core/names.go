package core

import "strings"

// PipelineName returns the render pipeline as the Unity editor spells it, or
// "" when it is not known.
func PipelineName(pipeline string) string {
	switch strings.ToUpper(strings.TrimSpace(pipeline)) {
	case "", "UNKNOWN":
		return ""
	case "BUILT_IN", "BUILTIN":
		return "Built-in"
	}
	return pipeline
}

// PlatformName returns the build target as Unity Hub spells it. The words come
// from Hub itself: `just hub words`.
func PlatformName(target string) string {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "standalonewindows64":
		return "Windows 64-bit"
	case "standalonewindows":
		return "Windows (32-bit)"
	case "standaloneosx":
		return "macOS"
	case "standalonelinux64":
		return "Linux"
	case "embeddedlinux":
		return "Embedded Linux"
	case "iphone", "ios":
		return "iOS"
	case "visionos":
		return "visionOS"
	case "webgl":
		return "Web"
	case "wsaplayer":
		return "Universal Windows Platform"
	case "gamecorexboxseries":
		return "Game Core - Xbox Series"
	case "gamecorexboxone":
		return "Game Core - Xbox One"
	case "switch2":
		return "Switch 2"
	}
	return target
}

// ModuleNames lists an editor's modules with the same platform names.
func ModuleNames(e Editor) string {
	names := e.ModuleNames
	if len(names) == 0 {
		names = strings.Split(e.Modules, ",")
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = PlatformName(strings.TrimSpace(n))
	}
	return strings.Join(out, ", ")
}

// EditorName is the name Hub gives an editor: "Unity 6.3 (6000.3.27f1)".
func EditorName(e Editor) string {
	full := e.Alias
	if full == "" {
		full = e.Version
	}
	if parts := strings.SplitN(full, ".", 3); len(parts) == 3 {
		return "Unity " + parts[0] + "." + parts[1] + " (" + e.Version + ")"
	}
	return "Unity " + e.Version
}
