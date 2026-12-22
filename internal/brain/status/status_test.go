package status

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestStartPublishesOnline holds the session's first snapshot: it is taken at
// once, whatever the board's last was, shows the bot online and carries what
// the world holds.
func TestStartPublishesOnline(t *testing.T) {
	r := newRig(t)
	r.w.Self.RunSpeed, r.w.Self.Running = 120, true
	r.w.Self.Load, r.w.Self.MaxLoad = 600, 1000
	r.w.Self.DeathPenalty = 2
	r.cfg.Link().Board().SetAt(t0)

	r.status().Start(t0)

	st := r.board()
	if st.State != botclient.StateOnline || !st.At.Equal(t0) || st.Character != "Bot" || st.ClassID != 10 || st.Level != 20 {
		t.Errorf("snapshot %v at %v of %q class %d level %d, want online at t0 of Bot, 10, 20", st.State, st.At, st.Character, st.ClassID, st.Level)
	}
	if st.HP != 80 || st.MaxHP != 100 || st.MP != 50 || st.MaxMP != 60 {
		t.Errorf("vitals %d/%d %d/%d, want 80/100 50/60", st.HP, st.MaxHP, st.MP, st.MaxMP)
	}
	if st.RunSpeed != 120 || !st.Running || st.Load != 600 || st.MaxLoad != 1000 || st.Weight != 60 || st.DeathPenalty != 2 {
		t.Errorf("body %d %t load %d/%d weight %d%% penalty %d", st.RunSpeed, st.Running, st.Load, st.MaxLoad, st.Weight, st.DeathPenalty)
	}
	if want := botclient.WeightBand(600, 1000); st.WeightPenalty != want {
		t.Errorf("weight band %d, want %d", st.WeightPenalty, want)
	}
	if st.Rule != "" || st.PartyOff {
		t.Errorf("rule %q, party off %t before any decision, want none, a persona with the party", st.Rule, st.PartyOff)
	}
	if !r.cfg.Link().Board().At().Equal(t0) {
		t.Error("the board's last publication is not the start")
	}
}

// TestPublishRate holds the throttle of the present brain: a decision
// publishes at most once a second, a start whenever it comes, and the rule a
// throttled decision settled is the one the next snapshot shows.
func TestPublishRate(t *testing.T) {
	r := newRig(t)
	r.status().Start(t0)
	r.decide("rest", at(100*time.Millisecond))
	if st := r.board(); st.Rule != "" || !st.At.Equal(t0) {
		t.Errorf("a decision 100 ms after the start published rule %q at %v", st.Rule, st.At)
	}
	r.w.Self.HP = 90
	r.decide("farm", at(999*time.Millisecond))
	if st := r.board(); st.Rule != "" || st.HP != 80 {
		t.Errorf("a decision under a second after the last publication published rule %q, HP %d", st.Rule, st.HP)
	}
	r.decide("farm", at(time.Second))
	if st := r.board(); st.Rule != "farm" || st.HP != 90 || !st.At.Equal(at(time.Second)) {
		t.Errorf("a decision a second after published rule %q, HP %d at %v, want farm, 90 at +1s", st.Rule, st.HP, st.At)
	}
	r.decide("rest", at(1500*time.Millisecond))
	if r.board().Rule != "farm" {
		t.Error("a throttled decision published")
	}
	r.status().Start(at(1600 * time.Millisecond))
	if st := r.board(); !st.At.Equal(at(1600*time.Millisecond)) || st.Rule != "rest" {
		t.Errorf("a start at +1.6s published at %v rule %q, want it forced, with the latest decision's rule", st.At, st.Rule)
	}
}

// TestNoLinkNoSnapshot holds that a brain with no panel link publishes nothing
// and does not fail.
func TestNoLinkNoSnapshot(t *testing.T) {
	var cfg botclient.BrainConfig
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	s := New(Deps{World: w, Persona: &cfg.Persona, Cfg: &cfg})
	s.Start(t0)
	s.Publish("rest", botclient.Action{}, at(2*time.Second))
}

