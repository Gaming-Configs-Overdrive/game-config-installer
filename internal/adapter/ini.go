package adapter

import "strings"

type iniSection struct {
	name  string // "" = lines before the first header
	lines []string
}

func parseINI(s string) []*iniSection {
	secs := []*iniSection{{}}
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			secs = append(secs, &iniSection{name: t[1 : len(t)-1], lines: []string{line}})
			continue
		}
		cur := secs[len(secs)-1]
		cur.lines = append(cur.lines, line)
	}
	return secs
}

// iniKey returns the key of a "key=value" line, or "" for comments/blank/other lines.
func iniKey(line string) (key, rawKey string) {
	t := strings.TrimSpace(line)
	if t == "" || t[0] == ';' || t[0] == '#' || t[0] == '[' {
		return "", ""
	}
	i := strings.IndexByte(line, '=')
	if i < 0 {
		return "", ""
	}
	return strings.ToLower(strings.TrimSpace(line[:i])), line[:i]
}

// isArrayOp reports UE array syntax (+Key= add, -Key= remove, .Key= add dup, !Key= clear).
func isArrayOp(key string) bool {
	return key != "" && strings.ContainsRune("+-.!", rune(key[0]))
}

// MergeINI merges patch into orig per section/key (case-insensitive). Unknown lines and
// comments are kept; UE array operations are appended (once) instead of overwritten.
func MergeINI(orig, patch string) (string, error) {
	secs := parseINI(orig)
	find := func(name string) *iniSection {
		for _, s := range secs {
			if strings.EqualFold(s.name, name) {
				return s
			}
		}
		return nil
	}
	for _, ps := range parseINI(patch) {
		sec := find(ps.name)
		if sec == nil {
			sec = &iniSection{name: ps.name, lines: []string{"[" + ps.name + "]"}}
			if last := secs[len(secs)-1]; len(last.lines) > 0 && strings.TrimSpace(last.lines[len(last.lines)-1]) != "" {
				last.lines = append(last.lines, "")
			}
			secs = append(secs, sec)
		}
		for _, pl := range ps.lines {
			key, _ := iniKey(pl)
			if key == "" {
				continue
			}
			val := pl[strings.IndexByte(pl, '=')+1:]
			if isArrayOp(key) {
				if !hasLine(sec.lines, pl) {
					insertINI(sec, strings.TrimSpace(pl))
				}
				continue
			}
			idx := -1
			for i, l := range sec.lines {
				if k, _ := iniKey(l); k == key {
					idx = i
				}
			}
			if idx >= 0 {
				_, raw := iniKey(sec.lines[idx])
				sec.lines[idx] = raw + "=" + strings.TrimSpace(val)
			} else {
				insertINI(sec, strings.TrimSpace(pl))
			}
		}
	}
	var out []string
	for _, s := range secs {
		out = append(out, s.lines...)
	}
	res := strings.Join(out, "\n")
	if orig == "" {
		res = strings.TrimPrefix(res, "\n")
	}
	if (orig == "" || strings.HasSuffix(orig, "\n")) && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res, nil
}

func hasLine(lines []string, l string) bool {
	for _, x := range lines {
		if strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(l)) {
			return true
		}
	}
	return false
}

// insertINI inserts after the last non-blank line of the section (keeps blank separators).
func insertINI(sec *iniSection, line string) {
	i := len(sec.lines)
	for i > 0 && strings.TrimSpace(sec.lines[i-1]) == "" {
		i--
	}
	sec.lines = append(sec.lines[:i], append([]string{line}, sec.lines[i:]...)...)
}
