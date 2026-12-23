package backend

import (
	"time"

	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/sse"
)

const (
	initialComment   = ": ok\n\n"
	heartbeatComment = ":\n\n"
)

// heartbeatInterval is how often an idle SSE stream writes a keep-alive comment
// so reverse proxies (Cloudflare's 100 s read timeout, nginx) keep the stream open.
var heartbeatInterval = 25 * time.Second

// SSEServer handles Server-Sent Events streaming connections.
type SSEServer struct {
	config *sse.ServerConfig
	hub    *hub
}

var _ router.APIModule = (*SSEServer)(nil)

// NewServer creates a new SSEServer instance.
func NewServer(c *sse.ServerConfig) *SSEServer {
	return &SSEServer{
		config: c,
		hub:    newHub(c),
	}
}

// OpenStreamCount is how many streams are open now.
func (s *SSEServer) OpenStreamCount() int {
	return int(s.hub.openStreams.Load())
}

// ModelName is the module identity (router.APIModule).
func (s *SSEServer) ModelName() string {
	return sse.ModuleName
}

// MountAPI registers the stream route with the configured gate.
func (s *SSEServer) MountAPI(r router.Router) {
	if s.config.Path == "" {
		panic("sse: ServerConfig.Path is required")
	}
	if s.config.ChannelProvider == nil {
		panic("sse: ServerConfig.ChannelProvider is required")
	}
	if s.config.Access == model.AccessGuarded && s.config.Resource == "" {
		panic("sse: ServerConfig.Resource is required when Access is AccessGuarded")
	}
	if s.config.Access != model.AccessGuarded && s.config.Resource != "" {
		panic("sse: ServerConfig.Resource must be empty unless Access is AccessGuarded")
	}

	route := r.Stream(s.config.Path, s.streamHandler())
	switch s.config.Access {
	case model.AccessPublic:
		route.Public()
	case model.AccessAuthenticated:
		route.Authenticated()
	case model.AccessGuarded:
		route.Requires(s.config.Resource, model.Read)
	}
}

// streamHandler returns a router.StreamFunc that serves SSE to a connected Streamer.
func (s *SSEServer) streamHandler() router.StreamFunc {
	return func(st router.Streamer) {
		// 1. Resolve channels
		var channels []string
		var err error

		if s.config.ChannelProvider != nil {
			channels, err = s.config.ChannelProvider.ResolveChannels(st)
		} else {
			st.WriteStatus(500)
			st.Write([]byte("channel provider not configured\n")) //nolint:errcheck
			return
		}

		if err != nil {
			st.WriteStatus(401)
			st.Write([]byte(err.Error() + "\n")) //nolint:errcheck
			return
		}

		// 2. Set SSE headers
		st.SetHeader("Content-Type", "text/event-stream")
		st.SetHeader("Cache-Control", "no-cache")
		st.SetHeader("X-Accel-Buffering", "no")

		// 3. Flush headers and an initial comment so proxies (Cloudflare, nginx)
		// see response bytes immediately and do not time out with 524 on quiet streams.
		st.WriteStatus(200)
		if _, err := st.Write([]byte(initialComment)); err != nil {
			return
		}
		st.Flush()

		// 4. Create client connection
		client := &clientConnection{
			channels: channels,
			send:     make(chan []byte, s.config.ClientChannelBuffer),
		}

		// Handle Last-Event-ID for replay
		lastEventID := st.GetHeader("Last-Event-ID")

		s.hub.register <- registerRequest{
			client:      client,
			lastEventID: lastEventID,
		}

		// Ensure unregister on exit
		defer func() {
			s.hub.unregister <- client
		}()

		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()

		// 5. Loop: push messages until the client disconnects (Done() or Write error) or hub closes send
		for {
			select {
			case <-st.Done():
				return
			case <-ticker.C:
				if _, err := st.Write([]byte(heartbeatComment)); err != nil {
					return
				}
				st.Flush()
			case msg, ok := <-client.send:
				if !ok {
					return
				}
				if _, err := st.Write(msg); err != nil {
					return
				}
				st.Flush()
			}
		}
	}
}

// ClearHistory forgets every replayable message published only to channel: a client that connects afterwards
// starts from the next message. A new session of the same stream calls it so the old one is not replayed.
//
// Example: s.ClearHistory("logs/myapp")
func (s *SSEServer) ClearHistory(channel string) {
	s.hub.clearHistory(channel)
}

// Publish sends data to a single channel.
func (s *SSEServer) Publish(data []byte, channel string) {
	s.hub.broadcast <- &broadcastMessage{
		msg: &sse.SSEMessage{
			Event: "", // Default
			Data:  data,
		},
		channels: []string{channel},
	}
}

// PublishEvent sends data with an event type for client-side routing.
func (s *SSEServer) PublishEvent(event string, data []byte, channels ...string) {
	s.hub.broadcast <- &broadcastMessage{
		msg: &sse.SSEMessage{
			Event: event,
			Data:  data,
		},
		channels: channels,
	}
}
