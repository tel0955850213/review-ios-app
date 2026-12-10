// Package config reads .review-ios-app.yml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"gopkg.in/yaml.v3"
)

// FileName is the default per-repo config file.
const FileName = ".review-ios-app.yml"

// Config is the per-repo configuration.
type Config struct {
	Skip        []string `yaml:"skip"`
	IgnorePaths []string `yaml:"ignore_paths"`
}

// Load reads the config at path; a missing file yields an empty Config.
func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}
