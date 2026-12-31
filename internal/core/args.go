package core

var globalFlags = [...]string{
	"--json",
	"--no-banner",
	"--non-interactive",
	"--no-pager",
	"--no-color",
}

func appendGlobalFlags(args ...string) []string {
	out := make([]string, 0, len(args)+len(globalFlags))
	out = append(out, args...)
	out = append(out, globalFlags[:]...)
	return out
}

// ListProjectsArgs returns argv for listing all Hub projects.
func ListProjectsArgs() []string {
	return appendGlobalFlags("projects", "--all")
}

// OpenProjectArgs returns argv for opening a project in its editor.
func OpenProjectArgs(path string) []string {
	return appendGlobalFlags("open", path)
}

// SetPinnedArgs returns argv for pinning or unpinning a project in Hub.
func SetPinnedArgs(path string, pinned bool) []string {
	verb := "unpin"
	if pinned {
		verb = "pin"
	}
	return appendGlobalFlags("projects", verb, path)
}

// RemoveProjectArgs returns argv for removing a project from Hub.
func RemoveProjectArgs(path string) []string {
	return appendGlobalFlags("projects", "remove", path, "--force")
}

// AddProjectArgs returns argv for adding a project to Hub.
func AddProjectArgs(path string) []string {
	return appendGlobalFlags("projects", "add", path)
}

// CloseProjectArgs returns argv for closing a running project editor.
func CloseProjectArgs(path string) []string {
	return appendGlobalFlags("close", path)
}

// ListEditorsArgs returns argv for listing installed editors.
func ListEditorsArgs() []string {
	return appendGlobalFlags("editors", "-i")
}

// ListRunningEditorsArgs returns argv for listing running editor instances.
func ListRunningEditorsArgs() []string {
	return appendGlobalFlags("editors", "running")
}
