// Package demo provides a self-contained demo: mock agents, sample consumers
// and a day of synthetic traffic, so `wayport -demo` shows a populated UI
// without any real agent behind it.
package demo

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/catalog"
	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/usage"
)

// ConsumerKey is the API key of the demo consumer "demo-app".
const ConsumerKey = "demo"

// AdminKey is the admin key used in demo mode.
const AdminKey = "demo-admin"

// Mock is an adapter that pretends to be an agent. In demo mode one Mock
// replaces each real adapter (dify, http-sse, a2a) under the same name.
type Mock struct{ Kind string }

// Mocks returns stand-ins for the real adapters.
func Mocks() []adapter.Adapter {
	return []adapter.Adapter{Mock{"dify"}, Mock{"http-sse"}, Mock{"a2a"}}
}

// Name implements adapter.Adapter.
func (m Mock) Name() string { return m.Kind }

// Invoke implements adapter.Adapter.
func (Mock) Invoke(ctx context.Context, cp catalog.Capability, req adapter.Request) (*adapter.Response, error) {
	select {
	case <-time.After(time.Duration(80+rand.Intn(400)) * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	q := adapter.LastUserMessage(req.Messages)
	return &adapter.Response{
		Text:  fmt.Sprintf("[%s] demo answer to: %s", cp.Name, q),
		Usage: adapter.Usage{PromptTokens: len(q)/4 + 20, CompletionTokens: 60 + rand.Intn(200)},
	}, nil
}

// Stream implements adapter.Adapter.
func (m Mock) Stream(ctx context.Context, cp catalog.Capability, req adapter.Request) (<-chan adapter.Chunk, error) {
	resp, err := m.Invoke(ctx, cp, req)
	if err != nil {
		return nil, err
	}
	ch := make(chan adapter.Chunk)
	go func() {
		defer close(ch)
		for _, w := range strings.SplitAfter(resp.Text, " ") {
			if !adapter.Send(ctx, ch, adapter.Chunk{Delta: w}) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		u := resp.Usage
		adapter.Send(ctx, ch, adapter.Chunk{Done: true, Usage: &u})
	}()
	return ch, nil
}

type capSpec struct {
	cp      catalog.Capability
	adapter string // shown adapter kind in the demo
	weight  int    // relative traffic
	errRate float64
	latency int // typical latency in ms
}

var specs = []capSpec{
	{catalog.Capability{ID: "contract-review", Name: "Contract review", Description: "Reviews a contract and lists risky clauses.", Owner: "legal-tech", Tags: []string{"legal", "dify"}}, "dify", 34, 0.01, 2400},
	{catalog.Capability{ID: "ticket-triage", Name: "Ticket triage", Description: "Classifies support tickets and drafts a first reply.", Owner: "support", Tags: []string{"support", "in-house"}}, "http-sse", 28, 0.03, 900},
	{catalog.Capability{ID: "sql-assistant", Name: "SQL assistant", Description: "Turns business questions into SQL over the warehouse.", Owner: "data-platform", Tags: []string{"data", "in-house"}}, "http-sse", 17, 0.06, 1600},
	{catalog.Capability{ID: "weekly-report", Name: "Weekly report", Description: "Builds a weekly sales report for a region.", Owner: "sales-ops", Tags: []string{"sales", "dify", "workflow"}}, "dify", 9, 0.02, 5200},
	{catalog.Capability{ID: "meeting-notes", Name: "Meeting notes", Description: "Summarizes a meeting transcript into decisions and actions.", Owner: "it", Tags: []string{"productivity", "dify"}}, "dify", 6, 0.01, 1900},
	{catalog.Capability{ID: "travel-planner", Name: "Travel planner", Description: "Plans business trips within the travel policy.", Owner: "admin", Tags: []string{"a2a"}}, "a2a", 1, 0.15, 3100},
	{catalog.Capability{ID: "hr-policy-qa", Name: "HR policy Q&A", Description: "Answers questions about HR policies.", Owner: "hr", Tags: []string{"hr", "dify"}}, "dify", 0, 0, 0},
}

var consumerSpecs = []struct {
	c      keys.Consumer
	weight int
}{
	{keys.Consumer{ID: "demo-app", Name: "Demo app", RateLimitPerMinute: 120}, 10},
	{keys.Consumer{ID: "crm-web", Name: "CRM web", Capabilities: []string{"contract-review", "ticket-triage", "weekly-report"}, RateLimitPerMinute: 600}, 45},
	{keys.Consumer{ID: "helpdesk-bot", Name: "Helpdesk bot", Capabilities: []string{"ticket-triage", "hr-policy-qa"}, RateLimitPerMinute: 300}, 30},
	{keys.Consumer{ID: "bi-portal", Name: "BI portal", Capabilities: []string{"sql-assistant", "weekly-report"}}, 20},
	{keys.Consumer{ID: "ops-scripts", Name: "Ops scripts"}, 5},
}

// Capabilities returns the demo catalog, served by the Mocks.
func Capabilities() []catalog.Capability {
	out := make([]catalog.Capability, len(specs))
	for i, s := range specs {
		cp := s.cp
		cp.Adapter = s.adapter
		cp.Endpoint = "http://" + cp.ID + ".demo.internal"
		out[i] = cp
	}
	return out
}

// Consumers returns the demo consumers; demo-app uses ConsumerKey and the
// others random keys.
func Consumers() []keys.Consumer {
	out := make([]keys.Consumer, len(consumerSpecs))
	for i, cs := range consumerSpecs {
		c := cs.c
		if c.ID == "demo-app" {
			c.KeySHA256 = keys.Hash(ConsumerKey)
		} else {
			c.KeySHA256 = keys.Hash(fmt.Sprintf("demo-%s-%d", c.ID, rand.Int63()))
		}
		out[i] = c
	}
	return out
}

func allowed(c keys.Consumer, id string) bool { return c.CanSee(id) }

// Seed fills store with about a week of synthetic traffic ending at now, with
// a business-hours shape.
func Seed(store usage.Store, now time.Time, r *rand.Rand) {
	start := now.Add(-7 * 24 * time.Hour)
	var recs []usage.Record
	defer func() {
		sort.Slice(recs, func(i, j int) bool { return recs[i].Time.Before(recs[j].Time) })
		for _, rec := range recs {
			store.Add(rec)
		}
	}()
	for t := start; t.Before(now); t = t.Add(time.Minute) {
		h := t.Hour()
		rate := 0.4            // calls per minute, off hours
		if h >= 1 && h <= 11 { // ~09:00-19:00 Beijing time
			rate = 3.2
		}
		if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
			rate *= 0.25
		}
		n := poisson(r, rate)
		for i := 0; i < n; i++ {
			s := pickCap(r)
			c := pickConsumer(r, s.cp.ID)
			if c == "" {
				continue
			}
			ok := r.Float64() >= s.errRate
			lat := float64(s.latency) * (0.5 + r.ExpFloat64()*0.5)
			rec := usage.Record{
				Time: minTime(t.Add(time.Duration(r.Intn(60))*time.Second), now), Consumer: c, Capability: s.cp.ID,
				Adapter: s.adapter, API: []string{"openai", "openai", "rest", "a2a"}[r.Intn(4)],
				Duration: time.Duration(lat) * time.Millisecond, OK: ok,
				Usage: adapter.Usage{PromptTokens: 200 + r.Intn(1500), CompletionTokens: 80 + r.Intn(600)},
			}
			if !ok {
				rec.Error = []string{"upstream status 502: bad gateway", "context deadline exceeded", "upstream status 429: rate limited"}[r.Intn(3)]
			}
			recs = append(recs, rec)
		}
	}
}

func poisson(r *rand.Rand, lambda float64) int {
	n := 0
	for p := r.Float64(); p > math.Exp(-lambda); p *= r.Float64() {
		n++
	}
	return n
}

func pickCap(r *rand.Rand) capSpec {
	total := 0
	for _, s := range specs {
		total += s.weight
	}
	x := r.Intn(total)
	for _, s := range specs {
		if x < s.weight {
			return s
		}
		x -= s.weight
	}
	return specs[0]
}

func pickConsumer(r *rand.Rand, capID string) string {
	total := 0
	for _, cs := range consumerSpecs {
		if allowed(cs.c, capID) {
			total += cs.weight
		}
	}
	if total == 0 {
		return ""
	}
	x := r.Intn(total)
	for _, cs := range consumerSpecs {
		if !allowed(cs.c, capID) {
			continue
		}
		if x < cs.weight {
			return cs.c.ID
		}
		x -= cs.weight
	}
	return ""
}

func minTime(a, b time.Time) time.Time {
	if a.After(b) {
		return b
	}
	return a
}