// TestSnapshotIsBuiltWhole holds that no field of an earlier snapshot survives
// but the three the board keeps between sessions: the preset, the reconnects
// and the error of the last attempt.
func TestSnapshotIsBuiltWhole(t *testing.T) {
	r := newRig(t)
	boom := errors.New("connection lost")
	r.cfg.Link().Board().Store(botclient.Status{
		State: botclient.StateReconnecting, Preset: "support", Reconnects: 2, Err: boom,
		Rule: "stale", Spot: "stale", Walk: "stale", Stuck: "stale", NoSpot: "stale", Errand: "stale", PartyCall: "stale",
		HuntTargets: []int32{1}, SpotDrops: []int32{1}, SpotSpoils: []int32{1}, SignsEvents: []string{"x"}, Sells: []int32{1},
		Leader: "stale", Members: []string{"stale"}, Sighted: []botclient.SightedPlayer{{Name: "stale"}},
		Ledger: []botclient.LedgerEntry{{Template: 1}}, Project: &botclient.Project{Recipe: 1},
		Stranded: true, Carried: true, CarryTrip: true, NoWayOut: true, Heals: true, Whispered: true, Order: botclient.Command{Kind: botclient.CommandLead},
	})
	r.status().Start(t0)
	got := r.board()
	if got.Preset != "support" || got.Reconnects != 2 || !errors.Is(got.Err, boom) {
		t.Errorf("preset %q reconnects %d err %v, want the board's kept three", got.Preset, got.Reconnects, got.Err)
	}
	want := botclient.Status{
		At: t0, State: botclient.StateOnline, Preset: "support", Reconnects: 2, Err: boom,
		Character: "Bot", ClassID: 10, Level: 20, HP: 80, MaxHP: 100, MP: 50, MaxMP: 60,
		Position: got.Position, Build: got.Build, PartyOff: false,
	}
	got.Heals = false
	if !statusEqual(got, want) {
		t.Errorf("snapshot %+v, want only the live fields over the kept three", got)
	}
}

// statusEqual compares two snapshots field by field, nil and empty slices
// alike.
func statusEqual(a, b botclient.Status) bool {
	return a.At.Equal(b.At) && a.State == b.State && a.Preset == b.Preset && a.Reconnects == b.Reconnects && a.Err == b.Err &&
		a.Character == b.Character && a.ClassID == b.ClassID && a.Level == b.Level && a.HP == b.HP && a.MaxHP == b.MaxHP &&
		a.MP == b.MP && a.MaxMP == b.MaxMP && a.Position == b.Position && a.Build == b.Build && a.PartyOff == b.PartyOff &&
		a.Rule == b.Rule && a.Spot == b.Spot && a.Walk == b.Walk && a.Stuck == b.Stuck && a.NoSpot == b.NoSpot &&
		a.Errand == b.Errand && a.PartyCall == b.PartyCall && len(a.HuntTargets) == 0 && len(a.SpotDrops) == 0 &&
		len(a.SpotSpoils) == 0 && len(a.SignsEvents) == 0 && len(a.Sells) == 0 && a.Leader == b.Leader && len(a.Members) == 0 &&
		len(a.Sighted) == 0 && len(a.Ledger) == 0 && a.Project == nil && !a.Stranded && !a.Carried && !a.CarryTrip &&
		!a.NoWayOut && !a.Heals && !a.Whispered && a.Order.Kind == 0 && a.Party == b.Party
}

// TestBuild holds that a persona with a role publishes the build it plays, with
// slices of its own, and one with none publishes nil.
func TestBuild(t *testing.T) {
	r := newRig(t)
	r.status().Start(t0)
	st := r.board()
	if st.Build == nil || st.Build.Role != botclient.RoleDamage {
		t.Fatalf("build %+v, want the damage role's", st.Build)
	}
	want := r.build.Get(10, 20, r.p, r.cfg).Build
	if len(st.Build.Skills) != len(want.Kit.Skills) || len(st.Build.Rotation) != len(want.Kit.Rotation) {
		t.Errorf("build skills %v rotation %v, want the kit's %d and %d", st.Build.Skills, st.Build.Rotation, len(want.Kit.Skills), len(want.Kit.Rotation))
	}
	if len(want.Kit.Skills) > 0 && &st.Build.Skills[0] == &want.Kit.Skills[0] {
		t.Error("the snapshot shares the kit's skills slice")
	}

	r = newRig(t)
	r.p.Role = botclient.RoleNone
	r.status().Start(t0)
	if r.board().Build != nil {
		t.Error("a persona with no role publishes a build")
	}
}

