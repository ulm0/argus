package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// CleanupPolicy says how many recordings of a TeslaCam folder to keep.
type CleanupPolicy struct {
	Enabled     bool `json:"enabled" yaml:"enabled"`
	BootCleanup bool `json:"boot_cleanup" yaml:"boot_cleanup"`
	KeepLast    int  `json:"keep_last" yaml:"keep_last"`
}

// ChimesConfig is when the lock chime changes by itself.
type ChimesConfig struct {
	Schedules []ChimeSchedule   `yaml:"schedules"`
	Groups    []ChimeGroup      `yaml:"groups"`
	Random    ChimeRandomConfig `yaml:"random"`
}

type ScheduleType string

type ChimeSchedule struct {
	ID            string       `json:"id" yaml:"id"`
	ChimeFilename string       `json:"chime_filename" yaml:"chime_filename"`
	Time          string       `json:"time" yaml:"time"`
	Type          ScheduleType `json:"type" yaml:"type"`
	Days          []int        `json:"days,omitempty" yaml:"days,omitempty,flow"`
	Month         int          `json:"month,omitempty" yaml:"month,omitempty"`
	Day           int          `json:"day,omitempty" yaml:"day,omitempty"`
	Holiday       string       `json:"holiday,omitempty" yaml:"holiday,omitempty"`
	Interval      string       `json:"interval,omitempty" yaml:"interval,omitempty"`
	Name          string       `json:"name,omitempty" yaml:"name,omitempty"`
	Enabled       bool         `json:"enabled" yaml:"enabled"`
	// LastRun is not a setting: it is in the chime service's state file.
	LastRun *time.Time `json:"last_run,omitempty" yaml:"-"`
}

type ChimeGroup struct {
	ID          string   `json:"id" yaml:"id"`
	Name        string   `json:"name" yaml:"name"`
	Description string   `json:"description,omitempty" yaml:"description,omitempty"`
	Chimes      []string `json:"chimes" yaml:"chimes"`
}

type ChimeRandomConfig struct {
	Enabled bool   `json:"enabled" yaml:"enabled"`
	GroupID string `json:"group_id" yaml:"group_id"`
	// LastUsed is not a setting: it is in the chime service's state file.
	LastUsed string `json:"last_used,omitempty" yaml:"-"`
}

// CleanupPolicies returns a copy of the cleanup rules.
func (c *Config) CleanupPolicies() map[string]CleanupPolicy {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	if c.Cleanup == nil {
		return map[string]CleanupPolicy{}
	}
	return maps.Clone(c.Cleanup)
}

// SetCleanupPolicies saves the cleanup rules. If they cannot be saved the old ones stay.
func (c *Config) SetCleanupPolicies(p map[string]CleanupPolicy) error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	old := c.Cleanup
	c.Cleanup = maps.Clone(p)
	if err := c.save(); err != nil {
		c.Cleanup = old
		return err
	}
	return nil
}

// NeedsPassword reports whether the web UI must ask for a password before anything else.
func (c *Config) NeedsPassword() bool {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	return c.AuthEnabled() && c.Web.AuthPassword == ""
}

// SessionKey signs the login sessions.
func (c *Config) SessionKey() string {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	return c.Web.SecretKey
}

// ErrPasswordSet is a first password asked for when there is one.
var ErrPasswordSet = errors.New("the password is already set")

// SetFirstPassword sets the web login when there is no password yet, and ends every session there was: whoever reset a
// forgotten or stolen login by emptying it in the file must not leave an old session behind.
func (c *Config) SetFirstPassword(username, password string) error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	if !c.AuthEnabled() || c.Web.AuthPassword != "" {
		return ErrPasswordSet
	}
	old := c.Web
	if username != "" {
		c.Web.AuthUsername = username
	}
	c.Web.AuthPassword, c.Web.SecretKey = password, generateRandomKey()
	if err := c.save(); err != nil {
		c.Web = old
		return err
	}
	return nil
}

// ChimeSettings returns a copy of the chime schedules, groups and random mode.
func (c *Config) ChimeSettings() ChimesConfig {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	return c.Chimes.clone()
}

// SetChimeSettings saves them. If they cannot be saved the old ones stay.
func (c *Config) SetChimeSettings(s ChimesConfig) error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	old := c.Chimes
	c.Chimes = s.clone()
	if err := c.save(); err != nil {
		c.Chimes = old
		return err
	}
	return nil
}

func (s ChimesConfig) clone() ChimesConfig {
	s.Schedules, s.Groups = slices.Clone(s.Schedules), slices.Clone(s.Groups)
	for i := range s.Schedules {
		s.Schedules[i].Days = slices.Clone(s.Schedules[i].Days)
	}
	for i := range s.Groups {
		s.Groups[i].Chimes = slices.Clone(s.Groups[i].Chimes)
	}
	return s
}

// moveOldFiles takes in the settings that versions before 0.10.1 kept in files of their own, next to the drives. The
// files are removed only once config.yaml has them.
func (c *Config) moveOldFiles() error {
	var moved []string
	read := func(name string, v any) error {
		path := filepath.Join(c.GadgetDir, name)
		b, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		if err := json.Unmarshal(b, v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		moved = append(moved, path)
		return nil
	}
	// the first versions limited by count_based.max_count
	var policies map[string]struct {
		CleanupPolicy
		CountBased struct {
			MaxCount int `json:"max_count"`
		} `json:"count_based"`
	}
	chimes := c.Chimes.clone()
	if err := errors.Join(read("cleanup_config.json", &policies), read("chime_schedules.json", &chimes.Schedules),
		read("chime_groups.json", &chimes.Groups), read("chime_random_config.json", &chimes.Random)); err != nil {
		return err
	}
	if len(moved) == 0 {
		return nil
	}
	c.Chimes = chimes
	for folder, p := range policies {
		if c.Cleanup == nil {
			c.Cleanup = map[string]CleanupPolicy{}
		}
		if p.KeepLast <= 0 {
			p.KeepLast = p.CountBased.MaxCount
		}
		c.Cleanup[folder] = p.CleanupPolicy
	}
	if err := c.Save(); err != nil {
		return err
	}
	for _, path := range moved {
		_ = os.Remove(path)
	}
	return nil
}
