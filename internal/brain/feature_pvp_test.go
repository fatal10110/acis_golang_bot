package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// pvpRig is a brain of the combat and pvp features, a bot of the PvP policy
// policy at the origin, with the arms the spec driver steps.
func pvpRig(t *testing.T, policy botclient.PvPPolicy, fs ...botclient.Feature) *arms {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona.BlacklistFor = time.Minute
	cfg.Persona.PvP = policy
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	var table []featureEntry
	for _, e := range features() {
		if e.place == "combat" || e.place == "pvp" {
			table = append(table, e)
		}
	}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	r.b.Start(t0)
	return &arms{r: r, now: t0}
}

// feed plays events through the kernel's lists as one batch received at now.
func (a *arms) feed(t *testing.T, now time.Time, evs ...botclient.Event) {
	t.Helper()
	if err := a.r.b.queueArm(evs, now); err != nil {
		t.Fatalf("the brain ended: %v", err)
	}
}

// TestPvPEntry holds the entry to its form: the feature PvPGuards at the place
// pvp with the tags pvp and guard; on, the world model is read by the layers above through
// peek and combat's facts are set; off, none of them is.
func TestPvPEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "pvp" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeaturePvPGuards || entry.wire == nil || !slices.Equal(entry.tags, []string{"pvp", "guard"}) {
		t.Fatalf("the table holds %+v for pvp, want the PvPGuards feature with a wire and the tags pvp, guard", entry)
	}
	on := pvpRig(t, botclient.PvPPolicy{}, botclient.FeatureCombat, botclient.FeaturePvPGuards).r.b
	if peek[*pvp.Pvp](on, "pvp") == nil {
		t.Fatal("the persona names pvp and the brain holds none")
	}
	h := peek[*combat.Combat](on, "combat").Hooks()
	for name, set := range map[string]bool{
		"Duel": h.Duel != nil, "Fight": h.Fight != nil, "StandIn": h.StandIn != nil, "MoveOK": h.MoveOK != nil,
		"SameArena": h.SameArena != nil, "CastInRange": h.CastInRange != nil, "StepHeld": h.StepHeld != nil,
		"LongCastHeld": h.LongCastHeld != nil, "Archetype": h.Archetype != nil, "SupportAllowed": h.SupportAllowed != nil,
		"PoleHeld": h.PoleHeld != nil, "PoleReposition": h.PoleReposition != nil,
		"PvPFoe": h.PvPFoe != nil, "FirstSummon": h.FirstSummon != nil, "PkFightBack": h.PkFightBack != nil,
		"PvPCast": h.PvPCast != nil, "SelectPending": h.SelectPending != nil, "SwingHeld": h.SwingHeld != nil,
		"MeleeInRange": h.MeleeInRange != nil, "KarmaLine": h.KarmaLine != nil,
	} {
		if !set {
			t.Errorf("combat's %s is not set by pvp", name)
		}
	}
	// What the modes own is not set here.
	if h.Peels != nil || h.SiegeAlly != nil || h.SameField != nil {
		t.Error("pvp sets a hook of the modes")
	}
	own := peek[*pvp.Pvp](on, "pvp").Hooks()
	for name, set := range map[string]bool{
		"PkVictim": own.PkVictim != nil, "PkAllowed": own.PkAllowed != nil, "SummonPays": own.SummonPays != nil,
		"FirstSummon": own.FirstSummon != nil, "PetHealSeen": own.PetHealSeen != nil, "RootCast": own.RootCast != nil,
		"RootSeen": own.RootSeen != nil, "RootResisted": own.RootResisted != nil, "GuardClicked": own.GuardClicked != nil,
		"InterruptEnded": own.InterruptEnded != nil, "DuelDecided": own.DuelDecided != nil, "DamageHeld": own.DamageHeld != nil,
		"DuelGround": own.DuelGround != nil, "DuelHeld": own.DuelHeld != nil, "DuelGroundStop": own.DuelGroundStop != nil,
		"GearSeen": own.GearSeen != nil, "Event": own.Event != nil,
	} {
		if !set {
			t.Errorf("pvp's own hook %s is not set by its wire", name)
		}
	}
	if own.InOlympiad != nil || own.SameField != nil || own.PartyStrike != nil || own.FieldHolds != nil || own.FieldSeen != nil || own.DuelRefused != nil || own.BuffedAt != nil {
		t.Error("pvp's wire sets a hook of a mode")
	}

	off := pvpRig(t, botclient.PvPPolicy{}, botclient.FeatureCombat).r.b
	if peek[*pvp.Pvp](off, "pvp") != nil {
		t.Error("a brain whose set lacks pvp holds one")
	}
	if h := peek[*combat.Combat](off, "combat").Hooks(); h.Fight != nil || h.Duel != nil || h.StandIn != nil {
		t.Error("combat's facts are set with pvp off")
	}
}

