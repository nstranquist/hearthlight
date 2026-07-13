package game

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

type World struct {
	mu           sync.RWMutex
	state        *PersistentState
	collectibles map[string]*Collectible
	challenges   map[string]Challenge
	store        Store
	dirty        bool
	bootedAt     time.Time
	lastWeather  time.Time
	questDay     string
	questYear    int
	questYearDay int
}

func NewWorld(store Store) (*World, error) {
	loaded, err := store.Load()
	if err != nil {
		return nil, fmt.Errorf("load world: %w", err)
	}
	now := time.Now().UTC()
	migrated := false
	if loaded == nil {
		loaded = &PersistentState{
			SchemaVersion:  2,
			Players:        map[string]*Player{},
			Crops:          defaultCrops(now),
			Furniture:      map[string]*Furniture{},
			Weather:        Weather{Kind: "sunny", ChangedAt: now},
			ClockStartedAt: now,
		}
		migrated = true
	}
	if loaded.Players == nil {
		loaded.Players = map[string]*Player{}
		migrated = true
	}
	if loaded.Crops == nil || len(loaded.Crops) == 0 {
		loaded.Crops = defaultCrops(now)
		migrated = true
	}
	if loaded.Furniture == nil {
		loaded.Furniture = map[string]*Furniture{}
		migrated = true
	}
	if loaded.ClockStartedAt.IsZero() {
		loaded.ClockStartedAt = now
		migrated = true
	}
	if loaded.SchemaVersion < 2 {
		loaded.SchemaVersion = 2
		migrated = true
	}
	for _, player := range loaded.Players {
		if normalizePlayer(player, now) {
			migrated = true
		}
		player.Online = false
		if player.LastSeen.IsZero() {
			player.LastSeen = now
			migrated = true
		}
	}
	lastWeather := loaded.Weather.ChangedAt
	if lastWeather.IsZero() {
		lastWeather = now
	}
	questYear, questYearDay := now.Year(), now.YearDay()
	w := &World{
		state:        loaded,
		collectibles: defaultCollectibles(now),
		challenges:   map[string]Challenge{},
		store:        store,
		dirty:        migrated,
		bootedAt:     now,
		lastWeather:  lastWeather,
		questDay:     questDay(now),
		questYear:    questYear,
		questYearDay: questYearDay,
	}
	return w, nil
}

func defaultCrops(now time.Time) map[string]*Crop {
	crops := map[string]*Crop{}
	for x := 0; x < 4; x++ {
		for z := 0; z < 3; z++ {
			id := fmt.Sprintf("plot-%d-%d", x, z)
			crops[id] = &Crop{
				ID: id, X: -27 + float64(x)*3.2, Z: 4 - float64(z)*3.0,
				State: "wild", UpdatedAt: now,
			}
		}
	}
	return crops
}

func defaultCollectibles(now time.Time) map[string]*Collectible {
	items := []*Collectible{
		{ID: "berry-1", Kind: "berry", X: -18, Z: 9, AvailableAt: now},
		{ID: "berry-2", Kind: "berry", X: 9, Z: -10, AvailableAt: now},
		{ID: "berry-3", Kind: "berry", X: 35, Z: 7, AvailableAt: now},
		{ID: "flower-1", Kind: "flower", X: -10, Z: 8, AvailableAt: now},
		{ID: "flower-2", Kind: "flower", X: 10, Z: 11, AvailableAt: now},
		{ID: "wood-1", Kind: "wood", X: -31, Z: 20, AvailableAt: now},
		{ID: "wood-2", Kind: "wood", X: 34, Z: -32, AvailableAt: now},
		{ID: "stone-1", Kind: "stone", X: 38, Z: 20, AvailableAt: now},
		{ID: "stone-2", Kind: "stone", X: -8, Z: -30, AvailableAt: now},
		{ID: "bug-1", Kind: "bug", X: -16, Z: -9, AvailableAt: now},
		{ID: "bug-2", Kind: "bug", X: 8, Z: 9, AvailableAt: now},
		{ID: "bird-1", Kind: "bird", X: 39, Z: -35, AvailableAt: now},
	}
	result := make(map[string]*Collectible, len(items))
	for _, item := range items {
		result[item.ID] = item
	}
	return result
}

