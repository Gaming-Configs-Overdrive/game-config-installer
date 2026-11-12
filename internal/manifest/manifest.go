// Package manifest loads and validates game.yml (schema 1).
// The JSON Schema in game-config-skeleton is authoritative; this checks the
// core fields the installer relies on.
package manifest

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Manifest struct {
	Schema      int      `yaml:"schema"`
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	Online      bool     `yaml:"online"`
	GameVersion string   `yaml:"gameVersion"`
	Stores      Stores   `yaml:"stores"`
	Detect      Detect   `yaml:"detect"`
	Processes   []string `yaml:"processes"`
	Variants    []string `yaml:"variants"`
	Files       []File   `yaml:"files"`
	Mods        *Mods    `yaml:"mods"`
	Notes       Notes    `yaml:"notes"`

	// Dir is the absolute directory of the manifest; src paths are relative to it.
	Dir string `yaml:"-"`
}

type Stores struct {
	Steam *struct {
		AppID int `yaml:"appid"`
	} `yaml:"steam"`
	Epic *struct {
		AppName       string `yaml:"appName"`
		CatalogItemID string `yaml:"catalogItemId"`
	} `yaml:"epic"`
	GOG *struct {
		ID string `yaml:"id"`
	} `yaml:"gog"`
	Xbox *struct {
		Folder string `yaml:"folder"`
	} `yaml:"xbox"`
}

type Detect struct {
	Exe string `yaml:"exe"`
}

type File struct {
	Src           string   `yaml:"src"`
	Target        string   `yaml:"target"`
	Format        string   `yaml:"format"`
	Strategy      string   `yaml:"strategy"`
	Encoding      string   `yaml:"encoding"`
	ReadOnly      bool     `yaml:"readOnly"`
	SurvivesPatch *bool    `yaml:"survivesPatch"`
	CloudSynced   bool     `yaml:"cloudSynced"`
	OnlineRisk    string   `yaml:"onlineRisk"`
	Variants      []string `yaml:"variants"`
}

type Mods struct {
	Layout []string `yaml:"layout"`
	Items  []Mod    `yaml:"items"`
}

type Mod struct {
	ID      string `yaml:"id"`
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	Source  struct {
		Type   string `yaml:"type"`
		Repo   string `yaml:"repo"`
		Asset  string `yaml:"asset"`
		ModID  int    `yaml:"modId"`
		FileID int    `yaml:"fileId"`
		URL    string `yaml:"url"`
	} `yaml:"source"`
	SHA256     string   `yaml:"sha256"`
	License    string   `yaml:"license"`
	Distribute string   `yaml:"distribute"`
	Requires   []string `yaml:"requires"`
	Risk       string   `yaml:"risk"`
	Optional   bool     `yaml:"optional"`
	Notes      string   `yaml:"notes"`
}

type Notes struct {
	LaunchOptions string `yaml:"launchOptions"`
	Linux         string `yaml:"linux"`
	General       string `yaml:"general"`
}

// PathVars are the variables allowed in files[].target.
var PathVars = []string{"GAME_DIR", "LOCALAPPDATA", "APPDATA", "LOCALLOW", "DOCUMENTS",
	"SAVED_GAMES", "USERPROFILE", "STEAM_USERDATA", "UE_PLATFORM"}

var (
	idRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	varRe = regexp.MustCompile(`\{([^{}]*)\}`)
)

// Load reads and validates a manifest file.
func Load(path string) (*Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true) // schema: additionalProperties false
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	abs, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	m.Dir = abs
	var hasFiles struct {
		Files *[]File `yaml:"files"`
	}
	_ = yaml.Unmarshal(raw, &hasFiles)
	if hasFiles.Files == nil {
		return nil, fmt.Errorf("%s: missing required field files", path)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &m, nil
}

// Validate checks core fields; it does not touch the filesystem except for src checks.
func (m *Manifest) Validate() error {
	if m.Schema != 1 {
		return fmt.Errorf("unsupported schema %d (want 1)", m.Schema)
	}
	if !idRe.MatchString(m.ID) {
		return fmt.Errorf("invalid id %q", m.ID)
	}
	if m.Name == "" {
		return fmt.Errorf("name is required")
	}
	seen := map[string]bool{}
	for _, v := range m.Variants {
		if !idRe.MatchString(v) || seen[v] {
			return fmt.Errorf("invalid or duplicate variant %q", v)
		}
		seen[v] = true
	}
	for i, f := range m.Files {
		if err := m.validateFile(f, seen); err != nil {
			return fmt.Errorf("files[%d]: %w", i, err)
		}
	}
	if m.Mods != nil {
		if len(m.Mods.Layout) == 0 {
			return fmt.Errorf("mods.layout must not be empty")
		}
		for _, l := range m.Mods.Layout {
			if err := relSafe(l); err != nil {
				return fmt.Errorf("mods.layout %q: %w", l, err)
			}
		}
		for i, it := range m.Mods.Items {
			if !idRe.MatchString(it.ID) {
				return fmt.Errorf("mods.items[%d]: invalid id %q", i, it.ID)
			}
			switch it.Distribute {
			case "link":
			case "bundle":
				if it.Source.Type != "local" {
					return fmt.Errorf("mods.items[%d]: bundle requires source.type local", i)
				}
			default:
				return fmt.Errorf("mods.items[%d]: invalid distribute %q", i, it.Distribute)
			}
			if m.Online && it.Risk == "injector" {
				return fmt.Errorf("mods.items[%d]: injector mods are forbidden for online games", i)
			}
		}
	}
	return nil
}

