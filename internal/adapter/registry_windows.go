package adapter

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// RegistrySupported reports whether registry targets can be applied on this OS.
const RegistrySupported = true

// ApplyRegistry writes the values below HKCU and returns the previous state.
func ApplyRegistry(key string, vals []RegValue) (*RegBackup, error) {
	bk := &RegBackup{Key: key}
	if k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE); err == nil {
		bk.KeyExisted = true
		for _, v := range vals {
			old, err := readOld(k, v.Name)
			if err != nil {
				k.Close()
				return nil, err
			}
			bk.Values = append(bk.Values, old)
		}
		k.Close()
	} else {
		for _, v := range vals {
			bk.Values = append(bk.Values, RegOld{Name: v.Name})
		}
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
	if err != nil {
		return nil, fmt.Errorf("open HKCU\\%s: %w", key, err)
	}
	defer k.Close()
	for _, v := range vals {
		switch v.Type {
		case "dword":
			err = k.SetDWordValue(v.Name, uint32(v.Num))
		case "qword":
			err = k.SetQWordValue(v.Name, v.Num)
		case "string":
			err = k.SetStringValue(v.Name, v.Str)
		case "binary-utf8":
			err = k.SetBinaryValue(v.Name, []byte(v.Str))
		}
		if err != nil {
			return bk, fmt.Errorf("set HKCU\\%s\\%s: %w", key, v.Name, err)
		}
	}
	return bk, nil
}

func readOld(k registry.Key, name string) (RegOld, error) {
	o := RegOld{Name: name}
	_, typ, err := k.GetValue(name, nil)
	if errors.Is(err, registry.ErrNotExist) {
		return o, nil
	}
	if err != nil && !errors.Is(err, registry.ErrShortBuffer) {
		return o, err
	}
	o.Existed, o.Type = true, typ
	switch typ {
	case registry.DWORD, registry.QWORD:
		o.Int, _, err = k.GetIntegerValue(name)
	case registry.SZ, registry.EXPAND_SZ:
		o.Str, _, err = k.GetStringValue(name)
	case registry.MULTI_SZ:
		o.Strs, _, err = k.GetStringsValue(name)
	case registry.BINARY:
		o.Bin, _, err = k.GetBinaryValue(name)
	default:
		err = fmt.Errorf("value %q has unsupported registry type %d; refusing to overwrite", name, typ)
	}
	return o, err
}

// RestoreRegistry puts back the values recorded by ApplyRegistry.
func RestoreRegistry(bk *RegBackup) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, bk.Key, registry.SET_VALUE|registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, o := range bk.Values {
		var e error
		switch {
		case !o.Existed:
			e = k.DeleteValue(o.Name)
			if errors.Is(e, registry.ErrNotExist) {
				e = nil
			}
		case o.Type == registry.DWORD:
			e = k.SetDWordValue(o.Name, uint32(o.Int))
		case o.Type == registry.QWORD:
			e = k.SetQWordValue(o.Name, o.Int)
		case o.Type == registry.SZ:
			e = k.SetStringValue(o.Name, o.Str)
		case o.Type == registry.EXPAND_SZ:
			e = k.SetExpandStringValue(o.Name, o.Str)
		case o.Type == registry.MULTI_SZ:
			e = k.SetStringsValue(o.Name, o.Strs)
		case o.Type == registry.BINARY:
			e = k.SetBinaryValue(o.Name, o.Bin)
		}
		if e != nil {
			errs = append(errs, fmt.Errorf("%s: %w", o.Name, e))
		}
	}
	k.Close()
	if !bk.KeyExisted && len(errs) == 0 {
		_ = registry.DeleteKey(registry.CURRENT_USER, bk.Key) // fails harmlessly if not empty
	}
	return errors.Join(errs...)
}

// RegistryMatches reports whether all values currently equal vals.
func RegistryMatches(key string, vals []RegValue) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()
	for _, v := range vals {
		o, err := readOld(k, v.Name)
		if err != nil || !o.Existed {
			return false, err
		}
		switch v.Type {
		case "dword", "qword":
			if o.Int != v.Num {
				return false, nil
			}
		case "string":
			if o.Str != v.Str {
				return false, nil
			}
		case "binary-utf8":
			if string(o.Bin) != v.Str {
				return false, nil
			}
		}
	}
	return true, nil
}