func normalizePlayer(player *Player, now time.Time) bool {
	changed := false
	if player.Inventory == nil {
		player.Inventory = map[string]int{}
		changed = true
	}
	if player.Hobbies == nil {
		player.Hobbies = map[string]int{}
		changed = true
	}
	day := questDay(now)
	if player.QuestDay != day || len(player.Quests) == 0 {
		player.Quests = cloneQuests(DailyQuests)
		player.QuestDay = day
		changed = true
	}
	if player.Level < 1 {
		player.Level = 1
		changed = true
	}
	return changed
}

func questDay(now time.Time) string { return now.UTC().Format("2006-01-02") }

func cloneQuests(source []Quest) []Quest {
	result := make([]Quest, len(source))
	copy(result, source)
	return result
}

func playerID(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])[:12]
}

func (w *World) Connect(token, name, color string) *Player {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now().UTC()
	id := playerID(token)
	player, ok := w.state.Players[id]
	if !ok {
		player = &Player{
			ID: id, Name: sanitizeName(name), Color: sanitizeColor(color), X: -4, Z: 7,
			Coins: 120, Level: 1,
			Inventory: map[string]int{"seed_wheat": 4, "seed_carrot": 3, "seed_pumpkin": 2, "berry": 2},
			Hobbies:   map[string]int{}, Quests: cloneQuests(DailyQuests), QuestDay: questDay(now),
		}
		w.state.Players[id] = player
	}
	normalizePlayer(player, now)
	if clean := sanitizeName(name); clean != "" {
		player.Name = clean
	}
	player.Color = sanitizeColor(color)
	player.Online = true
	player.LastSeen = now
	player.input = InputState{Seq: player.LastSeq}
	w.dirty = true
	return clonePlayer(player)
}

func (w *World) Disconnect(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if player := w.state.Players[id]; player != nil {
		player.Online = false
		player.Moving = false
		player.Running = false
		player.LastSeen = time.Now().UTC()
		delete(w.challenges, id)
		w.dirty = true
	}
}

func (w *World) SetInput(id string, command Command) {
	w.SetInputAt(id, command, time.Now().UTC())
}

func (w *World) SetInputAt(id string, command Command, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	player := w.state.Players[id]
	if player == nil || !player.Online || command.Seq <= player.input.Seq {
		return
	}
	dx, dz := normalizeDirection(command.DX, command.DZ)
	player.input = InputState{DX: dx, DZ: dz, Running: command.Running, Seq: command.Seq, ReceivedAt: now.UTC()}
}

func normalizeDirection(x, z float64) (float64, float64) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return 0, 0
	}
	length := math.Hypot(x, z)
	if length > 1 {
		return x / length, z / length
	}
	return x, z
}

