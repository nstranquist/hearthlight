# Feature and acceptance matrix

This matrix tracks Hearthlight against the cozy multiplayer life-sim target. “Implemented” means a real client/server path exists; “verified” additionally requires automated or browser evidence.

| Area | Target behavior | Status | Evidence |
|---|---|---|---|
| World | Original explorable town, home meadow, river, coast, shops | Verified | strict Blender validation + browser screenshots |
| Multiplayer | Presence, authoritative movement, interpolation, reconnect | Verified | two-client WebSocket integration test + two-profile browser smoke |
| Social | Chat, emotes, player names, shared activities | Verified | shared-chat and social-quest browser smoke |
| Character | Eight color choices, movement, authored idle/walk/run clips | Verified | GLB animation inspection + browser clip telemetry |
| Farming | Three crops; till, plant, water, quality, grow, harvest | Verified | deterministic ownership/quality simulation tests |
| Fishing | Cast and server-timed reel interaction with rewards | Verified | challenge timing test + browser minigame path |
| Gathering | Forage, chop, mine, bug catch, birdwatch | Verified | proximity/action tests + browser bug catch |
| Cooking/crafting | Recipes, ingredient validation, outputs | Verified | recipe transaction tests |
| Economy | Coins, inventory, shops, buy/sell reward loop | Verified | buy/sell transaction and rejection tests + browser shop UI |
| Progression | XP, levels, hobby mastery, UTC daily quests | Verified | progression and day-boundary reset tests |
| Housing | Owned, persisted furniture placement and removal | Verified | ownership/removal validation + persistence round-trip tests |
| Pets | Cat/dog adoption, follow, and bond interaction | Verified | authoritative pet state test + browser rendering |
| Atmosphere | Time, weather, lighting, rain, sound | Verified | live snapshot/renderer path + screenshot set |
| Accessibility | keyboard, touch, reduced motion, quality tiers | Verified | desktop/mobile scripted browser acceptance |
| Performance | bounded draw calls/assets and scalable server loops | Verified | CDP load profile + 100-player benchmarks |

## Deliberate originality boundary

Hearthlight does not use the Heartopia name in-game, copied meshes, textures, audio, writing, maps, characters, UI layouts, data tables, or progression values. Genre mechanics and high-level feature categories are reinterpreted as a smaller original game.

“Verified” describes this repository's deliberately compact end-to-end game, not content-volume parity with a continuously operated commercial title. It has one dense original town, three crops, eight recipes, seven furniture types, eight wardrobe colors, two pets, and single-process versioned JSON persistence. The runtime seams support expanding those catalogs, adding sharding, or replacing guest identity and persistence without trusting the client.
