import "./style.css";
import { HearthlightGame, type PerformanceStats } from "./game";
import { TownConnection } from "./network";
import { formatDayMinute, qualityForDevice } from "./logic";
import { AudioGarden } from "./audio";
import type {
  CatalogEntry,
  ClientCommand,
  ColorName,
  EventMessage,
  PlayerState,
  QualityTier,
  Recipe,
  ServerMessage,
  SnapshotMessage,
  Tool,
} from "./types";

const $ = <T extends Element>(selector: string): T => {
  const element = document.querySelector<T>(selector);
  if (!element) throw new Error(`Missing required element: ${selector}`);
  return element;
};

const canvas = $("#game-canvas") as HTMLCanvasElement;
const loadingScreen = $("#loading-screen") as HTMLElement;
const loadingProgress = $("#loading-progress") as HTMLElement;
const loadingLabel = $("#loading-label") as HTMLElement;
const joinScreen = $("#join-screen") as HTMLElement;
const joinForm = $("#join-form") as HTMLFormElement;
const hud = $("#hud") as HTMLElement;
const sheet = $("#sheet") as HTMLDialogElement;
const sheetTitle = $("#sheet-title") as HTMLElement;
const sheetEyebrow = $("#sheet-eyebrow") as HTMLElement;
const sheetContent = $("#sheet-content") as HTMLElement;
const fishingDialog = $("#fishing-game") as HTMLDialogElement;

let connection: TownConnection | undefined;
let self: PlayerState | undefined;
let recipes: Recipe[] = [];
let catalog: CatalogEntry[] = [];
let latestSnapshot: SnapshotMessage | undefined;
let selectedColor: ColorName =
  (localStorage.getItem("hearthlight-color") as ColorName | null) ?? "mint";
let quality: QualityTier = chooseQuality();
let challengeFrame = 0;
let challengeTimeout = 0;
const audio = new AudioGarden();

const game = new HearthlightGame(canvas, {
  command: (command) => connection?.send(command),
  prompt: (text, available) => {
    const prompt = $("#interaction-prompt") as HTMLElement;
    prompt.textContent = text;
    prompt.classList.toggle("available", available);
  },
  panel: openPanel,
  performance: updatePerformance,
});
game.setQuality(quality);
game.setReducedMotion(
  localStorage.getItem("hearthlight-reduced-motion") === "true" ||
    matchMedia("(prefers-reduced-motion: reduce)").matches,
);

void boot();

async function boot(): Promise<void> {
  restoreJoinPreferences();
  bindUI();
  try {
    await game.load((progress, label) => {
      loadingProgress.style.width = `${Math.max(3, progress * 100)}%`;
      loadingLabel.textContent = label;
    });
    await wait(330);
    loadingScreen.classList.add("hidden");
    joinScreen.classList.remove("hidden");
    game.start();
  } catch (error) {
    console.error(error);
    loadingLabel.textContent =
      "The ferry hit a snag. Refresh to try the crossing again.";
    loadingProgress.style.background = "#f45b65";
  }
}