func (w *World) Tick(now time.Time, dt time.Duration) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	resetProfiles := make([]string, 0)
	utc := now.UTC()
	year, yearDay := utc.Year(), utc.YearDay()
	if year != w.questYear || yearDay != w.questYearDay {
		w.questYear, w.questYearDay = year, yearDay
		w.questDay = questDay(utc)
	}
	seconds := dt.Seconds()
	for _, player := range w.state.Players {
		if !player.Online {
			continue
		}
		if player.QuestDay != w.questDay || len(player.Quests) == 0 {
			player.Quests = cloneQuests(DailyQuests)
			player.QuestDay = w.questDay
			resetProfiles = append(resetProfiles, player.ID)
			w.dirty = true
		}
		if player.input.ReceivedAt.IsZero() || now.Sub(player.input.ReceivedAt) > InputTimeout {
			player.input.DX = 0
			player.input.DZ = 0
			player.input.Running = false
		}
		speed := WalkSpeed
		if player.input.Running {
			speed = RunSpeed
		}
		moving := math.Abs(player.input.DX)+math.Abs(player.input.DZ) > 0.01
		if moving {
			nextX := clamp(player.X+player.input.DX*speed*seconds, WorldMin, WorldMax)
			nextZ := clamp(player.Z+player.input.DZ*speed*seconds, WorldMin, WorldMax)
			player.X, player.Z = resolveCollision(player.X, player.Z, nextX, nextZ)
			player.Direction = math.Atan2(player.input.DX, player.input.DZ)
		}
		player.Moving = moving
		player.Running = moving && player.input.Running
		player.LastSeq = player.input.Seq
	}
	for _, crop := range w.state.Crops {
		if crop.State == "planted" && crop.Watered && crop.Stage < 3 && now.Sub(crop.UpdatedAt) >= 12*time.Second {
			crop.Stage++
			crop.UpdatedAt = now
			crop.Watered = crop.Stage >= 3
			w.dirty = true
		}
	}
	if now.Sub(w.lastWeather) >= 3*time.Minute {
		weather := []string{"sunny", "breezy", "rain", "sunset"}
		current := 0
		for i, kind := range weather {
			if kind == w.state.Weather.Kind {
				current = i
				break
			}
		}
		w.state.Weather = Weather{Kind: weather[(current+1)%len(weather)], ChangedAt: now.UTC()}
		w.lastWeather = now
		w.dirty = true
	}
	return resetProfiles
}

func clamp(value, minimum, maximum float64) float64 {
	return math.Max(minimum, math.Min(maximum, value))
}

type obstacle struct{ x, z, halfX, halfZ float64 }

var buildingObstacles = []obstacle{
	{x: -14, z: 14, halfX: 4.2, halfZ: 3.5},
	{x: 14, z: 15, halfX: 4.2, halfZ: 3.5},
	{x: -15, z: -15, halfX: 4.8, halfZ: 4.1},
	{x: 14, z: -16, halfX: 4.2, halfZ: 3.5},
	{x: -38, z: -23, halfX: 3.8, halfZ: 3.2},
	{x: 39, z: -35, halfX: 2.8, halfZ: 2.8},
}

func resolveCollision(oldX, oldZ, nextX, nextZ float64) (float64, float64) {
	if walkable(nextX, nextZ) {
		return nextX, nextZ
	}
	if walkable(nextX, oldZ) {
		return nextX, oldZ
	}
	if walkable(oldX, nextZ) {
		return oldX, nextZ
	}
	return oldX, oldZ
}

func walkable(x, z float64) bool {
	const radius = 0.62
	for _, obstacle := range buildingObstacles {
		if math.Abs(x-obstacle.x) < obstacle.halfX+radius && math.Abs(z-obstacle.z) < obstacle.halfZ+radius {
			return false
		}
	}
	if distance(x, z, 0, 0) < 4.1+radius {
		return false
	}
	if math.Abs(x-23) < 5.2+radius {
		for _, bridgeZ := range []float64{23, -4, -31} {
			if math.Abs(z-bridgeZ) < 2.25 {
				return true
			}
		}
		return false
	}
	return true
}

func (w *World) Handle(id string, command Command) []Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	player := w.state.Players[id]
	if player == nil || !player.Online {
		return []Event{{Type: "error", Code: "not_connected", Message: "Join the town before interacting."}}
	}
	now := time.Now().UTC()
	if command.Type == "chat" {
		events := w.handleChat(player, command, now)
		if len(events) > 0 && events[0].Type != "error" {
			w.dirty = true
			events = append(events, Event{Type: "state", Payload: clonePlayer(player)})
		}
		return events
	}
	if command.Type == "emote" {
		return w.handleEmote(player, command)
	}
	if command.Type != "action" {
		return []Event{{Type: "error", Code: "unknown_command", Message: "That town action is not supported."}}
	}
	if now.Sub(player.lastAct) < 140*time.Millisecond {
		return []Event{{Type: "error", Code: "slow_down", Message: "Take a breath between actions."}}
	}
	player.lastAct = now
	events := w.handleAction(player, command, now)
	if len(events) > 0 && events[0].Type != "error" {
		w.dirty = true
		events = append(events, Event{Type: "state", Payload: clonePlayer(player)})
	}
	return events
}

