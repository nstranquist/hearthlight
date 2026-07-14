import * as THREE from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { mergeGeometries } from "three/addons/utils/BufferGeometryUtils.js";
import {
  DIRECTION_KEYS,
  farmAction,
  hasDirectionalKey,
  KEYBOARD_INPUT_LEASE_MS,
  keyboardMovementLeaseExpired,
  MOVEMENT_KEYS,
  resolveWorldCollision,
} from "./logic";
import type {
  ClientCommand,
  CollectibleState,
  CropState,
  FurnitureState,
  PlayerView,
  QualityTier,
  SnapshotMessage,
  Tool,
  WeatherKind,
} from "./types";

const COLORS: Record<string, number> = {
  mint: 0x47c99a,
  coral: 0xf24f59,
  lavender: 0xa37ae5,
  sunny: 0xffbe2e,
  sky: 0x4d93ea,
  rose: 0xe7689a,
  aqua: 0x22b8b5,
  plum: 0x7651a8,
};

const ASSET_FOR_COLLECTIBLE: Record<CollectibleState["kind"], string> = {
  berry: "Crop_Ripe",
  flower: "Flower",
  wood: "Tree",
  stone: "Rock",
  bug: "Bug",
  bird: "Bird",
};

const ASSET_FOR_FURNITURE: Record<string, string> = {
  chair: "Chair",
  table: "Table",
  lamp: "Lamp",
  bench: "Bench",
  crate: "Crate",
  sign: "Sign",
  planter: "Plot",
};

export interface GameHooks {
  command: (command: ClientCommand) => void;
  prompt: (text: string, available: boolean) => void;
  panel: (name: "garden" | "cook" | "build" | "shop" | "pet") => void;
  performance: (stats: PerformanceStats) => void;
}

export interface PerformanceStats {
  fps: number;
  calls: number;
  triangles: number;
  geometries: number;
  textures: number;
  quality: QualityTier;
}

interface VisualEntity {
  root: THREE.Object3D;
  target: THREE.Vector3;
  direction: number;
  moving: boolean;
  running: boolean;
  phase: number;
  color: string;
  label?: HTMLDivElement;
  pet?: THREE.Object3D;
  mixer?: THREE.AnimationMixer;
  actions?: Map<string, THREE.AnimationAction>;
  activeAction?: string;
}

interface LoadedArt {
  town: THREE.Object3D;
  avatar: THREE.Object3D;
  avatarClips: THREE.AnimationClip[];
  assets: Map<string, THREE.Object3D>;
}

export class HearthlightGame {
  private readonly scene = new THREE.Scene();
  private readonly camera = new THREE.PerspectiveCamera(48, 1, 0.1, 260);
  private readonly renderer: THREE.WebGLRenderer;
  private readonly dynamic = new THREE.Group();
  private readonly labels: HTMLElement;
  private readonly keys = new Set<string>();
  private readonly players = new Map<string, VisualEntity>();
  private readonly crops = new Map<string, THREE.Object3D>();
  private readonly collectibles = new Map<string, THREE.Object3D>();
  private readonly furniture = new Map<string, THREE.Object3D>();
  private readonly rain = createRain();
  private readonly sun: THREE.DirectionalLight;
  private readonly fill: THREE.HemisphereLight;
  private art: LoadedArt | undefined;
  private snapshot: SnapshotMessage | undefined;
  private localID = "";
  private localAuthoritative = new THREE.Vector3(-4, 0, 7);
  private animationFrame = 0;
  private inputSequence = 0;
  private inputAccumulator = 0;
  private keyboardLeaseUntil = 0;
  private inputLeaseReleases = 0;
  private promptAccumulator = 0;
  private statsAccumulator = 0;
  private statsFrames = 0;
  private cameraYaw = -0.66;
  private cameraDistance = 18;
  private dragging = false;
  private dragMoved = false;
  private lastPointer = new THREE.Vector2();
  private virtualInput = new THREE.Vector2();
  private readonly frameInput = new THREE.Vector2();
  private readonly petTarget = new THREE.Vector3();
  private readonly cameraFocus = new THREE.Vector3(-4, 0, 7);
  private readonly cameraDesired = new THREE.Vector3();
  private readonly labelViewport = new THREE.Vector3();
  private readonly labelOffset = new THREE.Vector3(0, 4.4, 0);
  private readonly skyColor = new THREE.Color();
  private readonly fogColor = new THREE.Color(0xbfe4df);
  private readonly placementPointer = new THREE.Vector2();
  private readonly placementRaycaster = new THREE.Raycaster();
  private readonly placementTarget = new THREE.Vector3();
  private readonly groundPlane = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
  private virtualRunning = false;
  private selectedTool: Tool = "explore";
  private quality: QualityTier = "high";
  private reducedMotion = matchMedia("(prefers-reduced-motion: reduce)")
    .matches;
  private placementItem = "";
  private plantingTarget = "";
  private weather: WeatherKind = "sunny";
  private dayMinute = 8 * 60;
  private lastFrameTime = performance.now();

