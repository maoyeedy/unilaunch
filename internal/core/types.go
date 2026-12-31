package core

import (
	"strings"
	"time"
)

// Project is one Unity Hub project entry as reported by the unity CLI.
type Project struct {
	Title                       string `json:"title"`
	Path                        string `json:"path"`
	Version                     string `json:"version"`
	Architecture                string `json:"architecture"`
	Changeset                   string `json:"changeset"`
	LastModified                *int64 `json:"lastModified"`
	IsFavorite                  bool   `json:"isFavorite"`
	Missing                     bool   `json:"missing"`
	RenderPipeline              string `json:"renderPipeline"`
	BuildTarget                 string `json:"buildTarget"`
	VcsProvider                 string `json:"vcsProvider"`
	OrganizationName            string `json:"organizationName"`
	RepositoryName              string `json:"repositoryName"`
	ProjectPathInsideRepository string `json:"projectPathInsideRepository"`
	Running                     bool   `json:"-"`
	RunningPID                  int    `json:"-"`
	EditorInstalled             bool   `json:"-"`
	HasSolution                 bool   `json:"-"`

	displayTitle string
	searchKey    string
}

func displayTitleFrom(title, path string) string {
	if strings.TrimSpace(title) != "" {
		return title
	}
	trimmed := strings.TrimRight(path, "/\\")
	if trimmed == "" {
		return ""
	}
	if i := strings.LastIndexAny(trimmed, "/\\"); i >= 0 {
		return trimmed[i+1:]
	}
	return trimmed
}

// DisplayTitle returns the project title or the base name of its path when blank.
func (p Project) DisplayTitle() string {
	if p.displayTitle != "" {
		return p.displayTitle
	}
	return displayTitleFrom(p.Title, p.Path)
}

func buildSearchKey(p Project) string {
	return strings.ToLower(p.DisplayTitle()) + "\x00" +
		strings.ToLower(p.Version) + "\x00" +
		strings.ToLower(p.Path) + "\x00" +
		strings.ToLower(p.RenderPipeline) + "\x00" +
		strings.ToLower(p.RepositoryName)
}

func normalizeProject(p Project) Project {
	p.displayTitle = displayTitleFrom(p.Title, p.Path)
	p.searchKey = buildSearchKey(p)
	return p
}

// Editor is one installed Unity editor entry as reported by the unity CLI.
type Editor struct {
	Version      string   `json:"version"`
	Alias        string   `json:"alias"`
	Architecture string   `json:"architecture"`
	Installed    bool     `json:"installed"`
	Location     string   `json:"location"`
	Modules      string   `json:"modules"`
	ModuleNames  []string `json:"moduleNames"`
	IsDefault    bool     `json:"default"`
	Running      bool     `json:"-"`
}

// RunningEditor is one running Unity editor instance.
type RunningEditor struct {
	ProjectPath string `json:"projectPath"`
	Version     string `json:"version"`
	PID         *int   `json:"pid"`
	State       string `json:"state"`
}

// Snapshot is one complete workspace load including per-call errors.
type Snapshot struct {
	Projects    []Project
	Editors     []Editor
	Running     []RunningEditor
	ProjectsErr error
	EditorsErr  error
	RunningErr  error
	LoadedAt    time.Time
}

// Correlate recomputes derived running and editor-installed fields.
func (s *Snapshot) Correlate() {
	for i := range s.Projects {
		s.Projects[i].Running = false
		s.Projects[i].RunningPID = 0
		s.Projects[i].EditorInstalled = false
	}
	for i := range s.Editors {
		s.Editors[i].Running = false
	}

	byPath := make(map[string]RunningEditor, len(s.Running))
	runningVersions := make(map[string]struct{}, len(s.Running))
	for _, r := range s.Running {
		if key := NormalizePathKey(r.ProjectPath); key != "" {
			byPath[key] = r
		}
		if strings.TrimSpace(r.Version) != "" {
			runningVersions[strings.ToLower(r.Version)] = struct{}{}
		}
	}

	installed := make(map[string]struct{}, len(s.Editors))
	for _, e := range s.Editors {
		if strings.TrimSpace(e.Version) != "" {
			installed[strings.ToLower(e.Version)] = struct{}{}
		}
	}

	for i := range s.Projects {
		p := &s.Projects[i]
		if key := NormalizePathKey(p.Path); key != "" {
			if r, ok := byPath[key]; ok {
				p.Running = true
				if r.PID != nil {
					p.RunningPID = *r.PID
				}
			}
		}
		if strings.TrimSpace(p.Version) != "" {
			if _, ok := installed[strings.ToLower(p.Version)]; ok {
				p.EditorInstalled = true
			}
		}
	}

	for i := range s.Editors {
		e := &s.Editors[i]
		if strings.TrimSpace(e.Version) == "" {
			continue
		}
		if _, ok := runningVersions[strings.ToLower(e.Version)]; ok {
			e.Running = true
		}
	}
}

// EditorsLoaded reports whether the editor list request succeeded.
func (s Snapshot) EditorsLoaded() bool { return s.EditorsErr == nil }

// ProjectsLoaded reports whether the project list request succeeded.
func (s Snapshot) ProjectsLoaded() bool { return s.ProjectsErr == nil }

// RunningLoaded reports whether the running editor request succeeded.
func (s Snapshot) RunningLoaded() bool { return s.RunningErr == nil }

// EditorInstalled reports whether version matches any listed editor version.
func (s Snapshot) EditorInstalled(version string) bool {
	if strings.TrimSpace(version) == "" {
		return false
	}
	needle := strings.ToLower(version)
	for _, e := range s.Editors {
		if strings.TrimSpace(e.Version) != "" && strings.ToLower(e.Version) == needle {
			return true
		}
	}
	return false
}

// EditorMissing reports whether the project's editor version is known not to be
// installed.
func (s Snapshot) EditorMissing(p Project) bool {
	return !p.Missing && p.Version != "" && s.EditorsLoaded() && !p.EditorInstalled
}

// InstallURL is the Unity Hub link that installs the project's editor version,
// or empty when the project does not say enough to build one.
func (p Project) InstallURL() string {
	safe := func(s, extra string) bool {
		for _, c := range s {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune(extra, c) {
				return false
			}
		}
		return s != ""
	}
	if !safe(p.Version, ".-_") || !safe(p.Changeset, "") {
		return ""
	}
	return "unityhub://" + p.Version + "/" + p.Changeset
}
