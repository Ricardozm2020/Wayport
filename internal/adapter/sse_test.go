package adapter

import (
	"strings"
	"testing"
)

func TestReadSSELargeWorkflowEventAndTerminator(t *testing.T) {
	payload := strings.Repeat("a", 5<<20)
	input := "data: " + payload + "\r\n\r\ndata: finished"
	var events []SSEEvent
	err := ReadSSE(strings.NewReader(input), func(e SSEEvent) bool {
		events = append(events, e)
		return true
	})
	if err != nil || len(events) != 2 || events[0].Data != payload || events[1].Data != "finished" {
		t.Fatalf("read %d events: %v", len(events), err)
	}
}