  constructor(
    private readonly canvas: HTMLCanvasElement,
    private readonly hooks: GameHooks,
  ) {
    this.labels = document.querySelector<HTMLElement>("#world-labels")!;
    this.renderer = new THREE.WebGLRenderer({
      canvas,
      antialias: true,
      alpha: false,
      powerPreference: "high-performance",
    });
    this.renderer.outputColorSpace = THREE.SRGBColorSpace;
    this.renderer.toneMapping = THREE.ACESFilmicToneMapping;
    this.renderer.toneMappingExposure = 1.18;
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.type = THREE.PCFShadowMap;
    this.renderer.setClearColor(0x9edcf2, 1);
    this.canvas.dataset.inputLeaseReleases = "0";
    this.scene.background = new THREE.Color(0x9edcf2);
    this.scene.fog = new THREE.FogExp2(0xbfe4df, 0.007);
    this.scene.add(this.dynamic, this.rain);

    this.fill = new THREE.HemisphereLight(0xc8efff, 0x4a6d2d, 2.7);
    this.sun = new THREE.DirectionalLight(0xffd7a2, 3.8);
    this.sun.position.set(-30, 45, 24);
    this.sun.castShadow = true;
    this.sun.shadow.mapSize.set(2048, 2048);
    this.sun.shadow.camera.left = -55;
    this.sun.shadow.camera.right = 55;
    this.sun.shadow.camera.top = 55;
    this.sun.shadow.camera.bottom = -55;
    this.sun.shadow.camera.far = 140;
    this.sun.shadow.bias = -0.00025;
    this.scene.add(this.fill, this.sun, this.sun.target);

    this.bindInput();
    this.resize();
    window.addEventListener("resize", () => this.resize(), { passive: true });
  }

  async load(progress: (value: number, label: string) => void): Promise<void> {
    const manager = new THREE.LoadingManager();
    manager.onProgress = (_url, loaded, total) =>
      progress(total ? loaded / total : 0.5, "Growing the town…");
    const loader = new GLTFLoader(manager);
    const [townGLTF, avatarGLTF, assetGLTF] = await Promise.all([
      loader.loadAsync("/assets/town.glb"),
      loader.loadAsync("/assets/avatar.glb"),
      loader.loadAsync("/assets/assets.glb"),
    ]);
    progress(0.82, "Optimizing the scenery…");
    const town = mergeStaticWorld(townGLTF.scene);
    town.name = "HearthlightTown";
    town.traverse((object) => {
      if (object instanceof THREE.Mesh) {
        object.receiveShadow = true;
        object.castShadow = this.quality === "high";
      }
    });
    this.scene.add(town);

    const avatarSource =
      avatarGLTF.scene.getObjectByName("Avatar") ?? avatarGLTF.scene;
    const avatar = mergeAvatarArt(avatarSource);
    this.canvas.dataset.avatarClips = avatarGLTF.animations
      .map((clip) => clip.name)
      .sort()
      .join(",");
    const assets = new Map<string, THREE.Object3D>();
    for (const name of [
      "Crop_Seed",
      "Crop_Ripe",
      "Flower",
      "Tree",
      "Rock",
      "Fish",
      "Bug",
      "Bird",
      "Cat",
      "Dog",
      "Bench",
      "Chair",
      "Table",
      "Lamp",
      "Crate",
      "Sign",
      "Plot",
      "NPC",
    ]) {
      const source = assetGLTF.scene.getObjectByName(name);
      if (source) assets.set(name, mergeArtByMaterial(source));
    }
    this.art = { town, avatar, avatarClips: avatarGLTF.animations, assets };
    this.addNPCs();
    progress(1, "Welcome home");
  }

  start(): void {
    this.lastFrameTime = performance.now();
    this.animationFrame = requestAnimationFrame(() => this.frame());
  }

  stop(): void {
    cancelAnimationFrame(this.animationFrame);
    this.releaseInput();
    this.renderer.dispose();
  }

  setLocalPlayer(id: string): void {
    this.localID = id;
  }

  setTool(tool: Tool): void {
    this.selectedTool = tool;
    this.placementItem = "";
    this.updatePrompt();
  }

  setQuality(quality: QualityTier): void {
    this.quality = quality;
    const ratio =
      quality === "high"
        ? Math.min(devicePixelRatio, 1.75)
        : quality === "medium"
          ? Math.min(devicePixelRatio, 1.25)
          : 1;
    this.renderer.setPixelRatio(ratio);
    this.renderer.shadowMap.enabled = quality !== "low";
    this.sun.castShadow = quality !== "low";
    this.rain.visible = quality !== "low" && this.weather === "rain";
    this.art?.town.traverse((object) => {
      if (object instanceof THREE.Mesh) object.castShadow = quality === "high";
    });
    this.dynamic.traverse((object) => {
      if (object instanceof THREE.Mesh) object.castShadow = quality !== "low";
    });
    this.renderer.shadowMap.needsUpdate = true;
    this.canvas.dataset.quality = quality;
    this.resize();
  }

