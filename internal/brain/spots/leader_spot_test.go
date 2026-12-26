package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What a party leader's pick reads (#1585): the route question (#1578) and the pay of a spot's
// deaths (#1573) are the solo bot's, and a leader of one bot member reaches both. The death
// path is the kernel's (feature_spots.go: the bot's own Die calls Died).

// asLeader makes s the leader of a bot party of one bot member, Mate, of level mate.
func asLeader(s *Spots, mate int32) {
	s.slotOf = func() botclient.Command { return botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"} }
	s.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{{ObjectID: mateID, Name: "Mate", Level: mate, HP: 100, MaxHP: 100}}}, t0)
}

// TestLeaderRouteLesson holds that a death of a party leader on the way to its spot teaches its
// restart's pick (learnRoute, #1578): the walk past the monster that killed it is refused, as a solo
// bot's is (TestRouteLearnsFromADeathOnTheWay). With SpotPolicy.DeathAvoid 0, the setting of
// TestLiveBotPartyLeaderDeathNewBrain, Died teaches nothing (the scenario spares the GM's kill the
// avoid), so a leader that died to a pack on its way walks the same route again: a scenario that
// sets it off cannot see the lesson act.
func TestLeaderRouteLesson(t *testing.T) {
	for _, tt := range []struct {
		name   string
		avoid  time.Duration
		refuse bool
	}{
		{"the default window", botclient.DefaultPersona().Spots.DeathAvoid, true},
		{"no window, as the scenario sets it", 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sibling := farmSpot("sibling", 4600, 18, 22)
			rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, sibling)
			s := rig.s
			asLeader(s, 20)
			s.p.Spots.DeathAvoid = tt.avoid
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 || f.Weight != 2 {
				t.Fatalf("farms %+v, want the near spot first, with the party's weight\n%s", f, rig.buf)
			}
			s.NoteDeath(packNPC, at(time.Second))
			s.Died(at(time.Second))
			rig.buf.Reset()
			s.pickSpot(at(time.Minute))
			f := s.Farm()
			if refused := rig.count("answer=refused"); (refused > 0) != tt.refuse {
				t.Errorf("%d refusals, want refused %v:\n%s", refused, tt.refuse, rig.buf)
			}
			if !f.Held || tt.refuse && f.Spot != 1 || !tt.refuse && f.Spot == 1 {
				t.Errorf("farms %+v, want %v\n%s", f, map[bool]string{true: "the far spot", false: "a spot of the pack's walk"}[tt.refuse], rig.buf)
			}
		})
	}
}

// TestLeaderPickPaysItsDeaths holds that a leader of a band of one level takes the spot that pays
// after the deaths over the nearer thin one (payShare in huntValueBy, #1573): both fit the band;
// without the price the nearer wins.
func TestLeaderPickPaysItsDeaths(t *testing.T) {
	for _, tt := range []struct {
		name  string
		price bool
		want  string
	}{
		{"no price: the nearer", false, "thin"},
		{"the price: the one that pays", true, "mid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := payBot(t, false, paySpot("thin", 2500, 14, 30), paySpot("mid", 2700, 14, 15))
			asLeader(s, 14)
			if !tt.price {
				s.price = payPrice{}
			}
			if !s.leadsBotMembers() || s.leadsWide() {
				t.Fatal("not a leader of a narrow band")
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || s.spotAt(f.Spot).Maker != tt.want {
				t.Errorf("claimed %+v (%s), want %s", f, s.spotAt(f.Spot).Maker, tt.want)
			}
		})
	}
}
