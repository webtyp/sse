# TinySSE Architecture

> **Package:** `webtyp.com/sse`

## System Overview

`SSEServer` implements `router.APIModule` (`ModelName()` and `MountAPI(r)`), mounting itself as a streaming route with configured path and access gate (`model.Access`).

```mermaid
flowchart TB
    subgraph Browser["🌐 Browser (WASM)"]
        APP["Go App\n(TinyGo WASM)"]
        ES["EventSource\nWrapper"]
        SUB["sse.Subscriber"]
    end
    
    subgraph Server["🖥️ Server (Go)"]
        PUB["sse.Publisher"]
        HUB["SSEHub"]
        BUF["Message Buffer"]
        CLIENTS["Clients Map"]
    end
    
    APP -->|"1. OnEvent / Subscribe"| ES
    ES -->|"2. GET /events"| HUB
    
    HUB -->|"3. Register"| CLIENTS
    
    PUB -->|"4. Publish(Event)"| HUB
    HUB -->|"5. Store in"| BUF
    HUB -->|"6. Broadcast"| CLIENTS
    CLIENTS -->|"7. SSE event: topic data: {payload}"| ES
    ES -->|"8. OnEvent Callback"| SUB
```

## Connection Flow (Hybrid Reconnection)

```mermaid
sequenceDiagram
    participant App as Go App (WASM)
    participant ES as JS Wrapper
    participant Server as SSE Server
    participant Hub as SSEHub

    Note over App,Hub: 1. Initial Connection
    App->>ES: New EventSource(url)
    ES->>Server: Connection Request (MountAPI route)
    Server-->>ES: 200 OK (Stream Open)

    Note over App,Hub: 2. Network Drop (Native Retry)
    ES->>ES: Network Error
    ES-->>ES: Wait retryInterval
    ES->>Server: Reconnect
    Server-->>ES: 200 OK (Resumed)
```

## Package Structure

```mermaid
flowchart TB
    subgraph Root["webtyp.com/sse (shared)"]
        DEF["definition.go\nSSEMessage"]
        CFG["server_config.go / client_config.go\nServerConfig, ClientConfig, ModuleName"]
        IFACE["interfaces_server.go\nChannelProvider"]
    end

    subgraph Backend["webtyp.com/sse/backend (server)"]
        SERVER["server.go\nNewServer, SSEServer, MountAPI"]
        HUB["hub.go\nhub"]
        PUB["events_publisher.go\nPublisher"]
        NOTICES["user_notices.go\nNewUserNotices, UserNotices"]
    end

    subgraph Frontend["webtyp.com/sse/frontend (browser)"]
        CLIENT["client.go\nNewClient, SSEClient, OnEvent"]
        SUB["subscriber.go\nSubscriber"]
    end

    Backend --> Root
    Frontend --> Root
```

## Key Design Decisions

| Aspect | Decision | Reason |
|--------|----------|--------|
| **Mounting** | **`router.APIModule`** | `MountAPI` registers streaming route with `Path`, `Access`, `Resource`. |
| **Browser Events** | **Named `addEventListener`** | Browser `OnMessage` only handles unnamed events; `OnEvent` registers named SSE handlers. |
| **Pub/Sub Adapters** | **`Publisher` & `Subscriber`** | Adapter pattern to `events.Publisher` and `events.Subscriber`. |
| **Hub Location** | **Server-Only** | Reduce WASM binary size. Client is single-connection. |
| **Protocol** | **SSE Standard** | `event: ...\ndata: ...\n\n` for standard browser `EventSource` dispatch. |
| **HTTP/2 Transport** | **No hop-by-hop headers** | RFC 9113 §8.2.2 prohibits `Connection` in HTTP/2. TinySSE emits only `Content-Type: text/event-stream` and `Cache-Control: no-cache`. |

