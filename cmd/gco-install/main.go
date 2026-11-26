// Command gco-install applies Gaming-Configs-Overdrive configs described by game.yml.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/detect"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/install"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/manifest"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/paths"
)

// Exit codes.
const (
	exitOK       = 0
	exitError    = 1
	exitUsage    = 2
	exitNotFound = 3
	exitRunning  = 4
	exitAborted  = 5
)

var version = "dev"

const usage = `gco-install %s - apply Gaming-Configs-Overdrive configs

Usage: gco-install [install|restore|status|detect] [flags]

  install   detect the game, show the plan, back up and apply (default)
  restore   undo the last install exactly
  status    show the installed variant and whether files changed since
  detect    show detected installs and resolved paths

Flags:
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gco-install", flag.ContinueOnError)
	fs.SetOutput(stderr)
	variant := fs.String("variant", "", "variant to install (default: ask, or first with --yes)")
	dryRun := fs.Bool("dry-run", false, "show the plan only, change nothing")
	gameDir := fs.String("game-dir", "", "game directory (skips store detection)")
	manifestPath := fs.String("manifest", "", "path to game.yml (default: next to the binary, else current directory)")
	modPayloads := fs.String("mod-payloads", "", "directory containing extracted linked mods, grouped by manifest mod ID")
	yes := fs.Bool("yes", false, "do not ask for confirmation")
	store := fs.String("store", "", "only use this store: steam|epic|gog|xbox")
	steamUser := fs.String("steam-user", "", "Steam userdata id when several users exist")
	fs.Usage = func() {
		fmt.Fprintf(stderr, usage, version)
		fs.PrintDefaults()
		fmt.Fprintf(stderr, "\nExit codes: 0 ok, 1 error, 2 usage, 3 game not found, 4 game running, 5 aborted\n")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	cmd := "install"
	if fs.NArg() > 0 {
		cmd = fs.Arg(0)
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return exitUsage
		}
		if fs.NArg() > 0 {
			fmt.Fprintf(stderr, "unexpected argument %q\n", fs.Arg(0))
			return exitUsage
		}
	}
	switch cmd {
	case "install", "restore", "status", "detect":
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", cmd)
		fs.Usage()
		return exitUsage
	}
	if *store != "" && *store != "steam" && *store != "epic" && *store != "gog" && *store != "xbox" {
		fmt.Fprintf(stderr, "invalid --store %q\n", *store)
		return exitUsage
	}
	if *modPayloads != "" && cmd != "install" {
		fmt.Fprintln(stderr, "--mod-payloads is only valid for install")
		return exitUsage
	}

	err := execute(cmd, opts{variant: *variant, dryRun: *dryRun, gameDir: *gameDir, manifest: *manifestPath, yes: *yes, store: *store, steamUser: *steamUser, modPayloads: *modPayloads}, stdin, stdout)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, install.ErrAborted):
		fmt.Fprintln(stderr, "Aborted, nothing changed.")
		return exitAborted
	}
	fmt.Fprintf(stderr, "Error: %v\n", err)
	switch {
	case errors.Is(err, detect.ErrNotFound):
		fmt.Fprintln(stderr, "Hint: pass --game-dir <path to the game folder>.")
		return exitNotFound
	case errors.Is(err, install.ErrRunning):
		return exitRunning
	}
	return exitError
}

type opts struct {
	variant, gameDir, manifest string
	dryRun                     bool
	yes                        bool
	store, steamUser           string
	modPayloads                string
}

// defaultManifest prefers game.yml next to the binary, then the working directory.
func defaultManifest() string {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "game.yml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "game.yml"
}

func execute(cmd string, o opts, stdin io.Reader, out io.Writer) error {
	if o.manifest == "" {
		o.manifest = defaultManifest()
	}
	m, err := manifest.Load(o.manifest)
	if err != nil {
		return err
	}
	stateDir, err := paths.StateDir(m.ID)
	if err != nil {
		return err
	}
	s := &install.Session{M: m, StateDir: stateDir, ModPayloads: o.modPayloads, Yes: o.yes, In: bufio.NewReader(stdin), Out: out}
	dopts := detect.Options{Store: o.store, GameDir: o.gameDir, SteamUser: o.steamUser}

	switch cmd {
	case "status":
		s.R, _ = detect.Find(m, dopts) // for the current buildid; status works without detection
		return s.Status()
	case "restore":
		return s.Restore()
	case "detect":
		var all []*detect.Result
		if o.gameDir != "" {
			r, err := detect.Find(m, dopts)
			if err != nil {
				return err
			}
			all = []*detect.Result{r}
		} else if all, err = detect.FindAll(m, dopts); err != nil {
			return err
		}
		for i, r := range all {
			if i > 0 {
				fmt.Fprintln(out)
			}
			s.R = r
			if s.Roots, err = paths.Build(r); err != nil {
				return err
			}
			s.PrintHeader()
			for _, v := range manifest.PathVars {
				if d, ok := s.Roots.Dirs[v]; ok {
					fmt.Fprintf(out, "  {%s} = %s\n", v, d)
				} else if v == "UE_PLATFORM" {
					fmt.Fprintf(out, "  {%s} = %s\n", v, s.Roots.UEPlatform)
				} else if reason := s.Roots.Missing[v]; reason != "" {
					fmt.Fprintf(out, "  {%s} unavailable: %s\n", v, reason)
				}
			}
		}
		fmt.Fprintf(out, "State dir: %s\n", stateDir)
		return nil
	}

	// install
	if s.R, err = detect.Find(m, dopts); err != nil {
		return err
	}
	if s.Roots, err = paths.Build(s.R); err != nil {
		return err
	}
	s.PrintHeader()
	variant, err := s.SelectVariant(o.variant)
	if err != nil {
		return err
	}
	acts, err := s.Plan(variant)
	if err != nil {
		return err
	}
	s.PrintPlan(variant, acts)
	if o.dryRun {
		fmt.Fprintln(out, "Dry run: nothing changed.")
		return nil
	}
	if !s.Confirm("Apply these changes?") {
		return install.ErrAborted
	}
	return s.Apply(variant, acts)
}
