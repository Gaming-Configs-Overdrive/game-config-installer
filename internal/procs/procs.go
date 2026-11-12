// Package procs checks whether game processes are running.
package procs

import (
	"path/filepath"
	"strings"
)

// Running returns the entries of want that match a running process (case-insensitive,
// with or without .exe).
func Running(want []string) ([]string, error) {
	if len(want) == 0 {
		return nil, nil
	}
	names, err := list()
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[norm(n)] = true
	}
	var out []string
	for _, w := range want {
		if have[norm(w)] {
			out = append(out, w)
		}
	}
	return out, nil
}

func norm(n string) string {
	n = strings.ToLower(filepath.Base(strings.ReplaceAll(n, `\`, "/")))
	return strings.TrimSuffix(n, ".exe")
}
