# Hearthlight

Hearthlight is an original, browser-based cozy multiplayer life simulator. It aims for the warm social play, expressive home building, and interlocking hobbies people love in modern life sims while using an original world, characters, code, and Blender-generated art.

## Showcase

<img src="assets/brand/hearthlight.svg" width="96" height="96" alt="Hearthlight application icon">

![Hearthlight town gameplay with the player exploring the original cozy multiplayer world](portfolio/assets/town-gameplay.png)

| Multiplayer exploration | Inventory and equipment |
| --- | --- |
| ![Two Hearthlight players exploring beside the river](portfolio/assets/multiplayer-river.png) | ![Hearthlight backpack panel showing the playable inventory interface](portfolio/assets/backpack-panel.png) |

These are the same reviewed, project-owned evidence assets declared in `portfolio/manifest.yaml` and consumed by the software catalog. They are current product captures, not mockups.

## Play locally

Requirements: Go 1.26+, Node 22+, and a WebGL2-capable browser.

```bash
make setup
make build
make run
```

Open `http://127.0.0.1:8080`. Open a second browser or private window to verify multiplayer.

For devices on the same network, bind the production server to all interfaces and open the host machine's LAN address from each browser:

```bash
./bin/hearthlight -addr 0.0.0.0:8080 -data data/world.json
```

For internet play, put the process behind a controlled HTTPS reverse proxy and configure its exact public WebSocket host. For example:

```bash
./bin/hearthlight \
  -addr 127.0.0.1:8080 \
  -secure-cookies \
  -trust-proxy-headers \
  -origin-patterns play.example.com \
  -max-connections 128 \
  -max-profiles 10000 \
  -new-profiles-per-hour 12
```

The client automatically uses same-origin `wss`. Hearthlight issues an opaque, `HttpOnly`, same-site guest cookie; bearer credentials are never placed in URLs or browser storage. Connection/profile caps, command throttles, inactive-profile pruning, origin checks, and server-authoritative rewards make an internet guest town bounded, but the guest cookie is still not a cross-device account. Add an identity provider at the server seam described in the architecture docs when account recovery or moderation identity is required. Only enable `-trust-proxy-headers` when direct access to the Go listener is blocked.

For split frontend/backend development, run `go run ./cmd/server -dev` and `npm run dev` in separate terminals, then open `http://127.0.0.1:4173`.

## Controls

- WASD / arrow keys: move
- Shift: run
- E or Space: interact
- 1-8: select action/tool
- Enter: focus chat
- Escape: close the current panel
- Mouse/touch drag: rotate camera
- Mouse wheel/pinch: zoom

## Systems

- Authoritative real-time multiplayer movement, presence, chat, emotes, and shared interactions
- Farming with till, plant, water, growth, harvest, and crop quality
- Fishing timing game, bug catching, birdwatching, foraging, tree chopping, and mining
- Cooking and crafting stations, shops with buy/sell transactions, coins, inventory, experience, levels, and UTC-reset daily quests
- Personal home plot with server-persisted furniture placement
- Cats and dogs with follow behavior and bond interactions
- Dynamic time, weather, rain, ambient lighting, procedural sound, minimap, and an explorable town
- Server/client collision parity for buildings, the fountain, riverbanks, and bridges
- Persistent wardrobe colors and responsive desktop/mobile UI with configurable quality and reduced-motion support
- Blender-authored idle, walk, and run animation clips with runtime crossfades

See [docs/FEATURE_MATRIX.md](docs/FEATURE_MATRIX.md) for honest acceptance status and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the runtime model.

## Art pipeline

Authoritative art source and procedural generation live in the sibling `blender-workspace`:

- `projects/hearthlight/hearthlight.blend`
- `projects/hearthlight/project.json`
- `scripts/blender/projects/hearthlight/build_hearthlight.py`
- `exports/hearthlight/*.glb`

The optimized runtime derivatives are committed to `web/public/assets/`, so the game builds and runs from this repository alone. The generation step above is not public: that workspace and its `blendctl` driver are separate and unpublished, so the source scene, GLB animation metadata, validator result, and review render are reproducible for the maintainer but not from this checkout. No Heartopia assets are included.

## Verification

```bash
make verify
```

`make verify` is the full public gate — formatting, unit tests, race tests, vet, and build. It needs only Go and Node.

`make browser-smoke` and `make art` are additional gates that depend on tooling outside this repository — scripted browser acceptance and the Blender asset pipeline respectively. Neither is required to build, run, test, or contribute to Hearthlight. Both write their receipts to `evidence/generated/`, which is gitignored, so those runs are reproducible locally but their output is not committed here.

Additional gates:

```bash
make art-verify      # strict validation of the authoritative .blend
make benchmark       # 100-player tick and snapshot microbenchmarks
make browser-smoke   # desktop + mobile acceptance; requires make run
```

See [docs/PERFORMANCE.md](docs/PERFORMANCE.md) for measured budgets and [docs/ART_PROVENANCE.md](docs/ART_PROVENANCE.md) for the original Blender source/export chain.
