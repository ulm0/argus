package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"gopkg.in/yaml.v3"
)

// config.yaml is the only place settings are kept: setup, the web UI and people editing it by hand all change that file.
// Save therefore writes only what changed since the file was read. Comments, order and unknown keys stay, and an edit
// made by hand while Argus runs is not undone by a save of something else.

// Writable runs write with the config file's volume writable. The LinuxKit image keeps the file on the boot partition,
// which is mounted read-only between saves (cmd/argus/cmd/bootvolume.go).
var Writable = func(write func() error) error { return write() }

// Save writes the settings changed since the last Load or Save to the config file.
func (c *Config) Save() error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	return c.save()
}

func (c *Config) save() error {
	now, err := toNode(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	raw, err := os.ReadFile(c.ConfigFilePath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read config: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		// someone is editing it: writing would throw their work away
		return fmt.Errorf("config.yaml has an error, so nothing was saved: %w", err)
	}
	if doc.Kind == 0 { // no file, or an empty one
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return errors.New("config.yaml is not a list of settings, so nothing was saved")
	}
	if !applyChanges(doc.Content[0], c.saved, now) {
		c.saved = now
		return nil
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := WriteFile(c.ConfigFilePath, out.Bytes()); err != nil {
		return err
	}
	c.saved = now
	return nil
}

// WriteFile replaces the config file so that a power cut leaves the old one or the new one. It holds secrets: only its
// owner may read it.
func WriteFile(path string, data []byte) error {
	return Writable(func() error {
		tmp := path + ".tmp"
		f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			return fmt.Errorf("write config: %w", err)
		}
		// Argus runs as root; whoever owns the file must still be able to edit it
		if fi, err := os.Stat(path); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok {
				_ = f.Chown(int(st.Uid), int(st.Gid))
			}
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
			err = os.Rename(tmp, path)
		}
		if err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("write config: %w", err)
		}
		if d, err := os.Open(filepath.Dir(path)); err == nil {
			_ = d.Sync()
			_ = d.Close()
		}
		return nil
	})
}

// Parse reads a config file without using it: no defaults, nothing written.
func Parse(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	c := &Config{}
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("config.yaml: %w", err)
	}
	return c, nil
}

// MoveTo makes path the config file. It must hold a config already: only the settings that differ are written, so its
// comments stay.
func (c *Config) MoveTo(path string) error {
	there, err := Parse(path)
	if err != nil {
		return err
	}
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	if c.saved, err = toNode(there); err != nil {
		return err
	}
	c.ConfigFilePath = path
	return c.save()
}

func toNode(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

// applyChanges sets in file every value that differs between before and now, and says whether there was one.
func applyChanges(file, before, now *yaml.Node) (changed bool) {
	for i := 0; i+1 < len(now.Content); i += 2 {
		key, val := now.Content[i], now.Content[i+1]
		old := lookup(before, key.Value)
		if old != nil && sameValue(old, val) {
			continue
		}
		changed = true
		cur := lookup(file, key.Value)
		switch {
		case cur == nil:
			file.Content = append(file.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key.Value}, val)
		case val.Kind == yaml.MappingNode && cur.Kind == yaml.MappingNode:
			if len(cur.Content) == 0 {
				cur.Style = 0 // the template's {}: what goes in is one setting per line
			}
			applyChanges(cur, old, val)
		default:
			head, line, foot := cur.HeadComment, cur.LineComment, cur.FootComment
			*cur = *val
			cur.HeadComment, cur.LineComment, cur.FootComment = head, line, foot
		}
	}
	if before == nil {
		return changed
	}
	for i := 0; i+1 < len(before.Content); i += 2 { // a setting that is gone (an emptied omitempty one)
		name := before.Content[i].Value
		if lookup(now, name) != nil {
			continue
		}
		for j := 0; j+1 < len(file.Content); j += 2 {
			if file.Content[j].Value == name {
				file.Content = slices.Delete(file.Content, j, j+2)
				changed = true
				break
			}
		}
	}
	return changed
}

func lookup(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func sameValue(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.Tag == b.Tag && a.Value == b.Value && slices.EqualFunc(a.Content, b.Content, sameValue)
}
