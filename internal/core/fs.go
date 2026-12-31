package core

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maoyeedy/unilaunch/internal/text"
)

// ProjectVersion reads ProjectSettings/ProjectVersion.txt in projectDir.
func ProjectVersion(projectDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(projectDir, "ProjectSettings", "ProjectVersion.txt"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "m_EditorVersion:") {
			rest := strings.TrimPrefix(line, "m_EditorVersion:")
			return text.Sanitize(strings.TrimSpace(rest)), true
		}
	}
	return "", true
}

// IsUnityProject reports whether dir contains ProjectSettings/ProjectVersion.txt.
func IsUnityProject(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "ProjectSettings", "ProjectVersion.txt"))
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// FindSolutionFile returns the first top-level .slnx or .sln file in projectDir.
func FindSolutionFile(projectDir string) string {
	if strings.TrimSpace(projectDir) == "" {
		return ""
	}
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		return ""
	}
	findFirst := func(ext string) string {
		names := make([]string, 0)
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.EqualFold(filepath.Ext(name), ext) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return ""
		}
		sort.Slice(names, func(i, j int) bool {
			li := strings.ToLower(names[i])
			lj := strings.ToLower(names[j])
			if li != lj {
				return li < lj
			}
			return names[i] < names[j]
		})
		return filepath.Join(projectDir, names[0])
	}
	if found := findFirst(".slnx"); found != "" {
		return found
	}
	return findFirst(".sln")
}

// Subfolder is one direct subdirectory entry shown in the add-project dialog.
type Subfolder struct {
	Name    string
	Path    string
	IsUnity bool
}

// ListSubfolders lists direct non-dot subdirectories of dir sorted case-insensitively.
func ListSubfolders(dir string) (string, []Subfolder) {
	entries := make([]Subfolder, 0)
	if strings.TrimSpace(dir) == "" {
		return "", entries
	}
	clean := filepath.Clean(dir)
	parent := filepath.Dir(clean)
	if parent == clean {
		parent = ""
	}
	dirEntries, err := os.ReadDir(clean)
	if err != nil {
		return parent, entries
	}
	for _, entry := range dirEntries {
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(clean, name)
		info, err := os.Stat(fullPath)
		if err != nil || !info.IsDir() {
			continue
		}
		entries = append(entries, Subfolder{
			Name:    name,
			Path:    fullPath,
			IsUnity: IsUnityProject(fullPath),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		li := strings.ToLower(entries[i].Name)
		lj := strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})
	return parent, entries
}
