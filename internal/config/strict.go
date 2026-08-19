package config

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// keyLines records the source line of every key in the document, addressed by
// dotted path (e.g. "timeouts.per_stage_seconds", "custom_detectors[0].name").
// Value validation runs against the decoded struct, which has no line
// information of its own, so it looks the line up here.
type keyLines map[string]int

func (k keyLines) lineOf(path string) int {
	if n, ok := k[path]; ok {
		return n
	}
	return 0
}

// validateKeys walks the raw YAML document and hard-fails on the first
// unrecognized key, per design doc §12. Walking the node tree rather than
// relying on yaml.Decoder.KnownFields lets the error name the offending key,
// its line, and the valid keys at that specific nesting level — the structured
// output §12 specifies so that a human or an orchestrating agent can correct
// the file without Tinkit guessing at intent.
func validateKeys(data []byte) (keyLines, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, &ConfigError{Message: fmt.Sprintf("could not parse YAML: %v", err)}
	}

	lines := keyLines{}

	// An empty document is a valid config: everything falls back to defaults.
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return lines, nil
	}

	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		return lines, nil
	}

	if err := walkMapping(root, configKeySpec, "", lines); err != nil {
		return nil, err
	}

	return lines, nil
}

func walkMapping(node *yaml.Node, spec *keySpec, prefix string, lines keyLines) error {
	if node.Kind != yaml.MappingNode {
		return &ConfigError{
			Key:     prefix,
			Line:    node.Line,
			Message: fmt.Sprintf("expected a mapping at %s", describePath(prefix)),
		}
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode, valNode := node.Content[i], node.Content[i+1]
		key := keyNode.Value

		if !contains(spec.validKeys(), key) {
			return &ConfigError{
				Kind:      errUnknownKey,
				Key:       key,
				Line:      keyNode.Line,
				Level:     describePath(prefix),
				ValidKeys: spec.validKeys(),
			}
		}

		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		lines[path] = keyNode.Line

		child, hasChild := spec.children[key]
		if !hasChild {
			continue
		}

		if child.element != nil {
			if err := walkSequence(valNode, child.element, path, lines); err != nil {
				return err
			}
			continue
		}

		// A nested block may legitimately be empty or omitted.
		if valNode.Kind == yaml.ScalarNode && valNode.Tag == "!!null" {
			continue
		}
		if err := walkMapping(valNode, child, path, lines); err != nil {
			return err
		}
	}

	return nil
}

func walkSequence(node *yaml.Node, element *keySpec, prefix string, lines keyLines) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return nil
	}
	if node.Kind != yaml.SequenceNode {
		return &ConfigError{
			Key:     prefix,
			Line:    node.Line,
			Message: fmt.Sprintf("expected a list at %s", describePath(prefix)),
		}
	}

	for i, item := range node.Content {
		itemPath := fmt.Sprintf("%s[%d]", prefix, i)
		if err := walkMapping(item, element, itemPath, lines); err != nil {
			return err
		}
	}

	return nil
}

func describePath(prefix string) string {
	if prefix == "" {
		return "top level"
	}
	return prefix
}
