package paths

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// knownFolders uses SHGetKnownFolderPath so OneDrive-redirected folders resolve correctly.
func knownFolders() (map[string]string, error) {
	ids := map[string]*windows.KNOWNFOLDERID{
		"DOCUMENTS":    windows.FOLDERID_Documents,
		"SAVED_GAMES":  windows.FOLDERID_SavedGames,
		"LOCALAPPDATA": windows.FOLDERID_LocalAppData,
		"APPDATA":      windows.FOLDERID_RoamingAppData,
		"LOCALLOW":     windows.FOLDERID_LocalAppDataLow,
		"USERPROFILE":  windows.FOLDERID_Profile,
	}
	out := map[string]string{}
	for k, id := range ids {
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
		if err != nil {
			return nil, fmt.Errorf("known folder %s: %w", k, err)
		}
		out[k] = p
	}
	return out, nil
}
