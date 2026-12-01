// Package config loads the gateway's YAML configuration.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/Ricardozm2020/wayport/internal/catalog"
	"github.com/Ricardozm2020/wayport/internal/keys"
)

// Config is the top-level configuration file.
type Config struct {
	// Listen is the HTTP listen address (default ":8080").
	Listen string `yaml:"listen"`
	// PublicURL is the externally reachable base URL, used in A2A agent cards.
	PublicURL string `yaml:"public_url"`
	// AdminKeyEnv names the env var holding the admin API key.
	AdminKeyEnv  string               `yaml:"admin_key_env"`
	Capabilities []catalog.Capability `yaml:"capabilities"`
	Consumers    []keys.Consumer      `yaml:"consumers"`
}

// Load reads and validates a config file. Environment variables in the file
// are expanded with os.ExpandEnv.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse([]byte(os.ExpandEnv(string(raw))))
}

// Parse decodes and validates YAML config bytes.
func Parse(raw []byte) (*Config, error) {
	var c Config
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if c.Listen == "" {
		c.Listen = ":8080"
	}
	seen := map[string]bool{}
	for _, cp := range c.Capabilities {
		if err := cp.Validate(); err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
		if seen[cp.ID] {
			return nil, fmt.Errorf("config: duplicate capability id %q", cp.ID)
		}
		seen[cp.ID] = true
	}
	return &c, nil
}
