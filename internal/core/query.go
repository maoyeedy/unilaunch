package core

import (
	"runtime"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SortColumn identifies a project sort column.
type SortColumn int

// Supported project sort columns.
const (
	SortRecent SortColumn = iota
	SortTitle
	SortVersion
	SortPipeline
)

// FilterMode identifies a project filter scope.
type FilterMode int

// Supported project filter scopes.
const (
	FilterAll FilterMode = iota
	FilterPinned
	FilterRunning
	FilterMissing
)

// NormalizePathKey canonicalizes a path for comparison and running correlation.
func NormalizePathKey(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	normalized := strings.TrimSpace(path)
	normalized = strings.ReplaceAll(normalized, "\\", "/")
	normalized = strings.TrimRight(normalized, "/")
	if runtime.GOOS == "windows" {
		normalized = strings.ToLower(normalized)
	}
	return normalized
}

func hasUpper(s string) bool {
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

func projectMatches(p *Project, trimmed string, caseSensitive bool, folded string) bool {
	if caseSensitive {
		return strings.Contains(p.DisplayTitle(), trimmed) ||
			strings.Contains(p.Version, trimmed) ||
			strings.Contains(p.Path, trimmed) ||
			strings.Contains(p.RenderPipeline, trimmed) ||
			strings.Contains(p.RepositoryName, trimmed)
	}
	if strings.IndexByte(folded, 0) >= 0 {
		return strings.Contains(strings.ToLower(p.DisplayTitle()), folded) ||
			strings.Contains(strings.ToLower(p.Version), folded) ||
			strings.Contains(strings.ToLower(p.Path), folded) ||
			strings.Contains(strings.ToLower(p.RenderPipeline), folded) ||
			strings.Contains(strings.ToLower(p.RepositoryName), folded)
	}
	key := p.searchKey
	if key == "" {
		key = buildSearchKey(*p)
	}
	return strings.Contains(key, folded)
}

// Filter returns projects matching query with smart-case matching.
func Filter(projects []Project, query string) []Project {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		out := make([]Project, len(projects))
		copy(out, projects)
		return out
	}
	caseSensitive := hasUpper(trimmed)
	folded := ""
	if !caseSensitive {
		folded = strings.ToLower(trimmed)
	}
	out := make([]Project, 0)
	for i := range projects {
		if projectMatches(&projects[i], trimmed, caseSensitive, folded) {
			out = append(out, projects[i])
		}
	}
	return out
}

// FilterIndices appends indices of projects matching query into dst[:0].
func FilterIndices(all []Project, query string, dst []int) []int {
	out := dst[:0]
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		for i := range all {
			out = append(out, i)
		}
		return out
	}
	caseSensitive := hasUpper(trimmed)
	folded := ""
	if !caseSensitive {
		folded = strings.ToLower(trimmed)
	}
	for i := range all {
		if projectMatches(&all[i], trimmed, caseSensitive, folded) {
			out = append(out, i)
		}
	}
	return out
}

// FilterBy scopes projects by mode and then applies the query filter.
func FilterBy(projects []Project, query string, mode FilterMode) []Project {
	if mode == FilterAll {
		return Filter(projects, query)
	}
	scoped := make([]Project, 0)
	for _, p := range projects {
		switch mode {
		case FilterPinned:
			if p.IsFavorite {
				scoped = append(scoped, p)
			}
		case FilterRunning:
			if p.Running {
				scoped = append(scoped, p)
			}
		case FilterMissing:
			if p.Missing {
				scoped = append(scoped, p)
			}
		default:
			scoped = append(scoped, p)
		}
	}
	return Filter(scoped, query)
}

func compareFold(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		ra, sa := utf8.DecodeRuneInString(a)
		rb, sb := utf8.DecodeRuneInString(b)
		la, lb := unicode.ToLower(ra), unicode.ToLower(rb)
		if la < lb {
			return -1
		}
		if la > lb {
			return 1
		}
		a = a[sa:]
		b = b[sb:]
	}
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return -1
	default:
		return 1
	}
}

func compareBoolTrueFirst(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return -1
	}
	return 1
}

func compareLastModifiedDesc(a, b *int64) int {
	if c := compareBoolTrueFirst(a != nil, b != nil); c != 0 {
		return c
	}
	if a == nil || b == nil {
		return 0
	}
	if *a > *b {
		return -1
	}
	if *a < *b {
		return 1
	}
	return 0
}