// TestPvPFightRule: combat's MayFight asks pvp's rule: a flagged clan mate is
// refused, which combat's fallback does not know, and the duel's facts are the
// duel's.
func TestPvPFightRule(t *testing.T) {
	const foe = int32(0x10000002)
	a := pvpRig(t, botclient.PvPPolicy{FightFlagged: true}, botclient.FeatureCombat, botclient.FeaturePvPGuards)
	b := a.r.b
	c := peek[*combat.Combat](b, "combat")
	b.world.Clan.ID = 7
	a.feed(t, t0, botclient.CharInfo{ObjectID: foe, Name: "Foe", ClanID: 8, PvPFlag: 1, Pos: botclient.Point{X: 30}})
	if !c.MayFight(foe, t0) {
		t.Fatal("a flagged player of another clan is not fought")
	}
	a.feed(t, t0, botclient.CharInfo{ObjectID: foe, Name: "Foe", ClanID: 7, PvPFlag: 1, Pos: botclient.Point{X: 30}})
	if c.MayFight(foe, t0) {
		t.Error("a flagged clan mate is fought: combat answered by its fallback")
	}
	if d := c.Hooks().Duel(); d.Active {
		t.Errorf("the duel is %+v before one", d)
	}
}

// TestPvPReactionAndDuel: a duel's challenge is a PvP event: the record's PvPAt
// moves the reaction up within the reaction delay, and the duel's state is the
// one combat reads, at the clock's now.
func TestPvPReactionAndDuel(t *testing.T) {
	a := pvpRig(t, botclient.PvPPolicy{}, botclient.FeatureCombat, botclient.FeaturePvPGuards)
	b := a.r.b
	p := peek[*pvp.Pvp](b, "pvp")
	c := peek[*combat.Combat](b, "combat")
	b.reactAt = time.Time{}
	a.feed(t, t0, botclient.ExDuelAskStart{Requester: "Foe"})
	if b.reactAt.IsZero() || b.reactAt.Before(t0.Add(200*time.Millisecond)) || b.reactAt.After(t0.Add(600*time.Millisecond)) {
		t.Errorf("the reaction to a challenge is armed at %v, want %v to %v", b.reactAt, t0.Add(200*time.Millisecond), t0.Add(600*time.Millisecond))
	}
	if p.Duel(t0).Phase != pvp.DuelAsked {
		t.Errorf("duel %+v after a challenge, want asked", p.Duel(t0))
	}
	a.feed(t, t0, botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{"Foe"}})
	if d := c.Hooks().Duel(); !d.Active || d.Foe != 0 {
		t.Errorf("combat sees the duel as %+v in the countdown, want active with no foe", d)
	}
	// A stale duel is gone at the clock's now, not only at the next event.
	a.r.clock.Advance(10 * time.Minute)
	if d := c.Hooks().Duel(); d.Active {
		t.Errorf("combat sees the stale duel as %+v", d)
	}
}

