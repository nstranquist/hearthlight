package game

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestWorld(t *testing.T) *World {
	t.Helper()
	world, err := NewWorld(&MemoryStore{})
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	return world
}

func TestMovementIsNormalizedAndBounded(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("1234567890abcdef", "Runner", "coral")
	world.SetInput(player.ID, Command{Type: "input", Seq: 1, DX: 99, DZ: 99, Running: true})
	world.Tick(time.Now(), time.Second)
	updated := world.Player(player.ID)
	distanceMoved := distance(player.X, player.Z, updated.X, updated.Z)
	if distanceMoved > RunSpeed+0.001 {
		t.Fatalf("authoritative movement exceeded run speed: %.3f", distanceMoved)
	}
	world.SetInput(player.ID, Command{Type: "input", Seq: 2, DX: 1, Running: true})
	world.Tick(time.Now(), 30*time.Second)
	updated = world.Player(player.ID)
	if updated.X != WorldMax {
		t.Fatalf("world bound = %.2f, want %.2f", updated.X, WorldMax)
	}
}

func TestMovementInputExpiresAuthoritatively(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("input-timeout-player", "Safe Walker", "mint")
	started := time.Now().UTC()
	world.SetInputAt(player.ID, Command{Type: "input", Seq: 1, DX: 1, Running: true}, started)
	world.Tick(started.Add(100*time.Millisecond), 100*time.Millisecond)
	moved := world.Player(player.ID)
	if moved.X <= player.X {
		t.Fatal("fresh movement input did not move the player")
	}
	world.Tick(started.Add(InputTimeout+time.Millisecond), time.Second)
	stopped := world.Player(player.ID)
	if stopped.X != moved.X || stopped.Moving || stopped.Running {
		t.Fatalf("expired input continued movement: before=%#v after=%#v", moved, stopped)
	}
}

func TestFarmLifecycleAndProgression(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("farm-player-token", "Farmer", "mint")
	world.mu.Lock()
	world.state.Players[player.ID].X = -27
	world.state.Players[player.ID].Z = 4
	world.mu.Unlock()

	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "till", Target: "plot-0-0"}))
	time.Sleep(145 * time.Millisecond)
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "plant", Target: "plot-0-0", Item: "wheat"}))
	for stage := 2; stage <= 3; stage++ {
		time.Sleep(145 * time.Millisecond)
		assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "water", Target: "plot-0-0"}))
		world.mu.Lock()
		world.state.Crops["plot-0-0"].UpdatedAt = time.Now().Add(-13 * time.Second)
		world.mu.Unlock()
		world.Tick(time.Now(), 50*time.Millisecond)
		if len(world.Snapshot(time.Now()).Crops) == 0 {
			t.Fatal("crop snapshot missing")
		}
	}
	time.Sleep(145 * time.Millisecond)
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "harvest", Target: "plot-0-0"}))
	updated := world.Player(player.ID)
	if updated.Inventory["wheat"] != 5 {
		t.Fatalf("wheat inventory = %d, want premium yield 5", updated.Inventory["wheat"])
	}
	if updated.Hobbies["gardening"] == 0 || updated.Quests[1].Progress == 0 {
		t.Fatalf("progression not advanced: hobbies=%v quests=%v", updated.Hobbies, updated.Quests)
	}
}

func TestFarmOwnershipPreventsSharedWorldGriefing(t *testing.T) {
	world := newTestWorld(t)
	owner := world.Connect("garden-owner-token", "Owner", "mint")
	neighbor := world.Connect("garden-neighbor-token", "Neighbor", "sky")
	world.mu.Lock()
	world.state.Players[owner.ID].X, world.state.Players[owner.ID].Z = -27, 4
	world.state.Players[neighbor.ID].X, world.state.Players[neighbor.ID].Z = -27, 4
	world.mu.Unlock()
	assertSuccess(t, world.Handle(owner.ID, Command{Type: "action", Action: "till", Target: "plot-0-0"}))
	events := world.Handle(neighbor.ID, Command{Type: "action", Action: "plant", Target: "plot-0-0", Item: "wheat"})
	if events[0].Type != "error" || events[0].Code != "plot_owned" {
		t.Fatalf("neighbor could alter owned crop: %#v", events)
	}
}

func TestDailyQuestsResetOnUTCDateBoundary(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("daily-quest-player", "Wisher", "lavender")
	now := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	world.mu.Lock()
	profile := world.state.Players[player.ID]
	profile.QuestDay = questDay(now.Add(-24 * time.Hour))
	profile.Quests[0].Progress = profile.Quests[0].Goal
	profile.Quests[0].Claimed = true
	world.mu.Unlock()
	reset := world.Tick(now, time.Second/TickRate)
	if len(reset) != 1 || reset[0] != player.ID {
		t.Fatalf("reset profiles = %v", reset)
	}
	updated := world.Player(player.ID)
	if updated.QuestDay != questDay(now) || updated.Quests[0].Progress != 0 || updated.Quests[0].Claimed {
		t.Fatalf("daily quests were not refreshed: %#v", updated.Quests)
	}
}