func (m *Manifest) validateFile(f File, variants map[string]bool) error {
	if !oneOf(f.Format, "ini", "json", "kv", "xml", "registry", "opaque") {
		return fmt.Errorf("invalid format %q", f.Format)
	}
	if !oneOf(f.Strategy, "merge", "replace", "create-if-missing") {
		return fmt.Errorf("invalid strategy %q", f.Strategy)
	}
	if f.Format == "opaque" && f.Strategy == "merge" {
		return fmt.Errorf("format opaque does not support merge")
	}
	if !oneOf(f.Encoding, "", "auto", "utf8", "utf8-bom", "utf16le-bom") {
		return fmt.Errorf("invalid encoding %q", f.Encoding)
	}
	if !oneOf(f.OnlineRisk, "", "none", "tos", "ban-reported") {
		return fmt.Errorf("invalid onlineRisk %q", f.OnlineRisk)
	}
	if m.Online && f.OnlineRisk == "ban-reported" {
		return fmt.Errorf("onlineRisk ban-reported is forbidden for online games")
	}
	for _, v := range f.Variants {
		if !variants[v] {
			return fmt.Errorf("unknown variant %q", v)
		}
	}
	// src: relative, inside manifest dir; {variant} is the only allowed variable.
	src := strings.ReplaceAll(f.Src, "{variant}", "x")
	if strings.ContainsAny(src, "{}") {
		return fmt.Errorf("src %q: only {variant} is allowed", f.Src)
	}
	if strings.Contains(f.Src, "{variant}") && len(m.Variants) == 0 {
		return fmt.Errorf("src %q uses {variant} but no variants are defined", f.Src)
	}
	if err := relSafe(src); err != nil {
		return fmt.Errorf("src %q: %w", f.Src, err)
	}
	if f.Format == "registry" {
		if !strings.HasPrefix(f.Target, "HKCU/Software/") || strings.Contains(f.Target, "..") || strings.ContainsAny(f.Target, `{}\`) {
			return fmt.Errorf("registry target %q must be HKCU/Software/<...>", f.Target)
		}
		return nil
	}
	if strings.Contains(f.Target, "{variant}") {
		return fmt.Errorf("target %q: {variant} is only allowed in src", f.Target)
	}
	if !strings.HasPrefix(f.Target, "{") {
		return fmt.Errorf("target %q must start with a path variable", f.Target)
	}
	for _, mm := range varRe.FindAllStringSubmatch(f.Target, -1) {
		if !oneOf(mm[1], PathVars...) {
			return fmt.Errorf("target %q: unknown variable {%s}", f.Target, mm[1])
		}
	}
	for _, seg := range strings.FieldsFunc(f.Target, isSep) {
		if seg == ".." {
			return fmt.Errorf("target %q must not contain ..", f.Target)
		}
	}
	return nil
}

// SrcPath returns the absolute payload path for a variant, guaranteed inside m.Dir.
func (m *Manifest) SrcPath(f File, variant string) (string, error) {
	p := filepath.Join(m.Dir, filepath.FromSlash(strings.ReplaceAll(f.Src, "{variant}", variant)))
	if !Within(m.Dir, p) {
		return "", fmt.Errorf("src %q escapes the manifest directory", f.Src)
	}
	return p, nil
}

// FilesFor returns the files that apply to a variant.
func (m *Manifest) FilesFor(variant string) []File {
	var out []File
	for _, f := range m.Files {
		if len(f.Variants) == 0 || oneOf(variant, f.Variants...) {
			out = append(out, f)
		}
	}
	return out
}

// Within reports whether p is root or inside root (both cleaned, case-insensitive on Windows).
func Within(root, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

func relSafe(p string) error {
	if p == "" || filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || filepath.VolumeName(p) != "" {
		return fmt.Errorf("must be a relative path")
	}
	for _, seg := range strings.FieldsFunc(p, isSep) {
		if seg == ".." {
			return fmt.Errorf("must not contain ..")
		}
	}
	return nil
}

func isSep(r rune) bool { return r == '/' || r == '\\' }

func oneOf(s string, opts ...string) bool {
	for _, o := range opts {
		if s == o {
			return true
		}
	}
	return false
}
