---
PLAN: "refactor!: separar sse en raiz, backend/ y frontend/ sin build tags (S3)"
---

> Read AGENTS.md at the repo root before any change.
> Termina por tu cuenta: ejecuta todas las etapas en orden, corre el delivery check al final y no pauses para pedir permiso ni reportar avances intermedios. Haz commit tras cada etapa y nunca uses `git reset`, `git restore`, `git checkout -- <file>` ni `git stash` sobre tu propio trabajo.

## Tools
```bash
go install webtyp.com/devflow/cmd/gotest@latest
go install webtyp.com/lang/cmd/langc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```
Entorno: `GOPRIVATE=webtyp.com/*,github.com/veltylabs/*`, `GOFLAGS=-mod=mod`. Nunca edites `go.sum` a mano; usa solo `go mod tidy`.

## Ecosystem search
Se buscó en `~/Dev/Project/webtyp` y `~/Dev/Project/veltylabs` (`grep -rln '"webtyp.com/sse'`):
- `webtyp/sse` es el único paquete de Server-Sent Events del ecosistema.
- Consumidores existentes (6 archivos en 3 repos):
  - `webtyp/appkit/backend/notices.go` (`sse.NewUserNotices`)
  - `webtyp/appkit/browser/notices_wasm.go` (`sse.New(...).Client(...)`, `sse.Subscriber`)
  - `webtyp/appkit/frontend/device.go` (`sse.New(...).Client(...)`)
  - `webtyp/app/sse_adapter.go` y `webtyp/app/start.go` (`sse.New(...).Server(...)`, `*sse.SSEServer`)
  - `webtyp/dbsync/server_nowasm.go` (`sse.New(...).Server(...)`, `*sse.SSEServer`)
- Decisión: **extender/reorganizar** `webtyp/sse` siguiendo el patrón ya usado en `webtyp/appkit` y `webtyp/auth/devicepermit` (raíz compartida + `backend/` + `frontend/`).

