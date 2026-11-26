package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/adapter"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/procs"
)

// Entry records one change for restore/status.
type Entry struct {
	Kind        string             `json:"kind"` // file, mod, registry
	Target      string             `json:"target"`
	Existed     bool               `json:"existed"`
	Backup      string             `json:"backup,omitempty"` // relative to the state dir
	OldSHA      string             `json:"oldSha256,omitempty"`
	NewSHA      string             `json:"newSha256,omitempty"`
	OldMode     uint32             `json:"oldMode,omitempty"`
	CreatedDirs []string           `json:"createdDirs,omitempty"`
	Registry    *adapter.RegBackup `json:"registry,omitempty"`
	RegVals     []adapter.RegValue `json:"registryValues,omitempty"`
}

// Record is one install run.
type Record struct {
	Time     string  `json:"time"`
	Variant  string  `json:"variant"`
	Store    string  `json:"store"`
	GameDir  string  `json:"gameDir"`
	BuildID  string  `json:"buildId,omitempty"`
	Backups  string  `json:"backups"`
	Complete bool    `json:"complete"`
	Entries  []Entry `json:"entries"`
}

// State is state.json: a stack of installs; restore pops the last one.
type State struct {
	Installs []Record `json:"installs"`
}

func (s *Session) statePath() string { return filepath.Join(s.StateDir, "state.json") }

func (s *Session) LoadState() (*State, error) {
	b, err := os.ReadFile(s.statePath())
	if errors.Is(err, fs.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("%s: %w", s.statePath(), err)
	}
	return &st, nil
}

func (s *Session) saveState(st *State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		return err
	}
	return writeAtomic(s.statePath(), b, 0o644)
}

// writeAtomic writes via a temp file in the same directory and renames it over path.
func writeAtomic(path string, data []byte, perm fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".gco-*")
	if err != nil {
		return notWritable(path, err)
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, perm|0o200)
	}
	if err == nil {
		if fi, statErr := os.Stat(path); statErr == nil && fi.Mode().Perm()&0o200 == 0 {
			err = os.Chmod(path, fi.Mode().Perm()|0o200) // read-only targets cannot be replaced on Windows
		}
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
		return notWritable(path, err)
	}
	return nil
}

func notWritable(path string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%s is not writable (%v); the installer never asks for admin rights - check the folder permissions", path, err)
	}
	return err
}

// mkdirs creates dir and returns the directories that did not exist (outermost first).
func mkdirs(dir string) ([]string, error) {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		}
		missing = append([]string{d}, missing...)
		if filepath.Dir(d) == d {
			break
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, notWritable(dir, err)
	}
	return missing, nil
}

func modeFor(ro bool) fs.FileMode {
	if ro {
		return 0o444
	}
	return 0o644
}

