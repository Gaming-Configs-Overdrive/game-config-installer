// Package detect finds a game install (Steam, Epic, GOG, Xbox) and resolves {GAME_DIR}.
package detect

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/manifest"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/vdf"
)

// Result describes one detected install.
type Result struct {
	Store     string // steam, epic, gog, xbox, manual
	GameDir   string
	AppID     int
	SteamRoot string
	Libraries []string // Steam library folders
	BuildID   string
	SteamUser string // <steam>/userdata/<id>
	// SteamUserErr explains why SteamUser is empty (only matters if {STEAM_USERDATA} is used).
	SteamUserErr string
	CompatPfx    string // Linux/Proton: steamapps/compatdata/<appid>/pfx
}

type Options struct {
	Store     string // restrict to one store
	GameDir   string // --game-dir: skip store lookup
	SteamUser string // --steam-user: userdata id
}

// ErrNotFound is returned when no install was found.
var ErrNotFound = errors.New("game install not found")

// Platform lookups; replaced in tests.
var (
	steamRoots      = platformSteamRoots
	epicManifestDir = platformEpicManifestDir
	gogPath         = platformGOGPath
	xboxDrives      = platformXboxDrives
)

var Stores = []string{"steam", "epic", "gog", "xbox"}

// Find returns the first install found (manifest store order steam, epic, gog, xbox).
func Find(m *manifest.Manifest, o Options) (*Result, error) {
	if o.GameDir != "" {
		dir, err := filepath.Abs(o.GameDir)
		if err != nil {
			return nil, err
		}
		if err := checkExe(m, dir); err != nil {
			return nil, err
		}
		r := &Result{Store: "manual", GameDir: dir}
		if o.Store != "" {
			r.Store = o.Store
		}
		if m.Stores.Steam != nil && (r.Store == "manual" || r.Store == "steam") {
			// Best effort: Steam metadata (userdata, Proton prefix, buildid) for the manual dir.
			if s, _ := findSteam(m, o, false); s != nil {
				s.GameDir, s.Store = dir, r.Store
				return s, nil
			}
		}
		return r, nil
	}
	all, err := FindAll(m, o)
	if err != nil {
		return nil, err
	}
	return all[0], nil
}

// FindAll returns every install found, in store order.
func FindAll(m *manifest.Manifest, o Options) ([]*Result, error) {
	var out []*Result
	var errs []error
	for _, st := range Stores {
		if o.Store != "" && o.Store != st {
			continue
		}
		var r *Result
		var err error
		switch {
		case st == "steam" && m.Stores.Steam != nil:
			r, err = findSteam(m, o, true)
		case st == "epic" && m.Stores.Epic != nil:
			r, err = findEpic(m)
		case st == "gog" && m.Stores.GOG != nil:
			r, err = findGOG(m)
		case st == "xbox" && m.Stores.Xbox != nil:
			r, err = findXbox(m)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", st, err))
		}
		if r != nil {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil, errors.Join(append([]error{ErrNotFound}, errs...)...)
	}
	return out, nil
}

func checkExe(m *manifest.Manifest, dir string) error {
	if m.Detect.Exe == "" {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			return fmt.Errorf("game directory %s does not exist", dir)
		}
		return nil
	}
	p := filepath.Join(dir, filepath.FromSlash(m.Detect.Exe))
	if !manifest.Within(dir, p) {
		return fmt.Errorf("detect.exe %q escapes the game directory", m.Detect.Exe)
	}
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("%s not found in %s (wrong game directory?)", m.Detect.Exe, dir)
	}
	return nil
}

func readVDF(path string) (*vdf.Node, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return vdf.Parse(string(b))
}

// steamLibraries returns root plus every library path from libraryfolders.vdf.
func steamLibraries(root string) []string {
	libs := []string{root}
	n, err := readVDF(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return libs
	}
	lf := n.Get("libraryfolders")
	if lf == nil {
		return libs
	}
	for _, k := range lf.Keys {
		p := lf.String(k, "path")
		if p == "" {
			continue
		}
		dup := false
		for _, l := range libs {
			if sameDir(l, p) {
				dup = true
			}
		}
		if !dup {
			libs = append(libs, p)
		}
	}
	return libs
}

func sameDir(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		ra, rb = filepath.Clean(a), filepath.Clean(b)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ra, rb)
	}
	return ra == rb
}