func TestActionsRejectDistanceAndInvalidInventory(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("distance-player", "Distant", "sky")
	events := world.Handle(player.ID, Command{Type: "action", Action: "till", Target: "plot-0-0"})
	if events[0].Type != "error" || events[0].Code != "too_far" {
		t.Fatalf("unexpected result: %#v", events)
	}
	world.mu.Lock()
	world.state.Players[player.ID].X = 0
	world.state.Players[player.ID].Z = 0
	world.state.Players[player.ID].Coins = 0
	world.mu.Unlock()
	time.Sleep(145 * time.Millisecond)
	events = world.Handle(player.ID, Command{Type: "action", Action: "buy", Item: "chair"})
	if events[0].Code != "coins" {
		t.Fatalf("buy without coins returned %#v", events)
	}
}

func TestMovementCollidesWithBuildingsAndUsesBridges(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("collision-player", "Walker", "mint")
	world.mu.Lock()
	world.state.Players[player.ID].X = -21
	world.state.Players[player.ID].Z = 14
	world.mu.Unlock()
	world.SetInput(player.ID, Command{Type: "input", Seq: 1, DX: 1})
	world.Tick(time.Now(), time.Second)
	blocked := world.Player(player.ID)
	if blocked.X > -18.7 {
		t.Fatalf("player entered bakery collider: x=%.2f", blocked.X)
	}
	if !walkable(23, 23) || walkable(23, 12) {
		t.Fatalf("river bridge contract broken: bridge=%v water=%v", walkable(23, 23), walkable(23, 12))
	}
}

func TestFishingChallengeUsesServerTiming(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("fishing-player", "Fisher", "sunny")
	world.mu.Lock()
	world.state.Players[player.ID].X = 23
	world.state.Players[player.ID].Z = 8
	world.mu.Unlock()
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "fish_start"}))
	world.mu.Lock()
	challenge := world.challenges[player.ID]
	challenge.StartedAt = time.Now().Add(-time.Duration(challenge.TargetMS) * time.Millisecond)
	world.challenges[player.ID] = challenge
	world.state.Players[player.ID].lastAct = time.Time{}
	world.mu.Unlock()
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "fish_catch"}))
	if world.Player(player.ID).Inventory["fish"] < 1 {
		t.Fatal("successful server-timed catch did not award fish")
	}
}

func TestJSONStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.json")
	store := &JSONStore{Path: path}
	world, err := NewWorld(store)
	if err != nil {
		t.Fatal(err)
	}
	player := world.Connect("persist-player", "Keeper", "lavender")
	if err := world.ForceSave(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewWorld(store)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Player(player.ID); got == nil || got.Name != "Keeper" {
		t.Fatalf("reloaded player = %#v", got)
	}
}

func TestWorldClockPersistsAcrossRestart(t *testing.T) {
	store := &MemoryStore{}
	world, err := NewWorld(store)
	if err != nil {
		t.Fatal(err)
	}
	origin := time.Date(2026, time.July, 13, 9, 0, 0, 0, time.UTC)
	world.mu.Lock()
	world.state.ClockStartedAt = origin
	world.dirty = true
	world.mu.Unlock()
	if err := world.ForceSave(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewWorld(store)
	if err != nil {
		t.Fatal(err)
	}
	observed := origin.Add(37 * time.Minute)
	if before, after := world.Snapshot(observed).DayMinute, reloaded.Snapshot(observed).DayMinute; before != after {
		t.Fatalf("clock changed across restart: before=%d after=%d", before, after)
	}
}

type blockingStore struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *blockingStore) Load() (*PersistentState, error) { return nil, nil }
func (s *blockingStore) Save(*PersistentState) error {
	s.once.Do(func() { close(s.started) })
	<-s.release
	return nil
}

