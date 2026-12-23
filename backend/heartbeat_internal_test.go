package backend

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/sse"
)

type fixedChannels struct{ ch []string }

func (f fixedChannels) ResolveChannels(router.Context) ([]string, error) { return f.ch, nil }

type recordingStreamer struct {
	mu      sync.Mutex
	headers map[string]string
	status  int
	buf     bytes.Buffer
	flushes int
	done    chan struct{}
}

func newRecordingStreamer() *recordingStreamer {
	return &recordingStreamer{
		headers: make(map[string]string),
		done:    make(chan struct{}),
	}
}

func (r *recordingStreamer) Method() string                      { return "GET" }
func (r *recordingStreamer) Path() string                        { return "/events" }
func (r *recordingStreamer) RawQuery() string                    { return "" }
func (r *recordingStreamer) Param(string) string                 { return "" }
func (r *recordingStreamer) Body() []byte                        { return nil }
func (r *recordingStreamer) GetHeader(k string) string           { return "" }
func (r *recordingStreamer) Decode(model.Decodable) error        { return nil }
func (r *recordingStreamer) Encode(model.Encodable) error        { return nil }
func (r *recordingStreamer) SetValue(string, string)             {}
func (r *recordingStreamer) Value(string) string                 { return "" }
func (r *recordingStreamer) SetUserID(string)                    {}
func (r *recordingStreamer) UserID() string                      { return "" }
func (r *recordingStreamer) SetAssurance(model.Assurance)        {}
func (r *recordingStreamer) Assurance() model.Assurance          { return model.AssuranceNone }
func (r *recordingStreamer) Done() <-chan struct{}               { return r.done }

func (r *recordingStreamer) SetHeader(k, v string) {
	r.mu.Lock()
	r.headers[k] = v
	r.mu.Unlock()
}

func (r *recordingStreamer) WriteStatus(code int) {
	r.mu.Lock()
	r.status = code
	r.mu.Unlock()
}

func (r *recordingStreamer) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.Write(b)
}

func (r *recordingStreamer) Flush() {
	r.mu.Lock()
	r.flushes++
	r.mu.Unlock()
}

func (r *recordingStreamer) snapshot() (status int, buffering string, body string, flushes int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status, r.headers["X-Accel-Buffering"], r.buf.String(), r.flushes
}

func TestStreamHandler_InitialCommentAndHeartbeat(t *testing.T) {
	prev := heartbeatInterval
	heartbeatInterval = 20 * time.Millisecond
	t.Cleanup(func() { heartbeatInterval = prev })

	srv := NewServer(&sse.ServerConfig{
		Path:            "/events",
		Access:          model.AccessPublic,
		ChannelProvider: fixedChannels{ch: []string{"quiet"}},
	})
	st := newRecordingStreamer()

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		srv.streamHandler()(st)
	}()

	time.Sleep(75 * time.Millisecond)
	close(st.done)

	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("streamHandler did not exit after Done() closed")
	}

	status, buffering, body, flushes := st.snapshot()
	if status != 200 {
		t.Fatalf("status = %d, want 200", status)
	}
	if buffering != "no" {
		t.Errorf("X-Accel-Buffering = %q, want %q", buffering, "no")
	}
	if !strings.HasPrefix(body, initialComment) {
		t.Errorf("stream must start with initial comment %q, got %q", initialComment, body)
	}
	if count := strings.Count(body, heartbeatComment); count < 1 {
		t.Errorf("expected at least 1 heartbeat %q on idle stream, got %d (body=%q)", heartbeatComment, count, body)
	}
	if flushes < 2 {
		t.Errorf("expected at least 2 flushes (initial + heartbeat), got %d", flushes)
	}
}