function bindUI(): void {
  for (const button of document.querySelectorAll<HTMLButtonElement>(
    ".color-choice",
  )) {
    button.addEventListener("click", () => {
      selectedColor = button.dataset.color as ColorName;
      document.querySelectorAll(".color-choice").forEach((choice) => {
        const selected = choice === button;
        choice.classList.toggle("selected", selected);
        choice.setAttribute("aria-pressed", String(selected));
      });
    });
  }
  joinForm.addEventListener("submit", (event) => {
    event.preventDefault();
    const nameInput = $("#player-name") as HTMLInputElement;
    const name = nameInput.value.trim();
    if (!name) return;
    localStorage.setItem("hearthlight-name", name);
    localStorage.setItem("hearthlight-color", selectedColor);
    audio.start();
    joinForm.querySelector<HTMLButtonElement>("button[type=submit]")!.disabled =
      true;
    connect(name, selectedColor);
  });

  for (const button of document.querySelectorAll<HTMLButtonElement>(
    "[data-tool]",
  )) {
    button.addEventListener("click", () =>
      selectTool(button.dataset.tool as Tool),
    );
  }
  window.addEventListener("keydown", (event) => {
    if (
      event.target instanceof HTMLInputElement ||
      event.target instanceof HTMLTextAreaElement
    )
      return;
    const tools: Tool[] = [
      "explore",
      "garden",
      "fish",
      "gather",
      "bug",
      "bird",
      "cook",
      "build",
    ];
    if (/^Digit[1-8]$/.test(event.code))
      selectTool(tools[Number(event.code.at(-1)) - 1]);
    if (event.code === "Enter") {
      event.preventDefault();
      ($("#chat-input") as HTMLInputElement).focus();
    }
  });
  $("#mobile-interact").addEventListener("click", () => game.interact());

  $("#inventory-button").addEventListener("click", () =>
    openPanel("inventory"),
  );
  $("#wardrobe-button").addEventListener("click", () => openPanel("wardrobe"));
  $("#journal-button").addEventListener("click", () => openPanel("journal"));
  $("#settings-button").addEventListener("click", () => openPanel("settings"));
  $("#close-sheet").addEventListener("click", () => sheet.close());
  sheet.addEventListener("click", (event) => {
    if (event.target === sheet) sheet.close();
  });
  $("#collapse-quests").addEventListener("click", () => {
    const list = $("#quest-list") as HTMLElement;
    list.classList.toggle("hidden");
    ($("#collapse-quests") as HTMLButtonElement).textContent =
      list.classList.contains("hidden") ? "+" : "−";
  });
  for (const button of document.querySelectorAll<HTMLButtonElement>(
    "[data-emote]",
  )) {
    button.addEventListener("click", () =>
      send({ type: "emote", emote: button.dataset.emote }),
    );
  }
  const chatForm = $("#chat-form") as HTMLFormElement;
  const chatInput = $("#chat-input") as HTMLInputElement;
  chatForm.addEventListener("submit", (event) => {
    event.preventDefault();
    const text = chatInput.value.trim();
    if (!text) return;
    send({ type: "chat", text });
    chatInput.value = "";
    canvas.focus();
  });
  $("#reel-button").addEventListener("click", () => {
    closeFishing();
    send({ type: "action", action: "fish_catch" });
  });
  bindJoystick();
}

function restoreJoinPreferences(): void {
  const savedName = localStorage.getItem("hearthlight-name");
  if (savedName) ($("#player-name") as HTMLInputElement).value = savedName;
  for (const button of document.querySelectorAll<HTMLButtonElement>(
    ".color-choice",
  )) {
    const selected = button.dataset.color === selectedColor;
    button.classList.toggle("selected", selected);
    button.setAttribute("aria-pressed", String(selected));
  }
}

function connect(name: string, color: ColorName): void {
  connection?.stop();
  connection = new TownConnection(name, color);
  connection.onStatus((status) => {
    const badge = $("#connection-status") as HTMLElement;
    badge.className = `status-pill ${status}`;
    badge.querySelector("span")!.textContent =
      status === "online"
        ? "Town online"
        : status === "offline"
          ? "Reconnecting"
          : "Connecting";
  });
  connection.onMessage(handleMessage);
  connection.connect();
}

function handleMessage(message: ServerMessage): void {
  if (message.type === "welcome") {
    self = message.self;
    recipes = message.recipes;
    catalog = message.catalog;
    game.setLocalPlayer(self.id);
    joinScreen.classList.add("hidden");
    hud.classList.remove("hidden");
    hud.dataset.test = "game-ready";
    renderSelf();
    addChatLine("", `Welcome home, ${self.name}.`, true);
    return;
  }
  if (message.type === "snapshot") {
    latestSnapshot = message;
    game.applySnapshot(message);
    updateWorldHUD(message);
    return;
  }
  handleEvent(message);
}

