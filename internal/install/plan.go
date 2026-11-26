// Package install plans, applies, restores and reports config installs.
package install

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/adapter"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/detect"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/manifest"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/paths"
)

var (
	ErrAborted = errors.New("aborted")
	ErrRunning = errors.New("game is running")
)

// Session bundles everything one command needs.
type Session struct {
	M           *manifest.Manifest
	R           *detect.Result
	Roots       *paths.Roots
	StateDir    string
	ModPayloads string // optional directory containing extracted linked mods
	Yes         bool
	In          *bufio.Reader
	Out         io.Writer
}

// Action is one planned change.
type Action struct {
	Kind     string // file, registry, mod
	Src      string // manifest-relative source, for display
	Target   string // absolute path, or registry key below HKCU
	Format   string
	Strategy string
	ReadOnly bool   // desired read-only flag after writing
	Change   string // new, modify, attrs, unchanged, unsupported
	Content  []byte
	RegVals  []adapter.RegValue
	Warnings []string
}

func (s *Session) printf(format string, a ...any) { fmt.Fprintf(s.Out, format, a...) }

// Confirm asks a yes/no question (default no); --yes answers yes.
func (s *Session) Confirm(q string) bool {
	if s.Yes {
		return true
	}
	s.printf("%s [y/N] ", q)
	line, _ := s.In.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "j", "ja":
		return true
	}
	return false
}

