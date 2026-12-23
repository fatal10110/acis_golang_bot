package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/townhops"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestCall: why the preset holds the bot out of its farming phase, in the order of
// the present partyCall.
func TestCall(t *testing.T) {
	huntFoe := int32(0x30000300)
	tests := []struct {
		name  string
		setup func(r *rig)
		want  string
	}{
		{"farming", func(*rig) {}, ""},
		{"a store left open", func(r *rig) { r.w.Self.StoreType = 1 }, "store"},
		{"a store opening", func(r *rig) { r.p.Hooks().StoreOpen = func() bool { return true } }, "store"},
		{"a workshop's town spell", func(r *rig) { r.p.Hooks().WorkshopCall = func(time.Time) bool { return true } }, "town spell"},
		{"an arena trip", func(r *rig) { r.p.Hooks().ArenaTrip = func() bool { return true } }, "arena"},
		{"store before arena", func(r *rig) {
			r.w.Self.StoreType = 1
			r.p.Hooks().ArenaTrip = func() bool { return true }
		}, "store"},
		{"a hunt, its foe the target", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.w.Target = huntFoe
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, 0 }
		}, "hunt"},
		{"a hunt, its foe attacked", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, huntFoe }
		}, "hunt"},
		{"a hunt, its foe out of sight", func(r *rig) {
			r.w.Target = huntFoe
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, huntFoe }
		}, ""},
		{"a hunt, its foe dead", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.w.Object(huntFoe).Dead = true
			r.w.Target = huntFoe
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, 0 }
		}, ""},
		{"a hunt with another target", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, 0 }
		}, ""},
		{"nobody hunted", func(r *rig) { r.p.Hooks().Hunted = func() (int32, int32) { return 0, 0 } }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.setup(r)
			if got := r.p.Call(at(time.Second)); got != tt.want {
				t.Errorf("Call = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestCarryTripOff: without a trip under way, a leader of bots carrying nobody and a
// bot in no party carry no trip; the trip's own state is trip's.
func TestCarryTripOff(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel"))
	r.w.Apply(window(selfID, abelID), t0)
	if r.p.CarryTrip() {
		t.Error("a leader with no trip carries one")
	}
}

// TestCallDuel: a duel in any phase holds the bot out of its farming phase, a bot with
// no pvp never is in one.
func TestCallDuel(t *testing.T) {
	r := newRig(t)
	pv := pvp.New(pvp.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	p := New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Pvp: pv})
	if got := p.Call(at(time.Second)); got != "" {
		t.Fatalf("Call = %q before a duel, want none", got)
	}
	for _, ev := range []botclient.Event{botclient.ExDuelReady{}, botclient.ExDuelStart{}} {
		r.w.Apply(ev, at(2*time.Second))
		pv.Keep(ev, at(2*time.Second))
	}
	if pv.Duel(at(2*time.Second)).Phase == pvp.DuelIdle {
		t.Fatal("the duel did not start")
	}
	if got := p.Call(at(2 * time.Second)); got != "duel" {
		t.Errorf("Call = %q in a duel, want duel", got)
	}
}

// travelMap is a travel map with one gatekeeper near the origin: the trip's gate.
func travelMap() *botclient.TravelMap {
	const keeper = int32(30006)
	dp := &datapack.Datapack{
		NPCs: map[int32]datapack.NPC{keeper: {ID: keeper, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: keeper, Positions: []datapack.Position{{X: 2000}}},
		}}}},
		Teleports: travel.TeleportTable{
			int(keeper): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 100, Location: location.Location{X: 60000}}},
		},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// TestCarryTrip: the leader of a bot party carrying a stranded member on its own
// gatekeeper trip carries a trip; each other bot does not (the present
// TestStatusCarryTrip's carry rows).
func TestCarryTrip(t *testing.T) {
	dest := trip.Destination{}
	tests := []struct {
		name  string
		slot  Command
		win   botclient.PartySmallWindowAll
		carry bool
		begin func(*trip.Trip)
		want  bool
	}{
		{"own trip, carrying a stranded member", leadSlot("Abel"), window(selfID, abelID), true, func(tr *trip.Trip) { tr.Begin(0, dest) }, true},
		{"own trip, carrying nobody", leadSlot("Abel"), window(selfID, abelID), false, func(tr *trip.Trip) { tr.Begin(0, dest) }, false},
		{"a follow trip", leadSlot("Abel"), window(selfID, abelID), true, func(tr *trip.Trip) { tr.BeginFollow(0, dest) }, false},
		{"no trip", leadSlot("Abel"), window(selfID, abelID), true, func(*trip.Trip) {}, false},
		{"not the leader", leadSlot("Abel"), window(abelID, abelID), true, func(tr *trip.Trip) { tr.Begin(0, dest) }, false},
		{"leads a join slot's party", joinSlot("Abel Mate"), window(selfID, abelID), true, func(tr *trip.Trip) { tr.Begin(0, dest) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.cfg.Travel = travelMap()
			tr := trip.New(trip.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
			r.p = New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Orders: r.o, Spots: r.spots, Death: r.death, Trip: tr})
			r.slot(tt.slot)
			r.w.Apply(tt.win, t0)
			if tt.carry {
				r.cfg.PartyClaims.Carry("Abel", true, 0)
			}
			tt.begin(tr)
			if got := r.p.CarryTrip(); got != tt.want {
				t.Errorf("CarryTrip = %v, want %v (trip active %v, follow %v)", got, tt.want, tr.Active(), tr.Follow())
			}
		})
	}
}

// TestCallTownSpell: a rotating town bot in its town spell is called out of its
// farming phase, one that does not rotate is not.
func TestCallTownSpell(t *testing.T) {
	for _, tt := range []struct {
		name string
		stay time.Duration
		want string
	}{
		{"rotating, in its town spell", time.Hour, "town spell"},
		{"never rotates", 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.cfg.Persona.Town = botclient.TownPolicy{HopMin: time.Hour, HopMax: time.Hour, StayMin: tt.stay, StayMax: tt.stay, FarmMin: time.Hour, FarmMax: time.Hour}
			th := townhops.New(townhops.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
			r.p = New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Orders: r.o, TownHops: th})
			if got := r.p.Call(at(time.Second)); got != tt.want {
				t.Errorf("Call = %q, want %q", got, tt.want)
			}
		})
	}
}
