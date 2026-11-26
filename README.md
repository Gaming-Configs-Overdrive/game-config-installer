# game-config-installer

> [Deutsche Readme Version hier](./README.de.md)

`gco-install` applies the configs and prepared mods of a
[Gaming-Configs-Overdrive](https://github.com/Gaming-Configs-Overdrive) game repo.
It reads the repo's `game.yml`, finds the game, shows a plan, backs up every file it
touches and can undo the last install exactly. It ships in every game's
`fullrelease.zip` next to `install.bat` / `install.sh`.

No network access, no admin rights, no writes outside the resolved game and user folders.

## Usage

Unpack `fullrelease.zip`, then double-click `install.bat` (Windows) or run
`./install.sh` (Linux; `chmod +x install.sh gco-install` once if needed).

```text
gco-install [install|restore|status|detect] [flags]

  install   detect the game, show the plan, back up and apply (default)
  restore   undo the last install exactly
  status    installed variant, time, files changed since, Steam buildid then vs. now
  detect    detected installs and resolved path variables

  --variant X        variant to install (default: ask; first one with --yes)
  --dry-run          show the plan only
  --game-dir PATH    game folder, skips store detection
  --manifest PATH    game.yml (default: next to the binary, else current directory)
  --mod-payloads DIR extracted linked mods grouped by mod ID
  --store S          only steam | epic | gog | xbox
  --steam-user ID    Steam userdata id when several accounts exist
  --yes              no questions
```

Exit codes: `0` ok, `1` error, `2` usage, `3` game not found, `4` game running, `5` aborted.

## Install linked mods

Download linked mods from their original sources or use the game's staging
helper when provided. Under a separate directory, extract each mod into a
folder named after its ID from `game.yml`, with paths relative to the game root.
For example, `payloads/example-mod/mods/ExampleMod/plugin.dll` is installed at
`{GAME_DIR}/mods/ExampleMod/plugin.dll`.

```text
gco-install install --mod-payloads payloads --dry-run
gco-install install --mod-payloads payloads
```

Supply every required linked mod. A missing optional mod is skipped. The plan
rejects files outside `mods.layout`, symlinks and conflicting destinations.
Installation and restore use the regular backups. Follow the game README for
loader prerequisites and mod activation. Without the flag, linked mods are
shown as source links.

## What it does

1. **Detect** `{GAME_DIR}` (the `detect.exe` file from `game.yml` must exist):
   - Steam: `HKCU\Software\Valve\Steam\SteamPath` (Windows) or `~/.local/share/Steam`,
     `~/.steam/steam`, Flatpak (Linux); all libraries from `libraryfolders.vdf`,
     `appmanifest_<appid>.acf` for `installdir` and `buildid`. `{STEAM_USERDATA}` is the
     only account, or the one with the newest `config/localconfig.vdf`, or `--steam-user`.
   - Epic: `%PROGRAMDATA%\Epic\EpicGamesLauncher\Data\Manifests\*.item`
     (matched by `AppName`, alternatively `CatalogItemId`).
   - GOG: `HKLM\SOFTWARE\(WOW6432Node\)GOG.com\Games\<id>` value `path`.
   - Xbox: `<drive>:\XboxGames\<folder>\Content`; sets `{UE_PLATFORM}` to `WinGDK`.
2. **Resolve paths**: Windows user folders via Known Folders (follows OneDrive
   redirection). On Linux the Windows folders map into the Proton prefix
   `steamapps/compatdata/<appid>/pfx/drive_c/users/steamuser/...`. Every target must stay
   inside the root of its variable; `src` must stay inside the manifest folder.
3. **Plan**: per file target, strategy, new/modify, and warnings (`cloudSynced`,
   `survivesPatch: false`, `onlineRisk`, `readOnly`), plus launch options, Linux notes
   and staged mods or their source links (`distribute: link`).
4. **Apply** (after confirmation, refused while a process from `processes` runs):
   backup to `<state>/backups/<timestamp>/`, record in `<state>/state.json`, atomic write
   (temp file + rename), read-only flag as in the manifest, SHA-256 verification. Any
   failure rolls the whole run back.

State folder: `%LOCALAPPDATA%\gaming-configs-overdrive\<id>\` (Windows),
`${XDG_STATE_HOME:-~/.local/state}/gaming-configs-overdrive/<id>/` (Linux). Installs are
stacked; each `restore` undoes one (restores backups and read-only flags, deletes files
and folders it created, resets registry values).

## Formats

| `format` | `merge` behaviour |
|---|---|
| `ini` | per section/key, case-insensitive; comments and unknown lines kept; UE array lines (`+Key=`, `-Key=`, `.Key=`, `!Key=`) appended once |
| `json` | deep merge, key order kept; arrays of objects with `name` (or `group_name`, Cyberpunk `UserSettings.json`) merged by that field, other arrays replaced; indentation detected |
| `kv` | `key value`, `key "value"`, `seta key "value"`, `bind "k" "cmd"`; per key, case-insensitive, quote style and `//` comments kept; new keys go before the closing `}` of braced files |
| `xml` | attributes of patch elements are set on elements with the same tag path; everything else unchanged |
| `registry` | Windows only; payload `{"Name": {"type": "dword\|qword\|string\|binary-utf8", "value": ...}}`, target `HKCU/Software/...`; every strategy sets the listed values |
| `opaque` | only `replace` / `create-if-missing` |

`encoding: auto` keeps UTF-8, UTF-8 BOM or UTF-16LE BOM of the existing file, as well as
CRLF/LF. Snowdrop-style Lua tables and other formats go through `opaque`.

## Development

Go version: see `go.mod`.

```bash
go vet ./...
go test ./...      # includes an end-to-end install -> status -> restore run
GOOS=windows GOARCH=amd64 go build -o bin/gco-install.exe ./cmd/gco-install
GOOS=linux   GOARCH=amd64 go build -o bin/gco-install     ./cmd/gco-install
```

`GCO_ROOT_OVERRIDE=<dir>` maps all user folders to `<dir>/<VARIABLE>` and the state to
`<dir>/state`. The tests use it; it is also handy for trying a manifest without touching
real folders (combine with `--game-dir`). `testdata/game.yml` is a sample manifest with payload.

The manifest contract lives in
[game-config-skeleton/docs/ARCHITECTURE.md](https://github.com/Gaming-Configs-Overdrive/game-config-skeleton/blob/main/docs/ARCHITECTURE.md).

## License

[MIT](./LICENSE)