  setReducedMotion(reduced: boolean): void {
    this.reducedMotion = reduced;
  }

  setVirtualInput(x: number, z: number, running = false): void {
    this.virtualInput.set(x, z);
    this.virtualRunning = running;
  }

  beginPlacement(item: string): void {
    this.placementItem = item;
    this.hooks.prompt(
      "Click inside your home meadow to place · Esc cancels",
      true,
    );
  }

  plantCrop(kind: string): void {
    if (!this.plantingTarget) return;
    this.hooks.command({
      type: "action",
      action: "plant",
      target: this.plantingTarget,
      item: kind,
    });
    this.plantingTarget = "";
  }

  interact(): void {
    if (!this.snapshot || !this.localID) return;
    const local = this.players.get(this.localID);
    if (!local) return;
    const position = local.root.position;
    if (this.selectedTool === "cook") {
      this.hooks.panel("cook");
      return;
    }
    if (this.selectedTool === "build") {
      this.hooks.panel("build");
      return;
    }
    if (this.selectedTool === "fish") {
      this.hooks.command({ type: "action", action: "fish_start" });
      return;
    }
    if (this.selectedTool === "garden") {
      const crop = nearest(this.snapshot.crops, position.x, position.z);
      if (!crop || crop.distance > 6) return;
      const state = crop.item;
      const action = farmAction(state);
      if (action === "plant") {
        this.plantingTarget = state.id;
        this.hooks.panel("garden");
      } else {
        this.hooks.command({ type: "action", action, target: state.id });
      }
      return;
    }
    const collectible = nearest(
      this.snapshot.collectibles,
      position.x,
      position.z,
    );
    if (collectible && collectible.distance <= 6) {
      const kind = collectible.item.kind;
      let action =
        kind === "wood"
          ? "chop"
          : kind === "stone"
            ? "mine"
            : kind === "bug"
              ? "bug"
              : kind === "bird"
                ? "bird"
                : "forage";
      if (this.selectedTool === "bug") action = "bug";
      if (this.selectedTool === "bird") action = "bird";
      if (this.selectedTool === "gather" && kind !== "wood" && kind !== "stone")
        action = "forage";
      this.hooks.command({
        type: "action",
        action,
        target: collectible.item.id,
      });
      return;
    }
    if (this.selectedTool === "explore") {
      if (distance2D(position.x, position.z, 0, 0) < 16)
        this.hooks.panel("shop");
      else if (distance2D(position.x, position.z, 14, -16) < 11)
        this.hooks.panel("pet");
    }
  }

  applySnapshot(snapshot: SnapshotMessage): void {
    this.snapshot = snapshot;
    this.weather = snapshot.weather.kind;
    this.dayMinute = snapshot.dayMinute;
    this.syncPlayers(snapshot.players);
    this.syncCrops(snapshot.crops);
    this.syncCollectibles(snapshot.collectibles);
    this.syncFurniture(snapshot.furniture);
    this.applyAtmosphere();
  }

  getPerformanceStats(): PerformanceStats {
    return {
      fps: 0,
      calls: this.renderer.info.render.calls,
      triangles: this.renderer.info.render.triangles,
      geometries: this.renderer.info.memory.geometries,
      textures: this.renderer.info.memory.textures,
      quality: this.quality,
    };
  }

  private frame(): void {
    this.animationFrame = requestAnimationFrame(() => this.frame());
    const now = performance.now();
    const dt = Math.min((now - this.lastFrameTime) / 1000, 0.05);
    this.lastFrameTime = now;
    if (document.hidden) return;
    this.updateInput(dt);
    this.updateEntities(dt);
    this.updateCamera(dt);
    this.updateRain(dt);
    this.updateLabels();
    this.renderer.render(this.scene, this.camera);
    this.promptAccumulator += dt;
    if (this.promptAccumulator > 0.2) {
      this.promptAccumulator = 0;
      this.updatePrompt();
    }
    this.statsAccumulator += dt;
    this.statsFrames++;
    if (this.statsAccumulator >= 2) {
      this.hooks.performance({
        ...this.getPerformanceStats(),
        fps: Math.round(this.statsFrames / this.statsAccumulator),
      });
      this.statsAccumulator = 0;
      this.statsFrames = 0;
    }
  }

