// Package usage records every call through the gateway and answers
// "which capabilities are used most, by whom, and how well".
package usage

import (
	"sort"
	"sync"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter"
)

// Record is one call through the gateway.
type Record struct {
	Time       time.Time     `json:"time"`
	Consumer   string        `json:"consumer"`
	Capability string        `json:"capability"`
	Adapter    string        `json:"adapter"`
	API        string        `json:"api"` // openai | rest | a2a
	Duration   time.Duration `json:"duration_ns"`
	OK         bool          `json:"ok"`
	Error      string        `json:"error,omitempty"`
	Usage      adapter.Usage `json:"usage"`
}

// Stat aggregates calls for one key (a capability or a consumer).
type Stat struct {
	Key              string  `json:"key"`
	Calls            int     `json:"calls"`
	Errors           int     `json:"errors"`
	ErrorRate        float64 `json:"error_rate"`
	AvgLatencyMS     float64 `json:"avg_latency_ms"`
	P95LatencyMS     float64 `json:"p95_latency_ms"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
}

// Summary is the usage overview served to the admin API.
type Summary struct {
	Since        time.Time `json:"since"`
	TotalCalls   int       `json:"total_calls"`
	ByCapability []Stat    `json:"by_capability"`
	ByConsumer   []Stat    `json:"by_consumer"`
}

// Store persists records. The in-memory store is the default; a SQLite /
// Postgres store is planned.
type Store interface {
	Add(Record)
	Summary(since time.Time) Summary
}

// MemoryStore keeps the most recent records in a bounded slice.
type MemoryStore struct {
	mu      sync.Mutex
	records []Record
	max     int
}

// NewMemoryStore keeps at most max records (default 100k when max <= 0).
func NewMemoryStore(max int) *MemoryStore {
	if max <= 0 {
		max = 100_000
	}
	return &MemoryStore{max: max}
}

// Add implements Store.
func (m *MemoryStore) Add(r Record) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = append(m.records, r)
	if len(m.records) > m.max {
		m.records = m.records[len(m.records)-m.max:]
	}
}

// Summary implements Store.
func (m *MemoryStore) Summary(since time.Time) Summary {
	m.mu.Lock()
	recs := make([]Record, 0, len(m.records))
	for _, r := range m.records {
		if !r.Time.Before(since) {
			recs = append(recs, r)
		}
	}
	m.mu.Unlock()
	return Summary{
		Since:        since,
		TotalCalls:   len(recs),
		ByCapability: aggregate(recs, func(r Record) string { return r.Capability }),
		ByConsumer:   aggregate(recs, func(r Record) string { return r.Consumer }),
	}
}

func aggregate(recs []Record, key func(Record) string) []Stat {
	groups := map[string][]Record{}
	for _, r := range recs {
		groups[key(r)] = append(groups[key(r)], r)
	}
	out := make([]Stat, 0, len(groups))
	for k, rs := range groups {
		st := Stat{Key: k, Calls: len(rs)}
		lat := make([]float64, 0, len(rs))
		var sum float64
		for _, r := range rs {
			if !r.OK {
				st.Errors++
			}
			ms := float64(r.Duration) / float64(time.Millisecond)
			lat = append(lat, ms)
			sum += ms
			st.PromptTokens += r.Usage.PromptTokens
			st.CompletionTokens += r.Usage.CompletionTokens
		}
		sort.Float64s(lat)
		st.AvgLatencyMS = sum / float64(len(rs))
		st.P95LatencyMS = lat[(len(lat)*95+99)/100-1]
		st.ErrorRate = float64(st.Errors) / float64(st.Calls)
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Calls != out[j].Calls {
			return out[i].Calls > out[j].Calls
		}
		return out[i].Key < out[j].Key
	})
	return out
}
