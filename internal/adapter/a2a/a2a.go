// Package a2a will adapt agents that already speak the Agent2Agent (A2A)
// protocol. It is registered so configs validate, but calls return
// adapter.ErrNotImplemented until the client is built on the official A2A Go SDK.
package a2a

import (
	"context"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/catalog"
)

// Adapter is the A2A client adapter (stub).
type Adapter struct{}

// New returns the stub adapter.
func New() *Adapter { return &Adapter{} }

// Name implements adapter.Adapter.
func (a *Adapter) Name() string { return "a2a" }

// Invoke implements adapter.Adapter.
// TODO: send message/send to the agent's A2A endpoint and map Task results.
func (a *Adapter) Invoke(context.Context, catalog.Capability, adapter.Request) (*adapter.Response, error) {
	return nil, adapter.ErrNotImplemented
}

// Stream implements adapter.Adapter.
// TODO: use message/stream and map TaskStatusUpdate / TaskArtifactUpdate events.
func (a *Adapter) Stream(context.Context, catalog.Capability, adapter.Request) (<-chan adapter.Chunk, error) {
	return nil, adapter.ErrNotImplemented
}