func (w *World) handleChat(player *Player, command Command, now time.Time) []Event {
	if now.Sub(player.lastChat) < time.Second {
		return []Event{{Type: "error", Code: "chat_rate", Message: "Chat is limited to one message per second."}}
	}
	text := strings.TrimSpace(command.Text)
	if len([]rune(text)) == 0 || len([]rune(text)) > 180 {
		return []Event{{Type: "error", Code: "chat_length", Message: "Messages must be 1-180 characters."}}
	}
	player.lastChat = now
	w.advanceQuest(player, "social", 1)
	return []Event{{Type: "chat", Player: player.ID, Name: player.Name, Text: text}}
}

func (w *World) handleEmote(player *Player, command Command) []Event {
	allowed := map[string]bool{"wave": true, "heart": true, "dance": true, "cheer": true}
	if !allowed[command.Emote] {
		return []Event{{Type: "error", Code: "emote", Message: "Unknown emote."}}
	}
	return []Event{{Type: "emote", Player: player.ID, Name: player.Name, Emote: command.Emote}}
}

func (w *World) handleAction(player *Player, command Command, now time.Time) []Event {
	switch command.Action {
	case "till", "plant", "water", "harvest":
		return w.farm(player, command, now)
	case "forage", "chop", "mine", "bug", "bird":
		return w.gather(player, command, now)
	case "fish_start":
		if !nearRiver(player) {
			return actionError("too_far", "Cast from the riverbank or dock.")
		}
		target := int64(1350 + now.UnixNano()%1700)
		challenge := Challenge{Kind: "fish", StartedAt: now, TargetMS: target, WindowMS: 650}
		w.challenges[player.ID] = challenge
		return []Event{{Type: "challenge", Message: "Watch the ripple and reel at the right moment.", Payload: map[string]any{"kind": "fish", "targetMs": target, "windowMs": challenge.WindowMS}}}
	case "fish_catch":
		return w.finishFishing(player, now)
	case "cook", "craft":
		return w.makeRecipe(player, command)
	case "buy", "sell":
		return w.trade(player, command)
	case "place", "remove":
		return w.decorate(player, command)
	case "adopt", "pet":
		return w.pet(player, command)
	case "appearance":
		player.Color = sanitizeColor(command.Item)
		return []Event{{Type: "toast", Message: "Your new look is ready!"}}
	case "quest_claim":
		return w.claimQuest(player, command.Target)
	default:
		return actionError("unknown_action", "Nothing happens with that tool here.")
	}
}

func (w *World) farm(player *Player, command Command, now time.Time) []Event {
	crop := w.state.Crops[command.Target]
	if crop == nil {
		return actionError("plot_missing", "Choose one of the garden plots.")
	}
	if distance(player.X, player.Z, crop.X, crop.Z) > InteractRange {
		return actionError("too_far", "Move closer to the garden plot.")
	}
	if crop.OwnerID != "" && crop.OwnerID != player.ID {
		return actionError("plot_owned", "Another neighbor is tending this plot until harvest.")
	}
	switch command.Action {
	case "till":
		if crop.State != "wild" {
			return actionError("plot_busy", "This soil is already prepared.")
		}
		crop.State, crop.Stage, crop.OwnerID, crop.Quality, crop.Waterings, crop.UpdatedAt = "tilled", 0, player.ID, 0, 0, now
	case "plant":
		if crop.State != "tilled" {
			return actionError("needs_tilling", "Till the soil before planting.")
		}
		kind := command.Item
		if kind != "wheat" && kind != "carrot" && kind != "pumpkin" {
			kind = "wheat"
		}
		seed := "seed_" + kind
		if !take(player.Inventory, seed, 1) {
			return actionError("no_seed", "Buy or find seeds before planting.")
		}
		crop.State, crop.Kind, crop.Stage, crop.Watered, crop.OwnerID, crop.Quality, crop.Waterings, crop.UpdatedAt = "planted", kind, 1, false, player.ID, 1, 0, now
	case "water":
		if crop.State != "planted" || crop.Stage >= 3 {
			return actionError("nothing_to_water", "Plant a growing crop here first.")
		}
		if now.Sub(crop.UpdatedAt) <= 20*time.Second {
			crop.Quality = min(3, crop.Quality+1)
		}
		crop.Waterings++
		crop.Watered, crop.UpdatedAt = true, now
	case "harvest":
		if crop.State != "planted" || crop.Stage < 3 {
			return actionError("not_ready", "This crop needs more time and water.")
		}
		yield := 2 + max(1, crop.Quality)
		kind := crop.Kind
		quality := crop.Quality
		add(player.Inventory, kind, yield)
		crop.State, crop.Kind, crop.Stage, crop.Watered, crop.OwnerID, crop.Quality, crop.Waterings, crop.UpdatedAt = "wild", "", 0, false, "", 0, 0, now
		w.addXP(player, "gardening", 12+quality*4)
		w.advanceQuest(player, "farm", 1)
		return []Event{{Type: "toast", Message: fmt.Sprintf("Harvested %d %s-quality %s!", yield, cropQualityLabel(quality), kind)}}
	}
	w.advanceQuest(player, "farm", 1)
	return []Event{{Type: "toast", Message: farmMessage(command.Action)}}
}

