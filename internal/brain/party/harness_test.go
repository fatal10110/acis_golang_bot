package party

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

// The cast: the bot, the members of its parties and the players. Talbot's id is
// below Zed's, which the handover's order reads.
const (
	selfID   = int32(0x10000001)
	abelID   = int32(0x100000b1)
	bethID   = int32(0x100000b2)
	coleID   = int32(0x100000b3)
	mateID   = int32(0x100000b4)
	talbotID = int32(0x30000203)
	zedID    = int32(0x30000205)
)

var names = map[int32]string{
	abelID: "Abel", bethID: "Beth", coleID: "Cole", mateID: "Mate", talbotID: "Talbot", zedID: "Zed", selfID: "Bot",
}

// byTurn is the loot rule every invitation of a lead bot carries (D27).
const byTurn = int32(wireconst.LootByTurn)

// leadSlot is a lead slot listing members, joinSlot a join slot naming its leader
// first.
func leadSlot(members string) Command { return Command{Kind: botclient.CommandLead, Arg: members} }
func joinSlot(names string) Command   { return Command{Kind: botclient.CommandJoin, Arg: names} }

// rig is a party as the kernel builds it over a real orders (which carries the
// withdrawal and the reply), spots and death: a world at t0 with the bot at the
// origin, the panel's link, the pacer and the reaction as counters.
type rig struct {
	t      testing.TB
	w      *botclient.World
	cfg    *botclient.BrainConfig
	o      *orders.Orders
	spots  *spots.Spots
	death  *death.Death
	p      *Party
	reg    *botclient.SpotRegistry
	allow  bool
	reacts int
}

// newRig is a party for a persona that has no party hook and the default lead
// policy. A test sets the persona, then calls build.
func newRig(t testing.TB) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona()}
	cfg.AttachLink()
	cfg.SetChat(botclient.NewChatLog())
	cfg.PartyClaims = botclient.NewPartyClaims()
	r := &rig{t: t, w: w, cfg: cfg, allow: true}
	r.reg = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "near", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 1, MaxLevel: 80, MaximumNPCs: 9},
	}, 1)
	cfg.Spots = r.reg
	r.spots = spots.New(spots.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	r.death = death.New(death.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	r.o = orders.New(orders.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Allow: func(botclient.Action, time.Time) bool { return r.allow }})
	r.p = New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Orders: r.o, Spots: r.spots, Death: r.death,
		Allow: func(botclient.Action, time.Time) bool { return r.allow },
		React: func(time.Time) { r.reacts++ },
	})
	return r
}

// slot sets c as the panel's slot, as the orders' SetSlot hook does.
func (r *rig) slot(c Command) {
	r.t.Helper()
	r.p.SetSlot(c)
}

// window is the PartySmallWindowAll of the party leader leads with the members
// rows (the bot itself is no row).
func window(leader int32, ids ...int32) botclient.PartySmallWindowAll {
	e := botclient.PartySmallWindowAll{LeaderID: leader, Loot: byTurn}
	for _, id := range ids {
		e.Members = append(e.Members, botclient.PartyMember{ObjectID: id, Name: names[id], HP: 100, MaxHP: 100})
	}
	return e
}

// feed runs ev through the handlers in the kernel's order: the party's early
// handler, the world, then the handlers after it.
func (r *rig) feed(ev botclient.Event, now time.Time) {
	r.t.Helper()
	wasIn := r.w.Party.In()
	r.p.LeadEvent(ev, now)
	r.w.Apply(ev, now)
	r.p.SlotEvent(ev, now)
	r.p.SpotJoin(ev, wasIn)
}

// feedAll runs each event at now.
func (r *rig) feedAll(now time.Time, evs ...botclient.Event) {
	r.t.Helper()
	for _, ev := range evs {
		r.feed(ev, now)
	}
}

// rule is the rule "party" at t0+d.
func (r *rig) rule(d time.Duration) (botclient.Action, bool) {
	r.t.Helper()
	return r.p.Rule(at(d))
}

// invitedAt runs rule "party" at each offset and returns the names invited, in
// order; it fails on a frame that is no invitation by turn.
func (r *rig) invitedAt(ds ...time.Duration) []string {
	r.t.Helper()
	var got []string
	for _, d := range ds {
		a, ok := r.rule(d)
		if !ok {
			continue
		}
		i := slices.IndexFunc([]string{"Abel", "Beth", "Cole", "Mate", "Talbot"}, func(n string) bool {
			return a.Kind() == botclient.ActInviteParty && bytes.Equal(a.Payload(), botwire.EncodeRequestJoinParty(n, byTurn))
		})
		if i < 0 {
			r.t.Fatalf("at %v: frame %v % x, want an invitation by turn", d, a.Kind(), a.Payload())
		}
		got = append(got, []string{"Abel", "Beth", "Cole", "Mate", "Talbot"}[i])
	}
	return got
}

// wantInvited fails unless the rule invites want, in order, at the offsets.
func (r *rig) wantInvited(when string, want []string, ds ...time.Duration) {
	r.t.Helper()
	if got := r.invitedAt(ds...); !slices.Equal(got, want) {
		r.t.Fatalf("%s: invited %q, want %q", when, got, want)
	}
}

// added is the answer that joins who to the bot's party: JoinParty, then the
// window add.
func added(id int32) []botclient.Event {
	return []botclient.Event{
		botclient.JoinParty{Response: 1},
		botclient.PartySmallWindowAdd{LeaderID: selfID, Loot: byTurn, Member: botclient.PartyMember{ObjectID: id, Name: names[id]}},
	}
}

// isFrame reports whether a is a frame of kind with payload.
func isFrame(a botclient.Action, kind botclient.ActionKind, payload []byte) bool {
	return a.Kind() == kind && bytes.Equal(a.Payload(), payload)
}