  private updateInput(dt: number): void {
    const inputNow = performance.now();
    if (this.movementBlockedByUI()) {
      this.clearMovementState();
    } else if (
      keyboardMovementLeaseExpired(this.keys, inputNow, this.keyboardLeaseUntil)
    ) {
      this.clearMovementState();
      this.inputLeaseReleases++;
      this.canvas.dataset.inputLeaseReleases = String(this.inputLeaseReleases);
    }
    const keyX =
      Number(this.keys.has("KeyD") || this.keys.has("ArrowRight")) -
      Number(this.keys.has("KeyA") || this.keys.has("ArrowLeft"));
    const keyZ =
      Number(this.keys.has("KeyS") || this.keys.has("ArrowDown")) -
      Number(this.keys.has("KeyW") || this.keys.has("ArrowUp"));
    const input = this.frameInput.set(
      keyX + this.virtualInput.x,
      keyZ + this.virtualInput.y,
    );
    if (input.lengthSq() > 1) input.normalize();
    const running =
      this.keys.has("ShiftLeft") ||
      this.keys.has("ShiftRight") ||
      this.virtualRunning;
    const local = this.players.get(this.localID);
    if (local) {
      const speed = running ? 11 : 7;
      const nextX = THREE.MathUtils.clamp(
        local.root.position.x + input.x * speed * dt,
        -58,
        58,
      );
      const nextZ = THREE.MathUtils.clamp(
        local.root.position.z + input.y * speed * dt,
        -58,
        58,
      );
      [local.root.position.x, local.root.position.z] = resolveWorldCollision(
        local.root.position.x,
        local.root.position.z,
        nextX,
        nextZ,
      );
      if (input.lengthSq() > 0.001)
        local.direction = Math.atan2(input.x, input.y);
      local.moving = input.lengthSq() > 0.001;
      local.running = local.moving && running;
      const error = local.root.position.distanceTo(this.localAuthoritative);
      if (error > 4) local.root.position.lerp(this.localAuthoritative, 0.65);
      else if (error > 0.18)
        local.root.position.lerp(
          this.localAuthoritative,
          1 - Math.pow(0.25, dt),
        );
    }
    this.inputAccumulator += dt;
    if (this.inputAccumulator >= 0.05) {
      this.inputAccumulator %= 0.05;
      this.hooks.command({
        type: "input",
        seq: ++this.inputSequence,
        dx: input.x,
        dz: input.y,
        running,
      });
    }
  }

  private updateEntities(dt: number): void {
    const time = performance.now() / 1000;
    for (const [id, entity] of this.players) {
      if (id !== this.localID)
        entity.root.position.lerp(entity.target, 1 - Math.pow(0.0008, dt));
      entity.root.rotation.y = dampAngle(
        entity.root.rotation.y,
        entity.direction,
        12,
        dt,
      );
      entity.phase += dt * (entity.running ? 12 : entity.moving ? 8 : 2);
      entity.root.position.y = this.reducedMotion
        ? 0
        : entity.moving
          ? Math.abs(Math.sin(entity.phase)) * 0.1
          : Math.sin(time * 2 + entity.phase) * 0.025;
      if (entity.pet) {
        const side = id === this.localID ? 1 : -1;
        this.petTarget.set(
          entity.root.position.x -
            Math.sin(entity.direction) * 1.6 +
            side * 0.7,
          0,
          entity.root.position.z - Math.cos(entity.direction) * 1.6,
        );
        entity.pet.position.lerp(this.petTarget, 1 - Math.pow(0.05, dt));
        entity.pet.rotation.y = entity.direction;
        entity.pet.position.y = this.reducedMotion
          ? 0
          : Math.abs(Math.sin(entity.phase * 1.3)) * 0.06;
      }
      entity.mixer?.update(dt);
      this.updateAvatarAction(entity);
    }
  }

  private updateCamera(dt: number): void {
    const local = this.players.get(this.localID);
    const focus = local?.root.position ?? this.cameraFocus;
    const desired = this.cameraDesired.set(
      focus.x + Math.sin(this.cameraYaw) * this.cameraDistance,
      focus.y + this.cameraDistance * 0.72,
      focus.z + Math.cos(this.cameraYaw) * this.cameraDistance,
    );
    this.camera.position.lerp(desired, 1 - Math.pow(0.001, dt));
    this.camera.lookAt(focus.x, focus.y + 1.9, focus.z);
  }

