# sse
<img src="docs/img/badges.svg">

Server-Sent Events (SSE) for `webtyp` applications, split by package side: shared contracts in `webtyp.com/sse`, server hub and stream handler in `webtyp.com/sse/backend`, and browser `EventSource` client in `webtyp.com/sse/frontend`.

## Packages

- `webtyp.com/sse` — shared message and configuration types (`ServerConfig`, `ClientConfig`, `SSEMessage`, `ChannelProvider`).
- `webtyp.com/sse/backend` — `NewServer`, `NewUserNotices`, `Publisher`.
- `webtyp.com/sse/frontend` — `NewClient`, `Subscriber` (also exposes `IsConnected()` and `OnConnectionChange(func(bool))` for connection status).

## Quick Links

- **[Usage Guide](./docs/USAGE.md)**: How to set up Server and Client.
- **[Configuration](./docs/CONFIG.md)**: Detailed configuration options.
- **[Architecture](./docs/ARCHITECTURE.md)**: Diagrams and system overview.
- **[Design Principles](./docs/DESIGN.md)**: Why we built it this way.
