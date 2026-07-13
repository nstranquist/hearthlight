# Art provenance and export chain

Every 3D world, character, creature, plant, building, and furniture asset in Hearthlight is original procedural Blender work created for this project. No Heartopia meshes, textures, audio, maps, UI art, or extracted game files are included.

## Authoritative source

The editable source lives in the sibling `blender-workspace`:

- `projects/hearthlight/hearthlight.blend`
- `projects/hearthlight/project.json`
- `scripts/blender/projects/hearthlight/build_hearthlight.py`

The generator builds the complete pastel town, chibi avatar, NPC, cat, dog, crops, fish, bug, bird, trees, flowers, rocks, furniture, shops, market stalls, lamps, bridges, river, coast, farm, and home plot. It authors separate `Idle`, `Walk`, and `Run` actions, saves the `.blend`, renders visual evidence, exports collection-scoped GLBs, and copies runtime derivatives into this repository.

## Validation baseline

Blender 5.1.2 strict validation reports zero errors and zero warnings. The source scene uses metric units and Eevee and contains:

| Signal | Count |
|---|---:|
| Objects | 687 |
| Meshes | 590 |
| Materials | 25 |
| Source triangles | 21,106 |
| Animation actions | 3 |

All exported meshes have UV layers even though the intentionally soft, low-poly look uses flat PBR materials rather than downloaded texture imagery.

## Runtime derivatives

| Export | Bytes | Purpose |
|---|---:|---|
| `town.glb` | 1,484,312 | static town and landscape |
| `assets.glb` | 241,924 | interactive props, creatures, and furniture templates |
| `avatar.glb` | 51,476 | tintable player avatar with three named animation clips |

Use `make art` to rebuild and `make art-verify` for strict validation. The promoted review render is `/Users/nicostran/dev/blender-workspace/evidence/review/hearthlight.png`; its adjacent JSON receipt records scene and artifact hashes plus visual-review status. `blendctl artifact inspect` verifies the runtime GLBs, including `Idle` (2 s), `Walk` (1 s), and `Run` (1 s).

Interface typography, canvas minimap marks, CSS shapes, and Unicode control glyphs are runtime UI rather than imported game art. Ambient sound is synthesized in the browser and uses no samples.