func TestSaveDoesNotHoldWorldLockDuringIO(t *testing.T) {
	store := &blockingStore{started: make(chan struct{}), release: make(chan struct{})}
	world, err := NewWorld(store)
	if err != nil {
		t.Fatal(err)
	}
	player := world.Connect("nonblocking-save-player", "Saver", "coral")
	done := make(chan error, 1)
	go func() { done <- world.SaveIfDirty() }()
	<-store.started
	inputDone := make(chan struct{})
	go func() {
		world.SetInput(player.ID, Command{Type: "input", Seq: 1, DX: 1})
		close(inputDone)
	}()
	select {
	case <-inputDone:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("world input blocked behind persistence I/O")
	}
	close(store.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestInactiveProfilePruningReleasesOwnedState(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("inactive-profile-token", "Old Neighbor", "mint")
	world.Disconnect(player.ID)
	world.mu.Lock()
	world.state.Players[player.ID].LastSeen = time.Now().Add(-100 * 24 * time.Hour)
	world.state.Furniture["old-chair"] = &Furniture{ID: "old-chair", OwnerID: player.ID, Kind: "chair"}
	world.state.Crops["plot-0-0"].OwnerID = player.ID
	world.state.Crops["plot-0-0"].State = "tilled"
	world.mu.Unlock()
	if removed := world.PruneInactive(time.Now().Add(-90 * 24 * time.Hour)); removed != 1 {
		t.Fatalf("removed profiles = %d", removed)
	}
	if world.Player(player.ID) != nil || len(world.Snapshot(time.Now()).Furniture) != 0 {
		t.Fatal("inactive profile state was not fully released")
	}
	for _, crop := range world.Snapshot(time.Now()).Crops {
		if crop.ID == "plot-0-0" && (crop.OwnerID != "" || crop.State != "wild") {
			t.Fatalf("pruned crop remains owned: %#v", crop)
		}
	}
}

func TestCookingShoppingDecoratingAndPets(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("home-life-player", "Homemaker", "lavender")
	world.mu.Lock()
	profile := world.state.Players[player.ID]
	profile.X, profile.Z = -14, 14
	profile.Inventory["berry"] = 3
	profile.Inventory["wheat"] = 1
	world.mu.Unlock()
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "cook", Item: "berry_tart"}))
	clearRateLimit(world, player.ID)
	world.mu.Lock()
	profile.X, profile.Z = 0, 0
	world.mu.Unlock()
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "buy", Item: "chair"}))
	clearRateLimit(world, player.ID)
	coinsBeforeSale := world.Player(player.ID).Coins
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "sell", Item: "chair"}))
	if sold := world.Player(player.ID); sold.Coins <= coinsBeforeSale || sold.Inventory["chair"] != 0 {
		t.Fatalf("shop sale did not transact: %#v", sold)
	}
	clearRateLimit(world, player.ID)
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "buy", Item: "chair"}))
	clearRateLimit(world, player.ID)
	world.mu.Lock()
	profile.X, profile.Z = -38, -23
	world.mu.Unlock()
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "place", Item: "chair", X: -37, Z: -22, Rotation: 1.2}))
	furniture := world.Snapshot(time.Now()).Furniture
	if len(furniture) != 1 {
		t.Fatal("placed furniture missing from snapshot")
	}
	clearRateLimit(world, player.ID)
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "remove", Target: furniture[0].ID}))
	if updated := world.Player(player.ID); updated.Inventory["chair"] != 1 || len(world.Snapshot(time.Now()).Furniture) != 0 {
		t.Fatalf("furniture removal did not return item: %#v", updated)
	}
	clearRateLimit(world, player.ID)
	world.mu.Lock()
	profile.X, profile.Z = 14, -16
	world.mu.Unlock()
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "adopt", Item: "dog"}))
	clearRateLimit(world, player.ID)
	assertSuccess(t, world.Handle(player.ID, Command{Type: "action", Action: "appearance", Item: "sky"}))
	updated := world.Player(player.ID)
	if updated.Inventory["berry_tart"] != 1 || updated.Pet != "dog" || updated.Color != "sky" {
		t.Fatalf("home-life state not committed: %#v", updated)
	}
}

func TestRecipeRequiresMatchingStationKind(t *testing.T) {
	world := newTestWorld(t)
	player := world.Connect("station-player", "Maker", "plum")
	world.mu.Lock()
	profile := world.state.Players[player.ID]
	profile.X, profile.Z = -14, 14
	profile.Inventory["wood"] = 3
	profile.Inventory["flower"] = 2
	world.mu.Unlock()
	events := world.Handle(player.ID, Command{Type: "action", Action: "cook", Item: "picnic_basket"})
	if len(events) == 0 || events[0].Code != "recipe_station" {
		t.Fatalf("craft recipe accepted by cooking station: %#v", events)
	}
}

func assertSuccess(t *testing.T, events []Event) {
	t.Helper()
	if len(events) == 0 || events[0].Type == "error" {
		t.Fatalf("expected success, got %#v", events)
	}
}

func clearRateLimit(world *World, id string) {
	world.mu.Lock()
	world.state.Players[id].lastAct = time.Time{}
	world.mu.Unlock()
}

func BenchmarkWorldTick100Players(b *testing.B) {
	world, _ := NewWorld(&MemoryStore{})
	now := time.Now().UTC()
	for index := 0; index < 100; index++ {
		player := world.Connect(fmt.Sprintf("benchmark-player-%016d", index), "Neighbor", "mint")
		world.SetInputAt(player.ID, Command{Type: "input", Seq: 1, DX: 0.7, DZ: 0.7, Running: true}, now)
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		world.Tick(now, time.Second/TickRate)
	}
}

func BenchmarkSnapshot100Players(b *testing.B) {
	world, _ := NewWorld(&MemoryStore{})
	for index := 0; index < 100; index++ {
		world.Connect(fmt.Sprintf("benchmark-player-%016d", index), "Neighbor", "mint")
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		_ = world.Snapshot(time.Now())
	}
}
