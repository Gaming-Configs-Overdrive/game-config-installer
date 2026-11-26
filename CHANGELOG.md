# Changelog

## [Unreleased]

### Added

- Install and restore extracted upstream mod files with `install --mod-payloads`.

## [1.0.0] - 2026-11-12

### Added

- `gco-install` with `install`, `restore`, `status` and `detect`.
- Store detection for Steam (incl. libraries, userdata, Proton prefix), Epic, GOG and Xbox.
- Format adapters `ini`, `json`, `kv`, `xml`, `registry` and `opaque` that keep comments,
  key order, encoding (UTF-8 / UTF-8 BOM / UTF-16LE BOM) and line endings.
- Backups and `state.json` per install, atomic writes, verification and exact restore.
- Bundled mods (`distribute: bundle`) restricted to `mods.layout`; link mods are listed only.
- Wrappers `install.bat` and `install.sh`.
