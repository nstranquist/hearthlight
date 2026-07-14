import { describe, expect, it } from "vitest";
import {
  DIRECTION_KEYS,
  farmAction,
  formatDayMinute,
  hasDirectionalKey,
  keyboardMovementLeaseExpired,
  qualityForDevice,
  resolveWorldCollision,
  walkable,
} from "./logic";
import type { CropState } from "./types";

const crop = (patch: Partial<CropState>): CropState => ({
  id: "plot",
  x: 0,
  z: 0,
  state: "wild",
  stage: 0,
  watered: false,
  updatedAt: "2026-01-01T00:00:00Z",
  ...patch,
});

describe("life-sim client rules", () => {
  it("selects the correct contextual farm action", () => {
    expect(farmAction(crop({ state: "wild" }))).toBe("till");
    expect(farmAction(crop({ state: "tilled" }))).toBe("plant");
    expect(farmAction(crop({ state: "planted", stage: 2 }))).toBe("water");
    expect(farmAction(crop({ state: "planted", stage: 3 }))).toBe("harvest");
  });

  it("chooses bounded quality tiers from device capability", () => {
    expect(qualityForDevice(4, 16)).toBe("low");
    expect(qualityForDevice(8, 8)).toBe("medium");
    expect(qualityForDevice(12, 16)).toBe("high");
  });

  it("formats the shared day clock", () => {
    expect(formatDayMinute(0)).toBe("12:00 AM");
    expect(formatDayMinute(8 * 60 + 7)).toBe("8:07 AM");
    expect(formatDayMinute(13 * 60 + 30)).toBe("1:30 PM");
  });

  it("matches the server's building and bridge collision contract", () => {
    expect(resolveWorldCollision(-21, 14, -14, 14)).toEqual([-21, 14]);
    expect(walkable(23, 23)).toBe(true);
    expect(walkable(23, 12)).toBe(false);
  });

  it("expires a direction whose browser key-up was lost", () => {
    const keys = new Set(["KeyD"]);

    expect(hasDirectionalKey(keys)).toBe(true);
    expect(keyboardMovementLeaseExpired(keys, 10_000, 10_000)).toBe(false);
    expect(keyboardMovementLeaseExpired(keys, 10_001, 10_000)).toBe(true);

    keys.delete("KeyD");
    expect(keyboardMovementLeaseExpired(keys, 99_999, 0)).toBe(false);
    expect(DIRECTION_KEYS.has("ShiftLeft")).toBe(false);
  });
});
