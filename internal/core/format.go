package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/maoyeedy/unilaunch/internal/text"
)

const (
	minUnixMillis = -62135596800000
	maxUnixMillis = 253402300799999
)

// FormatPlain renders one pipe-separated line per project.
func FormatPlain(projects []Project) string {
	var b strings.Builder
	for _, p := range projects {
		status := "OK"
		if p.Missing {
			status = "MISSING"
		} else if p.IsFavorite {
			status = "FAVORITE"
		}
		version := p.Version
		if strings.TrimSpace(version) == "" {
			version = "unknown"
		}
		b.WriteString(text.Sanitize(p.DisplayTitle()))
		b.WriteString(" | ")
		b.WriteString(text.Sanitize(version))
		b.WriteString(" | ")
		b.WriteString(status)
		b.WriteString(" | ")
		b.WriteString(text.Sanitize(p.Path))
		b.WriteByte('\n')
	}
	return b.String()
}

// FormatJSON renders projects as a pretty 2-space indented JSON array.
func FormatJSON(projects []Project) ([]byte, error) {
	if projects == nil {
		projects = []Project{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(projects); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

// FormatRelativeTime formats epochMs relative to now in the largest whole unit.
func FormatRelativeTime(epochMs *int64, now time.Time) string {
	if epochMs == nil {
		return ""
	}
	v := *epochMs
	if v < minUnixMillis || v > maxUnixMillis {
		return ""
	}
	deltaMs := now.UnixMilli() - v
	if deltaMs < 60000 {
		return "just now"
	}
	if deltaMs < 3600000 {
		return fmt.Sprintf("%dm ago", deltaMs/60000)
	}
	if deltaMs < 86400000 {
		return fmt.Sprintf("%dh ago", deltaMs/3600000)
	}
	days := deltaMs / 86400000
	switch {
	case days < 31:
		return fmt.Sprintf("%dd ago", days)
	case days < 365:
		return fmt.Sprintf("%dmo ago", days/30)
	}
	return fmt.Sprintf("%dy ago", days/365)
}