// SelectVariant validates --variant or asks for a number (default: first).
func (s *Session) SelectVariant(flag string) (string, error) {
	vs := s.M.Variants
	if flag != "" {
		for _, v := range vs {
			if v == flag {
				return v, nil
			}
		}
		return "", fmt.Errorf("unknown variant %q (available: %s)", flag, strings.Join(vs, ", "))
	}
	if len(vs) == 0 {
		return "", nil
	}
	if len(vs) == 1 || s.Yes {
		return vs[0], nil
	}
	s.printf("Variants:\n")
	for i, v := range vs {
		s.printf("  %d) %s\n", i+1, v)
	}
	s.printf("Choose variant [1]: ")
	line, err := s.In.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" && err != nil {
		return "", fmt.Errorf("%w: no variant chosen (use --variant)", ErrAborted)
	}
	if line == "" {
		return vs[0], nil
	}
	n, convErr := strconv.Atoi(line)
	if convErr != nil || n < 1 || n > len(vs) {
		return "", fmt.Errorf("invalid choice %q", line)
	}
	return vs[n-1], nil
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readOptional(p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func isReadOnly(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().Perm()&0o200 == 0
}

// Plan computes all actions for a variant without touching anything.
func (s *Session) Plan(variant string) ([]Action, error) {
	var acts []Action
	pending := map[string][]byte{} // later files targeting the same path see earlier output
	key := func(p string) string {
		if runtime.GOOS == "windows" {
			return strings.ToLower(p)
		}
		return p
	}
	current := func(p string) ([]byte, error) {
		if b, ok := pending[key(p)]; ok {
			return b, nil
		}
		return readOptional(p)
	}
	for _, f := range s.M.FilesFor(variant) {
		src, err := s.M.SrcPath(f, variant)
		if err != nil {
			return nil, err
		}
		patch, err := os.ReadFile(src)
		if err != nil {
			return nil, fmt.Errorf("payload %s: %w", f.Src, err)
		}
		a := Action{Kind: "file", Src: strings.ReplaceAll(f.Src, "{variant}", variant), Format: f.Format, Strategy: f.Strategy, ReadOnly: f.ReadOnly}
		a.Warnings = fileWarnings(f)
		if f.Format == "registry" {
			a.Kind = "registry"
			if a.Target, err = adapter.RegistryKey(f.Target); err != nil {
				return nil, err
			}
			if a.RegVals, err = adapter.ParseRegistryPatch(patch); err != nil {
				return nil, fmt.Errorf("%s: %w", f.Src, err)
			}
			a.Change = "modify"
			if !adapter.RegistrySupported {
				a.Change = "unsupported"
			} else if ok, _ := adapter.RegistryMatches(a.Target, a.RegVals); ok {
				a.Change = "unchanged"
			}
			acts = append(acts, a)
			continue
		}
		if a.Target, err = s.Roots.Resolve(f.Target); err != nil {
			return nil, err
		}
		old, err := current(a.Target)
		if err != nil {
			return nil, err
		}
		if a.Content, err = adapter.Apply(f.Format, f.Strategy, f.Encoding, old, patch); err != nil {
			return nil, fmt.Errorf("%s -> %s: %w", f.Src, a.Target, err)
		}
		a.Change = change(old, a.Content, a.Target, a.ReadOnly)
		if f.Strategy == "create-if-missing" && old != nil {
			a.Change = "unchanged"
		}
		pending[key(a.Target)] = a.Content
		acts = append(acts, a)
	}
	mods, err := s.planMods(current, pending)
	if err != nil {
		return nil, err
	}
	return append(acts, mods...), nil
}

func change(old, new []byte, target string, ro bool) string {
	switch {
	case old == nil:
		return "new"
	case !bytes.Equal(old, new):
		return "modify"
	case isReadOnly(target) != ro:
		return "attrs"
	}
	return "unchanged"
}

func fileWarnings(f manifest.File) []string {
	var w []string
	if f.CloudSynced {
		w = append(w, "cloud-synced: the launcher may overwrite this file from the cloud")
	}
	if f.SurvivesPatch != nil && !*f.SurvivesPatch {
		w = append(w, "game updates reset this file: re-run the installer after patches")
	}
	if f.OnlineRisk == "tos" {
		w = append(w, "online risk: may violate the game's terms of service")
	}
	if f.OnlineRisk == "ban-reported" {
		w = append(w, "online risk: bans have been reported for this change")
	}
	if f.ReadOnly {
		w = append(w, "will be set read-only")
	}
	return w
}

// planMods applies bundled and user-provided mods under the same layout restrictions.
func (s *Session) planMods(current func(string) ([]byte, error), pending map[string][]byte) ([]Action, error) {
	var staged *os.Root
	if s.ModPayloads != "" {
		var err error
		staged, err = os.OpenRoot(s.ModPayloads)
		if err != nil {
			return nil, fmt.Errorf("mod payloads: %w", err)
		}
		defer staged.Close()
	}
	if s.M.Mods == nil {
		if staged != nil {
			return nil, fmt.Errorf("manifest has no linked mods to install")
		}
		return nil, nil
	}
	var acts []Action
	seen := make(map[string]bool, len(pending))
	for target := range pending {
		seen[strings.ToLower(target)] = true
	}
	stagedCount := 0
	for _, it := range s.M.Mods.Items {
		source := "bundled"
		var payload fs.FS
		var info fs.FileInfo
		var err error
		switch {
		case it.Distribute == "bundle":
			base := filepath.Join(s.M.Dir, "mods")
			payload = os.DirFS(base)
			info, err = os.Lstat(filepath.Join(base, it.ID))
		case staged != nil && it.Distribute == "link":
			source, payload = "staged", staged.FS()
			info, err = staged.Lstat(it.ID)
			if it.Optional && errors.Is(err, fs.ErrNotExist) {
				continue
			}
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s mod %s: %w", source, it.ID, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s mod %s: expected a real directory", source, it.ID)
		}
		before := len(acts)
		err = fs.WalkDir(payload, it.ID, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("only regular files are allowed (%s)", p)
			}
			rel := strings.TrimPrefix(p, it.ID+"/")
			if !filepath.IsLocal(filepath.FromSlash(rel)) || !inLayout(rel, s.M.Mods.Layout) {
				return fmt.Errorf("%s is outside mods.layout %v", rel, s.M.Mods.Layout)
			}
			gameDir := s.Roots.Dirs["GAME_DIR"]
			target := filepath.Join(gameDir, filepath.FromSlash(rel))
			if err := checkModTarget(gameDir, target); err != nil {
				return err
			}
			key := strings.ToLower(target)
			if seen[key] {
				return fmt.Errorf("duplicate mod target %s", target)
			}
			seen[key] = true
			content, err := fs.ReadFile(payload, p)
			if err != nil {
				return err
			}
			old, err := current(target)
			if err != nil {
				return err
			}
			acts = append(acts, Action{Kind: "mod", Src: source + " mods/" + p, Target: target, Format: "opaque",
				Strategy: "replace", Content: content, Change: change(old, content, target, false)})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("%s mod %s: %w", source, it.ID, err)
		}
		if source == "staged" {
			if len(acts) == before {
				return nil, fmt.Errorf("staged mod %s: no files", it.ID)
			}
			stagedCount++
		}
	}
	if staged != nil && stagedCount == 0 {
		return nil, fmt.Errorf("no linked mod payloads found in %s", s.ModPayloads)
	}
	return acts, nil
}

