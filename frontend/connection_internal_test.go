package frontend

import (
	"testing"

	"webtyp.com/sse"
)

func TestSSEClient_OnConnectionChangeOnlyWhenItChanges(t *testing.T) {
	c := NewClient(&sse.ClientConfig{Endpoint: "/events"})
	if !c.IsConnected() {
		t.Fatal("expected new SSEClient to start optimistic (connected = true)")
	}
	var log []bool
	c.OnConnectionChange(func(connected bool) {
		log = append(log, connected)
	})

	c.setConnected(true)
	c.setConnected(false)
	c.setConnected(false)
	c.setConnected(true)

	if len(log) != 2 || log[0] || !log[1] {
		t.Fatalf("connection changes = %v, want [false true]", log)
	}
}
