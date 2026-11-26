# game-config-installer

> [English Readme here](./README.md)

`gco-install` spielt die Configs und vorbereiteten Mods eines
[Gaming-Configs-Overdrive](https://github.com/Gaming-Configs-Overdrive)-Spiel-Repos ein.
Es liest die `game.yml` des Repos, findet das Spiel, zeigt einen Plan, sichert jede
berührte Datei und kann den letzten Install exakt zurückdrehen. Es liegt in jeder
`fullrelease.zip` neben `install.bat` / `install.sh`.

Kein Netzwerkzugriff, keine Admin-Rechte, keine Schreibzugriffe außerhalb der
aufgelösten Spiel- und Benutzerordner.

## Benutzung

`fullrelease.zip` entpacken, dann `install.bat` doppelklicken (Windows) oder
`./install.sh` ausführen (Linux; ggf. einmal `chmod +x install.sh gco-install`).

```text
gco-install [install|restore|status|detect] [Flags]

  install   Spiel finden, Plan zeigen, sichern und anwenden (Standard)
  restore   letzten Install exakt rückgängig machen
  status    installierte Variante, Zeitpunkt, seitdem geänderte Dateien, Steam-buildid damals/jetzt
  detect    gefundene Installationen und aufgelöste Pfadvariablen

  --variant X        Variante (Standard: Nachfrage; mit --yes die erste)
  --dry-run          nur den Plan zeigen
  --game-dir PFAD    Spielordner, überspringt die Store-Erkennung
  --manifest PFAD    game.yml (Standard: neben dem Binary, sonst aktueller Ordner)
  --mod-payloads ORDNER entpackte verlinkte Mods nach Mod-ID
  --store S          nur steam | epic | gog | xbox
  --steam-user ID    Steam-userdata-ID bei mehreren Konten
  --yes              keine Rückfragen
```

Exit-Codes: `0` ok, `1` Fehler, `2` Aufruf, `3` Spiel nicht gefunden, `4` Spiel läuft, `5` abgebrochen.

## Verlinkte Mods installieren

Lade die Mods aus ihren Originalquellen oder verwende das Vorbereitungsskript
des Spiel-Repos. Entpacke jeden Mod in einem separaten Ordner unter seiner ID
aus `game.yml`. Die Pfade darin sind relativ zum Spielordner. Aus
`payloads/beispiel-mod/mods/BeispielMod/plugin.dll` wird
`{GAME_DIR}/mods/BeispielMod/plugin.dll`.

```text
gco-install install --mod-payloads payloads --dry-run
gco-install install --mod-payloads payloads
```

Lege alle erforderlichen verlinkten Mods bereit. Fehlende optionale Mods
werden übersprungen. Pfade außerhalb von `mods.layout`, Symlinks und
Zielkonflikte führen zum Abbruch. Installation und Wiederherstellung nutzen
die regulären Backups. Hinweise zu Mod-Loadern und Aktivierung stehen in der
Spiel-README. Ohne den Parameter zeigt der Installer die Originalquellen an.

## Ablauf

1. **Erkennen** von `{GAME_DIR}` (die `detect.exe` aus `game.yml` muss existieren):
   - Steam: `HKCU\Software\Valve\Steam\SteamPath` (Windows) bzw. `~/.local/share/Steam`,
     `~/.steam/steam`, Flatpak (Linux); alle Libraries aus `libraryfolders.vdf`,
     `appmanifest_<appid>.acf` für `installdir` und `buildid`. `{STEAM_USERDATA}` ist das
     einzige Konto, sonst das mit der neuesten `config/localconfig.vdf`, sonst `--steam-user`.
   - Epic: `%PROGRAMDATA%\Epic\EpicGamesLauncher\Data\Manifests\*.item`
     (Abgleich über `AppName`, alternativ `CatalogItemId`).
   - GOG: `HKLM\SOFTWARE\(WOW6432Node\)GOG.com\Games\<id>`, Wert `path`.
   - Xbox: `<Laufwerk>:\XboxGames\<folder>\Content`; setzt `{UE_PLATFORM}` auf `WinGDK`.
2. **Pfade auflösen**: Windows-Benutzerordner über Known Folders (folgt der
   OneDrive-Umleitung). Unter Linux werden die Windows-Ordner auf das Proton-Prefix
   `steamapps/compatdata/<appid>/pfx/drive_c/users/steamuser/...` abgebildet. Jedes Ziel
   muss im Root seiner Variable bleiben, `src` im Manifest-Ordner.
3. **Plan**: pro Datei Ziel, Strategie, neu/ändern und Warnungen (`cloudSynced`,
   `survivesPatch: false`, `onlineRisk`, `readOnly`), dazu Startoptionen, Linux-Hinweise
   und vorbereitete Mods oder ihre Originalquellen (`distribute: link`).
4. **Anwenden** (nach Bestätigung; verweigert, solange ein Prozess aus `processes` läuft):
   Backup nach `<state>/backups/<Zeitstempel>/`, Eintrag in `<state>/state.json`, atomares
   Schreiben (Temp-Datei + Rename), Schreibschutz laut Manifest, SHA-256-Prüfung. Jeder
   Fehler rollt den gesamten Lauf zurück.

State-Ordner: `%LOCALAPPDATA%\gaming-configs-overdrive\<id>\` (Windows),
`${XDG_STATE_HOME:-~/.local/state}/gaming-configs-overdrive/<id>/` (Linux). Installs werden
gestapelt; jedes `restore` macht einen rückgängig (Backups und Schreibschutz zurück,
angelegte Dateien und Ordner löschen, Registry-Werte zurücksetzen).

## Formate

| `format` | Verhalten bei `merge` |
|---|---|
| `ini` | pro Section/Key, ohne Groß-/Kleinschreibung; Kommentare und unbekannte Zeilen bleiben; UE-Array-Zeilen (`+Key=`, `-Key=`, `.Key=`, `!Key=`) werden einmalig angehängt |
| `json` | Deep-Merge, Key-Reihenfolge bleibt; Arrays aus Objekten mit `name` (oder `group_name`, Cyberpunk `UserSettings.json`) per Feld gemergt, andere Arrays ersetzt; Einrückung wird erkannt |
| `kv` | `key value`, `key "value"`, `seta key "value"`, `bind "k" "cmd"`; pro Key ohne Groß-/Kleinschreibung, Quote-Stil und `//`-Kommentare bleiben; neue Keys vor die schließende `}` geklammerter Dateien |
| `xml` | Attribute der Patch-Elemente werden auf Elemente mit gleichem Tag-Pfad gesetzt; alles andere bleibt |
| `registry` | nur Windows; Payload `{"Name": {"type": "dword\|qword\|string\|binary-utf8", "value": ...}}`, Ziel `HKCU/Software/...`; jede Strategie setzt die gelisteten Werte |
| `opaque` | nur `replace` / `create-if-missing` |

`encoding: auto` behält UTF-8, UTF-8-BOM oder UTF-16LE-BOM der vorhandenen Datei sowie
CRLF/LF. Snowdrop-Lua-Tabellen und andere Formate laufen über `opaque`.

## Entwicklung

Go-Version: siehe `go.mod`.

```bash
go vet ./...
go test ./...      # inkl. Ende-zu-Ende-Lauf install -> status -> restore
GOOS=windows GOARCH=amd64 go build -o bin/gco-install.exe ./cmd/gco-install
GOOS=linux   GOARCH=amd64 go build -o bin/gco-install     ./cmd/gco-install
```

`GCO_ROOT_OVERRIDE=<ordner>` legt alle Benutzerordner nach `<ordner>/<VARIABLE>` und den
State nach `<ordner>/state`. Die Tests nutzen das; es eignet sich auch zum gefahrlosen
Ausprobieren eines Manifests (zusammen mit `--game-dir`). `testdata/game.yml` ist ein
Beispiel-Manifest mit Payload.

Der Manifest-Vertrag steht in
[game-config-skeleton/docs/ARCHITECTURE.md](https://github.com/Gaming-Configs-Overdrive/game-config-skeleton/blob/main/docs/ARCHITECTURE.md).

## Lizenz

[MIT](./LICENSE)