func cropQualityLabel(quality int) string {
	return map[int]string{1: "good", 2: "lovely", 3: "premium"}[max(1, min(3, quality))]
}

func farmMessage(action string) string {
	return map[string]string{"till": "The soil is soft and ready.", "plant": "A hopeful seed is tucked in.", "water": "The crop sparkles with water.", "harvest": "A beautiful harvest!"}[action]
}

func (w *World) gather(player *Player, command Command, now time.Time) []Event {
	collectible := w.collectibles[command.Target]
	if collectible == nil {
		return actionError("target_missing", "Choose a nearby wild treasure.")
	}
	if now.Before(collectible.AvailableAt) {
		return actionError("regrowing", "That spot is resting and will return soon.")
	}
	if distance(player.X, player.Z, collectible.X, collectible.Z) > InteractRange {
		return actionError("too_far", "Move closer to gather this.")
	}
	required := map[string]string{"chop": "wood", "mine": "stone", "bug": "bug", "bird": "bird"}
	if kind, strict := required[command.Action]; strict && collectible.Kind != kind {
		return actionError("wrong_tool", "Try the matching hobby tool here.")
	}
	if command.Action == "forage" && (collectible.Kind == "wood" || collectible.Kind == "stone" || collectible.Kind == "bug" || collectible.Kind == "bird") {
		return actionError("wrong_tool", "Use a specialized tool for this find.")
	}
	add(player.Inventory, collectible.Kind, 1)
	collectible.AvailableAt = now.Add(45 * time.Second)
	hobby := map[string]string{"wood": "woodcraft", "stone": "mining", "bug": "bugcatching", "bird": "birdwatching"}[collectible.Kind]
	if hobby == "" {
		hobby = "foraging"
	}
	w.addXP(player, hobby, 10)
	w.advanceQuest(player, "gather", 1)
	return []Event{{Type: "toast", Message: fmt.Sprintf("Found 1 %s!", collectible.Kind)}}
}

func (w *World) finishFishing(player *Player, now time.Time) []Event {
	challenge, ok := w.challenges[player.ID]
	delete(w.challenges, player.ID)
	if !ok || challenge.Kind != "fish" || now.Sub(challenge.StartedAt) > 6*time.Second {
		return actionError("fish_expired", "The ripple faded. Cast again.")
	}
	elapsed := now.Sub(challenge.StartedAt).Milliseconds()
	accuracy := int64(math.Abs(float64(elapsed - challenge.TargetMS)))
	if accuracy > challenge.WindowMS {
		return actionError("fish_missed", "The fish slipped away—reel closer to the bright ring.")
	}
	quality := 1
	if accuracy < challenge.WindowMS/3 {
		quality = 2
	}
	add(player.Inventory, "fish", quality)
	w.addXP(player, "fishing", 12*quality)
	w.advanceQuest(player, "gather", 1)
	return []Event{{Type: "toast", Message: fmt.Sprintf("Caught %d shimmerfin!", quality)}}
}

