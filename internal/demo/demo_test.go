package demo

import (
	"math/rand"
	"testing"
	"time"

	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/usage"
)

func TestSeedIsOrderedAndRespectsAccess(t *testing.T) {
	store := usage.NewMemoryStore(0)
	now := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	Seed(store, now, rand.New(rand.NewSource(1)))
	recent := store.Recent(0)
	if len(recent) < 1000 {
		t.Fatalf("too few records: %d", len(recent))
	}
	cons := map[string]keys.Consumer{}
	for _, c := range Consumers() {
		cons[c.ID] = c
	}
	for i, r := range recent {
		if i > 0 && r.Time.After(recent[i-1].Time) {
			t.Fatalf("records not newest-first at %d", i)
		}
		if r.Time.After(now) {
			t.Fatalf("record in the future: %v", r.Time)
		}
		if !cons[r.Consumer].CanSee(r.Capability) {
			t.Fatalf("%s may not call %s", r.Consumer, r.Capability)
		}
	}
}

func TestCapabilitiesUseRealAdapterNames(t *testing.T) {
	names := map[string]bool{}
	for _, m := range Mocks() {
		names[m.Name()] = true
	}
	for _, cp := range Capabilities() {
		if err := cp.Validate(); err != nil {
			t.Fatal(err)
		}
		if !names[cp.Adapter] {
			t.Fatalf("%s uses adapter %s with no mock", cp.ID, cp.Adapter)
		}
	}
}
