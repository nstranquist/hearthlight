# Hearthlight agent contract

Hearthlight is an original cozy multiplayer life-sim inspired by the genre, not a source or asset clone of Heartopia.

- Keep the Go server authoritative for movement-adjacent actions, inventory, economy, progression, crops, decorating, and shared-world state.
- Prefer deterministic data-driven systems. Every client command needs server validation and an error response.
- Keep Blender source in `/Users/nicostran/dev/blender-workspace/projects/hearthlight/` and generation automation in its matching scripts directory. Runtime GLBs are derivatives.
- Preserve mobile, keyboard, reduced-motion, and lower-power rendering paths.
- Never introduce copied or scraped game assets.
- Validate with `make verify`; use `ndev browser` for browser acceptance evidence.