  private syncPlayers(players: PlayerView[]): void {
    if (!this.art) return;
    const active = new Set(players.map((player) => player.id));
    for (const player of players) {
      let visual = this.players.get(player.id);
      if (!visual) {
        const root = cloneArt(this.art.avatar, true);
        root.name = `Player_${player.id}`;
        tintAvatar(root, player.color);
        root.position.set(player.x, 0, player.z);
        root.traverse((object) => {
          if (object instanceof THREE.Mesh) {
            object.castShadow = this.quality !== "low";
            object.receiveShadow = true;
          }
        });
        const label = document.createElement("div");
        label.className = "world-label";
        label.textContent = `${player.name} · Lv ${player.level}`;
        this.labels.append(label);
        const mixer =
          this.art.avatarClips.length > 0
            ? new THREE.AnimationMixer(root)
            : undefined;
        const actions = mixer
          ? new Map(
              this.art.avatarClips.map((clip) => [
                clip.name.toLowerCase(),
                mixer.clipAction(clip),
              ]),
            )
          : undefined;
        visual = {
          root,
          target: new THREE.Vector3(player.x, 0, player.z),
          direction: player.direction,
          moving: player.moving,
          running: player.running,
          phase: Math.random() * Math.PI,
          color: player.color,
          label,
          mixer,
          actions,
        };
        if (actions?.get("idle")) {
          actions.get("idle")!.play();
          visual.activeAction = "idle";
        }
        this.players.set(player.id, visual);
        this.dynamic.add(root);
      }
      visual.target.set(player.x, 0, player.z);
      visual.direction = player.direction;
      visual.moving = player.moving;
      visual.running = player.running;
      if (visual.color !== player.color) {
        visual.color = player.color;
        tintAvatar(visual.root, player.color);
      }
      if (player.id === this.localID)
        this.localAuthoritative.copy(visual.target);
      if (player.pet && !visual.pet) {
        const source = this.art.assets.get(
          player.pet === "dog" ? "Dog" : "Cat",
        );
        if (source) {
          visual.pet = cloneArt(source, true);
          visual.pet.scale.setScalar(0.9);
          visual.pet.position.copy(visual.root.position);
          visual.pet.position.x += 1;
          visual.pet.position.z += 1;
          this.dynamic.add(visual.pet);
        }
      }
      if (!player.pet && visual.pet) {
        this.dynamic.remove(visual.pet);
        visual.pet = undefined;
      }
    }
    for (const [id, visual] of this.players) {
      if (id.startsWith("npc-")) continue;
      if (!active.has(id)) {
        visual.root.removeFromParent();
        visual.pet?.removeFromParent();
        visual.label?.remove();
        this.players.delete(id);
      }
    }
  }

  private updateAvatarAction(entity: VisualEntity): void {
    if (!entity.actions) return;
    const desired = entity.running ? "run" : entity.moving ? "walk" : "idle";
    if (desired === entity.activeAction) return;
    const next = entity.actions.get(desired);
    if (!next) return;
    if (entity.activeAction)
      entity.actions.get(entity.activeAction)?.fadeOut(0.16);
    next.reset().fadeIn(0.16).play();
    entity.activeAction = desired;
  }

  private syncCrops(crops: CropState[]): void {
    if (!this.art) return;
    const active = new Set<string>();
    for (const crop of crops) {
      active.add(crop.id);
      const assetName =
        crop.state === "planted"
          ? crop.stage >= 3
            ? "Crop_Ripe"
            : "Crop_Seed"
          : "Plot";
      const current = this.crops.get(crop.id);
      if (current?.userData.assetName === assetName) {
        const qualityScale =
          crop.stage >= 3 ? Math.max(1, crop.quality ?? 1) * 0.07 : 0;
        current.scale.setScalar(
          crop.state === "planted"
            ? 0.65 + crop.stage * 0.18 + qualityScale
            : 0.92,
        );
        current.userData.quality = crop.quality ?? 0;
        continue;
      }
      current?.removeFromParent();
      const source = this.art.assets.get(assetName);
      if (!source) continue;
      const root = cloneArt(source);
      root.userData.assetName = assetName;
      root.userData.quality = crop.quality ?? 0;
      root.position.set(crop.x, 0.1, crop.z);
      const qualityScale =
        crop.stage >= 3 ? Math.max(1, crop.quality ?? 1) * 0.07 : 0;
      const scale =
        crop.state === "planted"
          ? 0.65 + crop.stage * 0.18 + qualityScale
          : 0.92;
      root.scale.setScalar(scale);
      this.dynamic.add(root);
      this.crops.set(crop.id, root);
    }
    pruneVisuals(this.crops, active);
  }

  private syncCollectibles(items: CollectibleState[]): void {
    if (!this.art) return;
    const active = new Set(items.map((item) => item.id));
    for (const item of items) {
      if (this.collectibles.has(item.id)) continue;
      const source = this.art.assets.get(ASSET_FOR_COLLECTIBLE[item.kind]);
      if (!source) continue;
      const root = cloneArt(source);
      root.position.set(item.x, item.kind === "bird" ? 1.2 : 0, item.z);
      const scale =
        item.kind === "wood"
          ? 0.75
          : item.kind === "bug"
            ? 0.55
            : item.kind === "bird"
              ? 0.72
              : 0.65;
      root.scale.setScalar(scale);
      this.dynamic.add(root);
      this.collectibles.set(item.id, root);
    }
    pruneVisuals(this.collectibles, active);
  }

  private syncFurniture(items: FurnitureState[]): void {
    if (!this.art) return;
    const active = new Set(items.map((item) => item.id));
    for (const item of items) {
      let root = this.furniture.get(item.id);
      if (!root) {
        const source = this.art.assets.get(
          ASSET_FOR_FURNITURE[item.kind] ?? item.kind,
        );
        if (!source) continue;
        root = cloneArt(source, true);
        this.furniture.set(item.id, root);
        this.dynamic.add(root);
      }
      root.position.set(item.x, 0, item.z);
      root.rotation.y = item.rotation;
    }
    pruneVisuals(this.furniture, active);
  }

