package status

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// clock is a botclient.Clock the walker and spots read, fixed at t0: no test
// here waits on it.
type clock struct{}

func (clock) Now() time.Time { return t0 }

func (clock) NewTimer(time.Duration) botclient.Timer { panic("status: no timer") }

// walkingSpots is spots over the rig's registry with a walker on nav n (nil is
// no navigation), the bot standing at pos.
func (r *rig) walkingSpots(n *botclient.Nav, pos Point) *spots.Spots {
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "toad", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 1, MaxLevel: 80, MaximumNPCs: 3},
	}, 1)
	if n != nil {
		r.w.SetGround(n.Engine)
	}
	r.w.Self.RunSpeed = 120
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: pos}, t0)
	var s *spots.Spots
	wk := walk.New(r.w, clock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Dry: func() { s.Dry() }})
	s = spots.New(spots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk, Clock: clock{}})
	r.deps.Spots = s
	return s
}

// TestStuckHasNoSpotReason holds the earning mode's give-up: the snapshot says
// "stuck: death penalty unaffordable" and no reason of the pick, which the
// give-up replaces; a bot that has not given up says neither.
func TestStuckHasNoSpotReason(t *testing.T) {
	r := newRig(t)
	r.w.Self.DeathPenalty = 1
	s := r.walkingSpots(splitNav(t), Point{X: 1000, Y: 2000})
	give := r.p.Spots.EarnGiveUp
	if give <= 0 {
		t.Fatalf("the persona's earning give-up is %v, the test needs one", give)
	}
	s.Rule(t0)
	if s.Stuck() {
		t.Fatal("the earning mode gave up at its first claim")
	}
	r.status().Start(t0)
	if st := r.board(); st.Stuck != "" || st.NoSpot != "" {
		t.Errorf("before the give-up: stuck %q no-spot %q, want none", st.Stuck, st.NoSpot)
	}

	s.Rule(t0.Add(give))
	if !s.Stuck() {
		t.Fatal("the earning mode did not give up after its window")
	}
	r.status().Start(t0.Add(give))
	if st := r.board(); st.Stuck != "stuck: death penalty unaffordable" || st.NoSpot != "" || st.NoWayOut {
		t.Errorf("after the give-up: stuck %q no-spot %q no way out %t, want the stuck text only", st.Stuck, st.NoSpot, st.NoWayOut)
	}
}

// TestNoSpotIsThePicksReason holds that a bot off the navigation publishes the
// reason of its latest pick, which leaves it no way out of where it stands.
func TestNoSpotIsThePicksReason(t *testing.T) {
	r := newRig(t)
	s := r.walkingSpots(nil, Point{X: 1000, Y: 2000})
	s.Rule(t0)
	r.status().Start(t0)
	st := r.board()
	if st.NoSpot != "no spot: not on the navigation" || !st.NoWayOut || st.Stuck != "" {
		t.Errorf("no-spot %q no way out %t stuck %q, want the pick's reason and no way out", st.NoSpot, st.NoWayOut, st.Stuck)
	}
}

