# Hearthlight agent contract

Hearthlight is an original cozy multiplayer life-sim. Every asset, system, and line of writing in it is authored for this project.

- Keep the Go server authoritative for movement-adjacent actions, inventory, economy, progression, crops, decorating, and shared-world state.
- Prefer deterministic data-driven systems. Every client command needs server validation and an error response.
- Keep Blender source in `<blender-workspace>/projects/hearthlight/` and generation automation in its matching scripts directory. Runtime GLBs are derivatives.
- Preserve mobile, keyboard, reduced-motion, and lower-power rendering paths.
- Never introduce copied or scraped game assets.
- Validate with `make verify` — that is the gate, and it needs only Go and Node. `make browser-smoke` and `make art` additionally depend on tooling outside this repository and are optional.
