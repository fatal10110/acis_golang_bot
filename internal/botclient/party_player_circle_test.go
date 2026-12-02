package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Tests of a player's party member at its town's edge (#974): the town is
// its zone where the zone reaches past storeTownRadius, and a town errand
// it started keeps its town while its walk crosses the edge.

// gludio is world point (x, y) of Gludio moved onto the test ground
// (walkOn: open flat ground at height 0 east and south of the origin):
// distances and the zone's shape are kept.
func gludio(x, y int32) Point { return Point{X: x + 17000, Y: y - 122700} }

// gludioPoint is Gludio's gatekeeper, the travel map's town point.
var gludioPoint = gludio(-12736, 122816)

// gludioZone is Gludio Castle Town of zones/TownZone.xml (townId 7), moved
// as gludio moves a point.
var gludioZone = func() datapack.Zone {
	nodes := [][2]int32{
		{-14960, 121148},
		{-14875, 121120},
		{-14717, 121106},
		{-14394, 121109},
		{-14242, 121104},
		{-12659, 121098},
		{-12025, 121767},
		{-12024, 123944},
		{-12277, 124668},
		{-12648, 125573},
		{-12879, 126199},
		{-13855, 126470},
		{-14484, 126463},
		{-15236, 126178},
		{-16126, 125356},
		{-16531, 124493},
		{-16537, 123850},
		{-16492, 123330},
		{-16194, 123160},
		{-16057, 123101},
		{-15327, 122741},
		{-14958, 121150},
	}
	z := datapack.Zone{MinZ: -3200, MaxZ: -2900, TownID: 7, CastleID: 1, Peaceful: true}
	for _, n := range nodes {
		p := gludio(n[0], n[1])
		z.X, z.Y = append(z.X, p.X), append(z.Y, p.Y)
	}
	return z
}()

var (
	// gludioLeader stands in Gludio's west part, about 2,950 from its
	// point; gludioSelf beside it, inside the circle.
	gludioLeader = gludio(-15400, 124100)
	gludioSelf   = gludio(-15300, 124100)
	// gludioGrocer is a merchant spawn in the west part, about 3,900 from
	// the point: past the circle, inside the zone.
	gludioGrocer = gludio(-16350, 124300)
)

// gludioMember is a member of Leader's party (a player's) beside its leader
// in Gludio, low on potions with the grocer 30004 (newShopBrain) spawned at
// gludioGrocer; zoned loads Gludio's town zone into the travel map.
func gludioMember(t *testing.T, zoned bool) *Brain {
	t.Helper()
	b := newShopBrain(t, adenaStack(5000), potionsOf(2))
	m := b.cfg.Travel
	m.gatekeepers, b.towns = []gatekeeper{{npcID: townGK, at: gludioPoint}}, nil
	m.spawns = map[int32][]Point{30004: {gludioGrocer}}
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
	if zoned {
		m.zones.Towns = []datapack.Zone{gludioZone}
	}
	b.world.Self.move = stopAt(gludioSelf)
	joinMember(t, b, Command{}, memberParty, gludioLeader)
	if !b.playerLed() {
		t.Fatal("want a member of a player's party")
	}
	return b
}

// shopFollowFlips counts the turns a rule sequence passes between "shop"
// and "follow".
func shopFollowFlips(rules []string) int {
	flips, last := 0, ""
	for _, r := range rules {
		if r != "shop" && r != "follow" {
			continue
		}
		if last != "" && r != last {
			flips++
		}
		last = r
	}
	return flips
}

// TestPlayerPartyTownEdge is #974's acceptance: a member of a player's
// party, its leader in Gludio 2,900 from the town point, a shop errand due
// to a Gludio merchant 3,900 from it, walks a lap that leaves the town by
// its west gate and comes back by its south gate (a route round the
// buildings, #894). With the town zone it walks to the merchant the whole
// way, and in reach, talks to it; with the circle alone (no zone loaded) the
// merchant is past its town's edge and it follows. It never alternates
// "shop" and "follow" more than once.
func TestPlayerPartyTownEdge(t *testing.T) {
	if d := dist2D(gludioLeader, gludioPoint); d < 2900 || d > storeTownRadius {
		t.Fatalf("leader %.0f from the town point, want 2,900 to 3,000", d)
	}
	if d := dist2D(gludioGrocer, gludioPoint); d < 3900 || d > 4000 {
		t.Fatalf("merchant %.0f from the town point, want 3,900", d)
	}
	// The lap the live bots ran: out past the circle, the west gate, round
	// the outside to the south gate, back inside the circle.
	lap := []Point{
		gludioSelf,
		gludio(-15800, 124200), // past the circle, in the zone
		gludio(-16700, 124330), // out by the west gate
		gludio(-16400, 125700), // round the outside
		gludio(-14336, 126600), // the south gate
		gludio(-14450, 125600), // in the zone, past the circle
		gludio(-14460, 125240), // inside the circle
		gludio(-15500, 124300),
	}
	tests := []struct {
		name  string
		zoned bool
		// want is the rule every step of the lap runs.
		want string
	}{
		{name: "town zone: the errand runs", zoned: true, want: "shop"},
		{name: "circle alone: it follows", want: "follow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := gludioMember(t, tt.zoned)
			var rules []string
			for i, p := range lap {
				now := at(time.Duration(i+1) * 5 * time.Second)
				// The lap's route is the server's walk round the buildings,
				// not the test ground's straight line: each step plans afresh
				// from where the lap put the bot.
				b.world.Self.move = stopAt(p)
				b.walk = newWalker(testNav(t))
				rule, a := decideSend(t, b, now)
				rules = append(rules, rule)
				if rule != tt.want {
					t.Fatalf("step %d at %v: rule %q kind %d, want %q (rules %v)", i, p, rule, a.kind, tt.want, rules)
				}
			}
			if n := shopFollowFlips(rules); n > 1 {
				t.Fatalf("rules %v flip %d times, want at most one", rules, n)
			}
			if !tt.zoned {
				return
			}
			// In reach: it talks to the merchant.
			now := at(time.Minute)
			b.world.Self.move = stopAt(gludio(-16250, 124300))
			handleAt(t, b, now, NPCInfo{ObjectID: merchantObj, NPCID: 30004, Pos: gludioGrocer})
			if rule, a := decideSend(t, b, now.Add(time.Second)); rule != "shop" || a.kind != actSelect {
				t.Fatalf("at the merchant: rule %q kind %d, want shop selecting it", rule, a.kind)
			}
		})
	}
}

