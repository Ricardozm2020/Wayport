// Package catalog holds the registry of capabilities exposed by the gateway.
//
// A capability is one callable agent (a Dify app, an in-house agent engine, an
// A2A agent, ...) described once and reachable through every northbound API.
package catalog

import (
	"fmt"
	"sort"
	"sync"
)

// Capability describes one agent capability registered in the gateway.
type Capability struct {
	// ID is the stable identifier used by callers, e.g. "contract-review".
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description" json:"description"`
	Owner       string   `yaml:"owner,omitempty" json:"owner,omitempty"`
	Tags        []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	// Adapter selects the southbound adapter, e.g. "dify", "http-sse", "a2a".
	Adapter string `yaml:"adapter" json:"adapter"`
	// Endpoint is the upstream base URL.
	Endpoint string `yaml:"endpoint" json:"-"`
	// Options carries adapter-specific settings (API key env var, app mode, field mapping...).
	Options map[string]string `yaml:"options,omitempty" json:"-"`
	// InputSchema is an optional JSON Schema for structured inputs.
	InputSchema map[string]any `yaml:"input_schema,omitempty" json:"input_schema,omitempty"`
}

// Validate checks the required fields.
func (c Capability) Validate() error {
	if c.ID == "" {
		return fmt.Errorf("capability: id is required")
	}
	if c.Adapter == "" {
		return fmt.Errorf("capability %q: adapter is required", c.ID)
	}
	return nil
}

// Catalog is a concurrency-safe in-memory capability registry.
type Catalog struct {
	mu   sync.RWMutex
	caps map[string]Capability
}

// New returns an empty catalog.
func New() *Catalog { return &Catalog{caps: map[string]Capability{}} }

// Register adds or replaces a capability.
func (c *Catalog) Register(cp Capability) error {
	if err := cp.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.caps[cp.ID] = cp
	return nil
}

// Get returns a capability by ID.
func (c *Catalog) Get(id string) (Capability, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cp, ok := c.caps[id]
	return cp, ok
}

// List returns all capabilities sorted by ID.
func (c *Catalog) List() []Capability {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Capability, 0, len(c.caps))
	for _, cp := range c.caps {
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