function handleEvent(event: EventMessage): void {
  switch (event.type) {
    case "state":
      self = event.payload as PlayerState;
      renderSelf();
      if (sheet.open) refreshOpenPanel();
      break;
    case "chat":
      addChatLine(event.name ?? "Neighbor", event.text ?? "");
      break;
    case "presence":
      addChatLine("", event.message ?? "", true);
      break;
    case "emote":
      toast(
        `${event.name ?? "A neighbor"} ${emoteText(event.emote ?? "wave")}`,
      );
      break;
    case "challenge": {
      const payload = event.payload as {
        kind: string;
        targetMs: number;
        windowMs: number;
      };
      if (payload.kind === "fish")
        openFishing(payload.targetMs, payload.windowMs);
      break;
    }
    case "error":
      toast(event.message ?? "That did not work.", true);
      break;
    case "toast":
      toast(event.message ?? "Done!");
      break;
  }
}

function send(command: ClientCommand): void {
  if (!connection?.send(command))
    toast("The town is reconnecting. Your action was not sent.", true);
}

function renderSelf(): void {
  if (!self) return;
  selectedColor = self.color;
  localStorage.setItem("hearthlight-color", self.color);
  $("#profile-name").textContent = self.name;
  $("#profile-level").textContent = `Town level ${self.level}`;
  $("#coin-count").textContent = String(self.coins);
  const progress = self.xp % 100;
  ($("#xp-progress") as HTMLElement).style.width = `${progress}%`;
  const avatar = $("#profile-avatar") as HTMLElement;
  avatar.style.background = colorCSS(self.color);
  renderQuests();
}

function renderQuests(): void {
  if (!self) return;
  const list = $("#quest-list") as HTMLElement;
  list.replaceChildren();
  for (const quest of self.quests) {
    const row = document.createElement("div");
    row.className = "quest";
    const header = document.createElement("div");
    header.className = "quest-header";
    const label = document.createElement("span");
    label.textContent = quest.label;
    const count = document.createElement("span");
    count.textContent = `${quest.progress}/${quest.goal}`;
    header.append(label, count);
    const progress = document.createElement("div");
    progress.className = "quest-progress";
    const fill = document.createElement("span");
    fill.style.width = `${Math.min(100, (quest.progress / quest.goal) * 100)}%`;
    progress.append(fill);
    row.append(header, progress);
    if (quest.progress >= quest.goal && !quest.claimed) {
      const claim = document.createElement("button");
      claim.className = "claim-button";
      claim.textContent = `Claim ${quest.reward} petals`;
      claim.addEventListener("click", () =>
        send({ type: "action", action: "quest_claim", target: quest.id }),
      );
      row.append(claim);
    }
    if (quest.claimed) row.style.opacity = "0.52";
    list.append(row);
  }
}

function updateWorldHUD(snapshot: SnapshotMessage): void {
  $("#time-label").textContent = formatDayMinute(snapshot.dayMinute);
  $("#weather-label").textContent = snapshot.weather.kind;
  $("#weather-icon").textContent = {
    sunny: "☀",
    breezy: "🍃",
    rain: "🌧",
    sunset: "🌤",
  }[snapshot.weather.kind];
  $("#online-count").textContent = `${snapshot.players.length} online`;
  drawMinimap(snapshot);
}

