package adapter

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

func xmlName(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

type xmlStart struct {
	path       string
	start, end int64
	el         xml.StartElement
}

// scanXML returns every start element with its tag path (a/b/c) and byte range in s.
func scanXML(s string) ([]xmlStart, error) {
	dec := xml.NewDecoder(strings.NewReader(s))
	dec.Strict = true
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil } // already decoded
	var out []xmlStart
	var stack []string
	for {
		off := dec.InputOffset()
		tok, err := dec.RawToken()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, xmlName(t.Name))
			out = append(out, xmlStart{strings.Join(stack, "/"), off, dec.InputOffset(), t.Copy()})
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), `"`, "&quot;")
}

// MergeXML sets, for every element in patch, its attributes on all elements of orig with
// the same tag path. Everything else in orig is kept byte-for-byte.
//
// shortcut: attribute-only merge. Text content and child elements of the patch are not
// merged and patch elements without a matching path are ignored; use strategy replace
// when a game needs structural XML changes.
func MergeXML(orig, patch string) (string, error) {
	ps, err := scanXML(patch)
	if err != nil {
		return "", fmt.Errorf("payload %w", err)
	}
	os, err := scanXML(orig)
	if err != nil {
		return "", fmt.Errorf("target %w", err)
	}
	attrs := map[string][]xml.Attr{}
	for _, p := range ps {
		attrs[p.path] = append(attrs[p.path], p.el.Attr...)
	}
	var b strings.Builder
	last := int64(0)
	for _, o := range os {
		set := attrs[o.path]
		if len(set) == 0 {
			continue
		}
		cur := append([]xml.Attr{}, o.el.Attr...)
		for _, a := range set {
			found := false
			for i := range cur {
				if xmlName(cur[i].Name) == xmlName(a.Name) {
					cur[i].Value, found = a.Value, true
				}
			}
			if !found {
				cur = append(cur, a)
			}
		}
		raw := orig[o.start:o.end]
		tag := "<" + xmlName(o.el.Name)
		for _, a := range cur {
			tag += " " + xmlName(a.Name) + `="` + xmlEscape(a.Value) + `"`
		}
		if strings.HasSuffix(strings.TrimSpace(raw[:len(raw)-1]), "/") {
			tag += " />"
		} else {
			tag += ">"
		}
		b.WriteString(orig[last:o.start])
		b.WriteString(tag)
		last = o.end
	}
	b.WriteString(orig[last:])
	return b.String(), nil
}