// findSteam looks for appmanifest_<appid>.acf in all libraries of all Steam roots.
// requireExe=false is used with --game-dir to collect metadata only.
func findSteam(m *manifest.Manifest, o Options, requireExe bool) (*Result, error) {
	appid := m.Stores.Steam.AppID
	var seen []string
	for _, root := range steamRoots() {
		dup := false
		for _, s := range seen {
			if sameDir(s, root) {
				dup = true
			}
		}
		if dup {
			continue
		}
		seen = append(seen, root)
		libs := steamLibraries(root)
		for _, lib := range libs {
			acf, err := readVDF(filepath.Join(lib, "steamapps", "appmanifest_"+strconv.Itoa(appid)+".acf"))
			if err != nil {
				continue
			}
			installdir := acf.String("AppState", "installdir")
			if installdir == "" || strings.ContainsAny(installdir, `/\`) || installdir == ".." {
				continue
			}
			dir := filepath.Join(lib, "steamapps", "common", installdir)
			if requireExe && checkExe(m, dir) != nil {
				continue
			}
			r := &Result{Store: "steam", GameDir: dir, AppID: appid, SteamRoot: root, Libraries: libs,
				BuildID: acf.String("AppState", "buildid")}
			r.SteamUser, r.SteamUserErr = steamUser(root, o.SteamUser)
			if runtime.GOOS != "windows" {
				r.CompatPfx = compatPfx(libs, appid)
			}
			return r, nil
		}
	}
	return nil, nil
}

// compatPfx searches steamapps/compatdata/<appid>/pfx in all libraries.
func compatPfx(libs []string, appid int) string {
	for _, lib := range libs {
		p := filepath.Join(lib, "steamapps", "compatdata", strconv.Itoa(appid), "pfx")
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return ""
}

// steamUser picks <root>/userdata/<id>: the flag, the only one, or the one whose
// config/localconfig.vdf was modified last.
func steamUser(root, want string) (string, string) {
	base := filepath.Join(root, "userdata")
	if want != "" {
		if _, err := strconv.ParseUint(want, 10, 32); err != nil {
			return "", "invalid --steam-user " + want
		}
		p := filepath.Join(base, want)
		if _, err := os.Stat(p); err != nil {
			return "", "Steam user " + want + " not found in " + base
		}
		return p, ""
	}
	entries, _ := os.ReadDir(base)
	var ids []string
	var best string
	var bestT time.Time
	for _, e := range entries {
		if _, err := strconv.ParseUint(e.Name(), 10, 32); err != nil || !e.IsDir() || e.Name() == "0" {
			continue
		}
		ids = append(ids, e.Name())
		if fi, err := os.Stat(filepath.Join(base, e.Name(), "config", "localconfig.vdf")); err == nil && fi.ModTime().After(bestT) {
			best, bestT = e.Name(), fi.ModTime()
		}
	}
	switch {
	case len(ids) == 0:
		return "", "no Steam user found in " + base
	case len(ids) == 1:
		return filepath.Join(base, ids[0]), ""
	case best != "":
		return filepath.Join(base, best), ""
	}
	return "", "multiple Steam users (" + strings.Join(ids, ", ") + "); choose one with --steam-user"
}

func findEpic(m *manifest.Manifest) (*Result, error) {
	dir := epicManifestDir()
	if dir == "" {
		return nil, nil
	}
	items, _ := filepath.Glob(filepath.Join(dir, "*.item"))
	for _, it := range items {
		b, err := os.ReadFile(it)
		if err != nil {
			continue
		}
		var v struct{ AppName, CatalogItemId, InstallLocation string }
		if json.Unmarshal(b, &v) != nil || v.InstallLocation == "" {
			continue
		}
		e := m.Stores.Epic
		if !strings.EqualFold(v.AppName, e.AppName) && (e.CatalogItemID == "" || !strings.EqualFold(v.CatalogItemId, e.CatalogItemID)) {
			continue
		}
		if checkExe(m, v.InstallLocation) == nil {
			return &Result{Store: "epic", GameDir: filepath.Clean(v.InstallLocation)}, nil
		}
	}
	return nil, nil
}

func findGOG(m *manifest.Manifest) (*Result, error) {
	p := gogPath(m.Stores.GOG.ID)
	if p != "" && checkExe(m, p) == nil {
		return &Result{Store: "gog", GameDir: filepath.Clean(p)}, nil
	}
	return nil, nil
}

func findXbox(m *manifest.Manifest) (*Result, error) {
	f := m.Stores.Xbox.Folder
	if f == "" || strings.ContainsAny(f, `/\`) || f == ".." {
		return nil, fmt.Errorf("invalid xbox folder %q", f)
	}
	for _, d := range xboxDrives() {
		p := filepath.Join(d, "XboxGames", f, "Content")
		if checkExe(m, p) == nil {
			return &Result{Store: "xbox", GameDir: p}, nil
		}
	}
	return nil, nil
}
