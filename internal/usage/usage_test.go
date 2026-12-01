package usage

import (
	"testing"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter"
)

func TestSummary(t *testing.T) {
	m := NewMemoryStore(3)
	t0 := time.Unix(1000, 0)
	m.Add(Record{Time: t0, Consumer: "old", Capability: "dropped", OK: true}) // evicted by max=3
	m.Add(Record{Time: t0, Consumer: "a", Capability: "x", OK: true, Duration: 100 * time.Millisecond, Usage: adapter.Usage{PromptTokens: 5}})
	m.Add(Record{Time: t0, Consumer: "a", Capability: "x", OK: false, Duration: 300 * time.Millisecond})
	m.Add(Record{Time: t0, Consumer: "b", Capability: "y", OK: true, Duration: 50 * time.Millisecond})

	s := m.Summary(t0.Add(-time.Hour))
	if s.TotalCalls != 3 {
		t.Fatalf("total = %d", s.TotalCalls)
	}
	x := s.ByCapability[0]
	if x.Key != "x" || x.Calls != 2 || x.Errors != 1 || x.ErrorRate != 0.5 || x.AvgLatencyMS != 200 || x.P95LatencyMS != 300 || x.PromptTokens != 5 {
		t.Fatalf("x = %+v", x)
	}
	if s.ByConsumer[0].Key != "a" || s.ByConsumer[1].Key != "b" {
		t.Fatalf("consumers = %+v", s.ByConsumer)
	}
	if got := m.Summary(t0.Add(time.Second)).TotalCalls; got != 0 {
		t.Fatalf("since filter: %d", got)
	}
}
