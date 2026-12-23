package frontend

import (
	"webtyp.com/backoff"
	"webtyp.com/js"
	"webtyp.com/sse"
	"webtyp.com/time"

	"webtyp.com/fmt"
)

type eventListener struct {
	name     string
	handler  func(msg *sse.SSEMessage)
	fn       js.Func
	attached bool
}

// SSEClient is the SSE client for WASM.
type SSEClient struct {
	config            *sse.ClientConfig
	handler           func(msg *sse.SSEMessage)
	errorHandler      func(err error)
	es                js.Value
	reconnectAttempts   int
	lastEventID         string
	listeners           []*eventListener
	connected           bool
	connectionListeners []func(connected bool)
}

// NewClient creates a new SSEClient instance. It starts optimistic (connected = true)
// because the page just loaded from the server: only an actual error marks it disconnected,
// avoiding a false "Reconnecting…" flash during the initial EventSource handshake.
func NewClient(c *sse.ClientConfig) *SSEClient {
	return &SSEClient{
		config:    c,
		connected: true,
	}
}

func (c *SSEClient) parseSSEEvent(event js.Value) *sse.SSEMessage {
	c.reconnectAttempts = 0 // Reset on successful message

	dataStr := event.Get("data").String()
	eventID := event.Get("lastEventId").String()
	eventType := event.Get("type").String()

	if eventID != "" {
		c.lastEventID = eventID
	}

	return &sse.SSEMessage{
		Id:    eventID,
		Event: eventType,
		Data:  []byte(dataStr),
	}
}

// OnEvent registers a handler for SSE frames whose event name is name
// (frames published with PublishEvent or through sse.Publisher).
// OnMessage keeps receiving only unnamed frames. Handlers registered before
// or after Connect both work, and survive reconnects.
func (c *SSEClient) OnEvent(name string, handler func(msg *sse.SSEMessage)) {
	el := &eventListener{
		name:    name,
		handler: handler,
	}
	c.listeners = append(c.listeners, el)

	if !c.es.IsUndefined() && !c.es.IsNull() {
		c.attachListener(el)
	}
}

func (c *SSEClient) attachListener(el *eventListener) {
	if el.attached {
		return
	}
	el.fn = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		msg := c.parseSSEEvent(args[0])
		if el.handler != nil {
			el.handler(msg)
		}
		return nil
	})
	c.es.Call("addEventListener", el.name, el.fn)
	el.attached = true
}

// Connect establishes a connection to the SSE endpoint.
func (c *SSEClient) Connect() {
	url := c.config.Endpoint
	c.es = js.Global().Get("EventSource").New(url)

	c.es.Set("onmessage", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		msg := c.parseSSEEvent(args[0])
		if c.handler != nil {
			c.handler(msg)
		}
		return nil
	}))

	c.es.Set("onerror", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		c.setConnected(false)
		readyState := c.es.Get("readyState").Int()

		if c.errorHandler != nil {
			c.errorHandler(fmt.Err("SSE connection error", "connection state", readyState))
		}

		if readyState == 0 || readyState == 2 {
			c.reconnect()
		}
		return nil
	}))

	c.es.Set("onopen", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		c.reconnectAttempts = 0
		c.setConnected(true)
		return nil
	}))

	// Re-attach all listeners to the new EventSource instance
	for _, el := range c.listeners {
		el.attached = false
		c.attachListener(el)
	}
}

// Close closes the SSE connection.
func (c *SSEClient) Close() {
	if !c.es.IsUndefined() && !c.es.IsNull() {
		c.es.Call("close")
	}
}

// OnMessage sets the handler for incoming messages.
func (c *SSEClient) OnMessage(handler func(msg *sse.SSEMessage)) {
	c.handler = handler
}

// OnError sets the handler for errors.
func (c *SSEClient) OnError(handler func(err error)) {
	c.errorHandler = handler
}

// IsConnected reports whether the stream to the server is open now.
func (c *SSEClient) IsConnected() bool { return c.connected }

// OnConnectionChange calls fn each time the stream opens or drops (never twice in a row with the same value).
func (c *SSEClient) OnConnectionChange(fn func(connected bool)) {
	c.connectionListeners = append(c.connectionListeners, fn)
}

func (c *SSEClient) setConnected(connected bool) {
	if c.connected == connected {
		return
	}
	c.connected = connected
	for _, fn := range c.connectionListeners {
		fn(connected)
	}
}

func (c *SSEClient) reconnect() {
	c.Close()

	delay := c.reconnectDelay()

	js.Global().Call("setTimeout", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		c.Connect()
		return nil
	}), delay)

	c.reconnectAttempts++
}

// reconnectDelay answers, in milliseconds, how long to wait before the next reconnection (D26: the framework's
// one wait towards the server, spread at random).
func (c *SSEClient) reconnectDelay() int {
	return int(backoff.WaitBeforeCallingServerAgain(int64(c.reconnectAttempts)+1) / time.Millisecond)
}