function drawMinimap(snapshot: SnapshotMessage): void {
  const canvas = $("#minimap") as HTMLCanvasElement;
  const context = canvas.getContext("2d");
  if (!context) return;
  const size = canvas.width;
  const point = (x: number, z: number): [number, number] => [
    ((x + 60) / 120) * size,
    ((z + 60) / 120) * size,
  ];
  context.clearRect(0, 0, size, size);
  context.fillStyle = "#8bcf71";
  context.fillRect(0, 0, size, size);
  context.strokeStyle = "#edd4a7";
  context.lineCap = "round";
  context.lineWidth = 14;
  context.beginPath();
  context.moveTo(size / 2, 18);
  context.lineTo(size / 2, size - 18);
  context.moveTo(18, size / 2);
  context.lineTo(size - 18, size / 2);
  context.stroke();
  const [riverX] = point(23, 0);
  context.strokeStyle = "#55cbe2";
  context.lineWidth = 24;
  context.beginPath();
  context.moveTo(riverX, 0);
  context.lineTo(riverX, size);
  context.stroke();
  context.fillStyle = "#e7eee8";
  context.beginPath();
  context.arc(size / 2, size / 2, 22, 0, Math.PI * 2);
  context.fill();
  context.fillStyle = "rgba(255,255,255,.82)";
  for (const [x, z] of [
    [-14, 14],
    [14, 15],
    [-15, -15],
    [14, -16],
    [-38, -23],
  ] as const) {
    const [mapX, mapY] = point(x, z);
    context.fillRect(mapX - 7, mapY - 6, 14, 12);
  }
  for (const player of snapshot.players) {
    const [x, y] = point(player.x, player.z);
    context.beginPath();
    context.arc(x, y, player.id === self?.id ? 7 : 5, 0, Math.PI * 2);
    context.fillStyle =
      player.id === self?.id ? "#f45b65" : colorCSS(player.color);
    context.fill();
    context.lineWidth = 3;
    context.strokeStyle = "#fff";
    context.stroke();
  }
}

function selectTool(tool: Tool): void {
  game.setTool(tool);
  for (const button of document.querySelectorAll<HTMLButtonElement>(
    "[data-tool]",
  ))
    button.classList.toggle("selected", button.dataset.tool === tool);
}

function openPanel(
  name:
    | "inventory"
    | "journal"
    | "settings"
    | "wardrobe"
    | "garden"
    | "cook"
    | "build"
    | "shop"
    | "pet",
): void {
  if (!self && name !== "settings") return;
  sheet.dataset.panel = name;
  sheetContent.replaceChildren();
  const titles = {
    inventory: ["Your pockets", "Backpack"],
    journal: ["Growing every day", "Hobby journal"],
    settings: ["Make it yours", "Settings"],
    wardrobe: ["Wear your mood", "Wardrobe"],
    garden: ["Community garden", "Choose a seed"],
    cook: ["Bloom Bakery", "Recipe book"],
    build: ["Home meadow", "Furniture"],
    shop: ["Town square", "Petal Market"],
    pet: ["Paws adoption house", "Companions"],
  } as const;
  [sheetEyebrow.textContent, sheetTitle.textContent] = titles[name];
  if (name === "inventory") renderInventory();
  if (name === "journal") renderJournal();
  if (name === "settings") renderSettings();
  if (name === "wardrobe") renderWardrobe();
  if (name === "garden") renderSeedChoice();
  if (name === "cook") renderCookbook();
  if (name === "build") renderBuilder();
  if (name === "shop") renderShop();
  if (name === "pet") renderPets();
  if (!sheet.open) sheet.showModal();
}

function renderSeedChoice(): void {
  if (!self) return;
  const grid = itemGrid();
  for (const entry of catalog.filter((item) => item.kind === "seed")) {
    const count = self.inventory[entry.id] ?? 0;
    const kind = entry.id.replace(/^seed_/, "");
    const card = itemCard(
      "🌱",
      entry.label,
      `${count} seed${count === 1 ? "" : "s"} in your backpack`,
      "Plant",
      () => {
        sheet.close();
        game.plantCrop(kind);
      },
      count < 1,
    );
    card.querySelector("button")?.setAttribute("data-action", "plant");
    grid.append(card);
  }
  sheetContent.append(grid);
}