func (w *World) makeRecipe(player *Player, command Command) []Event {
	recipe, ok := findRecipe(command.Item)
	if !ok {
		return actionError("recipe_missing", "That recipe is not in your journal.")
	}
	if command.Action != recipe.Kind {
		return actionError("recipe_station", "Use the correct cooking or crafting station for that recipe.")
	}
	if command.Action == "cook" && distance(player.X, player.Z, -14, 14) > 10 {
		return actionError("too_far", "Cook at Bloom Bakery.")
	}
	if command.Action == "craft" && distance(player.X, player.Z, 14, 15) > 10 {
		return actionError("too_far", "Craft at the Maker workshop.")
	}
	for ingredient, count := range recipe.Ingredients {
		if player.Inventory[ingredient] < count {
			return actionError("ingredients", "Gather the missing ingredients first.")
		}
	}
	for ingredient, count := range recipe.Ingredients {
		take(player.Inventory, ingredient, count)
	}
	add(player.Inventory, recipe.Output, recipe.Count)
	w.addXP(player, command.Action, recipe.XP)
	return []Event{{Type: "toast", Message: "Made " + recipe.Label + "!"}}
}

func (w *World) trade(player *Player, command Command) []Event {
	entry, ok := findCatalog(command.Item)
	if !ok {
		return actionError("shop_item", "The shop does not stock that item.")
	}
	if distance(player.X, player.Z, 0, 0) > 16 {
		return actionError("too_far", "Visit the town square market to trade.")
	}
	if command.Action == "buy" {
		if player.Level < entry.MinLevel {
			return actionError("level", "Gain a town level to unlock this item.")
		}
		if player.Coins < entry.Price {
			return actionError("coins", "You need more petals for that.")
		}
		player.Coins -= entry.Price
		add(player.Inventory, entry.ID, 1)
		return []Event{{Type: "toast", Message: "Bought " + entry.Label + "."}}
	}
	if !take(player.Inventory, entry.ID, 1) {
		return actionError("inventory", "You do not have that item to sell.")
	}
	player.Coins += entry.Sell
	return []Event{{Type: "toast", Message: "Sold " + entry.Label + "."}}
}

func (w *World) decorate(player *Player, command Command) []Event {
	if command.Action == "remove" {
		item := w.state.Furniture[command.Target]
		if item == nil || item.OwnerID != player.ID {
			return actionError("furniture", "You can only move your own furniture.")
		}
		add(player.Inventory, item.Kind, 1)
		delete(w.state.Furniture, item.ID)
		return []Event{{Type: "toast", Message: "Furniture returned to your backpack."}}
	}
	if command.X < -50 || command.X > -25 || command.Z < -33 || command.Z > -12 {
		return actionError("home_bounds", "Place furniture inside your home meadow.")
	}
	if distance(player.X, player.Z, command.X, command.Z) > 22 {
		return actionError("too_far", "Walk into your home meadow before decorating it.")
	}
	entry, ok := findCatalog(command.Item)
	if !ok || entry.Kind != "furniture" {
		return actionError("furniture", "Choose a furniture item from your backpack.")
	}
	if !take(player.Inventory, entry.ID, 1) {
		return actionError("inventory", "Buy or craft that furniture first.")
	}
	count := 0
	for _, item := range w.state.Furniture {
		if item.OwnerID == player.ID {
			count++
		}
	}
	if count >= 60 {
		add(player.Inventory, entry.ID, 1)
		return actionError("furniture_limit", "This meadow supports up to 60 placed pieces.")
	}
	id := fmt.Sprintf("%s-%d", player.ID, time.Now().UnixNano())
	w.state.Furniture[id] = &Furniture{ID: id, OwnerID: player.ID, Kind: entry.ID, X: command.X, Z: command.Z, Rotation: command.Rotation}
	return []Event{{Type: "toast", Message: "Placed " + entry.Label + "."}}
}

