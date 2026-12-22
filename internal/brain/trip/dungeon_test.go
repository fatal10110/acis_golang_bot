package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const dungeonKeeper = int32(31114)

// dungeonRig is the bot at the origin on a travel map of one Seven Signs
// dungeon gatekeeper, alias at x 2000, taking it across the wall to travelDest,
// and the spot that fits it there; member makes the bot a Seven Signs member.
func dungeonRig(t *testing.T, alias string, member bool) *rig {
	t.Helper()
	r := newPlanRig(t, 0, nil, farmSpotAt("far", travelFar, 0, 18, 21, 9))
	r.cfg.Travel = mapWithDungeons(nil, []dungeon{{npc: dungeonKeeper, alias: alias, at: Point{X: 2000}, to: Point{X: travelDest}}})
	if member {
		r.p.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"Bot"}, MaxMembers: 1}
	}
	return r
}

// TestTripDungeonGates holds the gate of the trip search on a dungeon
// gatekeeper: only a Seven Signs member takes one, its way out always and its
// way in while the membership opens its seal.
func TestTripDungeonGates(t *testing.T) {
	enters := func(v bool) func(botclient.Seal, time.Time) bool {
		return func(botclient.Seal, time.Time) bool { return v }
	}
	tests := []struct {
		name   string
		alias  string
		member bool
		signs  func(botclient.Seal, time.Time) bool
		want   bool
	}{
		{name: "a member enters while its seal opens", alias: "enter_catacomb1", member: true, signs: enters(true), want: true},
		{name: "a member with no seal answer stays out", alias: "enter_catacomb1", member: true},
		{name: "a member whose seal is closed stays out", alias: "enter_catacomb1", member: true, signs: enters(false)},
		{name: "a non-member never enters", alias: "enter_catacomb1", signs: enters(true)},
		{name: "a member takes the way out", alias: "exit_catacomb1", member: true, want: true},
		{name: "a non-member takes no way out", alias: "exit_catacomb1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := dungeonRig(t, tt.alias, tt.member)
			tr := r.take()
			var seal botclient.Seal
			if tt.signs != nil {
				tr.Hooks().SignsEnters = func(s botclient.Seal, now time.Time) bool { seal = s; return tt.signs(s, now) }
			}
			tr.PlanTrip(r.here(), at(time.Second), false)
			if tr.Active() != tt.want {
				t.Fatalf("trip active %v, want %v", tr.Active(), tt.want)
			}
			if tt.want && tr.Dest().Cmd() == "" || tt.signs != nil && tt.member && seal != botclient.SealGnosis {
				t.Errorf("destination cmd %q, seal asked %v, want the link of the catacomb's seal", tr.Dest().Cmd(), seal)
			}
		})
	}
}

// dungeonPage is the dungeon gatekeeper's first page: the teleport link and a
// quest link.
func dungeonPage(link string) []string {
	return []string{"npc_" + itoa(keeper) + "_" + link, "npc_" + itoa(keeper) + "_Quest"}
}

// beginDungeon starts the trip of the dungeon gatekeeper in sight and takes it
// to the page, as walkToLink does for a standard gatekeeper.
func beginDungeon(t *testing.T, r *rig, page []string) *Trip {
	t.Helper()
	tr := r.take()
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 1900}}, t0)
	r.w.Apply(botclient.NPCInfo{ObjectID: keeper, NPCID: dungeonKeeper, Pos: Point{X: 2000}}, t0)
	tr.Begin(0, r.cfg.Travel.Gate(0).Dests()[0])
	now := at(time.Second)
	a, ok := tr.Rule(now)
	if !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("first frame = %v %v, want the select click", a.Kind(), ok)
	}
	send(tr, a, now)
	r.w.Apply(botclient.MyTargetSelected{ObjectID: keeper}, now)
	a, ok = tr.Rule(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("second frame = %v %v, want the talk click", a.Kind(), ok)
	}
	send(tr, a, at(2*time.Second))
	r.page(at(3*time.Second), page...)
	tr.Page(botclient.NpcHtmlMessage{ObjectID: keeper}, at(3*time.Second))
	return tr
}

// TestTripDungeonPage holds the dungeon gatekeeper's first page: it links the
// teleport itself, so the trip sends that link with no list between, and the
// gatekeeper that turns the bot away is reported with its seal.
func TestTripDungeonPage(t *testing.T) {
	r := dungeonRig(t, "enter_catacomb1", true)
	var refused []botclient.Seal
	r.take().Hooks().SignsRefused = func(s botclient.Seal, _ time.Time) { refused = append(refused, s) }
	tr := beginDungeon(t, r, dungeonPage("cata"))
	a, ok := tr.Rule(at(4 * time.Second))
	if !ok || !isBypass(a, "npc_"+itoa(keeper)+"_cata") {
		t.Fatalf("frame = %v %v, want the page's cata link", a.Kind(), ok)
	}
	send(tr, a, at(4*time.Second))
	if !tr.Gone() {
		t.Fatal("the link did not start the wait for the teleport")
	}
	if _, ok := tr.Rule(at(4*time.Second + DepartTimeout)); ok || tr.Active() {
		t.Errorf("a refused dungeon trip stays: active %v", tr.Active())
	}
	if len(refused) != 1 || refused[0] != botclient.SealGnosis {
		t.Errorf("SignsRefused = %v, want one call with the catacomb's seal", refused)
	}
	if !tr.Shunned(0, at(5*time.Minute)) {
		t.Error("the refusing dungeon gatekeeper is not shunned")
	}
}

// TestTripDungeonPageWithoutItsLink holds a dungeon gatekeeper's page with no
// teleport link: the trip ends and the gatekeeper is left alone for a day.
func TestTripDungeonPageWithoutItsLink(t *testing.T) {
	r := dungeonRig(t, "enter_catacomb1", true)
	tr := beginDungeon(t, r, []string{"npc_" + itoa(keeper) + "_Quest"})
	if tr.Active() {
		t.Fatal("a page with no cata link left the trip on")
	}
	if !tr.Shunned(0, at(23*time.Hour)) || tr.Shunned(0, at(25*time.Hour)) {
		t.Error("the gatekeeper is not shunned for a day")
	}
}
