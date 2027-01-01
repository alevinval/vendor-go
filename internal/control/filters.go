package control

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/alevinval/vendor-go/pkg/vending"
	"github.com/rogpeppe/go-internal/lockedfile"
	"gopkg.in/yaml.v3"
)

type filterSpec struct {
	data     []byte
	document yaml.Node
	spec     vending.Spec
}

func readFilterSpec(filename string) (*filterSpec, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("cannot read spec: %w", err)
	}
	file := &filterSpec{data: data}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&file.document); err != nil {
		return nil, fmt.Errorf("cannot decode spec: %w", err)
	}
	if decoder.Decode(new(yaml.Node)) != io.EOF || file.document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a single YAML mapping in %s", filename)
	}
	file.spec.Filters = vending.NewFilters()
	if err := file.document.Decode(&file.spec); err != nil {
		return nil, fmt.Errorf("invalid spec: %w", err)
	}
	if slices.Contains(file.spec.Deps, nil) {
		return nil, fmt.Errorf("spec contains a null dependency")
	}
	return file, nil
}

// GlobalFilters returns the rules applied to all dependencies.
func (c *Controller) GlobalFilters() (*vending.Filters, error) {
	file, err := readFilterSpec(c.preset.GetSpecFilename())
	if err != nil {
		return nil, err
	}
	return file.spec.Filters.ApplyPreset(c.preset), nil
}

// EditGlobalFilters adds or removes values in the top-level filter lists.
// Edit the YAML nodes directly: loading and saving a Spec also applies presets,
// upgrades the version and normalizes dependency-specific filters.
func (c *Controller) EditGlobalFilters(delta *vending.Filters, remove bool) error {
	if len(delta.Extensions)+len(delta.Targets)+len(delta.Ignores) == 0 {
		return fmt.Errorf("specify at least one of --ext, --targets or --ignores")
	}
	if c.preset.ForceFilters() {
		return fmt.Errorf("global filters are controlled by the preset")
	}
	filename := c.preset.GetSpecFilename()
	file, err := readFilterSpec(filename)
	if err != nil {
		return err
	}

	// An alias's Value names its anchor, not the field. An anchored key
	// may also be referenced elsewhere even after its list becomes empty.
	root := file.document.Content[0]
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Anchor != "" {
			return fmt.Errorf("editing filters requires unanchored string keys at the top level")
		}
	}

	preset := c.preset.GetFilters()
	changed := false
	for _, field := range []struct {
		key              string
		values, defaults []string
	}{
		{"extensions", delta.Extensions, preset.Extensions},
		{"targets", delta.Targets, preset.Targets},
		{"ignores", delta.Ignores, preset.Ignores},
	} {
		for _, value := range field.values {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("%s cannot contain blank values", field.key)
			}
			if slices.Contains(field.defaults, value) {
				if remove {
					return fmt.Errorf("cannot remove preset %s value %q", field.key, value)
				}
				continue
			}
			edited, err := editFilter(root, field.key, value, remove)
			if err != nil {
				return err
			}
			changed = changed || edited
		}
	}
	if !changed {
		return nil
	}

	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(&file.document); err != nil {
		return fmt.Errorf("cannot encode spec: %w", err)
	}
	return lockedfile.Transform(filename, func(current []byte) ([]byte, error) {
		if !bytes.Equal(current, file.data) {
			return nil, fmt.Errorf("spec changed during edit")
		}
		return buf.Bytes(), nil
	})
}

func editFilter(root *yaml.Node, key, value string, remove bool) (bool, error) {
	var list *yaml.Node
	index := -1
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			index, list = i, root.Content[i+1]
		}
	}
	if list == nil {
		if remove {
			return false, nil
		}
		list = &yaml.Node{Kind: yaml.SequenceNode}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, list)
	}
	if list.Kind != yaml.SequenceNode || list.Anchor != "" {
		return false, fmt.Errorf("expected an unshared list for %s", key)
	}
	for _, entry := range list.Content {
		if entry.Kind != yaml.ScalarNode || entry.Anchor != "" {
			return false, fmt.Errorf("expected unshared values in %s", key)
		}
	}
	matches := func(n *yaml.Node) bool { return n.Value == value }
	if !remove {
		if slices.ContainsFunc(list.Content, matches) {
			return false, nil
		}
		list.Content = append(list.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
		return true, nil
	}

	oldLen := len(list.Content)
	list.Content = slices.DeleteFunc(list.Content, matches)
	if len(list.Content) == oldLen {
		return false, nil
	}
	if len(list.Content) == 0 {
		root.Content = slices.Delete(root.Content, index, index+2)
	}
	return true, nil
}