  private addNPCs(): void {
    if (!this.art) return;
    const residents = [
      { name: "Marlow · Baker", x: -14, z: 8, color: "coral" },
      { name: "Juniper · Maker", x: 14, z: 9, color: "sky" },
      { name: "Pippa · Naturalist", x: 10, z: -10, color: "sunny" },
      { name: "Moss · Gardener", x: -20, z: 1, color: "lavender" },
    ];
    for (const resident of residents) {
      const root = cloneArt(this.art.avatar, true);
      root.scale.setScalar(0.94);
      root.position.set(resident.x, 0, resident.z);
      tintAvatar(root, resident.color);
      this.dynamic.add(root);
      const label = document.createElement("div");
      label.className = "world-label npc-label";
      label.textContent = resident.name;
      this.labels.append(label);
      this.players.set(`npc-${resident.name}`, {
        root,
        target: root.position.clone(),
        direction: Math.PI,
        moving: false,
        running: false,
        phase: Math.random() * 6,
        color: resident.color,
        label,
      });
    }
  }

  private applyAtmosphere(): void {
    const normalized = this.dayMinute / (24 * 60);
    const daylight = THREE.MathUtils.smoothstep(
      Math.sin((normalized - 0.25) * Math.PI * 2),
      -0.45,
      0.25,
    );
    this.fill.intensity = 0.8 + daylight * 2.1;
    this.sun.intensity = this.weather === "rain" ? 1.4 : 1.2 + daylight * 3.0;
    const sky = this.skyColor.setHex(
      this.weather === "rain"
        ? 0x8eafba
        : this.weather === "sunset"
          ? 0xf5a58c
          : 0x9edcf2,
    );
    this.scene.background = sky;
    if (this.scene.fog instanceof THREE.FogExp2) {
      this.scene.fog.color.copy(sky).lerp(this.fogColor, 0.45);
      this.scene.fog.density = this.weather === "rain" ? 0.012 : 0.007;
    }
    this.rain.visible = this.weather === "rain" && this.quality !== "low";
  }

  private updateRain(dt: number): void {
    if (!this.rain.visible) return;
    const positions = this.rain.geometry.getAttribute(
      "position",
    ) as THREE.BufferAttribute;
    for (let index = 1; index < positions.count * 3; index += 3) {
      let y = positions.array[index] as number;
      y -= 22 * dt;
      if (y < 0) y = 24;
      positions.array[index] = y;
    }
    positions.needsUpdate = true;
    const local = this.players.get(this.localID);
    if (local) {
      this.rain.position.x = local.root.position.x;
      this.rain.position.z = local.root.position.z;
    }
  }

  private updatePrompt(): void {
    if (!this.snapshot) return;
    const local = this.players.get(this.localID);
    if (!local) return;
    if (this.placementItem) {
      this.hooks.prompt(
        "Click inside your home meadow to place · Esc cancels",
        true,
      );
      return;
    }
    const position = local.root.position;
    if (this.selectedTool === "garden") {
      const crop = nearest(this.snapshot.crops, position.x, position.z);
      if (crop && crop.distance <= 6) {
        const action =
          crop.item.state === "wild"
            ? "Till soil"
            : crop.item.state === "tilled"
              ? "Plant wheat"
              : crop.item.stage >= 3
                ? "Harvest"
                : crop.item.watered
                  ? "Growing…"
                  : "Water crop";
        this.hooks.prompt(
          `${action} · E`,
          !crop.item.watered || crop.item.stage >= 3,
        );
        return;
      }
    }
    if (this.selectedTool === "fish") {
      const nearby = Math.abs(position.x - 23) < 8;
      this.hooks.prompt(
        nearby ? "Cast for shimmerfin · E" : "Find the bright river to fish",
        nearby,
      );
      return;
    }
    if (this.selectedTool === "cook") {
      const nearby = distance2D(position.x, position.z, -14, 14) < 10;
      this.hooks.prompt(
        nearby ? "Open Marlow's recipe book · E" : "Visit Bloom Bakery to cook",
        nearby,
      );
      return;
    }
    if (this.selectedTool === "build") {
      this.hooks.prompt("Open your furniture backpack · E", true);
      return;
    }
    const collectible = nearest(
      this.snapshot.collectibles,
      position.x,
      position.z,
    );
    if (collectible && collectible.distance <= 6) {
      this.hooks.prompt(
        `${verbFor(collectible.item.kind)} ${collectible.item.kind} · E`,
        true,
      );
      return;
    }
    if (
      this.selectedTool === "explore" &&
      distance2D(position.x, position.z, 0, 0) < 16
    ) {
      this.hooks.prompt("Browse the town market · E", true);
      return;
    }
    if (
      this.selectedTool === "explore" &&
      distance2D(position.x, position.z, 14, -16) < 11
    ) {
      this.hooks.prompt("Visit the adoption house · E", true);
      return;
    }
    this.hooks.prompt("Explore Hearthlight · WASD to move", false);
  }