function renderWardrobe(): void {
  if (!self) return;
  const grid = itemGrid();
  const looks: Array<[ColorName, string, string]> = [
    ["mint", "Meadow Mint", "Fresh, curious, and ready to grow."],
    ["coral", "Berry Coral", "Bright as a summer picnic."],
    ["lavender", "Twilight Lavender", "A little dreamy, a little magical."],
    ["sunny", "Sunbeam Yellow", "Warm enough to brighten a rainy day."],
    ["sky", "River Sky", "Cool, calm, and adventurous."],
    ["rose", "Firefly Rose", "Playful color for moonlit festivals."],
    ["aqua", "Lagoon Aqua", "Bright as a clear river morning."],
    ["plum", "Orchard Plum", "Cozy, grounded, and quietly magical."],
  ];
  for (const [color, label, detail] of looks) {
    const card = itemCard(
      "♥",
      label,
      detail,
      self.color === color ? "Wearing" : "Wear",
      () => send({ type: "action", action: "appearance", item: color }),
      self.color === color,
    );
    const wearButton = card.querySelector<HTMLButtonElement>("button");
    if (wearButton) wearButton.dataset.color = color;
    const cardIcon = card.querySelector<HTMLElement>(".item-icon");
    if (cardIcon) cardIcon.style.color = colorCSS(color);
    grid.append(card);
  }
  sheetContent.append(grid);
}

function refreshOpenPanel(): void {
  const panel = sheet.dataset.panel as
    | Parameters<typeof openPanel>[0]
    | undefined;
  if (panel) openPanel(panel);
}

function renderInventory(): void {
  if (!self) return;
  if (Object.keys(self.inventory).length === 0)
    sheetContent.textContent =
      "Your backpack is light and ready for an adventure.";
  for (const [item, count] of Object.entries(self.inventory).sort()) {
    const row = document.createElement("div");
    row.className = "inventory-row";
    const label = document.createElement("span");
    label.textContent = pretty(item);
    const value = document.createElement("strong");
    value.textContent = `× ${count}`;
    row.append(label, value);
    sheetContent.append(row);
  }
}

function renderJournal(): void {
  if (!self) return;
  const introduction = document.createElement("p");
  introduction.textContent = `Town level ${self.level} · ${self.xp} total experience`;
  sheetContent.append(introduction);
  const hobbies = Object.keys(self.hobbies).length
    ? self.hobbies
    : {
        gardening: 0,
        fishing: 0,
        foraging: 0,
        cooking: 0,
        bugcatching: 0,
        birdwatching: 0,
        petcare: 0,
      };
  for (const [hobby, xp] of Object.entries(hobbies).sort()) {
    const row = document.createElement("div");
    row.className = "hobby-row";
    const header = document.createElement("div");
    const label = document.createElement("span");
    label.textContent = pretty(hobby);
    const level = document.createElement("span");
    level.textContent = `Lv ${1 + Math.floor(xp / 50)} · ${xp} XP`;
    header.append(label, level);
    const track = document.createElement("div");
    track.className = "hobby-bar";
    const fill = document.createElement("span");
    fill.style.width = `${(xp % 50) * 2}%`;
    track.append(fill);
    row.append(header, track);
    sheetContent.append(row);
  }
}

function renderSettings(): void {
  const grid = document.createElement("div");
  grid.className = "settings-grid";
  const qualityRow = document.createElement("div");
  qualityRow.className = "setting-row";
  qualityRow.innerHTML = "<strong>Graphics quality</strong>";
  const buttons = document.createElement("div");
  buttons.className = "quality-buttons";
  for (const tier of ["low", "medium", "high"] as QualityTier[]) {
    const button = document.createElement("button");
    button.textContent = pretty(tier);
    button.dataset.quality = tier;
    button.classList.toggle("selected", quality === tier);
    button.addEventListener("click", () => {
      quality = tier;
      game.setQuality(tier);
      localStorage.setItem("hearthlight-quality", tier);
      renderSettings();
    });
    buttons.append(button);
  }
  qualityRow.append(buttons);
  const motionRow = document.createElement("label");
  motionRow.className = "setting-row";
  const motionText = document.createElement("strong");
  motionText.textContent = "Reduce motion";
  const toggle = document.createElement("input");
  toggle.type = "checkbox";
  toggle.checked =
    localStorage.getItem("hearthlight-reduced-motion") === "true";
  toggle.addEventListener("change", () => {
    localStorage.setItem("hearthlight-reduced-motion", String(toggle.checked));
    game.setReducedMotion(toggle.checked);
  });
  motionRow.append(motionText, toggle);
  const audioRow = document.createElement("label");
  audioRow.className = "setting-row";
  const audioText = document.createElement("strong");
  audioText.textContent = "Ambient sound";
  const audioToggle = document.createElement("input");
  audioToggle.type = "checkbox";
  audioToggle.checked = audio.enabled;
  audioToggle.addEventListener("change", () =>
    audio.setEnabled(audioToggle.checked),
  );
  audioRow.append(audioText, audioToggle);
  grid.append(qualityRow, motionRow, audioRow);
  sheetContent.replaceChildren(grid);
}

