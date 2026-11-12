package detect

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func platformSteamRoots() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	p, _, err := k.GetStringValue("SteamPath")
	if err != nil || p == "" {
		return nil
	}
	return []string{filepath.Clean(p)}
}

func platformEpicManifestDir() string {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		return ""
	}
	return filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests")
}

func platformGOGPath(id string) string {
	for _, base := range []string{`SOFTWARE\WOW6432Node\GOG.com\Games\`, `SOFTWARE\GOG.com\Games\`} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, base+id, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		p, _, err := k.GetStringValue("path")
		k.Close()
		if err == nil && p != "" {
			return p
		}
	}
	return ""
}

func platformXboxDrives() []string {
	var out []string
	for c := 'A'; c <= 'Z'; c++ {
		d := string(c) + `:\`
		if _, err := os.Stat(d); err == nil {
			out = append(out, d)
		}
	}
	return out
}