func (w *World) pet(player *Player, command Command) []Event {
	if distance(player.X, player.Z, 14, -16) > 11 {
		return actionError("too_far", "Visit the Paws adoption house.")
	}
	if command.Action == "adopt" {
		if player.Pet != "" {
			return actionError("pet_owned", "Your companion is already waiting for you.")
		}
		if command.Item != "dog" {
			command.Item = "cat"
		}
		player.Pet, player.PetBond = command.Item, 1
		return []Event{{Type: "toast", Message: "A new " + command.Item + " joined your home!"}}
	}
	if player.Pet == "" {
		return actionError("no_pet", "Adopt a cat or dog first.")
	}
	player.PetBond = min(player.PetBond+1, 100)
	w.addXP(player, "petcare", 5)
	return []Event{{Type: "toast", Message: "Your companion's bond grew."}}
}

func (w *World) claimQuest(player *Player, id string) []Event {
	for index := range player.Quests {
		quest := &player.Quests[index]
		if quest.ID != id {
			continue
		}
		if quest.Claimed || quest.Progress < quest.Goal {
			return actionError("quest", "Finish this daily wish before claiming it.")
		}
		quest.Claimed = true
		player.Coins += quest.Reward
		return []Event{{Type: "toast", Message: fmt.Sprintf("Daily wish complete: +%d petals!", quest.Reward)}}
	}
	return actionError("quest", "That daily wish is not active.")
}

func (w *World) addXP(player *Player, hobby string, amount int) {
	player.XP += amount
	player.Hobbies[hobby] += amount
	player.Level = 1 + player.XP/100
}

func (w *World) advanceQuest(player *Player, kind string, amount int) {
	for index := range player.Quests {
		quest := &player.Quests[index]
		if quest.Kind == kind && !quest.Claimed {
			quest.Progress = min(quest.Goal, quest.Progress+amount)
		}
	}
}

func add(inventory map[string]int, item string, count int) { inventory[item] += count }
func take(inventory map[string]int, item string, count int) bool {
	if inventory[item] < count {
		return false
	}
	inventory[item] -= count
	if inventory[item] == 0 {
		delete(inventory, item)
	}
	return true
}

func actionError(code, message string) []Event {
	return []Event{{Type: "error", Code: code, Message: message}}
}

func nearRiver(player *Player) bool {
	return math.Abs(player.X-23) < 8 && player.Z > -45 && player.Z < 48
}

func distance(x1, z1, x2, z2 float64) float64 { return math.Hypot(x1-x2, z1-z2) }

func sanitizeName(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > 18 {
		runes = runes[:18]
	}
	result := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '<' || r == '>' {
			return -1
		}
		return r
	}, string(runes))
	if result == "" {
		return "New Neighbor"
	}
	return result
}

func sanitizeColor(value string) string {
	allowed := map[string]bool{"mint": true, "coral": true, "lavender": true, "sunny": true, "sky": true, "rose": true, "aqua": true, "plum": true}
	if allowed[value] {
		return value
	}
	return "mint"
}

func clonePlayer(source *Player) *Player {
	copyPlayer := *source
	copyPlayer.Inventory = map[string]int{}
	for key, value := range source.Inventory {
		copyPlayer.Inventory[key] = value
	}
	copyPlayer.Hobbies = map[string]int{}
	for key, value := range source.Hobbies {
		copyPlayer.Hobbies[key] = value
	}
	copyPlayer.Quests = cloneQuests(source.Quests)
	copyPlayer.input = InputState{}
	return &copyPlayer
}