func normalizePipeline(pipeline string) string {
	if strings.TrimSpace(pipeline) == "" || strings.EqualFold(pipeline, "Unknown") {
		return ""
	}
	return pipeline
}

func compareByColumn(a, b Project, col SortColumn, desc bool) int {
	switch col {
	case SortTitle:
		c := compareFold(a.DisplayTitle(), b.DisplayTitle())
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		if c := compareLastModifiedDesc(a.LastModified, b.LastModified); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	case SortVersion:
		c := compareFold(a.Version, b.Version)
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		if c := compareFold(a.DisplayTitle(), b.DisplayTitle()); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	case SortPipeline:
		c := compareFold(normalizePipeline(a.RenderPipeline), normalizePipeline(b.RenderPipeline))
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		if c := compareFold(a.DisplayTitle(), b.DisplayTitle()); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	default:
		if desc {
			if c := compareBoolTrueFirst(a.Running, b.Running); c != 0 {
				return c
			}
			if c := compareBoolTrueFirst(a.IsFavorite, b.IsFavorite); c != 0 {
				return c
			}
			if c := compareBoolTrueFirst(a.LastModified != nil, b.LastModified != nil); c != 0 {
				return c
			}
			if a.LastModified != nil && b.LastModified != nil {
				if *a.LastModified > *b.LastModified {
					return -1
				}
				if *a.LastModified < *b.LastModified {
					return 1
				}
			}
			if c := compareFold(a.DisplayTitle(), b.DisplayTitle()); c != 0 {
				return c
			}
			return strings.Compare(a.Path, b.Path)
		}
		if c := compareBoolTrueFirst(a.LastModified != nil, b.LastModified != nil); c != 0 {
			return c
		}
		if a.LastModified != nil && b.LastModified != nil {
			if *a.LastModified < *b.LastModified {
				return -1
			}
			if *a.LastModified > *b.LastModified {
				return 1
			}
		}
		if c := compareFold(a.DisplayTitle(), b.DisplayTitle()); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	}
}

// Sort orders projects by favorites, modified date, title and path.
func Sort(projects []Project) {
	sort.Slice(projects, func(i, j int) bool {
		a, b := &projects[i], &projects[j]
		if c := compareBoolTrueFirst(a.IsFavorite, b.IsFavorite); c != 0 {
			return c < 0
		}
		if c := compareLastModifiedDesc(a.LastModified, b.LastModified); c != 0 {
			return c < 0
		}
		if c := compareFold(a.DisplayTitle(), b.DisplayTitle()); c != 0 {
			return c < 0
		}
		return strings.Compare(a.Path, b.Path) < 0
	})
}

// SortBy sorts projects in place by column and direction.
func SortBy(projects []Project, col SortColumn, desc bool) {
	sort.Slice(projects, func(i, j int) bool {
		return compareByColumn(projects[i], projects[j], col, desc) < 0
	})
}

// SortIndices sorts indices in place according to projects in all.
func SortIndices(indices []int, all []Project, col SortColumn, desc bool) {
	sort.Slice(indices, func(i, j int) bool {
		return compareByColumn(all[indices[i]], all[indices[j]], col, desc) < 0
	})
}

// ResolveSelectionIndex picks the next selection index after a list refresh.
func ResolveSelectionIndex(projects []Project, selectedPath string, previous int) int {
	if len(projects) == 0 {
		return -1
	}
	if selectedPath != "" {
		for i := range projects {
			if projects[i].Path == selectedPath {
				return i
			}
		}
	}
	idx := previous
	if idx < 0 {
		idx = 0
	}
	if idx >= len(projects) {
		idx = len(projects) - 1
	}
	return idx
}

// Pick returns the one project query stands for: the only one with that title,
// else the only one whose title contains it, else the only match anywhere.
func Pick(projects []Project, query string) (Project, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return Project{}, false
	}
	matches := Filter(projects, q)
	for _, test := range []func(title string) bool{
		func(title string) bool { return title == q },
		func(title string) bool { return strings.Contains(title, q) },
	} {
		var hit []Project
		for _, p := range matches {
			if test(strings.ToLower(p.DisplayTitle())) {
				hit = append(hit, p)
			}
		}
		if len(hit) > 0 {
			return hit[0], len(hit) == 1
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return Project{}, false
}