// TestParty holds the party fields: the slot, the leader and the members by
// name in order, and the stranded and carried facts each published for the
// bot's own side of a party only.
func TestParty(t *testing.T) {
	r := newRig(t)
	h := r.hooks()
	h.Stranded, h.Carried = func() bool { return true }, func() bool { return true }
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead Bot Mate"})
	r.cfg.Link().SetPartyLeft("timeout")

	r.status().Start(t0)
	st := r.board()
	if st.Party != "join Lead Bot Mate" || st.PartyLeft != "timeout" || st.Leader != "" || len(st.Members) != 0 {
		t.Errorf("solo: slot %q left %q leader %q members %v", st.Party, st.PartyLeft, st.Leader, st.Members)
	}
	if !st.Stranded || st.Carried {
		t.Errorf("solo: stranded %t carried %t, want stranded only", st.Stranded, st.Carried)
	}

	r.w.Party = botclient.Party{LeaderID: leaderID, Members: map[int32]*botclient.PartyMate{
		leaderID: {PartyMember: botclient.PartyMember{Name: "Lead"}}, mateID: {PartyMember: botclient.PartyMember{Name: "Abe"}},
	}}
	r.status().Start(at(time.Second))
	st = r.board()
	if st.Leader != "Lead" || !slices.Equal(st.Members, []string{"Abe", "Lead"}) {
		t.Errorf("member: leader %q members %v, want Lead, [Abe Lead]", st.Leader, st.Members)
	}
	if st.Stranded || !st.Carried {
		t.Errorf("member: stranded %t carried %t, want carried only", st.Stranded, st.Carried)
	}

	r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {PartyMember: botclient.PartyMember{Name: "Zed"}}, leaderID: {PartyMember: botclient.PartyMember{Name: "Abe"}}}}
	r.status().Start(at(2 * time.Second))
	if st = r.board(); st.Leader != "Bot" || !slices.Equal(st.Members, []string{"Abe", "Zed"}) {
		t.Errorf("leader: leader %q members %v, want Bot, [Abe Zed]", st.Leader, st.Members)
	}
}

// TestSighted holds the players in sight: the named ones, sorted by name then
// object id, in a new slice each snapshot.
func TestSighted(t *testing.T) {
	r := newRig(t)
	r.w.Objects = map[int32]*botclient.Object{
		5: {Kind: botclient.KindPlayer, Name: "Zed"},
		3: {Kind: botclient.KindPlayer, Name: "Abe"},
		4: {Kind: botclient.KindPlayer, Name: "Abe"},
		6: {Kind: botclient.KindPlayer},
		7: {Kind: botclient.KindNPC, Name: "Gatekeeper"},
	}
	r.status().Start(t0)
	want := []botclient.SightedPlayer{{ObjectID: 3, Name: "Abe"}, {ObjectID: 4, Name: "Abe"}, {ObjectID: 5, Name: "Zed"}}
	first := r.board().Sighted
	if !slices.Equal(first, want) {
		t.Fatalf("sighted %v, want %v", first, want)
	}
	delete(r.w.Objects, 3)
	r.status().Start(at(time.Second))
	if !slices.Equal(first, want) || len(r.board().Sighted) != 2 {
		t.Errorf("sighted changed under a published snapshot: %v, now %v", first, r.board().Sighted)
	}
}

