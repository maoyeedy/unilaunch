package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// FindExecutable locates the unity CLI in pathEnv for the given GOOS value.
func FindExecutable(pathEnv, goos string) string {
	if strings.TrimSpace(pathEnv) == "" {
		return ""
	}
	candidates := []string{"unity"}
	primarySep := ":"
	if goos == "windows" {
		candidates = []string{"unity.exe", "unity.cmd", "unity"}
		primarySep = ";"
	}
	seps := []string{primarySep}
	runtimeSep := ":"
	if runtime.GOOS == "windows" {
		runtimeSep = ";"
	}
	if runtimeSep != primarySep {
		seps = append(seps, runtimeSep)
	}
	for _, separator := range seps {
		if found := findExecutableWithSeparator(pathEnv, separator, candidates); found != "" {
			return found
		}
	}
	return ""
}

func splitPathEntries(pathEnv, separator string) []string {
	if separator != ":" || runtime.GOOS != "windows" {
		return strings.Split(pathEnv, separator)
	}
	entries := make([]string, 0)
	start := 0
	for i := start; i < len(pathEnv); i++ {
		if pathEnv[i] != ':' {
			continue
		}
		j := start
		if j < len(pathEnv) && pathEnv[j] == '"' {
			j++
		}
		isDriveColon := i == j+1 && j < len(pathEnv) &&
			((pathEnv[j] >= 'a' && pathEnv[j] <= 'z') || (pathEnv[j] >= 'A' && pathEnv[j] <= 'Z')) &&
			(i+1 == len(pathEnv) || pathEnv[i+1] == '\\' || pathEnv[i+1] == '/')
		if isDriveColon {
			continue
		}
		entries = append(entries, pathEnv[start:i])
		start = i + 1
	}
	entries = append(entries, pathEnv[start:])
	return entries
}

func findExecutableWithSeparator(pathEnv, separator string, candidates []string) string {
	for _, rawDir := range splitPathEntries(pathEnv, separator) {
		dir := strings.Trim(strings.TrimSpace(rawDir), "\"")
		if dir == "" {
			continue
		}
		for _, name := range candidates {
			fullPath := filepath.Join(dir, name)
			info, err := os.Stat(fullPath)
			if err != nil || info.IsDir() {
				continue
			}
			return fullPath
		}
	}
	return ""
}

// LookPath locates the unity CLI using the current process PATH and OS.
func LookPath() string {
	return FindExecutable(os.Getenv("PATH"), runtime.GOOS)
}
