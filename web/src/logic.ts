import type { CropState, QualityTier } from "./types";

export const DIRECTION_KEYS: ReadonlySet<string> = new Set([
  "KeyW",
  "KeyA",
  "KeyS",
  "KeyD",
  "ArrowUp",
  "ArrowLeft",
  "ArrowDown",
  "ArrowRight",
]);
export const MOVEMENT_KEYS: ReadonlySet<string> = new Set([
  ...DIRECTION_KEYS,
  "ShiftLeft",
  "ShiftRight",
]);
export const KEYBOARD_INPUT_LEASE_MS = 1800;

export function hasDirectionalKey(keys: ReadonlySet<string>): boolean {
  for (const key of DIRECTION_KEYS) if (keys.has(key)) return true;
  return false;
}

export function keyboardMovementLeaseExpired(
  keys: ReadonlySet<string>,
  now: number,
  leaseUntil: number,
): boolean {
  return hasDirectionalKey(keys) && now > leaseUntil;
}

export function farmAction(
  crop: CropState,
): "till" | "plant" | "water" | "harvest" {
  if (crop.state === "wild") return "till";
  if (crop.state === "tilled") return "plant";
  if (crop.stage >= 3) return "harvest";
  return "water";
}

export function qualityForDevice(cores: number, memoryGB: number): QualityTier {
  if (cores <= 4 || memoryGB <= 4) return "low";
  if (cores <= 8 || memoryGB <= 8) return "medium";
  return "high";
}

export function formatDayMinute(dayMinute: number): string {
  const normalized = ((Math.floor(dayMinute) % 1440) + 1440) % 1440;
  const hours24 = Math.floor(normalized / 60);
  const minutes = normalized % 60;
  const suffix = hours24 >= 12 ? "PM" : "AM";
  return `${hours24 % 12 || 12}:${minutes.toString().padStart(2, "0")} ${suffix}`;
}

const obstacles = [
  [-14, 14, 4.2, 3.5],
  [14, 15, 4.2, 3.5],
  [-15, -15, 4.8, 4.1],
  [14, -16, 4.2, 3.5],
  [-38, -23, 3.8, 3.2],
  [39, -35, 2.8, 2.8],
] as const;

export function resolveWorldCollision(
  oldX: number,
  oldZ: number,
  nextX: number,
  nextZ: number,
): [number, number] {
  if (walkable(nextX, nextZ)) return [nextX, nextZ];
  if (walkable(nextX, oldZ)) return [nextX, oldZ];
  if (walkable(oldX, nextZ)) return [oldX, nextZ];
  return [oldX, oldZ];
}

export function walkable(x: number, z: number): boolean {
  const radius = 0.62;
  for (const [centerX, centerZ, halfX, halfZ] of obstacles) {
    if (
      Math.abs(x - centerX) < halfX + radius &&
      Math.abs(z - centerZ) < halfZ + radius
    )
      return false;
  }
  if (Math.hypot(x, z) < 4.1 + radius) return false;
  if (Math.abs(x - 23) < 5.2 + radius) {
    return [23, -4, -31].some((bridgeZ) => Math.abs(z - bridgeZ) < 2.25);
  }
  return true;
}