// TestLeaderPublishesItsSpotItems holds the items of the spot a party leader
// farms: the drops and the spoils its monsters yield, sorted, and none for a
// bot in no party or one that follows a leader.
func TestLeaderPublishesItsSpotItems(t *testing.T) {
	const mob, ore, gem, hide int32 = 20001, 1864, 1865, 1867
	dropKind := func(kind datapack.DropKind, items ...int32) datapack.DropCategory {
		c := datapack.DropCategory{Kind: kind, Chance: 50}
		for _, it := range items {
			c.Drops = append(c.Drops, datapack.Drop{ItemID: it, Min: 1, Max: 2, Chance: 20})
		}
		return c
	}
	setup := func(t *testing.T, leading bool) *rig {
		r := newRig(t)
		r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{
			Maker: "toad", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 1, MaxLevel: 80, MaximumNPCs: 3,
			Monsters: []datapack.Mob{{NPCID: mob, Level: 5, Count: 5}},
		}}, 1)
		r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
			Spawnlist: &datapack.Spawnlist{},
			NPCs: map[int32]datapack.NPC{mob: {ID: mob, Drops: []datapack.DropCategory{
				dropKind(datapack.DropKindDrop, gem, ore), dropKind(datapack.DropKindSpoil, hide),
			}}},
		}, botclient.DefaultSupplyConfig())
		s := spots.New(spots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
		r.deps.Spots = s
		if moved, err := s.GoTo("toad", t0); err != nil || !moved {
			t.Fatalf("GoTo = %v, %v", moved, err)
		}
		lead := selfID
		if !leading {
			lead = leaderID
		}
		r.w.Party = botclient.Party{LeaderID: lead, Members: map[int32]*botclient.PartyMate{
			mateID: {PartyMember: botclient.PartyMember{Name: "Mate"}}, leaderID: {PartyMember: botclient.PartyMember{Name: "Lead"}},
		}}
		return r
	}

	r := setup(t, true)
	r.status().Start(t0)
	st := r.board()
	if st.Spot != "toad" || !slices.Equal(st.SpotDrops, []int32{ore, gem}) || !slices.Equal(st.SpotSpoils, []int32{hide}) {
		t.Errorf("leader farming %q publishes drops %v spoils %v, want [%d %d] and [%d]", st.Spot, st.SpotDrops, st.SpotSpoils, ore, gem, hide)
	}

	r = setup(t, false)
	r.status().Start(t0)
	if st := r.board(); st.SpotDrops != nil || st.SpotSpoils != nil || st.Leader != "Lead" {
		t.Errorf("a member publishes drops %v spoils %v leader %q, want none of the items", st.SpotDrops, st.SpotSpoils, st.Leader)
	}
}

// TestWalkIsTheWalkersFailure holds the walker's failure the kernel gives in
// Deps.Walk, and none without one.
func TestWalkIsTheWalkersFailure(t *testing.T) {
	r := newRig(t)
	r.status().Start(t0)
	if got := r.board().Walk; got != "" {
		t.Errorf("walk %q with no walker, want none", got)
	}

	r = newRig(t)
	r.deps.Walk = func() string { return "unreachable: no route" }
	r.status().Start(t0)
	if got := r.board().Walk; got != "unreachable: no route" {
		t.Errorf("walk %q, want the walker's failure", got)
	}
}

// TestBuildStatusCopies holds the build's lists as the kit's skills in order,
// each in a slice of its own, and the role and the branch.
func TestBuildStatusCopies(t *testing.T) {
	bd := botclient.Build{Role: botclient.RoleSupport, Branch: 11}
	bd.Kit.Skills = []int32{3, 1}
	bd.Kit.Rotation = []botclient.Step{{Skill: 10}, {Skill: 11}}
	bd.Kit.Buffs = []botclient.Buff{{Skill: 20}}
	bd.Kit.Heals = []botclient.Heal{{Skill: 30}, {Skill: 31}}
	bd.Kit.Toggles = []botclient.Toggle{{Skill: 40}}
	got := buildStatus(bd)
	if got.Role != botclient.RoleSupport || got.Branch != 11 {
		t.Errorf("role %v branch %d, want support, 11", got.Role, got.Branch)
	}
	for _, tt := range []struct {
		name      string
		got, want []int32
	}{
		{"skills", got.Skills, []int32{3, 1}},
		{"rotation", got.Rotation, []int32{10, 11}},
		{"buffs", got.Buffs, []int32{20}},
		{"heals", got.Heals, []int32{30, 31}},
		{"toggles", got.Toggles, []int32{40}},
	} {
		if !slices.Equal(tt.got, tt.want) {
			t.Errorf("%s %v, want %v", tt.name, tt.got, tt.want)
		}
	}
	bd.Kit.Skills[0] = 99
	if got.Skills[0] != 3 {
		t.Error("the build's skills share the kit's slice")
	}
}
