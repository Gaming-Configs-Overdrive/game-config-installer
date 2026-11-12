package adapter

import "strings"

type kvLine struct {
	key              string // normalised (lower-case) key
	val              string // unquoted value
	valStart, valEnd int    // byte range of the value token in the line
	quoted           bool
}

// readTok reads a bare or "quoted" token starting at i (after whitespace).
func readTok(s string, i int) (tok string, start, end int, quoted bool) {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	start = i
	if i >= len(s) || strings.HasPrefix(s[i:], "//") {
		return "", start, start, false
	}
	if s[i] == '"' {
		j := strings.IndexByte(s[i+1:], '"')
		if j < 0 {
			return s[i+1:], start, len(s), true
		}
		return s[i+1 : i+1+j], start, i + 2 + j, true
	}
	j := i
	for j < len(s) && s[j] != ' ' && s[j] != '\t' {
		j++
	}
	return s[i:j], start, j, false
}

// parseKV parses `key "value"`, `key value`, `seta key "value"` and `bind "k" "cmd"` lines.
func parseKV(line string) (kvLine, bool) {
	tok, _, end, _ := readTok(line, 0)
	if tok == "" || tok == "{" || tok == "}" {
		return kvLine{}, false
	}
	key := strings.ToLower(tok)
	if key == "seta" || key == "set" {
		tok, _, end, _ = readTok(line, end)
		key = "seta " + strings.ToLower(tok)
	}
	// shortcut: bind/alias use the first argument as part of the key; other multi-argument commands are not modelled.
	if strings.HasPrefix(key, "bind") || key == "alias" {
		tok, _, end, _ = readTok(line, end)
		key += " " + strings.ToLower(tok)
	}
	val, vs, ve, q := readTok(line, end)
	if vs == ve {
		return kvLine{}, false
	}
	return kvLine{key: key, val: val, valStart: vs, valEnd: ve, quoted: q}, true
}

// MergeKV merges Source-engine style key/value lines by key (case-insensitive),
// keeping the original quote style, comments and unknown lines.
func MergeKV(orig, patch string) (string, error) {
	lines := strings.Split(orig, "\n")
	for _, pl := range strings.Split(patch, "\n") {
		p, ok := parseKV(pl)
		if !ok {
			continue
		}
		idx := -1
		for i, l := range lines {
			if o, ok := parseKV(l); ok && o.key == p.key {
				idx = i
			}
		}
		if idx >= 0 {
			o, _ := parseKV(lines[idx])
			v := p.val
			if o.quoted || v == "" || strings.ContainsAny(v, " \t") {
				v = `"` + v + `"`
			}
			lines[idx] = lines[idx][:o.valStart] + v + lines[idx][o.valEnd:]
			continue
		}
		// New key: before the closing brace of a braced file (videoconfig.txt), else at the end.
		at := len(lines)
		for at > 0 && strings.TrimSpace(lines[at-1]) == "" {
			at--
		}
		indent := ""
		if at > 0 && strings.TrimSpace(lines[at-1]) == "}" {
			at--
			indent = "\t"
		}
		lines = append(lines[:at], append([]string{indent + strings.TrimSpace(pl)}, lines[at:]...)...)
	}
	return strings.Join(lines, "\n"), nil
}
