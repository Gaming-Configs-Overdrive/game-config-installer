// Package adapter merges or replaces config files per format.
package adapter

import "fmt"

var mergers = map[string]func(orig, patch string) (string, error){
	"ini":  MergeINI,
	"json": MergeJSON,
	"kv":   MergeKV,
	"xml":  MergeXML,
}

// Apply returns the new file content. existing == nil means the target does not exist.
// encoding is the manifest value ("" or "auto" keeps the original/payload encoding).
func Apply(format, strategy, encoding string, existing, patch []byte) ([]byte, error) {
	if format == "registry" {
		return nil, fmt.Errorf("registry is not a file format")
	}
	if strategy == "create-if-missing" {
		if existing != nil {
			return existing, nil
		}
		strategy = "replace"
	}
	explicit := encoding != "" && encoding != "auto"
	if strategy == "replace" || existing == nil {
		if format == "opaque" || !explicit {
			return patch, nil
		}
		s, t, err := Decode(patch)
		if err != nil {
			return nil, fmt.Errorf("payload: %w", err)
		}
		t.Encoding = encoding
		return Encode(s, t), nil
	}
	merge, ok := mergers[format]
	if !ok {
		return nil, fmt.Errorf("format %s does not support merge", format)
	}
	orig, t, err := Decode(existing)
	if err != nil {
		return nil, fmt.Errorf("target: %w", err)
	}
	p, _, err := Decode(patch)
	if err != nil {
		return nil, fmt.Errorf("payload: %w", err)
	}
	out, err := merge(orig, p)
	if err != nil {
		return nil, err
	}
	if explicit {
		t.Encoding = encoding
	}
	return Encode(out, t), nil
}
