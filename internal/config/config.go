package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds the user configuration for gitmap.
type Config struct {
	ScanPaths          []string          `yaml:"scan_paths"`
	AutoFetch          bool              `yaml:"auto_fetch"`
	ExcludeRepos       []string          `yaml:"exclude_repos"`
	Author             []string          `yaml:"author"`
	HeatmapIdleSeconds *int              `yaml:"heatmap_idle_seconds"`
	FolderAliases      map[string]string `yaml:"folder_aliases"`
	FolderOrder        []string          `yaml:"folder_order"`
}

// Default returns a config with ~/projects as the default scan path.
func Default() *Config {
	home, _ := os.UserHomeDir()
	d := 60
	return &Config{
		ScanPaths:          []string{filepath.Join(home, "projects")},
		HeatmapIdleSeconds: &d,
	}
}

// Load reads config from path, falling back to Default() if the file
// does not exist.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return nil, err
	}
	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	for i, p := range cfg.ScanPaths {
		cfg.ScanPaths[i] = expandTilde(p)
	}
	if len(cfg.FolderAliases) > 0 {
		aliases := make(map[string]string, len(cfg.FolderAliases))
		for p, name := range cfg.FolderAliases {
			p = strings.TrimSpace(p)
			name = strings.TrimSpace(name)
			if p == "" || name == "" {
				continue
			}
			aliases[filepath.Clean(expandTilde(p))] = name
		}
		cfg.FolderAliases = aliases
	}
	if len(cfg.FolderOrder) > 0 {
		order := make([]string, 0, len(cfg.FolderOrder))
		for _, entry := range cfg.FolderOrder {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if strings.HasPrefix(entry, "~") || filepath.IsAbs(entry) {
				entry = filepath.Clean(expandTilde(entry))
			}
			order = append(order, entry)
		}
		cfg.FolderOrder = order
	}
	if len(cfg.ScanPaths) == 0 {
		return Default(), nil
	}
	if cfg.HeatmapIdleSeconds == nil {
		d := 60
		cfg.HeatmapIdleSeconds = &d
	}
	return cfg, nil
}

// MatchesAny reports whether name matches any of the given filepath.Match patterns.
func MatchesAny(name string, patterns []string) bool {
	for _, pat := range patterns {
		if ok, _ := filepath.Match(pat, name); ok {
			return true
		}
	}
	return false
}

// IsExcluded returns true if name matches any pattern in the exclude list.
func (c *Config) IsExcluded(name string) bool {
	return MatchesAny(name, c.ExcludeRepos)
}

// expandTilde replaces a leading ~ with the user's home directory.
func expandTilde(path string) string {
	if len(path) > 0 && path[0] == '~' {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[1:])
	}
	return path
}