function renderCookbook(): void {
  if (!self) return;
  const grid = itemGrid();
  for (const recipe of recipes) {
    const missing = Object.entries(recipe.ingredients).some(
      ([item, count]) => (self?.inventory[item] ?? 0) < count,
    );
    const details = Object.entries(recipe.ingredients)
      .map(([item, count]) => `${count} ${pretty(item)}`)
      .join(" · ");
    grid.append(
      itemCard(
        recipe.kind === "craft" ? "🛠" : "🍲",
        recipe.label,
        details,
        missing ? "Missing ingredients" : pretty(recipe.kind),
        () => send({ type: "action", action: recipe.kind, item: recipe.id }),
        missing,
      ),
    );
  }
  sheetContent.append(grid);
}

function renderBuilder(): void {
  if (!self) return;
  const selfID = self.id;
  const grid = itemGrid();
  for (const entry of catalog.filter((item) => item.kind === "furniture")) {
    const count = self.inventory[entry.id] ?? 0;
    const card = itemCard(
      iconFor(entry.id),
      entry.label,
      `${count} in backpack`,
      "Place",
      () => {
        sheet.close();
        game.beginPlacement(entry.id);
      },
      count < 1,
    );
    card.querySelector("button")?.setAttribute("data-action", "place");
    grid.append(card);
  }
  sheetContent.append(grid);
  const placed =
    latestSnapshot?.furniture.filter((item) => item.ownerId === selfID) ?? [];
  const heading = document.createElement("h3");
  heading.className = "section-heading";
  heading.textContent = "Placed in your meadow";
  sheetContent.append(heading);
  if (placed.length === 0) {
    const empty = document.createElement("p");
    empty.className = "empty-note";
    empty.textContent =
      "Placed furniture will appear here so you can return it to your backpack.";
    sheetContent.append(empty);
    return;
  }
  const placedGrid = itemGrid();
  for (const item of placed) {
    const card = itemCard(
      iconFor(item.kind),
      pretty(item.kind),
      "Placed in your home meadow",
      "Return to backpack",
      () => {
        sheet.close();
        send({ type: "action", action: "remove", target: item.id });
      },
      false,
    );
    const button = card.querySelector<HTMLButtonElement>("button");
    if (button) {
      button.dataset.action = "remove";
      button.dataset.target = item.id;
    }
    placedGrid.append(card);
  }
  sheetContent.append(placedGrid);
}

function renderShop(): void {
  if (!self) return;
  const grid = itemGrid();
  for (const entry of catalog) {
    const disabled = self.coins < entry.price || self.level < entry.minLevel;
    const detail =
      entry.minLevel > self.level
        ? `Unlocks at level ${entry.minLevel}`
        : `${entry.price} petals · Own ${self.inventory[entry.id] ?? 0}`;
    const card = itemCard(
      iconFor(entry.id),
      entry.label,
      detail,
      `Buy · ${entry.price} ✿`,
      () => send({ type: "action", action: "buy", item: entry.id }),
      disabled,
    );
    const buy = card.querySelector<HTMLButtonElement>("button");
    if (buy) buy.dataset.action = "buy";
    const sell = document.createElement("button");
    sell.className = "secondary-action";
    sell.dataset.action = "sell";
    sell.textContent = `Sell · ${entry.sell} ✿`;
    sell.disabled = (self.inventory[entry.id] ?? 0) < 1;
    sell.addEventListener("click", () =>
      send({ type: "action", action: "sell", item: entry.id }),
    );
    card.append(sell);
    grid.append(card);
  }
  sheetContent.append(grid);
}

