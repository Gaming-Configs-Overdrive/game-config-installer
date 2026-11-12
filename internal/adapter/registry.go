package adapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RegValue is one value of a registry payload: {"<name>": {"type": "dword", "value": 1}}.
type RegValue struct {
	Name string
	Type string // dword, qword, string, binary-utf8
	Num  uint64
	Str  string
}

// RegOld is the pre-install state of one value, stored in state.json for restore.
type RegOld struct {
	Name    string   `json:"name"`
	Existed bool     `json:"existed"`
	Type    uint32   `json:"type,omitempty"`
	Int     uint64   `json:"int,omitempty"`
	Str     string   `json:"str,omitempty"`
	Strs    []string `json:"strs,omitempty"`
	Bin     []byte   `json:"bin,omitempty"`
}

// RegBackup records what ApplyRegistry changed.
type RegBackup struct {
	Key        string   `json:"key"` // Software\... below HKCU
	KeyExisted bool     `json:"keyExisted"`
	Values     []RegOld `json:"values"`
}

// RegistryKey converts a manifest target "HKCU/Software/A/B" to `Software\A\B`.
func RegistryKey(target string) (string, error) {
	rest, ok := strings.CutPrefix(target, "HKCU/")
	if !ok || !strings.HasPrefix(rest, "Software/") || strings.Contains(rest, "..") {
		return "", fmt.Errorf("registry target %q must be HKCU/Software/<...>", target)
	}
	return strings.ReplaceAll(strings.Trim(rest, "/"), "/", `\`), nil
}

// ParseRegistryPatch validates a registry payload; values are returned sorted by name.
func ParseRegistryPatch(b []byte) ([]RegValue, error) {
	var raw map[string]struct {
		Type  string          `json:"type"`
		Value json.RawMessage `json:"value"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("registry payload: %w", err)
	}
	var out []RegValue
	for name, r := range raw {
		v := RegValue{Name: name, Type: r.Type}
		var err error
		switch r.Type {
		case "dword", "qword":
			err = json.Unmarshal(r.Value, &v.Num)
			if err == nil && r.Type == "dword" && v.Num > 0xFFFFFFFF {
				err = fmt.Errorf("dword out of range")
			}
		case "string", "binary-utf8":
			err = json.Unmarshal(r.Value, &v.Str)
		default:
			err = fmt.Errorf("unknown type %q", r.Type)
		}
		if err != nil {
			return nil, fmt.Errorf("registry payload %q: %w", name, err)
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