  private updateLabels(): void {
    const viewport = this.labelViewport;
    for (const entity of this.players.values()) {
      if (!entity.label) continue;
      viewport
        .copy(entity.root.position)
        .add(this.labelOffset)
        .project(this.camera);
      const visible = viewport.z > -1 && viewport.z < 1;
      entity.label.hidden = !visible;
      if (!visible) continue;
      entity.label.style.transform = `translate(-50%, -50%) translate(${(viewport.x * 0.5 + 0.5) * this.canvas.clientWidth}px, ${(-viewport.y * 0.5 + 0.5) * this.canvas.clientHeight}px)`;
    }
  }

  private bindInput(): void {
    window.addEventListener(
      "keydown",
      (event) => {
        if (
          event.target instanceof HTMLInputElement ||
          event.target instanceof HTMLTextAreaElement
        )
          return;
        if (MOVEMENT_KEYS.has(event.code)) this.keys.add(event.code);
        if (DIRECTION_KEYS.has(event.code))
          this.keyboardLeaseUntil = performance.now() + KEYBOARD_INPUT_LEASE_MS;
        if (event.code === "KeyE" || event.code === "Space") {
          event.preventDefault();
          this.interact();
        }
        if (event.code === "Escape") this.placementItem = "";
      },
      { capture: true },
    );
    window.addEventListener(
      "keyup",
      (event) => {
        this.keys.delete(event.code);
        if (!hasDirectionalKey(this.keys)) this.keyboardLeaseUntil = 0;
      },
      { capture: true },
    );
    window.addEventListener("blur", () => this.releaseInput());
    window.addEventListener("pagehide", () => this.releaseInput());
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) this.releaseInput();
    });
    this.canvas.addEventListener("pointerdown", (event) => {
      this.dragging = true;
      this.dragMoved = false;
      this.lastPointer.set(event.clientX, event.clientY);
      this.canvas.setPointerCapture(event.pointerId);
    });
    this.canvas.addEventListener("pointermove", (event) => {
      if (!this.dragging) return;
      const deltaX = event.clientX - this.lastPointer.x;
      if (Math.abs(deltaX) > 2) this.dragMoved = true;
      this.cameraYaw -= deltaX * 0.006;
      this.lastPointer.set(event.clientX, event.clientY);
    });
    this.canvas.addEventListener("pointerup", (event) => {
      this.dragging = false;
      if (this.placementItem && !this.dragMoved) this.placeAtPointer(event);
    });
    this.canvas.addEventListener("pointercancel", () => {
      this.dragging = false;
    });
    this.canvas.addEventListener(
      "wheel",
      (event) => {
        this.cameraDistance = THREE.MathUtils.clamp(
          this.cameraDistance + event.deltaY * 0.012,
          10,
          28,
        );
      },
      { passive: true },
    );
  }

  private releaseInput(): void {
    this.clearMovementState();
    this.hooks.command({
      type: "input",
      seq: ++this.inputSequence,
      dx: 0,
      dz: 0,
      running: false,
    });
  }

  private clearMovementState(): void {
    for (const key of MOVEMENT_KEYS) this.keys.delete(key);
    this.keyboardLeaseUntil = 0;
    this.virtualInput.set(0, 0);
    this.virtualRunning = false;
  }

  private movementBlockedByUI(): boolean {
    const active = document.activeElement;
    return Boolean(
      document.querySelector("dialog[open]") ||
        active instanceof HTMLInputElement ||
        active instanceof HTMLTextAreaElement,
    );
  }

  private placeAtPointer(event: PointerEvent): void {
    const rect = this.canvas.getBoundingClientRect();
    const pointer = this.placementPointer.set(
      ((event.clientX - rect.left) / rect.width) * 2 - 1,
      -((event.clientY - rect.top) / rect.height) * 2 + 1,
    );
    this.placementRaycaster.setFromCamera(pointer, this.camera);
    const target = this.placementTarget;
    if (!this.placementRaycaster.ray.intersectPlane(this.groundPlane, target))
      return;
    this.hooks.command({
      type: "action",
      action: "place",
      item: this.placementItem,
      x: target.x,
      z: target.z,
      rotation: -this.cameraYaw,
    });
    this.placementItem = "";
  }

  private resize(): void {
    const width = Math.max(1, this.canvas.clientWidth);
    const height = Math.max(1, this.canvas.clientHeight);
    this.camera.aspect = width / height;
    this.camera.updateProjectionMatrix();
    this.renderer.setSize(width, height, false);
  }
}

function mergeStaticWorld(source: THREE.Object3D): THREE.Group {
  return mergeObjectMeshes(source, true);
}

function mergeArtByMaterial(source: THREE.Object3D): THREE.Group {
  const result = mergeObjectMeshes(source, false);
  result.name = source.name;
  return result;
}

function mergeAvatarArt(source: THREE.Object3D): THREE.Group {
  const motion = mergeObjectMeshes(source, false);
  motion.name = "AvatarMotion";
  const root = new THREE.Group();
  root.name = "Avatar";
  root.add(motion);
  return root;
}