// TestOrders holds the panel's standing order, which the link keeps whether or
// not the persona names panel orders, and the GM's whispered one, which the
// orders hold: false with no orders.
func TestOrders(t *testing.T) {
	r := newRig(t)
	r.cfg.Link().Stand(botclient.Command{Kind: botclient.CommandLead, Arg: "A B"}, 0)
	r.status().Start(t0)
	if st := r.board(); st.Order.Kind != botclient.CommandLead || st.Order.Arg != "A B" || st.Whispered {
		t.Errorf("order %v whispered %t with no orders, want the link's lead and none whispered", st.Order, st.Whispered)
	}

	r = newRig(t)
	o := r.ordersOn()
	r.w.Apply(botclient.CharInfo{ObjectID: gmID, Name: "Gm", Pos: botclient.Point{X: 2000}, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
	o.Heard(botclient.CreatureSay{ObjectID: gmID, Type: botclient.ChatTell, Name: "Gm", Text: "stay"}, t0)
	r.status().Start(t0)
	if st := r.board(); !st.Whispered {
		t.Error("a whispered stay is not published")
	}
}

// TestFarmingSpot holds the spot the bot farms, by its npcmaker name: held
// through a go order, and none without spots.
func TestFarmingSpot(t *testing.T) {
	r := newRig(t)
	s := r.spotsOn()
	r.status().Start(t0)
	if st := r.board(); st.Spot != "" || st.Earning {
		t.Errorf("spot %q before any claim", st.Spot)
	}
	if moved, err := s.GoTo("toad", t0); err != nil || !moved {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	r.status().Start(at(time.Second))
	st := r.board()
	if st.Spot != "toad" || st.Earning || st.NoSpot != "" {
		t.Errorf("spot %q earning %t no-spot %q, want toad held, no reason", st.Spot, st.Earning, st.NoSpot)
	}
	if st.SpotDrops != nil || st.SpotSpoils != nil {
		t.Errorf("a bot in no party publishes the items of its spot: %v %v", st.SpotDrops, st.SpotSpoils)
	}
}

// TestNearestTown holds the town of the travel map nearest to a point, as a
// copy, nil without a travel map, and the Town the snapshot names by it.
func TestNearestTown(t *testing.T) {
	r := newRig(t)
	if r.status().NearestTown(Point{X: 5}) != nil {
		t.Error("a town without a travel map")
	}
	r.status().Start(t0)
	if r.board().Town != nil {
		t.Error("the snapshot names a town without a travel map")
	}

	r = newRig(t)
	r.cfg.Travel = travelOf(0, 50000, 120000)
	s := r.status()
	got := s.NearestTown(Point{X: 60000, Y: 7})
	if got == nil || got.X != 50000 {
		t.Fatalf("nearest town to x 60000 = %v, want the one at 50000", got)
	}
	got.X = 1
	if again := s.NearestTown(Point{X: 60000}); again.X != 50000 {
		t.Errorf("the point returned is not a copy: %v", again)
	}
	r.w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", Pos: Point{X: 119000}}, t0)
	s.Start(t0)
	if st := r.board(); st.Town == nil || st.Town.X != 120000 {
		t.Errorf("snapshot town %v, want the one at 120000", st.Town)
	}
}

// TestHooks holds that each fact of a feature above reaches its field, and
// that none set leaves the field's zero value.
func TestHooks(t *testing.T) {
	r := newRig(t)
	pvp := &botclient.PvPStatus{PvPKills: 3}
	crafter := &botclient.CrafterStatus{}
	project := &botclient.Project{Recipe: 7}
	h := r.hooks()
	h.PvP = func() *botclient.PvPStatus { return pvp }
	h.BuffsMissing = func(time.Time) map[string][]int32 { return map[string][]int32{"Abe": {1}} }
	h.BuffsLapsed = func(time.Time) int { return 4 }
	h.CarryTrip = func() bool { return true }
	h.PartyCall = func(time.Time) string { return "arena" }
	h.Demand = func(st *botclient.Status, _ time.Time) { st.Spoils, st.Sells = true, []int32{9} }
	rows := []botclient.WarehouseRow{{}}
	h.Stash = func() botclient.WarehouseResult { return botclient.WarehouseResult{Rows: rows} }
	h.PaidTowns = func(near *Point) []Point { return []Point{{X: 3}} }
	h.Crafter = func(time.Time) *botclient.CrafterStatus { return crafter }
	h.Ledger = func() []botclient.LedgerEntry { return []botclient.LedgerEntry{{Template: 5}} }
	h.Project = func() *botclient.Project { return project }

	r.status().Start(t0)
	st := r.board()
	if st.PvP != pvp || st.BuffsLapsed != 4 || st.BuffsMissing["Abe"][0] != 1 || !st.CarryTrip || st.PartyCall != "arena" {
		t.Errorf("hooks of pvp, partybuffer and party: %+v", st)
	}
	if !st.Spoils || len(st.Sells) != 1 || st.Crafter != crafter || len(st.PaidTowns) != 1 || len(st.Ledger) != 1 || st.Project != project {
		t.Errorf("hooks of market, crafting, gear, valuables and project: %+v", st)
	}
	if len(st.Stash.Rows) != 1 || &st.Stash.Rows[0] == &rows[0] {
		t.Error("the stash's rows are not a copy")
	}

	r = newRig(t)
	r.status().Start(t0)
	off := r.board()
	if off.PvP != nil || off.BuffsMissing != nil || off.BuffsLapsed != 0 || off.CarryTrip || off.PartyCall != "" || off.Spoils ||
		off.Sells != nil || off.Crafter != nil || off.PaidTowns != nil || off.Ledger != nil || off.Project != nil || off.Stash.Rows != nil {
		t.Errorf("a status with no hooks publishes %+v", off)
	}
}
