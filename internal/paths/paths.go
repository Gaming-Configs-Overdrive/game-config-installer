// Package paths resolves manifest path variables to absolute, root-confined paths.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/detect"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/manifest"
)

// OverrideEnv redirects all user folders and the state dir below one directory
// (<dir>/<VAR>, <dir>/state). Used by tests and for dry experiments.
const OverrideEnv = "GCO_ROOT_OVERRIDE"

// userVars are the Windows user-folder variables.
var userVars = []string{"LOCALAPPDATA", "APPDATA", "LOCALLOW", "DOCUMENTS", "SAVED_GAMES", "USERPROFILE"}

// Roots maps variables to absolute directories; UEPlatform is the {UE_PLATFORM} value.
type Roots struct {
	Dirs       map[string]string
	Missing    map[string]string // variable -> reason it is unavailable
	UEPlatform string
	Proton     bool
}

// Build computes the roots for a detected install.
func Build(r *detect.Result) (*Roots, error) {
	rt := &Roots{Dirs: map[string]string{"GAME_DIR": r.GameDir}, Missing: map[string]string{}, UEPlatform: "Windows"}
	if r.Store == "xbox" {
		rt.UEPlatform = "WinGDK"
	}
	if r.SteamUser != "" {
		rt.Dirs["STEAM_USERDATA"] = r.SteamUser
	} else {
		rt.Missing["STEAM_USERDATA"] = r.SteamUserErr
		if rt.Missing["STEAM_USERDATA"] == "" {
			rt.Missing["STEAM_USERDATA"] = "Steam not detected"
		}
	}
	if o := os.Getenv(OverrideEnv); o != "" {
		for _, v := range append(userVars, "STEAM_USERDATA") {
			if _, ok := rt.Dirs[v]; !ok {
				rt.Dirs[v] = filepath.Join(o, v)
				delete(rt.Missing, v)
			}
		}
		return rt, nil
	}
	switch {
	case runtime.GOOS == "windows":
		kf, err := knownFolders()
		if err != nil {
			return nil, err
		}
		for k, v := range kf {
			rt.Dirs[k] = v
		}
	case r.CompatPfx != "":
		rt.Proton = true
		u := filepath.Join(r.CompatPfx, "drive_c", "users", "steamuser")
		for k, v := range map[string]string{
			"USERPROFILE":  "",
			"LOCALAPPDATA": "AppData/Local",
			"APPDATA":      "AppData/Roaming",
			"LOCALLOW":     "AppData/LocalLow",
			"DOCUMENTS":    "Documents",
			"SAVED_GAMES":  "Saved Games",
		} {
			rt.Dirs[k] = filepath.Join(u, filepath.FromSlash(v))
		}
	default:
		for _, v := range userVars {
			rt.Missing[v] = "no Windows user folders on " + runtime.GOOS + " without a Proton prefix"
		}
	}
	return rt, nil
}

var varRe = regexp.MustCompile(`\{([A-Z_]+)\}`)

// Resolve expands a files[].target. The result must lie inside the root of its leading variable.
func (rt *Roots) Resolve(target string) (string, error) {
	m := varRe.FindStringSubmatchIndex(target)
	if m == nil || m[0] != 0 {
		return "", fmt.Errorf("target %q must start with a path variable", target)
	}
	first := target[m[2]:m[3]]
	root, ok := rt.Dirs[first]
	if !ok {
		return "", rt.missing(first)
	}
	var err error
	out := varRe.ReplaceAllStringFunc(target, func(s string) string {
		v := s[1 : len(s)-1]
		if v == "UE_PLATFORM" {
			return rt.UEPlatform
		}
		d, ok := rt.Dirs[v]
		if !ok && err == nil {
			err = rt.missing(v)
		}
		return d
	})
	if err != nil {
		return "", err
	}
	for _, seg := range strings.FieldsFunc(out[len(root):], func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return "", fmt.Errorf("target %q contains ..", target)
		}
	}
	p := filepath.Clean(filepath.FromSlash(out))
	if !manifest.Within(root, p) || filepath.Clean(root) == p {
		return "", fmt.Errorf("target %q resolves outside {%s} (%s)", target, first, root)
	}
	return p, nil
}

func (rt *Roots) missing(v string) error {
	if r := rt.Missing[v]; r != "" {
		return fmt.Errorf("{%s} is not available: %s", v, r)
	}
	return fmt.Errorf("{%s} is not available", v)
}

// StateDir returns the per-game state directory.
func StateDir(id string) (string, error) {
	if o := os.Getenv(OverrideEnv); o != "" {
		return filepath.Join(o, "state", id), nil
	}
	if runtime.GOOS == "windows" {
		kf, err := knownFolders()
		if err != nil {
			return "", err
		}
		return filepath.Join(kf["LOCALAPPDATA"], "gaming-configs-overdrive", id), nil
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "gaming-configs-overdrive", id), nil
}
