package frontend

import (
	"testing"

	"webtyp.com/sse"
)

func TestSSEClient_OnConnectionChangeOnlyWhenItChanges(t *testing.T) {
	c := NewClient(&sse.ClientConfig{Endpoint: "/events"})
	var log []bool
	c.OnConnectionChange(func(connected bool) {
		log = append(log, connected)
	})

	c.setConnected(true)
	c.setConnected(true)
	c.setConnected(false)

	if len(log) != 2 || !log[0] || log[1] {
		t.Fatalf("connection changes = %v, want [true false]", log)
	}
}
