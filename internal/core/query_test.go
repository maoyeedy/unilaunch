package core

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func i64(v int64) *int64 { return &v }

func TestNormalizePathKey(t *testing.T) {
	t.Parallel()
	lower := func(s string) string {
		if runtime.GOOS == "windows" {
			return strings.ToLower(s)
		}
		return s
	}
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{`C:\Games\P\`, lower("C:/Games/P")},
		{"C:/Games/P", lower("C:/Games/P")},
		{" /a/b/ ", lower("/a/b")},
		{"/", ""},
		{`a\b`, lower("a/b")},
		{"//a//b//", lower("//a//b")},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			if got := NormalizePathKey(tt.in); got != tt.want {
				t.Fatalf("NormalizePathKey(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func filterTestProjects() []Project {
	return []Project{
		{Title: "Alpha", Path: `C:\Alpha`, Version: "6000.3.27f1"},
		{Title: "beta", Path: `C:\beta`, Version: "2022.3.1f1", RenderPipeline: "URP", RepositoryName: "my-repo"},
		{Title: "Gamma", Path: `C:\Gamma`, Version: "7000.0.0b1", RepositoryName: "my-repo"},
		{Title: "alpha", Path: "/lower", Version: "6000.3.27f1"},
	}
}

func TestFilterSmartCase(t *testing.T) {
	t.Parallel()
	projects := filterTestProjects()
	for i := range projects {
		projects[i] = normalizeProject(projects[i])
	}
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"empty", "", []string{"Alpha", "beta", "Gamma", "alpha"}},
		{"whitespace", "   ", []string{"Alpha", "beta", "Gamma", "alpha"}},
		{"lower alpha", "alpha", []string{"Alpha", "alpha"}},
		{"upper Alpha", "Alpha", []string{"Alpha"}},
		{"all caps ALPHA", "ALPHA", nil},
		{"upper Beta", "Beta", nil},
		{"version digits", "6000.3", []string{"Alpha", "alpha"}},
		{"version lower case", "7000.0.0b1", []string{"Gamma"}},
		{"version upper case", "7000.0.0B1", nil},
		{"pipeline lower", "urp", []string{"beta"}},
		{"pipeline upper", "URP", []string{"beta"}},
		{"repo lower", "my-repo", []string{"beta", "Gamma"}},
		{"repo upper", "My-Repo", nil},
		{"path lower", `c:\beta`, []string{"beta"}},
		{"path case sensitive", `C:\Beta`, nil},
		{"trimmed query", "  beta  ", []string{"beta"}},
		{"no match", "zzz", nil},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Filter(projects, tt.query)
			titles := make([]string, len(got))
			for i, p := range got {
				titles[i] = p.DisplayTitle()
			}
			if len(titles) == 0 {
				titles = nil
			}
			if !reflect.DeepEqual(titles, tt.want) {
				t.Fatalf("Filter(%q) titles = %v, want %v", tt.query, titles, tt.want)
			}
		})
	}
}

func TestFilterReturnsCopyForBlankQuery(t *testing.T) {
	t.Parallel()
	projects := []Project{{Title: "A"}, {Title: "B"}}
	out := Filter(projects, "  ")
	if len(out) != 2 {
		t.Fatalf("len(out) = %d", len(out))
	}
	out[0].Title = "Changed"
	if projects[0].Title != "A" {
		t.Fatalf("Filter aliased input slice: %+v", projects)
	}
	if got := Filter(nil, ""); len(got) != 0 {
		t.Fatalf("Filter(nil) = %#v", got)
	}
}

func TestFilterLiteralFallbackAndBoundaries(t *testing.T) {
	t.Parallel()
	projects := []Project{
		{Path: "/x/MyProj"},
		{Title: "ab", Path: "cd", Version: "ef"},
	}
	if got := Filter(projects, "myproj"); len(got) != 1 || got[0].Path != "/x/MyProj" {
		t.Fatalf("path fallback filter = %+v", got)
	}
	if got := Filter(projects, "MyProj"); len(got) != 1 {
		t.Fatalf("case-sensitive path filter = %+v", got)
	}
	if got := Filter(projects, "MYPROJ"); len(got) != 0 {
		t.Fatalf("case-sensitive uppercase path filter = %+v", got)
	}
	if got := Filter(projects, "abc"); len(got) != 0 {
		t.Fatalf("cross-field match leaked: %+v", got)
	}
	if got := Filter(projects, "ab\x00"); len(got) != 0 {
		t.Fatalf("NUL query matched separator: %+v", got)
	}
	if got := Filter(projects, "cd"); len(got) != 1 || got[0].Title != "ab" {
		t.Fatalf("path field match = %+v", got)
	}
}

func TestFilterIndicesReuse(t *testing.T) {
	t.Parallel()
	projects := filterTestProjects()
	for i := range projects {
		projects[i] = normalizeProject(projects[i])
	}
	dst := make([]int, 0, 8)
	all := FilterIndices(projects, "", dst)
	if !reflect.DeepEqual(all, []int{0, 1, 2, 3}) {
		t.Fatalf("all indices = %v", all)
	}
	backing := &all[0]
	alpha := FilterIndices(projects, "alpha", all)
	if !reflect.DeepEqual(alpha, []int{0, 3}) {
		t.Fatalf("alpha indices = %v", alpha)
	}
	if &alpha[0] != backing {
		t.Fatal("FilterIndices did not reuse destination backing array")
	}
	if got := FilterIndices(projects, "urp", alpha); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("urp indices = %v", got)
	}
	if got := FilterIndices(projects, "zzz", alpha); len(got) != 0 {
		t.Fatalf("no match indices = %v", got)
	}
	// Compare indices and Filter results for several queries.
	for _, q := range []string{"", "alpha", "Alpha", "urp", "my-repo", "7000"} {
		idx := FilterIndices(projects, q, nil)
		filtered := Filter(projects, q)
		if len(idx) != len(filtered) {
			t.Fatalf("query %q: indices %v vs filter %v", q, idx, filtered)
		}
		for k, i := range idx {
			if projects[i].Path != filtered[k].Path {
				t.Fatalf("query %q index %d -> %q, filter -> %q", q, i, projects[i].Path, filtered[k].Path)
			}
		}
	}
	dirty := []int{99, 98, 97}
	got := FilterIndices(projects, "", dirty)
	if !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("reuse dirty dst = %v", got)
	}
}

func TestFilterByModes(t *testing.T) {
	t.Parallel()
	projects := []Project{
		{Title: "Pinned", Path: "1", IsFavorite: true},
		{Title: "Run", Path: "2", Running: true},
		{Title: "Gone", Path: "3", Missing: true},
		{Title: "Pinned Run", Path: "4", IsFavorite: true, Running: true},
		{Title: "Both", Path: "5", IsFavorite: true, Missing: true},
	}
	tests := []struct {
		name  string
		mode  FilterMode
		query string
		want  []string
	}{
		{"all", FilterAll, "", []string{"Pinned", "Run", "Gone", "Pinned Run", "Both"}},
		{"all query", FilterAll, "run", []string{"Run", "Pinned Run"}},
		{"pinned", FilterPinned, "", []string{"Pinned", "Pinned Run", "Both"}},
		{"pinned query", FilterPinned, "both", []string{"Both"}},
		{"running", FilterRunning, "", []string{"Run", "Pinned Run"}},
		{"running query", FilterRunning, "pinned", []string{"Pinned Run"}},
		{"missing", FilterMissing, "", []string{"Gone", "Both"}},
		{"missing query", FilterMissing, "gone", []string{"Gone"}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := FilterBy(projects, tt.query, tt.mode)
			titles := make([]string, len(got))
			for i, p := range got {
				titles[i] = p.Title
			}
			if len(titles) == 0 {
				titles = nil
			}
			if !reflect.DeepEqual(titles, tt.want) {
				t.Fatalf("FilterBy(%v, %q) = %v, want %v", tt.mode, tt.query, titles, tt.want)
			}
		})
	}
}

func TestSortDefault(t *testing.T) {
	t.Parallel()
	input := []Project{
		{Title: "Zeta", Path: "p1", LastModified: i64(100)},
		{Title: "Beta", Path: "p2", LastModified: nil},
		{Title: "Alpha", Path: "p3", LastModified: nil},
		{Title: "Newer", Path: "p4", LastModified: i64(200)},
		{Title: "FavOld", Path: "p5", LastModified: i64(10), IsFavorite: true},
		{Title: "FavNew", Path: "p6", LastModified: i64(50), IsFavorite: true},
	}
	Sort(input)
	got := make([]string, len(input))
	for i, p := range input {
		got[i] = p.Title
	}
	want := []string{"FavNew", "FavOld", "Newer", "Zeta", "Alpha", "Beta"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Sort titles = %v, want %v", got, want)
	}

	tie := []Project{
		{Title: "Same", Path: "b"},
		{Title: "same", Path: "a"},
		{Title: "Same", Path: "c"},
	}
	Sort(tie)
	gotPaths := []string{tie[0].Path, tie[1].Path, tie[2].Path}
	if !reflect.DeepEqual(gotPaths, []string{"a", "b", "c"}) {
		t.Fatalf("Sort path tiebreak = %v, want [a b c]", gotPaths)
	}
}

func sortTestProjects() []Project {
	return []Project{
		{Title: "Alpha", Path: "pA", Version: "6000.3.27f1", RenderPipeline: "HDRP", IsFavorite: false, LastModified: i64(100), Running: false},
		{Title: "beta", Path: "pB", Version: "2022.3.1f1", RenderPipeline: "URP", IsFavorite: true, LastModified: i64(200), Running: true},
		{Title: "Gamma", Path: "pC", Version: "6000.3.27f1", RenderPipeline: "Unknown", IsFavorite: false, LastModified: nil, Running: false},
		{Title: "alpha", Path: "pD", Version: "6000.3.27f1", RenderPipeline: "", IsFavorite: false, LastModified: i64(100), Running: false},
		{Title: "Fav", Path: "pF", Version: "5000.0.0f1", RenderPipeline: "SRP", IsFavorite: true, LastModified: i64(50), Running: false},
	}
}

func TestSortByAllColumns(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		col  SortColumn
		desc bool
		want []string
	}{
		{"title asc", SortTitle, false, []string{"pA", "pD", "pB", "pF", "pC"}},
		{"title desc", SortTitle, true, []string{"pC", "pF", "pB", "pA", "pD"}},
		{"version asc", SortVersion, false, []string{"pB", "pF", "pA", "pD", "pC"}},
		{"version desc", SortVersion, true, []string{"pA", "pD", "pC", "pF", "pB"}},
		{"pipeline asc", SortPipeline, false, []string{"pD", "pC", "pA", "pF", "pB"}},
		{"pipeline desc", SortPipeline, true, []string{"pB", "pF", "pA", "pD", "pC"}},
		{"recent desc", SortRecent, true, []string{"pB", "pF", "pA", "pD", "pC"}},
		{"recent asc", SortRecent, false, []string{"pF", "pA", "pD", "pB", "pC"}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			all := sortTestProjects()
			byValues := make([]Project, len(all))
			copy(byValues, all)
			SortBy(byValues, tt.col, tt.desc)
			gotValues := make([]string, len(byValues))
			for i, p := range byValues {
				gotValues[i] = p.Path
			}
			if !reflect.DeepEqual(gotValues, tt.want) {
				t.Fatalf("SortBy(%v, %v) paths = %v, want %v", tt.col, tt.desc, gotValues, tt.want)
			}
			indices := []int{4, 2, 0, 3, 1}
			SortIndices(indices, all, tt.col, tt.desc)
			gotIndices := make([]string, len(indices))
			for i, idx := range indices {
				gotIndices[i] = all[idx].Path
			}
			if !reflect.DeepEqual(gotIndices, tt.want) {
				t.Fatalf("SortIndices(%v, %v) paths = %v, want %v", tt.col, tt.desc, gotIndices, tt.want)
			}
		})
	}
}

func TestResolveSelectionIndex(t *testing.T) {
	t.Parallel()
	list := []Project{
		{Title: "A", Path: "pA"},
		{Title: "B", Path: "pB"},
		{Title: "C", Path: "pC"},
	}
	tests := []struct {
		name     string
		projects []Project
		path     string
		previous int
		want     int
	}{
		{"path found", list, "pC", 0, 2},
		{"path missing clamps", list, "deleted", 1, 1},
		{"path missing clamps high", list, "deleted", 9, 2},
		{"empty path negative", list, "", -5, 0},
		{"empty list", nil, "pA", 0, -1},
		{"exact path with negative previous", list, "pA", -3, 0},
		{"beyond end", list, "", 9, 2},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ResolveSelectionIndex(tt.projects, tt.path, tt.previous); got != tt.want {
				t.Fatalf("ResolveSelectionIndex = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPick(t *testing.T) {
	t.Parallel()
	list := []Project{
		normalizeProject(Project{Title: "Kart", Path: "/work/Kart"}),
		normalizeProject(Project{Title: "Kart Old", Path: "/work/Kart Old"}),
		normalizeProject(Project{Title: "Maze", Path: "/work/kart-jam/Maze"}),
		normalizeProject(Project{Title: "Space", Path: "/games/Space"}),
	}
	for query, want := range map[string]string{
		"":         "",
		"kart":     "Kart",
		"KART":     "Kart",
		" kart ":   "Kart",
		"kart old": "Kart Old",
		"maze":     "Maze", // exact title wins even when another path contains it
		"old":      "",     // part of a title only
		"kar":      "",     // part of two titles
		"jam":      "",     // part of a path only
		"/work":    "",
		"nothing":  "",
	} {
		got, ok := Pick(list, query)
		if ok != (want != "") || ok && got.Title != want {
			t.Errorf("Pick(%q) = %q, %v; want %q", query, got.Title, ok, want)
		}
	}
}

func TestInstallURL(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ version, changeset, want string }{
		{"6000.0.1f1", "7f159b6136da", "unityhub://6000.0.1f1/7f159b6136da"},
		{"6000.0.1f1", "", ""},
		{"", "7f159b6136da", ""},
		{"6000.0.1f1/x", "7f159b6136da", ""},
		{"6000.0.1f1", "a b", ""},
	} {
		if got := (Project{Version: tc.version, Changeset: tc.changeset}).InstallURL(); got != tc.want {
			t.Errorf("InstallURL(%q, %q) = %q, want %q", tc.version, tc.changeset, got, tc.want)
		}
	}
}

func TestFilterByNameIgnoresPathsAndOtherFields(t *testing.T) {
	t.Parallel()
	projects := []Project{
		{Title: "theta", Path: "C:/Users/me/UnityProjects/theta"},
		{Title: "unity", Path: "E:/thesis/workspaces/unity", RepositoryName: "thesis"},
		{Title: "plain-track", Path: "E:/thesis/workspaces/plain-track", RepositoryName: "thesis"},
	}
	got := FilterByName(projects, "the")
	if len(got) != 1 || got[0].Title != "theta" {
		t.Fatalf("FilterByName(the) = %+v, want only theta", got)
	}
}