function renderPets(): void {
  if (!self) return;
  const grid = itemGrid();
  if (self.pet) {
    grid.append(
      itemCard(
        self.pet === "dog" ? "🐶" : "🐱",
        `Your ${pretty(self.pet)}`,
        `Bond ${self.petBond}/100`,
        "Pet gently",
        () => send({ type: "action", action: "pet" }),
        false,
      ),
    );
  } else {
    grid.append(
      itemCard(
        "🐱",
        "Lavender cat",
        "Curious, cozy, and fond of windows.",
        "Adopt",
        () => send({ type: "action", action: "adopt", item: "cat" }),
        false,
      ),
    );
    grid.append(
      itemCard(
        "🐶",
        "Sunbeam dog",
        "Loyal, bouncy, and always ready to explore.",
        "Adopt",
        () => send({ type: "action", action: "adopt", item: "dog" }),
        false,
      ),
    );
  }
  sheetContent.append(grid);
}

function itemGrid(): HTMLDivElement {
  const grid = document.createElement("div");
  grid.className = "item-grid";
  return grid;
}

function itemCard(
  icon: string,
  title: string,
  detail: string,
  action: string,
  onClick: () => void,
  disabled: boolean,
): HTMLDivElement {
  const card = document.createElement("div");
  card.className = "item-card";
  const iconElement = document.createElement("span");
  iconElement.className = "item-icon";
  iconElement.textContent = icon;
  const heading = document.createElement("h3");
  heading.textContent = title;
  const copy = document.createElement("p");
  copy.textContent = detail;
  const button = document.createElement("button");
  button.textContent = action;
  button.disabled = disabled;
  button.addEventListener("click", onClick);
  card.append(iconElement, heading, copy, button);
  return card;
}

function openFishing(targetMs: number, windowMs: number): void {
  cancelAnimationFrame(challengeFrame);
  window.clearTimeout(challengeTimeout);
  const duration = 4500;
  const target = $("#fishing-target") as HTMLElement;
  const marker = $("#fishing-marker") as HTMLElement;
  const width = Math.min(25, Math.max(9, ((windowMs * 2) / duration) * 100));
  target.style.width = `${width}%`;
  target.style.left = `${Math.min(100 - width, Math.max(0, (targetMs / duration) * 100 - width / 2))}%`;
  const started = performance.now();
  const animate = () => {
    const progress = Math.min(1, (performance.now() - started) / duration);
    marker.style.left = `${progress * 100}%`;
    if (progress < 1 && fishingDialog.open)
      challengeFrame = requestAnimationFrame(animate);
  };
  if (!fishingDialog.open) fishingDialog.showModal();
  challengeFrame = requestAnimationFrame(animate);
  challengeTimeout = window.setTimeout(() => closeFishing(), 5800);
}

function closeFishing(): void {
  cancelAnimationFrame(challengeFrame);
  window.clearTimeout(challengeTimeout);
  if (fishingDialog.open) fishingDialog.close();
}

function addChatLine(name: string, text: string, system = false): void {
  const log = $("#chat-log") as HTMLElement;
  const line = document.createElement("div");
  line.className = `chat-line${system ? " system" : ""}`;
  if (name) {
    const author = document.createElement("strong");
    author.textContent = `${name}: `;
    line.append(author);
  }
  line.append(document.createTextNode(text));
  log.append(line);
  while (log.children.length > 5) log.firstElementChild?.remove();
}