func (w *World) Snapshot(now time.Time) Snapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	players := make([]PlayerView, 0)
	for _, player := range w.state.Players {
		if player.Online {
			players = append(players, PlayerView{ID: player.ID, Name: player.Name, Color: player.Color,
				X: player.X, Z: player.Z, Direction: player.Direction, Moving: player.Moving, Running: player.Running,
				Level: player.Level, Pet: player.Pet, PetBond: player.PetBond, LastSeq: player.LastSeq})
		}
	}
	sort.Slice(players, func(i, j int) bool { return players[i].ID < players[j].ID })
	crops := make([]Crop, 0, len(w.state.Crops))
	for _, crop := range w.state.Crops {
		crops = append(crops, *crop)
	}
	furniture := make([]Furniture, 0, len(w.state.Furniture))
	for _, item := range w.state.Furniture {
		furniture = append(furniture, *item)
	}
	collectibles := make([]Collectible, 0, len(w.collectibles))
	for _, item := range w.collectibles {
		if !now.Before(item.AvailableAt) {
			collectibles = append(collectibles, *item)
		}
	}
	dayMinute := int(now.Sub(w.state.ClockStartedAt).Seconds()*6+8*60) % (24 * 60)
	if dayMinute < 0 {
		dayMinute += 24 * 60
	}
	return Snapshot{Type: "snapshot", ServerTime: now.UnixMilli(), DayMinute: dayMinute,
		Weather: w.state.Weather, Players: players, Crops: crops, Furniture: furniture, Collectibles: collectibles}
}

func (w *World) Player(id string) *Player {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if player := w.state.Players[id]; player != nil {
		return clonePlayer(player)
	}
	return nil
}

func (w *World) SaveIfDirty() error {
	w.mu.Lock()
	if !w.dirty {
		w.mu.Unlock()
		return nil
	}
	state := cloneState(w.state)
	w.dirty = false
	w.mu.Unlock()
	if err := w.store.Save(state); err != nil {
		w.mu.Lock()
		w.dirty = true
		w.mu.Unlock()
		return err
	}
	return nil
}

func (w *World) ForceSave() error {
	w.mu.RLock()
	state := cloneState(w.state)
	w.mu.RUnlock()
	return w.store.Save(state)
}

func cloneState(source *PersistentState) *PersistentState {
	copyState := &PersistentState{SchemaVersion: source.SchemaVersion, SavedAt: source.SavedAt,
		Players: map[string]*Player{}, Crops: map[string]*Crop{}, Furniture: map[string]*Furniture{}, Weather: source.Weather,
		ClockStartedAt: source.ClockStartedAt}
	for id, player := range source.Players {
		copyState.Players[id] = clonePlayer(player)
	}
	for id, crop := range source.Crops {
		copyCrop := *crop
		copyState.Crops[id] = &copyCrop
	}
	for id, item := range source.Furniture {
		copyItem := *item
		copyState.Furniture[id] = &copyItem
	}
	return copyState
}

func (w *World) Stats() map[string]any {
	w.mu.RLock()
	defer w.mu.RUnlock()
	online := 0
	for _, player := range w.state.Players {
		if player.Online {
			online++
		}
	}
	return map[string]any{"ok": true, "online": online, "profiles": len(w.state.Players),
		"crops": len(w.state.Crops), "furniture": len(w.state.Furniture), "weather": w.state.Weather.Kind,
		"uptimeSeconds": int(time.Since(w.bootedAt).Seconds())}
}

func (w *World) HasProfileToken(token string) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, exists := w.state.Players[playerID(token)]
	return exists
}

func (w *World) ProfileCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.state.Players)
}

func (w *World) PruneInactive(cutoff time.Time) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	removed := 0
	for id, player := range w.state.Players {
		if player.Online || player.LastSeen.IsZero() || !player.LastSeen.Before(cutoff) {
			continue
		}
		delete(w.state.Players, id)
		delete(w.challenges, id)
		for furnitureID, item := range w.state.Furniture {
			if item.OwnerID == id {
				delete(w.state.Furniture, furnitureID)
			}
		}
		for _, crop := range w.state.Crops {
			if crop.OwnerID == id {
				crop.State, crop.Kind, crop.Stage, crop.Watered, crop.OwnerID, crop.Quality, crop.Waterings = "wild", "", 0, false, "", 0, 0
			}
		}
		removed++
	}
	if removed > 0 {
		w.dirty = true
	}
	return removed
}
