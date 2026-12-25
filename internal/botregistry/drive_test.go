package botregistry

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The drive's example: Chain Mail Shirt's recipe at Create Item 4 (scroll 2204), dropped by a level 40
// monster (1 % a roll) and spoiled from another; other recipes the drive leaves out.
const (
	driveScroll int32 = 2204
	driveRecipe int32 = 100
	driveShirt  int32 = 2400
	npcDropper  int32 = 20100
	npcSpoiled  int32 = 20101
	npcNoSpot   int32 = 20102
	npcRing     int32 = 20103
)

func driveData() (*botclient.TravelMap, []datapack.Spot) {
	armor := func(id int32, price int32) datapack.Item {
		return datapack.Item{ID: id, Type: "Armor", BodyPart: "chest", Kind: "HEAVY", Grade: 3, Price: price, Weight: 1}
	}
	drop := func(kind datapack.DropKind, scrolls ...int32) []datapack.DropCategory {
		var ds []datapack.Drop
		for _, s := range scrolls {
			ds = append(ds, datapack.Drop{ItemID: s, Min: 1, Max: 1, Chance: 1})
		}
		return []datapack.DropCategory{{Kind: kind, Chance: 100, Drops: ds}}
	}
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Items: map[int32]datapack.Item{
			driveShirt: armor(driveShirt, 9000), 2401: armor(2401, 7000), 2402: armor(2402, 6000),
			2403: {ID: 2403, Type: "Armor", BodyPart: "neck", Kind: "MAGIC", Grade: 3, Price: 8000, Weight: 1},
			2500: {ID: 2500, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 3, Price: 99999, Weight: 1},
		},
		Prices: map[int32]int32{driveShirt: 9000, 2401: 7000, 2402: 6000, 2403: 8000, 2500: 99999},
		NPCs: map[int32]datapack.NPC{
			npcDropper: {ID: npcDropper, Name: "Dropper", Type: "Monster", Level: 40, Drops: drop(datapack.DropKindDrop, driveScroll)},
			npcSpoiled: {ID: npcSpoiled, Name: "Spoiled", Type: "Monster", Level: 41, Drops: drop(datapack.DropKindSpoil, driveScroll)},
			npcNoSpot:  {ID: npcNoSpot, Name: "Nowhere", Type: "Monster", Level: 42, Drops: drop(datapack.DropKindDrop, driveScroll)},
			npcRing:    {ID: npcRing, Name: "Ringer", Type: "Monster", Level: 40, Drops: drop(datapack.DropKindDrop, 2209, 2205, 2206, 2207)},
		},
		Recipes: map[int32]datapack.Recipe{
			driveRecipe: {ID: driveRecipe, ScrollID: driveScroll, Level: 4, SuccessRate: 60, Dwarven: true, Product: datapack.Ingredient{ItemID: driveShirt, Count: 1}},
			// A lower level, a weapon and a scroll no monster drops: not the drive's.
			101: {ID: 101, ScrollID: 2205, Level: 5, SuccessRate: 60, Product: datapack.Ingredient{ItemID: 2401, Count: 1}},
			102: {ID: 102, ScrollID: 2206, Level: 3, SuccessRate: 60, Product: datapack.Ingredient{ItemID: 2402, Count: 1}},
			103: {ID: 103, ScrollID: 2207, Level: 4, SuccessRate: 60, Product: datapack.Ingredient{ItemID: 2500, Count: 1}},
			// Jewelry is no armor of the drive.
			105: {ID: 105, ScrollID: 2209, Level: 4, SuccessRate: 60, Product: datapack.Ingredient{ItemID: 2403, Count: 1}},
			104: {ID: 104, ScrollID: 2208, Level: 4, SuccessRate: 60, Product: datapack.Ingredient{ItemID: 2402, Count: 1}},
		},
	}
	spots := []datapack.Spot{
		{Maker: "a", Center: datapack.Point{X: 100, Y: 200}, Z: 7, Monsters: []datapack.Mob{{NPCID: npcDropper, Level: 40, Count: 3}, {NPCID: npcSpoiled, Level: 41, Count: 1}, {NPCID: npcRing, Level: 40, Count: 1}}},
		{Maker: "b", Event: "ssq", Monsters: []datapack.Mob{{NPCID: npcSpoiled, Level: 41, Count: 2}}},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig()), spots
}