// Apply backs up and writes all changed actions. On any failure the run is rolled back.
func (s *Session) Apply(variant string, acts []Action) error {
	running, err := procs.Running(s.M.Processes)
	if err != nil {
		return fmt.Errorf("process check: %w", err)
	}
	if len(running) > 0 {
		return fmt.Errorf("%w: close %v first", ErrRunning, running)
	}
	st, err := s.LoadState()
	if err != nil {
		return err
	}
	ts := time.Now().UTC().Format("20060102T150405.000Z")
	rec := Record{Time: time.Now().Format(time.RFC3339), Variant: variant, Store: s.R.Store, GameDir: s.R.GameDir,
		BuildID: s.R.BuildID, Backups: filepath.Join("backups", ts)}
	st.Installs = append(st.Installs, rec)
	cur := &st.Installs[len(st.Installs)-1]

	fail := func(err error) error {
		s.printf("Error: %v\nRolling back...\n", err)
		if rerr := s.restoreRecord(cur); rerr != nil {
			_ = s.saveState(st) // keep the (incomplete) record so 'restore' can retry
			return fmt.Errorf("%w; rollback incomplete: %v (run 'restore' again)", err, rerr)
		}
		st.Installs = st.Installs[:len(st.Installs)-1]
		_ = s.saveState(st)
		return err
	}

	for i, a := range acts {
		if a.Change == "unchanged" || a.Change == "unsupported" {
			continue
		}
		var e Entry
		if a.Kind == "registry" {
			e = Entry{Kind: "registry", Target: a.Target, RegVals: a.RegVals}
			bk, err := adapter.ApplyRegistry(a.Target, a.RegVals)
			e.Registry = bk
			if bk != nil {
				cur.Entries = append(cur.Entries, e)
			}
			if err != nil {
				return fail(err)
			}
			if ok, err := adapter.RegistryMatches(a.Target, a.RegVals); !ok {
				return fail(fmt.Errorf("verify HKCU\\%s failed %v", a.Target, err))
			}
			if err := s.saveState(st); err != nil {
				return fail(err)
			}
			continue
		}
		e = Entry{Kind: a.Kind, Target: a.Target, NewSHA: sum(a.Content)}
		if a.Kind == "mod" {
			if err := checkModTarget(s.R.GameDir, a.Target); err != nil {
				return fail(err)
			}
		}
		old, err := readOptional(a.Target)
		if err != nil {
			return fail(err)
		}
		if old != nil {
			fi, err := os.Stat(a.Target)
			if err != nil {
				return fail(err)
			}
			e.Existed, e.OldSHA, e.OldMode = true, sum(old), uint32(fi.Mode().Perm())
			e.Backup = filepath.Join(cur.Backups, strconv.Itoa(i)+"-"+filepath.Base(a.Target))
			if err := os.MkdirAll(filepath.Join(s.StateDir, cur.Backups), 0o755); err != nil {
				return fail(err)
			}
			if err := writeAtomic(filepath.Join(s.StateDir, e.Backup), old, 0o644); err != nil {
				return fail(fmt.Errorf("backup %s: %w", a.Target, err))
			}
		} else {
			if e.CreatedDirs, err = mkdirs(filepath.Dir(a.Target)); err != nil {
				return fail(err)
			}
		}
		// Record before writing so a crash mid-write is still restorable.
		cur.Entries = append(cur.Entries, e)
		if err := s.saveState(st); err != nil {
			return fail(err)
		}
		if err := writeAtomic(a.Target, a.Content, 0o644); err != nil {
			return fail(err)
		}
		if err := os.Chmod(a.Target, modeFor(a.ReadOnly)); err != nil {
			return fail(err)
		}
		if got, err := os.ReadFile(a.Target); err != nil || sum(got) != e.NewSHA {
			return fail(fmt.Errorf("verify %s failed (%v)", a.Target, err))
		}
		s.printf("  wrote %s\n", a.Target)
	}
	if len(cur.Entries) == 0 {
		st.Installs = st.Installs[:len(st.Installs)-1]
		s.printf("Nothing to do: everything is already up to date.\n")
		return nil
	}
	cur.Complete = true
	if err := s.saveState(st); err != nil {
		return fail(err)
	}
	s.printf("Installed %d change(s). Backups: %s\nUndo with: gco-install restore\n", len(cur.Entries), filepath.Join(s.StateDir, cur.Backups))
	return nil
}