function mergeObjectMeshes(
  source: THREE.Object3D,
  preserveWorldTransform: boolean,
): THREE.Group {
  source.updateMatrixWorld(true);
  const rootInverse = preserveWorldTransform
    ? new THREE.Matrix4()
    : source.matrixWorld.clone().invert();
  const groups = new Map<
    string,
    { material: THREE.Material; geometries: THREE.BufferGeometry[] }
  >();
  source.traverse((object) => {
    if (
      !(object instanceof THREE.Mesh) ||
      !(object.geometry instanceof THREE.BufferGeometry)
    )
      return;
    const materials = Array.isArray(object.material)
      ? object.material
      : [object.material];
    if (materials.length !== 1 || object.geometry.groups.length > 1) return;
    const geometry = object.geometry.clone();
    geometry.applyMatrix4(rootInverse.clone().multiply(object.matrixWorld));
    const signature = Object.keys(geometry.attributes).sort().join(",");
    const key = `${materials[0].uuid}:${signature}:${geometry.index ? "indexed" : "plain"}`;
    const bucket: {
      material: THREE.Material;
      geometries: THREE.BufferGeometry[];
    } = groups.get(key) ?? { material: materials[0], geometries: [] };
    bucket.geometries.push(geometry);
    groups.set(key, bucket);
  });
  const result = new THREE.Group();
  for (const { material, geometries } of groups.values()) {
    const merged = mergeGeometries(geometries, false);
    for (const geometry of geometries) geometry.dispose();
    if (!merged) continue;
    merged.computeBoundingSphere();
    const mesh = new THREE.Mesh(merged, material);
    mesh.name = `Material_${material.name || material.uuid}`;
    mesh.userData.materialName = material.name;
    mesh.castShadow = true;
    mesh.receiveShadow = true;
    result.add(mesh);
  }
  return result;
}

function cloneArt(source: THREE.Object3D, castShadow = false): THREE.Object3D {
  const clone = source.clone(true);
  clone.position.set(0, 0, 0);
  clone.rotation.set(0, 0, 0);
  clone.scale.set(1, 1, 1);
  clone.traverse((object) => {
    if (object instanceof THREE.Mesh) {
      object.material = Array.isArray(object.material)
        ? object.material.map((material) => material.clone())
        : object.material.clone();
      object.castShadow = castShadow;
      object.receiveShadow = true;
    }
  });
  return clone;
}

function tintAvatar(root: THREE.Object3D, color: string): void {
  root.traverse((object) => {
    if (
      object instanceof THREE.Mesh &&
      object.userData.materialName === "Mint" &&
      object.material instanceof THREE.MeshStandardMaterial
    ) {
      object.material.color.setHex(COLORS[color] ?? COLORS.mint);
    }
  });
}

function pruneVisuals(
  map: Map<string, THREE.Object3D>,
  active: Set<string>,
): void {
  for (const [id, root] of map) {
    if (!active.has(id)) {
      root.removeFromParent();
      map.delete(id);
    }
  }
}

function nearest<T extends { x: number; z: number }>(
  items: T[],
  x: number,
  z: number,
): { item: T; distance: number } | undefined {
  let best: { item: T; distance: number } | undefined;
  for (const item of items) {
    const candidate = distance2D(x, z, item.x, item.z);
    if (!best || candidate < best.distance)
      best = { item, distance: candidate };
  }
  return best;
}

function distance2D(x1: number, z1: number, x2: number, z2: number): number {
  return Math.hypot(x1 - x2, z1 - z2);
}

function dampAngle(
  current: number,
  target: number,
  lambda: number,
  dt: number,
): number {
  let delta = ((target - current + Math.PI) % (Math.PI * 2)) - Math.PI;
  if (delta < -Math.PI) delta += Math.PI * 2;
  return current + delta * (1 - Math.exp(-lambda * dt));
}

function verbFor(kind: CollectibleState["kind"]): string {
  return {
    berry: "Pick",
    flower: "Gather",
    wood: "Chop",
    stone: "Mine",
    bug: "Catch",
    bird: "Observe",
  }[kind];
}

function createRain(): THREE.Points<
  THREE.BufferGeometry,
  THREE.PointsMaterial
> {
  const positions = new Float32Array(360 * 3);
  for (let index = 0; index < positions.length; index += 3) {
    positions[index] = (Math.random() - 0.5) * 44;
    positions[index + 1] = Math.random() * 24;
    positions[index + 2] = (Math.random() - 0.5) * 44;
  }
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute("position", new THREE.BufferAttribute(positions, 3));
  const material = new THREE.PointsMaterial({
    color: 0xc8efff,
    size: 0.09,
    transparent: true,
    opacity: 0.65,
    depthWrite: false,
  });
  const rain = new THREE.Points(geometry, material);
  rain.visible = false;
  rain.frustumCulled = false;
  return rain;
}
