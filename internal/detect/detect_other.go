//go:build !windows

package detect

import (
	"os"
	"path/filepath"
)

func platformSteamRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range []string{
		".local/share/Steam",
		".steam/steam",
		".var/app/com.valvesoftware.Steam/.local/share/Steam",
	} {
		full := filepath.Join(home, p)
		if fi, err := os.Stat(full); err == nil && fi.IsDir() {
			out = append(out, full)
		}
	}
	return out
}

// shortcut: Epic/GOG/Xbox are not detected natively on Linux (Heroic/Lutris layouts vary); use --game-dir.
func platformEpicManifestDir() string { return "" }
func platformGOGPath(string) string   { return "" }
func platformXboxDrives() []string    { return nil }