// TestPvPGuardsWiring: the entry's second third sets the kernel's slots (the edge
// wake, the interrupts due at the top of a wake), the walker's karma area, and the
// hooks of the features below it that read pvp (outcome's summon owner, status'
// PvP view, spots' failed walk with its karma lift); a pvp that is off sets none.
func TestPvPGuardsWiring(t *testing.T) {
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1<<botclient.FeatureCombat | 1<<botclient.FeaturePvPGuards | 1<<botclient.FeatureSpots
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	var table []featureEntry
	for _, e := range features() {
		switch e.place {
		case "combat", "pvp", "spots", "outcome", "status":
			table = append(table, e)
		}
	}
	b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, layered(table))
	if b.edge == nil || len(b.wakeFirst) != 1 {
		t.Errorf("edge set %v, %d wake-first calls, want the edge wake and the interrupts due", b.edge != nil, len(b.wakeFirst))
	}
	if b.walkHooks().KarmaArea == nil {
		t.Error("the walker's karma area is not set")
	}
	if peek[*outcome.Outcome](b, "outcome").Hooks().SummonOwner == nil || peek[*status.Status](b, "status").Hooks().PvP == nil {
		t.Error("outcome's summon owner or status' PvP view is not set")
	}
	sp, p := peek[*spots.Spots](b, "spots"), peek[*pvp.Pvp](b, "pvp")
	if sp.Hooks().KarmaWalkFailed == nil || p.Hooks().KarmaLifted == nil {
		t.Error("the spots' failed walk and the karma lift are not wired")
	}
}

// TestPvPGroundWiring: the entry's last third sets the hooks of the duel ground
// and of the mix table, keeps the mix table only while PvPPolicy.GearWeight is
// above 0, and hands pvp the supply meter the CP stock reads: with it the stock
// asks for what it lacks, without it (usemeter not built) for nothing.
func TestPvPGroundWiring(t *testing.T) {
	build := func(weight float64, places ...string) *pvp.Pvp {
		var cfg botclient.BrainConfig
		cfg.Persona.Features = 1<<botclient.FeatureCombat | 1<<botclient.FeaturePvPGuards
		cfg.Persona.PvP = botclient.PvPPolicy{GearWeight: weight, CPStock: 10}
		cfg.Persona.Supply = botclient.SupplyPolicy{BuyLoad: 45, Refill: 25}
		w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
		var table []featureEntry
		for _, e := range features() {
			if e.place == "combat" || e.place == "pvp" || slices.Contains(places, e.place) {
				table = append(table, e)
			}
		}
		b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, layered(table))
		b.Start(t0)
		return peek[*pvp.Pvp](b, "pvp")
	}
	p := build(0.5, "usemeter", "outcome")
	h := p.Hooks()
	if h.DuelGround == nil || h.DuelHeld == nil || h.DuelGroundStop == nil || h.GearSeen == nil || h.Event == nil {
		t.Error("the duel ground's or the mix table's hook is not set")
	}
	if got := p.CPShort(); got != 10 {
		t.Errorf("CPShort with the supply meter = %d, want the stock, 10", got)
	}
	if got := build(0.5).CPShort(); got != 0 {
		t.Errorf("CPShort without the supply meter = %d, want none", got)
	}

	// The event hook keeps the table's clock only while PvP value has a weight:
	// a player seen at t0 ages out at an event two hours on only then.
	foe := botclient.CharInfo{ObjectID: 0x1001, Name: "Wolf", ClassID: 1}
	for weight, ages := range map[float64]bool{0.5: true, 0: false} {
		q := build(weight, "usemeter", "outcome")
		q.Hooks().GearSeen(foe, charmodel.Row{ID: "WA"}, t0)
		before := q.MixVersion()
		q.Hooks().Event(botclient.DeleteObject{}, t0.Add(2*time.Hour))
		if aged := q.MixVersion() != before; aged != ages {
			t.Errorf("GearWeight %v: the player aged out = %v, want %v", weight, aged, ages)
		}
	}
}
