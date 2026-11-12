//go:build !windows

package procs

import (
	"bytes"
	"os"
	"path/filepath"
)

// list reads /proc; for Wine/Proton processes the Windows exe path is in cmdline[0].
func list() ([]string, error) {
	dirs, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range dirs {
		if b, err := os.ReadFile(filepath.Join(d, "comm")); err == nil {
			out = append(out, string(bytes.TrimSpace(b)))
		}
		if b, err := os.ReadFile(filepath.Join(d, "cmdline")); err == nil && len(b) > 0 {
			out = append(out, string(bytes.SplitN(b, []byte{0}, 2)[0]))
		}
	}
	return out, nil
}
