package frontend_test

import (
	"testing"

	"webtyp.com/js"
	"webtyp.com/sse"
	. "webtyp.com/sse/frontend"
)

// recordDelays replaces setTimeout with a double that records each delay and never runs the callback.
func recordDelays() *[]int {
	delays := &[]int{}
	js.Global().Set("setTimeout", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		*delays = append(*delays, args[1].Int())
		return nil
	}))
	return delays
}

// failOnce simulates a lost connection (readyState 2) on the EventSource es.
func failOnce(es js.Value) {
	es.Set("readyState", 2)
	es.Get("onerror").Invoke()
}

func TestClientReconnect_DelayDoublesUpToTheCap(t *testing.T) {
	getInstances := setupMockEventSource()
	delays := recordDelays()
	client := NewClient(&sse.ClientConfig{Endpoint: "/events"})
	client.Connect()
	es := getInstances()[0]

	for i := 0; i < 4; i++ {
		failOnce(es)
	}

	bounds := [][2]int{{500, 1000}, {1000, 2000}, {2000, 4000}, {4000, 8000}}
	if len(*delays) != len(bounds) {
		t.Fatalf("delays = %v, want %d delays", *delays, len(bounds))
	}
	for i, b := range bounds {
		if (*delays)[i] < b[0] || (*delays)[i] >= b[1] {
			t.Fatalf("delay[%d] = %d ms, want in [%d, %d)", i, (*delays)[i], b[0], b[1])
		}
	}
}
