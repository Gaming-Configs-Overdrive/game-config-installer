//go:build !windows

package adapter

import "errors"

// shortcut: no registry support outside Windows. Proton keeps HKCU in
// compatdata/<appid>/pfx/user.reg; editing that text file is possible but untested,
// so registry entries are reported for manual application instead.
const RegistrySupported = false

var errRegistry = errors.New("registry targets are not supported on this OS (Proton: apply manually, e.g. via protontricks regedit)")

func ApplyRegistry(string, []RegValue) (*RegBackup, error) { return nil, errRegistry }
func RestoreRegistry(*RegBackup) error                     { return errRegistry }
func RegistryMatches(string, []RegValue) (bool, error)     { return false, errRegistry }