// TestDriveCatalog: the drive's recipes are those at craft level 4 whose product is armor and
// whose scroll a monster of a spot drops or spoils; each source is at the server's rates, the likeliest
// first, with the spots that hold it and its share of their spawns.
func TestDriveCatalog(t *testing.T) {
	tm, spots := driveData()
	for _, tt := range []struct {
		name  string
		rates botclient.DropRates
		finds map[int32]float64
	}{
		{"stock rates", botclient.DefaultDropRates(), map[int32]float64{npcDropper: 0.01, npcSpoiled: 0.01}},
		{"the live server's", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, map[int32]float64{npcDropper: 1, npcSpoiled: 0.01}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := buildDriveCatalog(tm, spots, tt.rates)
			if len(got) != 1 || got[0].scroll != driveScroll || got[0].recipe != driveRecipe || got[0].level != 4 || got[0].worth != 9000 {
				t.Fatalf("catalog = %+v, want the shirt's recipe only", got)
			}
			if len(got[0].sources) != 2 {
				t.Fatalf("sources = %+v, want the dropper and the spoiled, the monster with no spot left out", got[0].sources)
			}
			for _, s := range got[0].sources {
				if s.Finds != tt.finds[s.NPC] {
					t.Errorf("source %d finds %v a kill, want %v", s.NPC, s.Finds, tt.finds[s.NPC])
				}
				switch s.NPC {
				case npcDropper:
					want := []botparty.OrderSpot{{Spot: "a", Share: 0.6, Center: botparty.Point{X: 100, Y: 200, Z: 7}}}
					if s.Spoil || s.Level != 40 || len(s.Spots) != 1 || s.Spots[0] != want[0] {
						t.Errorf("dropper = %+v, want a drop source at %+v", s, want)
					}
				case npcSpoiled:
					if !s.Spoil || len(s.Spots) != 2 || s.Spots[0].Share != 0.2 || s.Spots[1].Event != "ssq" || s.Spots[1].Share != 1 {
						t.Errorf("spoiled = %+v, want a spoil source on two spots", s)
					}
				}
			}
		})
	}
}

// driveRoster puts a workshop of the new brain, of Create Item 4, with book on the registry's board.
func driveRoster(r *botclient.StoreRegistry, owner int32, book ...int32) {
	var e botclient.RosterEntry
	e.SetOwner(owner)
	e.SetCreateItem(4)
	e.SetReadsDrive(true)
	e.SetBook(book)
	r.SetRoster(owner, &e)
}

// driveRosterOld puts a workshop of the present brain (it does not read the drive's board) of Create
// Item 4 with book on the registry's board.
func driveRosterOld(r *botclient.StoreRegistry, owner int32, book ...int32) {
	var e botclient.RosterEntry
	e.SetOwner(owner)
	e.SetCreateItem(4)
	e.SetBook(book)
	r.SetRoster(owner, &e)
}

func driveSource(t *testing.T) (DemandSource, *botclient.StoreRegistry) {
	t.Helper()
	tm, spots := driveData()
	stores := botclient.NewStoreRegistry([]botclient.Point{{}}, tm, 5, 150)
	return DemandSource{Stores: stores, Spots: botclient.NewSpotRegistry(spots, 1), Travel: tm}, stores
}

