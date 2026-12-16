package sse

// ClientConfig holds configuration strictly for the Browser/WASM Client.
// Reconnection waits are fixed by the framework (backoff.WaitBeforeCallingServerAgain) and cannot be configured.
type ClientConfig struct {
	// Endpoint is the SSE server URL.
	Endpoint string
}