// TestPlayerPartyErrandTown checks the town a member holds to on a town
// errand (homeTown, #974), with the circle alone: started in its leader's
// town, the errand keeps the leash when the bot's walk leaves the town's
// edge, and the town's NPCs walkable; its leader leaving the town leaves it
// (the errand drops, rule "follow" takes it); with no errand running, past
// the edge it is out of town as before.
func TestPlayerPartyErrandTown(t *testing.T) {
	out := gludio(-16700, 124330) // the west gate, past the circle
	tests := []struct {
		name   string
		errand bool
		lead   Point
		want   townLeash
	}{
		{name: "errand, leader in town: town held", errand: true, lead: gludioLeader, want: leashTown},
		{name: "errand, leader gone: left", errand: true, lead: gludio(-9000, 124000), want: leashLeft},
		{name: "no errand: out of town", lead: gludioLeader, want: leashNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := gludioMember(t, false)
			now := at(5 * time.Second)
			if tt.errand {
				b.shop.v = npcVisit{npcID: 30004, at: gludio(-15000, 124000)}
			}
			// The tick ahead of the rules in town holds the errand's town.
			b.playerTownTick(now)
			now = now.Add(time.Second)
			b.world.Self.move = stopAt(out)
			handleAt(t, b, now, CharInfo{ObjectID: slotLeaderID, Name: "Leader", Pos: tt.lead, RunSpeed: 100, WalkSpeed: 50, Running: true})
			if got := b.townLeash(now); got != tt.want {
				t.Fatalf("leash past the edge = %d, want %d", got, tt.want)
			}
			if walk := b.spawnWalk(now); walk(gludioLeader) != (tt.want == leashTown) {
				t.Fatalf("walk to the town's spawn = %v, want %v", !walk(gludioLeader), tt.want == leashTown)
			}
			if tt.want != leashLeft {
				return
			}
			if rule, a := decideSend(t, b, now.Add(time.Second)); rule != "follow" || b.shop.v.active() {
				t.Fatalf("leader gone: rule %q kind %d visit %+v, want follow, the errand dropped", rule, a.kind, b.shop.v)
			}
		})
	}
}
