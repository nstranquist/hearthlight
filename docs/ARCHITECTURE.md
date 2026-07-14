# Architecture

## Runtime

The Go process owns the canonical world and exposes:

- `/ws`: WebSocket command/event transport
- `/api/health`: build and room health
- `/api/session`: issue/reuse an opaque `HttpOnly` guest session cookie
- `/api/world`: read-only world snapshot for diagnostics
- `/`: production client and Blender-authored assets

Clients send intent (`move`, `interact`, `chat`, `place`) rather than trusted results. The server bounds speed, rate-limits chat and actions, validates proximity, computes rewards, advances crops and weather, and persists durable state. World snapshots are broadcast at a lower rate than local rendering; clients interpolate remote players and predict only their own motion.

Movement is fail-safe on both sides. The client expires a directional key after 1.8 seconds without a browser keydown/repeat, publishes an immediate zero command on blur, page hide, or visibility loss, and clears keyboard/joystick state while a modal or text field owns input. Touch controls also release on pointer cancel, lost pointer capture, and window-level pointer release. The authoritative server independently expires stale input after 750 ms.

The room encodes each authoritative snapshot once and fans the same immutable JSON payload to every connected client. Static assets are gzip-compressed on demand. Only build-hashed JS/CSS derivatives receive one-year immutable caching; stable-name GLBs must revalidate so a newly exported model cannot be hidden behind an old browser cache entry. `Vary: Accept-Encoding`, a restrictive content security policy, and explicit missing-asset 404 behavior protect correct delivery.

## Simulation boundaries

```text
keyboard/touch -> local input -> predicted avatar -> command sequence
                                         |
                                         v
                               authoritative Go room
                                         |
                       validate -> mutate -> persist -> snapshot
                                         |
                                         v
                    interpolation + UI reconciliation on clients
```

The public town is shared. Inventory, progression, wardrobe, pet bond, and furniture layouts are keyed by a server-generated, 256-bit opaque guest cookie. It is `HttpOnly`, SameSite Strict, and can be forced `Secure` behind TLS termination. The WebSocket accepts only that cookie: query bearer tokens are rejected. Configurable connection/profile caps, per-address profile admission, command throttles, stale-input expiry, origin patterns, and retention pruning bound anonymous use. Forwarded client addresses are trusted only when explicitly enabled for a controlled proxy.

Persistence uses a versioned atomic JSON snapshot suitable for a single-process deployment. The world clock origin is persisted, daily quests reset on UTC day boundaries, and plot ownership prevents another guest from tending or harvesting an occupied crop. Save serialization and disk I/O happen outside the world mutex, with dirty state restored after failed writes. The `Store` interface remains the seam for a transactional production database and external identity provider.

## Performance budget

- One combined world GLB and one low-poly asset-library GLB
- Reused geometries/materials; repeated foliage and collectibles use instancing
- 20 Hz server simulation, 10 Hz snapshots, 60 Hz rendering
- Blender-authored animation clips crossfade between idle, walk, and run
- DPR capped by quality tier; shadows and post effects disabled on low tier
- Scratch vectors, rays, planes, and colors are reused in hot input, movement, camera, pet, placement, and label loops
- Paused rendering and input when the document is hidden

Measured acceptance and regression budgets live in [PERFORMANCE.md](PERFORMANCE.md).
