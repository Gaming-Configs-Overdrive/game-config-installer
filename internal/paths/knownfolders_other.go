//go:build !windows

package paths

import "errors"

func knownFolders() (map[string]string, error) {
	return nil, errors.New("known folders are Windows-only")
}
