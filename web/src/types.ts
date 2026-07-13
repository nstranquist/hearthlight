export type ColorName =
  | "mint"
  | "coral"
  | "lavender"
  | "sunny"
  | "sky"
  | "rose"
  | "aqua"
  | "plum";
export type WeatherKind = "sunny" | "breezy" | "rain" | "sunset";

export interface Quest {
  id: string;
  label: string;
  kind: string;
  progress: number;
  goal: number;
  reward: number;
  claimed: boolean;
}

export interface PlayerState {
  id: string;
  name: string;
  color: ColorName;
  x: number;
  z: number;
  direction: number;
  moving: boolean;
  running: boolean;
  coins: number;
  level: number;
  xp: number;
  inventory: Record<string, number>;
  hobbies: Record<string, number>;
  quests: Quest[];
  questDay: string;
  pet: string;
  petBond: number;
  online: boolean;
  lastSeq: number;
}

export type PlayerView = Pick<
  PlayerState,
  | "id"
  | "name"
  | "color"
  | "x"
  | "z"
  | "direction"
  | "moving"
  | "running"
  | "level"
  | "pet"
  | "petBond"
  | "lastSeq"
>;

export interface CropState {
  id: string;
  x: number;
  z: number;
  state: "wild" | "tilled" | "planted";
  kind?: string;
  stage: number;
  watered: boolean;
  ownerId?: string;
  quality?: number;
  waterings?: number;
  updatedAt: string;
}

export interface FurnitureState {
  id: string;
  ownerId: string;
  kind: string;
  x: number;
  z: number;
  rotation: number;
}

export interface CollectibleState {
  id: string;
  kind: "berry" | "flower" | "wood" | "stone" | "bug" | "bird";
  x: number;
  z: number;
  availableAt: string;
}

export interface Recipe {
  id: string;
  label: string;
  kind: "cook" | "craft";
  ingredients: Record<string, number>;
  output: string;
  count: number;
  xp: number;
}

export interface CatalogEntry {
  id: string;
  label: string;
  kind: "seed" | "furniture";
  price: number;
  sell: number;
  asset: string;
  minLevel: number;
}

export interface WelcomeMessage {
  type: "welcome";
  self: PlayerState;
  quests: Quest[];
  recipes: Recipe[];
  catalog: CatalogEntry[];
}

export interface SnapshotMessage {
  type: "snapshot";
  serverTime: number;
  dayMinute: number;
  weather: { kind: WeatherKind; changedAt: string };
  players: PlayerView[];
  crops: CropState[];
  furniture: FurnitureState[];
  collectibles: CollectibleState[];
}

export interface EventMessage {
  type:
    | "chat"
    | "emote"
    | "error"
    | "toast"
    | "state"
    | "challenge"
    | "presence";
  code?: string;
  message?: string;
  player?: string;
  name?: string;
  text?: string;
  emote?: string;
  payload?: unknown;
}

export type ServerMessage = WelcomeMessage | SnapshotMessage | EventMessage;

export interface ClientCommand {
  type: "input" | "action" | "chat" | "emote";
  seq?: number;
  dx?: number;
  dz?: number;
  running?: boolean;
  action?: string;
  target?: string;
  item?: string;
  text?: string;
  emote?: string;
  x?: number;
  z?: number;
  rotation?: number;
}

export type Tool =
  | "explore"
  | "garden"
  | "fish"
  | "gather"
  | "bug"
  | "bird"
  | "cook"
  | "build";
export type QualityTier = "low" | "medium" | "high";