// restoreRecord reverts the entries of rec in reverse order.
func (s *Session) restoreRecord(rec *Record) error {
	var errs []error
	for i := len(rec.Entries) - 1; i >= 0; i-- {
		e := rec.Entries[i]
		if e.Kind == "registry" {
			if e.Registry != nil {
				if err := adapter.RestoreRegistry(e.Registry); err != nil {
					errs = append(errs, fmt.Errorf("HKCU\\%s: %w", e.Target, err))
				}
			}
			continue
		}
		if e.Kind == "mod" {
			if err := checkModTarget(rec.GameDir, e.Target); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if e.Existed {
			b, err := os.ReadFile(filepath.Join(s.StateDir, e.Backup))
			if err == nil && sum(b) != e.OldSHA {
				err = fmt.Errorf("backup %s is corrupt (hash mismatch)", e.Backup)
			}
			if err == nil {
				err = writeAtomic(e.Target, b, fs.FileMode(e.OldMode))
			}
			if err == nil {
				err = os.Chmod(e.Target, fs.FileMode(e.OldMode))
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", e.Target, err))
			}
			continue
		}
		if fi, err := os.Stat(e.Target); err == nil && fi.Mode().Perm()&0o200 == 0 {
			_ = os.Chmod(e.Target, 0o644)
		}
		if err := os.Remove(e.Target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s: %w", e.Target, err))
		}
		for j := len(e.CreatedDirs) - 1; j >= 0; j-- {
			_ = os.Remove(e.CreatedDirs[j]) // only succeeds if empty
		}
	}
	return errors.Join(errs...)
}

// Restore reverts the last install exactly.
func (s *Session) Restore() error {
	st, err := s.LoadState()
	if err != nil {
		return err
	}
	if len(st.Installs) == 0 {
		return fmt.Errorf("nothing to restore: no install recorded in %s", s.StateDir)
	}
	rec := &st.Installs[len(st.Installs)-1]
	s.printf("Restore install from %s (variant %q, %d change(s)):\n", rec.Time, rec.Variant, len(rec.Entries))
	for _, e := range rec.Entries {
		what := "restore backup"
		if !e.Existed && e.Kind != "registry" {
			what = "delete (created by install)"
		}
		if e.Kind == "registry" {
			what = "restore registry values"
		}
		s.printf("  %-28s %s\n", what, e.Target)
		if e.Kind != "registry" {
			if b, err := readOptional(e.Target); err == nil && b != nil && sum(b) != e.NewSHA {
				s.printf("    ! changed since install; those changes will be lost\n")
			}
		}
	}
	if !s.Confirm("Restore now?") {
		return ErrAborted
	}
	if err := s.restoreRecord(rec); err != nil {
		return fmt.Errorf("restore incomplete (state kept, run restore again): %w", err)
	}
	_ = os.RemoveAll(filepath.Join(s.StateDir, rec.Backups))
	st.Installs = st.Installs[:len(st.Installs)-1]
	if err := s.saveState(st); err != nil {
		return err
	}
	s.printf("Restored.\n")
	return nil
}

// Status prints the last install and whether files changed since.
func (s *Session) Status() error {
	st, err := s.LoadState()
	if err != nil {
		return err
	}
	if len(st.Installs) == 0 {
		s.printf("Not installed (no state in %s).\n", s.StateDir)
		return nil
	}
	rec := st.Installs[len(st.Installs)-1]
	s.printf("Installed variant %q at %s (store %s)\n  game dir: %s\n", rec.Variant, rec.Time, rec.Store, rec.GameDir)
	if !rec.Complete {
		s.printf("  ! install did not complete; run restore\n")
	}
	if rec.BuildID != "" || (s.R != nil && s.R.BuildID != "") {
		now := "unknown"
		if s.R != nil && s.R.BuildID != "" {
			now = s.R.BuildID
		}
		note := ""
		if now != rec.BuildID {
			note = "  (game updated since install: re-run install if settings were reset)"
		}
		s.printf("  steam buildid: then %s, now %s%s\n", rec.BuildID, now, note)
	}
	for _, e := range rec.Entries {
		state := "ok"
		if e.Kind == "registry" {
			if ok, err := adapter.RegistryMatches(e.Target, e.RegVals); err != nil {
				state = "unknown: " + err.Error()
			} else if !ok {
				state = "changed since install"
			}
		} else if b, err := readOptional(e.Target); err != nil {
			state = "unreadable: " + err.Error()
		} else if b == nil {
			state = "missing"
		} else if sum(b) != e.NewSHA {
			state = "changed since install"
		}
		s.printf("  [%s] %s\n", state, e.Target)
	}
	if n := len(st.Installs) - 1; n > 0 {
		s.printf("%d earlier install(s) recorded; each restore undoes one.\n", n)
	}
	return nil
}
