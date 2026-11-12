// Package vdf parses Valve's text KeyValues format (libraryfolders.vdf, *.acf).
package vdf

import (
	"fmt"
	"strings"
)

// Node is either a string value or a nested object.
type Node struct {
	Value    string
	Children map[string]*Node // lower-cased keys; nil for leaf values
	Keys     []string         // original-case keys in file order
}

// Get walks a path of keys case-insensitively.
func (n *Node) Get(path ...string) *Node {
	for _, k := range path {
		if n == nil || n.Children == nil {
			return nil
		}
		n = n.Children[strings.ToLower(k)]
	}
	return n
}

// String returns the leaf value at path, or "".
func (n *Node) String(path ...string) string {
	if c := n.Get(path...); c != nil && c.Children == nil {
		return c.Value
	}
	return ""
}

// Parse parses a text VDF document into a root object.
func Parse(s string) (*Node, error) {
	p := &parser{s: s}
	root := &Node{Children: map[string]*Node{}}
	if err := p.object(root, true); err != nil {
		return nil, err
	}
	return root, nil
}

type parser struct {
	s   string
	pos int
}

func (p *parser) object(n *Node, top bool) error {
	for {
		tok, ok, err := p.token()
		if err != nil {
			return err
		}
		if !ok {
			if top {
				return nil
			}
			return fmt.Errorf("vdf: unexpected end of input")
		}
		if tok == "}" {
			if top {
				return fmt.Errorf("vdf: unexpected }")
			}
			return nil
		}
		val, ok, err := p.token()
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("vdf: missing value for %q", tok)
		}
		child := &Node{}
		if val == "{" {
			child.Children = map[string]*Node{}
			if err := p.object(child, false); err != nil {
				return err
			}
		} else {
			child.Value = val
		}
		lk := strings.ToLower(tok)
		if _, dup := n.Children[lk]; !dup {
			n.Keys = append(n.Keys, tok)
		}
		n.Children[lk] = child
	}
}

// token returns the next token; braces are returned as "{" / "}".
func (p *parser) token() (string, bool, error) {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case strings.HasPrefix(p.s[p.pos:], "//"):
			for p.pos < len(p.s) && p.s[p.pos] != '\n' {
				p.pos++
			}
		case c == '{' || c == '}':
			p.pos++
			return string(c), true, nil
		case c == '"':
			p.pos++
			var b strings.Builder
			for p.pos < len(p.s) {
				c = p.s[p.pos]
				if c == '\\' && p.pos+1 < len(p.s) {
					switch p.s[p.pos+1] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(p.s[p.pos+1])
					}
					p.pos += 2
					continue
				}
				if c == '"' {
					p.pos++
					return b.String(), true, nil
				}
				b.WriteByte(c)
				p.pos++
			}
			return "", false, fmt.Errorf("vdf: unterminated string")
		default:
			start := p.pos
			for p.pos < len(p.s) && !strings.ContainsRune(" \t\r\n{}\"", rune(p.s[p.pos])) {
				p.pos++
			}
			return p.s[start:p.pos], true, nil
		}
	}
	return "", false, nil
}