func checkModTarget(root, target string) error {
	root = filepath.Clean(root)
	if !manifest.Within(root, target) {
		return fmt.Errorf("mod target escapes the game directory: %s", target)
	}
	for p := target; p != root; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if (p == target && !info.Mode().IsRegular()) || (p != target && !info.IsDir()) {
			return fmt.Errorf("mod target has a symlink or unexpected file type: %s", p)
		}
	}
	return nil
}

func inLayout(rel string, layout []string) bool {
	for _, l := range layout {
		l = strings.Trim(filepath.ToSlash(l), "/")
		if l == "" {
			continue
		}
		if strings.EqualFold(rel, l) || (len(rel) > len(l) && strings.EqualFold(rel[:len(l)+1], l+"/")) {
			return true
		}
	}
	return false
}

// PrintHeader shows the detected install.
func (s *Session) PrintHeader() {
	r := s.R
	s.printf("%s (%s)\n  store:    %s\n  game dir: %s\n", s.M.Name, s.M.ID, r.Store, r.GameDir)
	if r.BuildID != "" {
		s.printf("  buildid:  %s\n", r.BuildID)
	}
	if r.SteamUser != "" {
		s.printf("  steam user data: %s\n", r.SteamUser)
	}
	if s.Roots != nil && s.Roots.Proton {
		s.printf("  proton prefix:   %s\n", r.CompatPfx)
	}
}

// PrintPlan shows the actions and all warnings/notes.
func (s *Session) PrintPlan(variant string, acts []Action) {
	if variant != "" {
		s.printf("Variant: %s\n", variant)
	}
	s.printf("Plan:\n")
	for _, a := range acts {
		target := a.Target
		if a.Kind == "registry" {
			target = `HKCU\` + target
		}
		s.printf("  [%-11s] %-8s %-17s %s\n", a.Change, a.Format, a.Strategy, target)
		s.printf("                from %s\n", a.Src)
		for _, w := range a.Warnings {
			s.printf("                ! %s\n", w)
		}
		if a.Change == "unsupported" {
			s.printf("                ERROR: registry not supported on %s, apply manually below HKCU\\%s:\n", runtime.GOOS, a.Target)
			for _, v := range a.RegVals {
				val := v.Str
				if v.Type == "dword" || v.Type == "qword" {
					val = strconv.FormatUint(v.Num, 10)
				}
				s.printf("                  %s (%s) = %s\n", v.Name, v.Type, val)
			}
		}
	}
	if s.M.Mods != nil && s.ModPayloads == "" {
		var links []manifest.Mod
		for _, it := range s.M.Mods.Items {
			if it.Distribute == "link" {
				links = append(links, it)
			}
		}
		if len(links) > 0 {
			s.printf("Mods to download yourself (nothing is downloaded):\n")
			for _, it := range links {
				opt := ""
				if it.Optional {
					opt = " (optional)"
				}
				s.printf("  - %s %s%s: %s\n", it.Name, it.Version, opt, modSource(it))
			}
		}
	}
	n := s.M.Notes
	if n.General != "" {
		s.printf("Note: %s\n", n.General)
	}
	if n.LaunchOptions != "" {
		s.printf("Launch options (set manually in the launcher): %s\n", n.LaunchOptions)
	}
	if n.Linux != "" && runtime.GOOS != "windows" {
		s.printf("Linux: %s\n", n.Linux)
	}
}

func modSource(it manifest.Mod) string {
	src := it.Source
	switch src.Type {
	case "github":
		return "https://github.com/" + src.Repo + "/releases" + map[bool]string{true: " (" + src.Asset + ")", false: ""}[src.Asset != ""]
	case "nexus":
		return fmt.Sprintf("Nexus Mods mod %d file %d", src.ModID, src.FileID)
	case "url":
		return src.URL
	}
	return src.Type
}