function toast(message: string, error = false): void {
  if (error) audio.error();
  else audio.success();
  const region = $("#toast-region") as HTMLElement;
  const element = document.createElement("div");
  element.className = `toast${error ? " error" : ""}`;
  element.textContent = message;
  region.append(element);
  window.setTimeout(() => element.remove(), 3400);
}

function updatePerformance(stats: PerformanceStats): void {
  const badge = $("#performance-badge") as HTMLElement;
  badge.textContent = `${stats.fps} FPS · ${stats.calls} calls · ${Math.round(stats.triangles / 1000)}k tris · ${stats.quality}`;
  badge.dataset.fps = String(stats.fps);
  badge.dataset.calls = String(stats.calls);
  badge.dataset.triangles = String(stats.triangles);
  badge.dataset.geometries = String(stats.geometries);
  badge.dataset.textures = String(stats.textures);
  badge.dataset.quality = stats.quality;
}

function bindJoystick(): void {
  const joystick = $("#joystick") as HTMLElement;
  const knob = $("#joystick-knob") as HTMLElement;
  let activePointer = -1;
  const move = (event: PointerEvent) => {
    if (event.pointerId !== activePointer) return;
    const rect = joystick.getBoundingClientRect();
    let x = event.clientX - (rect.left + rect.width / 2);
    let y = event.clientY - (rect.top + rect.height / 2);
    const radius = rect.width * 0.34;
    const length = Math.hypot(x, y);
    if (length > radius) {
      x = (x / length) * radius;
      y = (y / length) * radius;
    }
    knob.style.transform = `translate(calc(-50% + ${x}px), calc(-50% + ${y}px))`;
    game.setVirtualInput(x / radius, y / radius, length > radius * 0.82);
  };
  const reset = () => {
    activePointer = -1;
    knob.style.transform = "translate(-50%, -50%)";
    game.setVirtualInput(0, 0);
  };
  const end = (event: PointerEvent) => {
    if (event.pointerId !== activePointer) return;
    reset();
  };
  joystick.addEventListener("pointerdown", (event) => {
    activePointer = event.pointerId;
    joystick.setPointerCapture(event.pointerId);
    move(event);
  });
  joystick.addEventListener("pointermove", move);
  joystick.addEventListener("pointerup", end);
  joystick.addEventListener("pointercancel", end);
  joystick.addEventListener("lostpointercapture", end);
  window.addEventListener("pointerup", end, { capture: true });
  window.addEventListener("pointercancel", end, { capture: true });
  window.addEventListener("blur", reset);
  window.addEventListener("pagehide", reset);
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) reset();
  });
}

function chooseQuality(): QualityTier {
  const saved = localStorage.getItem(
    "hearthlight-quality",
  ) as QualityTier | null;
  if (saved && ["low", "medium", "high"].includes(saved)) return saved;
  const memory =
    (navigator as Navigator & { deviceMemory?: number }).deviceMemory ?? 8;
  return qualityForDevice(navigator.hardwareConcurrency, memory);
}

function pretty(value: string): string {
  return value
    .replaceAll("_", " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function colorCSS(color: ColorName): string {
  return {
    mint: "#47c99a",
    coral: "#f45b65",
    lavender: "#a379e5",
    sunny: "#ffbe2e",
    sky: "#4d93ea",
    rose: "#e7689a",
    aqua: "#22b8b5",
    plum: "#7651a8",
  }[color];
}

function iconFor(item: string): string {
  return (
    {
      chair: "🪑",
      table: "☕",
      lamp: "🏮",
      bench: "🪵",
      crate: "📦",
      seed_wheat: "🌾",
      seed_carrot: "🥕",
    }[item] ?? "✿"
  );
}

function emoteText(emote: string): string {
  return (
    {
      wave: "waves hello 👋",
      heart: "shares some love 💗",
      dance: "does a happy dance ✨",
      cheer: "cheers for the town 🎉",
    }[emote] ?? "waves"
  );
}

function wait(milliseconds: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, milliseconds));
}