// TestDriveRead: the drive's recipes are the recipes fewer than two workshops know; those held or found
// count toward the two before any hunt; none for a recipe no workshop could ask for; the board published
// asks the missing workshops of each, and goes with the setting.
func TestDriveRead(t *testing.T) {
	on := botparty.Drive{Bots: 3}
	tests := []struct {
		name  string
		setup func(r *botclient.StoreRegistry)
		want  *botparty.DriveRecipe
		asks  int
	}{
		{name: "no workshop on the board"},
		{name: "none knows it", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1); driveRoster(r, 2) }, want: &botparty.DriveRecipe{}, asks: 2},
		{name: "one knows it", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1, driveRecipe); driveRoster(r, 2) }, want: &botparty.DriveRecipe{Knowers: 1}, asks: 1},
		{name: "two know it", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1, driveRecipe); driveRoster(r, 2, driveRecipe) }},
		{
			name: "two of three know it",
			setup: func(r *botclient.StoreRegistry) {
				driveRoster(r, 1, driveRecipe)
				driveRoster(r, 2, driveRecipe)
				driveRoster(r, 3)
			},
		},
		{name: "every workshop knows it", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1, driveRecipe) }},
		{
			name: "a stored scroll counts", want: &botparty.DriveRecipe{Covered: 1}, asks: 2,
			setup: func(r *botclient.StoreRegistry) {
				driveRoster(r, 1)
				driveRoster(r, 2)
				r.NoteHeld(77, []int32{driveScroll}, t0)
			},
		},
		{
			name: "a found scroll counts", want: &botparty.DriveRecipe{Covered: 1}, asks: 2,
			setup: func(r *botclient.StoreRegistry) {
				driveRoster(r, 1)
				driveRoster(r, 2)
				var w botclient.WantPiece
				w.SetItem(driveScroll)
				w.SetUnits(2)
				w.SetPrice(1000)
				r.SetWants(1, []botclient.WantPiece{w})
				if !r.ClaimWant(77, driveScroll, true, time.Hour, t0) {
					t.Fatal("the claim of the found scroll was refused")
				}
			},
		},
		{
			name: "two bots hold it", want: &botparty.DriveRecipe{Covered: 2}, asks: 2,
			setup: func(r *botclient.StoreRegistry) {
				driveRoster(r, 1)
				driveRoster(r, 2)
				r.NoteHeld(77, []int32{driveScroll}, t0)
				r.NoteHeld(78, []int32{driveScroll}, t0)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, stores := driveSource(t)
			if tt.setup != nil {
				tt.setup(stores)
			}
			var d driveState
			got := d.read(src, on, t0)
			if tt.want == nil {
				if len(got) != 0 {
					t.Fatalf("recipes = %+v, want none", got)
				}
				return
			}
			if len(got) != 1 || got[0].Scroll != driveScroll || got[0].Knowers != tt.want.Knowers || got[0].Covered != tt.want.Covered || len(got[0].Sources) != 2 {
				t.Fatalf("recipes = %+v, want the shirt's with %+v", got, tt.want)
			}
			b := stores.Drive()
			if b == nil || len(b.Asks) != 1 || b.Asks[0].Workshops != tt.asks || b.Asks[0].Scroll != driveScroll || b.Watches(npcDropper) != (got[0].Need() > 0) {
				t.Fatalf("board = %+v, want an ask of %d workshops and the dropper watched only while the recipe is short", b, tt.asks)
			}
		})
	}
}

// TestDriveReadWithdraws: the drive off, or short of a source of facts, publishes nothing and takes a
// published board back.
func TestDriveReadWithdraws(t *testing.T) {
	src, stores := driveSource(t)
	driveRoster(stores, 1)
	var d driveState
	if got := d.read(src, botparty.Drive{Bots: 2}, t0); len(got) != 1 || stores.Drive() == nil {
		t.Fatalf("recipes %v, board %v, want the drive on", got, stores.Drive())
	}
	first := stores.Drive()
	d.read(src, botparty.Drive{Bots: 2}, t0.Add(time.Second))
	if stores.Drive() != first {
		t.Fatal("an unchanged board was published again")
	}
	if got := d.read(src, botparty.Drive{}, t0.Add(2*time.Second)); got != nil || stores.Drive() != nil {
		t.Fatalf("recipes %v, board %v, want the drive off and the board withdrawn", got, stores.Drive())
	}
	if d.read(src, botparty.Drive{Bots: 2}, t0.Add(3*time.Second)); stores.Drive() == nil {
		t.Fatal("the drive turned on again publishes no board")
	}
	src.Travel = nil
	if got := d.read(src, botparty.Drive{Bots: 2}, t0.Add(4*time.Second)); got != nil || stores.Drive() != nil {
		t.Fatalf("recipes %v, board %v, want none without a travel map", got, stores.Drive())
	}
}

