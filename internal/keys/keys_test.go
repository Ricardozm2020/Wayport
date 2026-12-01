package keys

import (
	"errors"
	"testing"
	"time"
)

func TestAuthorize(t *testing.T) {
	t.Setenv("K_A", "secret-a")
	s, err := NewStore([]Consumer{
		{ID: "a", KeyEnv: "K_A", Capabilities: []string{"x"}, RateLimitPerMinute: 2},
		{ID: "b", KeySHA256: Hash("secret-b")},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	s.now = func() time.Time { return now }

	if _, err := s.Authorize("nope", "x"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want unauthorized, got %v", err)
	}
	if _, err := s.Authorize("secret-a", "y"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("want forbidden, got %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := s.Authorize("secret-a", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Authorize("secret-a", "x"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("want rate limited, got %v", err)
	}
	now = now.Add(time.Minute)
	if _, err := s.Authorize("secret-a", "x"); err != nil {
		t.Fatalf("window should reset: %v", err)
	}
	if c, err := s.Authorize("secret-b", "anything"); err != nil || c.ID != "b" {
		t.Fatalf("b: %v %v", c, err)
	}
}

func TestNewStoreErrors(t *testing.T) {
	if _, err := NewStore([]Consumer{{ID: "a"}}); err == nil {
		t.Fatal("expected error for missing key")
	}
	if _, err := NewStore([]Consumer{{ID: "a", KeyEnv: "WAYPORT_UNSET_ENV"}}); err == nil {
		t.Fatal("expected error for empty env")
	}
	if _, err := NewStore([]Consumer{{ID: "a", KeySHA256: "zz"}}); err == nil {
		t.Fatal("expected error for bad hash")
	}
}