## Design gate (`api-design`)
1. **Prior art:**
   - SvelteKit [`$lib/server`](https://svelte.dev/docs/kit/server-only-modules): separa módulos de servidor por ruta/carpeta y el bundler falla si el navegador los importa.
   - React Router [`.server` / `.client`](https://reactrouter.com/api/framework-conventions/server-modules): mismo principio por convención de archivo; en Go la unidad de compilación es el paquete (carpeta).
   - Go `net/http` vs `syscall/js` (`BUILD_DESTINATIONS` D34): en Go los lados se separan por paquete (`backend/` y `frontend/`), no por `//go:build wasm`.
2. **Novice-name test:**
   - `ssebackend.NewServer(cfg)` y `ssebackend.NewUserNotices(path)`: verbo + sustantivo exacto, cero abreviaturas.
   - `ssefrontend.NewClient(cfg)` y `ssefrontend.Subscriber`: indican explícitamente el lado navegador.
   - En `dbsync`: `EventStream` (interfaz estrecha `{ Publish(data []byte, channel string); MountAPI(r router.Router) }`) describe exactamente qué necesita `dbsync.Server` sin acoplarlo a `sse/backend`.
3. **Complexity ledger:**
   ```
   Conceptos que aprende el dev       +0 / −1 (muere tinySSE / sse.New(&sse.Config{}))
   Archivos a tocar para usar SSE     +0 / −0 (1 import según el lado)
   Líneas en el sitio de llamada      −1 (constructor directo en vez de sse.New(...).Server/Client)
   Formas de hacer lo mismo           +0 / −1 (muere la rama //go:build wasm / !wasm)
   ```
4. **Where it belongs:**
   - **Acoplamiento:** `dbsync` deja de importar `webtyp/sse` y recibe `EventStream` desde `appkit/backend`; así el navegador nunca alcanza `sse/backend`.
   - **DRY:** tipos de mensaje y configuración viven una sola vez en `webtyp.com/sse`; cliente y servidor viven en `frontend/` y `backend/`.
   - **Cero deuda:** desaparecen los 7 avisos `sides ⚠️` en `sse`, los 2 archivos `server_*wasm.go` en `dbsync` y los 2 `notices*.go` en `appkit/browser`.
5. **What does this change delete?**
   - `webtyp/sse/tinysse.go` (`sse.New`, `tinySSE`) y todas las líneas `//go:build wasm` / `//go:build !wasm` en `webtyp/sse`.
   - `webtyp/dbsync/server_wasm.go` y `webtyp/dbsync/server_nowasm.go`.
   - `webtyp/appkit/browser/notices.go` y `webtyp/appkit/browser/notices_wasm.go`.

## Etapas

### Etapa 1 — Reorganizar `webtyp/sse` (raíz, `backend/`, `frontend/`)
1. **Raíz (`package sse`, sin build tags):** conservar `config.go`, `server_config.go`, `client_config.go` (quitar `//go:build wasm`), `definition.go`, `definition_gen.go`, `interfaces_server.go`. Mover `ErrNoSessionUser` aquí si lo comparten ambos lados, o dejarlo en `backend/`. Borrar `tinysse.go`.
2. **Servidor (`backend/`, `package backend`, sin build tags):** mover `server.go`, `hub.go`, `events_publisher.go`, `user_notices.go` a `backend/`, quitar `//go:build !wasm`, importar `"webtyp.com/sse"` y exponer:
   - `func NewServer(cfg *sse.ServerConfig) *SSEServer`
   - `func NewUserNotices(path string) *UserNotices`
   - `type Publisher` (sin cambios de firma salvo tipos `sse.*`).
3. **Navegador (`frontend/`, `package frontend`, sin build tags):** mover `client.go` y `subscriber.go` a `frontend/`, quitar `//go:build wasm`, importar `"webtyp.com/sse"` (es el único paquete que importa `"syscall/js"`) y exponer:
   - `func NewClient(cfg *sse.ClientConfig) *SSEClient`
   - `type Subscriber struct { Client *SSEClient }`
4. **Tests (`tests/`):** actualizar imports a `sse/backend` y `sse/frontend`, quitar etiquetas `//go:build` innecesarias. Correr `gotest` en `webtyp/sse`: debe reportar `sides` en 0.

### Etapa 2 — Actualizar consumidores (`dbsync`, `appkit`, `app`)
1. **`webtyp/dbsync`:**
   - En `server.go` / `definition.go`, agregar en `ServerConfig`:
     ```go
     type EventStream interface {
         Publish(data []byte, channel string)
         MountAPI(r router.Router)
     }
     ```
     y campo `Events EventStream` en `ServerConfig`.
   - En `Server`, si `s.cfg.Events != nil`, registrar `s.cfg.Log.OnChange(func(head int64) { s.cfg.Events.Publish([]byte(fmt.Convert(head).String()), channelHead) })` y llamar `s.cfg.Events.MountAPI(r)` en `Mount`.
   - Borrar `server_wasm.go` y `server_nowasm.go`. Quitar `webtyp.com/sse` de `dbsync/go.mod` (`go mod tidy`).
   - Verificar: `grep -rn 'webtyp.com/sse' /home/cesar/Dev/Project/webtyp/dbsync` → vacío; `gotest` en `dbsync` ✅.
2. **`webtyp/appkit` (absorbe `appkit/docs/PLAN_SIDES.md` para `notices`):**
   - En `backend/notices.go`: importar `ssebackend "webtyp.com/sse/backend"` y usar `ssebackend.NewUserNotices(appkit.NoticesPath)`. Donde `appkit/backend` arma `dbsync.NewServer`, pasar `Events: ssebackend.NewServer(&sse.ServerConfig{Path: dbsync.DefaultPrefix + "/events", Access: model.AccessAuthenticated, ChannelProvider: ...})`.
   - En `browser/offline.go` (interfaz `Device`): agregar `Notices(path string) events.Subscriber`.
   - En `frontend/device.go`: importar `ssefrontend "webtyp.com/sse/frontend"`, actualizar `Listen` a `ssefrontend.NewClient(...)`, e implementar `Notices(path string) events.Subscriber` abriendo `ssefrontend.NewClient` + `Connect()` y devolviendo `ssefrontend.Subscriber{Client: stream}`.
   - En `browser/browser.go`: reemplazar `connectNotices()` por `b.Device.Notices(appkit.NoticesPath)` (si `b.Device != nil`).
   - Borrar `browser/notices.go` y `browser/notices_wasm.go`. Actualizar `testDevice` en tests que implementen `browser.Device` (incluyendo `mjosefa-cms/tests/menu_test.go`).
   - Verificar: `gotest` en `appkit` ✅.
3. **`webtyp/app`:**
   - En `sse_adapter.go` y `start.go`: importar `ssebackend "webtyp.com/sse/backend"` y usar `*ssebackend.SSEServer` / `ssebackend.NewServer(...)`.
   - Verificar: `gotest` en `app` ✅.

### Etapa 3 — Traducciones y documentación
1. Correr `langc sync .` en `webtyp/sse` (0 claves sin traducir, 0 avisos de reutilización).
2. Actualizar `webtyp/sse/README.md` (≤150 líneas, 4 secciones obligatorias) y `webtyp/sse/docs/ARCHITECTURE.md` reflejando los paquetes `sse`, `sse/backend` y `sse/frontend`.

## Delivery check
- `grep -rn '^//go:build' webtyp/sse/*.go webtyp/sse/backend/*.go webtyp/sse/frontend/*.go` → vacío.
- `grep -rn 'sse\.New(' webtyp/ veltylabs/` → vacío.
- `gotest` en verde (con `sides` = 0 en `sse` y `dbsync`) en `webtyp/sse`, `webtyp/dbsync`, `webtyp/appkit`, `webtyp/app`.

| Etapa | Qué | Estado |
|---|---|---|
| 1 | Separar `webtyp/sse` en raíz, `backend/` y `frontend/` | 🟢 |
| 2 | Migrar `dbsync`, `appkit` y `app` | 🟢 |
| 3 | `langc sync .` y docs de `sse` | 🟢 |