// TestDriveWatch: the bots report kill times against the best sources of every recipe still short of
// scrolls: a recipe covered by knowers or scrolls holds no place, and the recipes after eight covered
// or unhuntable ones are watched too.
func TestDriveWatch(t *testing.T) {
	var rs []botparty.DriveRecipe
	for i := range 12 {
		r := botparty.DriveRecipe{Scroll: int32(100 + i)}
		for j := range 5 {
			r.Sources = append(r.Sources, botparty.DriveSource{NPC: int32(1000*(i+1) + j)})
		}
		switch {
		case i < 4:
			r.Covered = botparty.DriveKnowers
		case i < 8:
			r.Knowers, r.Covered = 1, 1
		}
		rs = append(rs, r)
	}
	got := driveWatch(rs)
	var want []int32
	for i := 8; i < 12; i++ {
		for j := range driveWatchSources {
			want = append(want, int32(1000*(i+1)+j))
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("watch = %v, want the best %d sources of the four recipes still short %v", got, driveWatchSources, want)
	}
}

// TestDropShareMirrorsBotclient: the planner's copy of the server's level rule is the bot's own
// (dropShare), over every pair of levels.
func TestDropShareMirrorsBotclient(t *testing.T) {
	for top := int32(1); top <= 80; top++ {
		for mob := int32(1); mob <= 80; mob++ {
			if got, want := botparty.DropShare(top, mob), botclient.DropShareOf(int(top), int(mob)); got != want {
				t.Fatalf("DropShare(%d, %d) = %v, want %v", top, mob, got, want)
			}
		}
	}
}

// TestPartyPolicyDrive: recipe_drive sets the policy's Drive, and unset leaves it off.
func TestPartyPolicyDrive(t *testing.T) {
	n := int64(6)
	if got := (Settings{RecipeDrive: &n}).partyPolicy(botparty.DefaultPolicy()).Drive; got != (botparty.Drive{Bots: 6}) {
		t.Fatalf("Drive %+v, want 6 bots", got)
	}
	if got := (Settings{}).partyPolicy(botparty.DefaultPolicy()).Drive; got != (botparty.Drive{}) {
		t.Fatalf("Drive %+v with none set, want off", got)
	}
}

// driveOrganizer is an organizer of two level 20 fighters and a healer over the drive's example, two
// workshops on the board lacking the recipe, the drive set to bots and the bots on the new brain
// where onNew.
func driveOrganizer(t *testing.T, bots int, onNew func(preset, account string) bool) (*Organizer, []*fakeBot) {
	t.Helper()
	o, f := organizerOf(t, newClock(), botparty.PresetFarmer, botparty.PresetFarmer, botparty.PresetSupport)
	src, stores := driveSource(t)
	driveRoster(stores, 1)
	driveRoster(stores, 2)
	o.cfg.Demand, o.cfg.OnNewBrain = src, onNew
	o.cfg.Policy.Drive = botparty.Drive{Bots: bots}
	o.cfg.Policy.Demand.Parties = 0
	for i, b := range f {
		b.set(func(s *botclient.Status) {
			s.Attacks = i < 2
			if s.Attacks {
				s.OrderKills = []botclient.OrderKill{{NPC: npcDropper, Seconds: 30, Spots: []string{"a"}}}
				s.Sells = []int32{driveScroll}
			}
		})
	}
	return o, f
}

// driveHunts are the hunts the fakes were handed, by command.
func driveHunts(f []*fakeBot) []*botclient.PartyHunt {
	var out []*botclient.PartyHunt
	for _, b := range f {
		b.mu.Lock()
		for _, c := range b.cmds {
			if c.Hunt != nil {
				out = append(out, c.Hunt)
			}
		}
		b.mu.Unlock()
	}
	return out
}

// driveRun runs the organizer's passes, answering each command handed once as the brains do.
func driveRun(o *Organizer, f []*fakeBot) {
	answered := make([]int, len(f))
	for range 4 {
		o.pass()
		for i, b := range f {
			b.mu.Lock()
			n := len(b.cmds)
			var slot string
			if n > 0 {
				slot = b.cmds[n-1].String()
			}
			b.mu.Unlock()
			if n > answered[i] {
				answered[i] = n
				b.answer(nil, slot)
			}
		}
	}
}

// TestOrganizerDrive: with the drive on, the organizer forms a bot party of new-brain bots for the
// recipe two workshops lack: its lead carries the hunt of the best source with the scroll; with the
// drive off (the default), or the bots on the present brain, it forms none.
func TestOrganizerDrive(t *testing.T) {
	yes := func(string, string) bool { return true }
	tests := []struct {
		name string
		bots int
		onew func(preset, account string) bool
		want bool
	}{
		{name: "on, the new brain", bots: 3, onew: yes, want: true},
		{name: "off", bots: 0, onew: yes},
		{name: "the hook is unset: no bot is known to play the new brain", bots: 3},
		{name: "the healer plays the present brain", bots: 3, onew: func(preset, _ string) bool { return preset != botparty.PresetSupport }},
		{name: "the bots the setting leaves are fewer than a pair", bots: 1, onew: yes},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, f := driveOrganizer(t, tt.bots, tt.onew)
			driveRun(o, f)
			hunts := driveHunts(f)
			if !tt.want {
				if len(hunts) != 0 {
					t.Fatalf("hunts %+v, want none", hunts)
				}
				return
			}
			if len(hunts) != 1 || hunts[0].NPC != npcDropper || hunts[0].Spot != "a" || !slices.Equal(hunts[0].Items, []int32{driveScroll}) || hunts[0].Receiver == "" {
				t.Fatalf("hunts %+v, want the dropper's spot for the scroll", hunts)
			}
		})
	}
}
