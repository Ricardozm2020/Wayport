// Package keys authenticates consumers (apps or teams calling the gateway),
// checks which capabilities they may call, and enforces simple rate limits.
package keys

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// Errors returned by Authorize.
var (
	ErrUnauthorized = errors.New("invalid or missing API key")
	ErrForbidden    = errors.New("consumer may not call this capability")
	ErrRateLimited  = errors.New("rate limit exceeded")
)

// Consumer is an app or team holding a gateway API key.
type Consumer struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	// KeyEnv names an env var holding the plaintext key (handy for dev).
	KeyEnv string `yaml:"key_env,omitempty" json:"-"`
	// KeySHA256 is the hex SHA-256 of the key (preferred in production).
	KeySHA256 string `yaml:"key_sha256,omitempty" json:"-"`
	// Capabilities lists allowed capability IDs; empty means all.
	Capabilities []string `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	// RateLimitPerMinute caps calls per minute; 0 means unlimited.
	RateLimitPerMinute int `yaml:"rate_limit_per_minute,omitempty" json:"rate_limit_per_minute,omitempty"`
}

// Hash returns the hex SHA-256 of a key.
func Hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

type window struct {
	start time.Time
	count int
}

// Store holds consumers and their rate-limit windows in memory.
type Store struct {
	mu        sync.Mutex
	consumers []Consumer
	hashes    [][]byte
	windows   map[string]*window
	now       func() time.Time
}

// NewStore builds a store, resolving key_env values from the environment.
func NewStore(cs []Consumer) (*Store, error) {
	s := &Store{windows: map[string]*window{}, now: time.Now}
	for _, c := range cs {
		h := c.KeySHA256
		if h == "" && c.KeyEnv != "" {
			k := os.Getenv(c.KeyEnv)
			if k == "" {
				return nil, fmt.Errorf("consumer %q: env %s is empty", c.ID, c.KeyEnv)
			}
			h = Hash(k)
		}
		if h == "" {
			return nil, fmt.Errorf("consumer %q: set key_env or key_sha256", c.ID)
		}
		raw, err := hex.DecodeString(h)
		if err != nil || len(raw) != sha256.Size {
			return nil, fmt.Errorf("consumer %q: key_sha256 must be 64 hex chars", c.ID)
		}
		s.consumers = append(s.consumers, c)
		s.hashes = append(s.hashes, raw)
	}
	return s, nil
}

// Authenticate returns the consumer owning key.
func (s *Store) Authenticate(key string) (Consumer, error) {
	if key == "" {
		return Consumer{}, ErrUnauthorized
	}
	sum := sha256.Sum256([]byte(key))
	for i, h := range s.hashes {
		if subtle.ConstantTimeCompare(sum[:], h) == 1 {
			return s.consumers[i], nil
		}
	}
	return Consumer{}, ErrUnauthorized
}

// CanSee reports whether the consumer may call the capability.
func (c Consumer) CanSee(capID string) bool {
	if len(c.Capabilities) == 0 {
		return true
	}
	for _, id := range c.Capabilities {
		if id == capID || id == "*" {
			return true
		}
	}
	return false
}

// Authorize authenticates key and checks access and rate limit for capID.
func (s *Store) Authorize(key, capID string) (Consumer, error) {
	c, err := s.Authenticate(key)
	if err != nil {
		return Consumer{}, err
	}
	if !c.CanSee(capID) {
		return c, ErrForbidden
	}
	if c.RateLimitPerMinute > 0 {
		s.mu.Lock()
		defer s.mu.Unlock()
		now := s.now()
		w := s.windows[c.ID]
		if w == nil || now.Sub(w.start) >= time.Minute {
			w = &window{start: now}
			s.windows[c.ID] = w
		}
		if w.count >= c.RateLimitPerMinute {
			return c, ErrRateLimited
		}
		w.count++
	}
	return c, nil
}

// ConsumerInfo is a consumer as shown to admins: never the key, only a short
// fingerprint of its hash.
type ConsumerInfo struct {
	Consumer
	KeyFingerprint string `json:"key_fingerprint"`
}

// Consumers lists all consumers with key fingerprints.
func (s *Store) Consumers() []ConsumerInfo {
	out := make([]ConsumerInfo, len(s.consumers))
	for i, c := range s.consumers {
		out[i] = ConsumerInfo{Consumer: c, KeyFingerprint: hex.EncodeToString(s.hashes[i])[:8]}
	}
	return out
}
