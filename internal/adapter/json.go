package adapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// jv is an order-preserving JSON value: *jobj, []any (of jv), or a scalar (json.Number, string, bool, nil).
type jobj struct {
	keys []string
	vals map[string]any
}

func decodeJSON(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("json: trailing data")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("json: %w", err)
	}
	switch tok {
	case json.Delim('{'):
		o := &jobj{vals: map[string]any{}}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("json: %w", err)
			}
			k := kt.(string)
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			if _, dup := o.vals[k]; !dup {
				o.keys = append(o.keys, k)
			}
			o.vals[k] = v
		}
		_, err = dec.Token()
		return o, err
	case json.Delim('['):
		arr := []any{}
		for dec.More() {
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		_, err = dec.Token()
		return arr, err
	}
	return tok, nil
}

// arrayKey returns the identity field ("name", or "group_name" for Cyberpunk UserSettings
// groups) shared by all objects in a, or "".
func arrayKey(a []any) string {
	for _, k := range []string{"name", "group_name"} {
		ok := len(a) > 0
		for _, e := range a {
			o, isObj := e.(*jobj)
			if !isObj {
				ok = false
				break
			}
			if _, has := o.vals[k].(string); !has {
				ok = false
				break
			}
		}
		if ok {
			return k
		}
	}
	return ""
}

func mergeJSONValue(orig, patch any) any {
	switch p := patch.(type) {
	case *jobj:
		o, ok := orig.(*jobj)
		if !ok {
			return p
		}
		for _, k := range p.keys {
			if ov, exists := o.vals[k]; exists {
				o.vals[k] = mergeJSONValue(ov, p.vals[k])
			} else {
				o.keys = append(o.keys, k)
				o.vals[k] = p.vals[k]
			}
		}
		return o
	case []any:
		o, ok := orig.([]any)
		key := arrayKey(p)
		if !ok || key == "" || arrayKey(o) != key {
			return p
		}
		for _, pe := range p {
			pname := pe.(*jobj).vals[key]
			found := false
			for i, oe := range o {
				if oe.(*jobj).vals[key] == pname {
					o[i] = mergeJSONValue(oe, pe)
					found = true
					break
				}
			}
			if !found {
				o = append(o, pe)
			}
		}
		return o
	}
	return patch
}

// detectIndent returns the indentation unit used by the first indented line (default 2 spaces).
func detectIndent(s string) string {
	for _, line := range strings.Split(s, "\n")[1:] {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed != "" && len(trimmed) < len(line) {
			return line[:len(line)-len(trimmed)]
		}
	}
	return "  "
}

func writeJSON(b *bytes.Buffer, v any, indent string, depth int) {
	nl := func(d int) {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat(indent, d))
	}
	switch x := v.(type) {
	case *jobj:
		if len(x.keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, k := range x.keys {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(depth + 1)
			writeScalar(b, k)
			b.WriteString(": ")
			writeJSON(b, x.vals[k], indent, depth+1)
		}
		nl(depth)
		b.WriteByte('}')
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(depth + 1)
			writeJSON(b, e, indent, depth+1)
		}
		nl(depth)
		b.WriteByte(']')
	default:
		writeScalar(b, x)
	}
}

func writeScalar(b *bytes.Buffer, v any) {
	enc := json.NewEncoder(b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	b.Truncate(b.Len() - 1) // Encode appends '\n'
}

// MergeJSON deep-merges patch into orig. Objects merge by key (order kept), arrays of
// objects with a "name"/"group_name" field merge by that field, other arrays are replaced.
func MergeJSON(orig, patch string) (string, error) {
	p, err := decodeJSON(patch)
	if err != nil {
		return "", fmt.Errorf("payload %w", err)
	}
	if strings.TrimSpace(orig) == "" {
		orig = "{}"
	}
	o, err := decodeJSON(orig)
	if err != nil {
		return "", fmt.Errorf("target %w", err)
	}
	var b bytes.Buffer
	writeJSON(&b, mergeJSONValue(o, p), detectIndent(orig), 0)
	if strings.HasSuffix(orig, "\n") || strings.TrimSpace(orig) == "{}" {
		b.WriteByte('\n')
	}
	return b.String(), nil
}
