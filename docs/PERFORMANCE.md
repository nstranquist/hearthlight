# Performance receipt

Measurements were taken on an Apple M1 Pro against the production Go server with browser cache disabled. They are acceptance baselines, not universal device promises.

## Browser and renderer

The final cache-disabled CDP profile records:

| Signal | Measured | Budget |
|---|---:|---:|
| DOM interactive | 38 ms | under 1,000 ms locally |
| First contentful paint | 112 ms | under 1,500 ms locally |
| Total transfer including HTML | 539,899 bytes | under 1 MB |
| Settled JS heap | 8.8 MB | under 32 MB |
| High-tier renderer | 119–120 FPS, 130–133 calls, 102–103k rendered triangles | at most 180 calls |

The 1.48 MB town GLB and 616 KB Three.js chunk are served through streaming gzip. Hashed JS/CSS assets receive one-year immutable caching; stable-name GLBs revalidate so newly published artwork is never masked by an old immutable response. Runtime screenshots observed 130–133 calls with one or two active players; the scripted gate fails above 180.

Rendering batches the static town and reusable Blender prop/avatar templates by material, uses shared geometry for repeated entities, caps device-pixel ratio by quality tier, and disables shadows on lower tiers. Remote avatars interpolate between 10 Hz snapshots while the local avatar predicts at display rate.

## Authoritative server

Three benchmark samples with 100 connected simulated players:

| Path | Measured range | Allocations |
|---|---:|---:|
| 20 Hz world tick | 68–123 µs | 0 B, 0 allocs |
| 10 Hz snapshot construction | 204–311 µs | 35,481 B, 13 allocs |

The benchmark command is `make benchmark`. The tick measurement keeps all 100 players actively moving. A closeout benchmark caught and removed a UTC daily-reset regression that had introduced 100 allocations per tick; the current hot path is back to zero allocations. The room serializes one snapshot per broadcast interval instead of once per client. Network commands remain rate-limited and authoritative movement uses normalized vectors, world bounds, collision checks, and stale-input expiry.

## Evidence

Generated local receipts are intentionally gitignored:

- browser run `run-20260714T001628.232-3694-001` (48/48 steps, including lost-key-up recovery; self-evaluation ratchet passed)
- `evidence/generated/browser-performance-final.json`
- `evidence/generated/server-benchmarks-optimized.txt`
- `evidence/generated/town-gameplay-optimized.png`
- `evidence/generated/multiplayer-separated.png`

Run `make verify`, `make benchmark`, and `make browser-smoke` after performance-sensitive changes.
