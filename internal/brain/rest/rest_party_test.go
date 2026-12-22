package rest

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const leaderID = int32(2)

var join = botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha"}

// member is a rig of a member of the bot party of leader alpha, the persona
// resting with its party and holding no rest level of its own: it knows Wind
// Strike, and the leader stands in sight unless sits.
func member(t *testing.T, sits bool, mod func(*botclient.Persona)) *rig {
	t.Helper()
	r := newRig(t, func(p *botclient.Persona) {
		p.RestWithParty, p.SitMP, p.StandMP = true, 0, 0
		if mod != nil {
			mod(p)
		}
	})
	r.know(windStrike)
	r.w.Party.LeaderID = leaderID
	r.w.Party.Members = map[int32]*botclient.PartyMate{leaderID: {PartyMember: botclient.PartyMember{ObjectID: leaderID, Name: "alpha", Level: 35, ClassID: 11, HP: 60, MaxHP: 60}}}
	r.w.Objects = map[int32]*botclient.Object{leaderID: {Kind: botclient.KindPlayer, Sitting: sits}}
	r.hooks.Slot = func() botclient.Command { return join }
	return r
}

// pvp is the persona of a pvp preset: it fights players.
func pvp(p *botclient.Persona) {
	p.PvP = botclient.PvPPolicy{Hunt: true, Arenas: true, Siege: true}
}

// TestMemberStandsWithItsLeader is a seated member whose HP and MP are above
// their sit levels: it stands once its leader is seen standing, then takes no MP
// rest for the gap. A persona that fights players does it too (#1370), a level
// of its own keeps the rule off.
func TestMemberStandsWithItsLeader(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mod    func(*botclient.Persona)
		stands bool
	}{
		{"a damage dealer", nil, true},
		{"a pvp persona", pvp, true},
		{"a pvp persona with a level of its own", func(p *botclient.Persona) { pvp(p); p.StandMP = 80 }, false},
		{"not resting with its party", func(p *botclient.Persona) { p.RestWithParty = false }, false},
		{"a support role", func(p *botclient.Persona) { p.Role = botclient.RoleSupport }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := member(t, false, tc.mod)
			r.w.Self.HP, r.w.Self.MP, r.w.Self.Sitting = 35, 100, true
			r.rest(nil).Keep()
			r.r.holds = holdHP
			// HP back above its sit level and under StandHP: held for the rest.
			r.w.Self.HP = 60
			a, ok := r.decide(at(time.Second))
			if got := toggled(a, ok); got != tc.stands {
				t.Fatalf("Rule = %v %v, want a stand %v", a.Kind(), ok, tc.stands)
			}
			if tc.stands {
				if r.r.Cause() != "stand" || r.r.holds != holdLeft {
					t.Errorf("cause %q holds %v, want the stand and the rest left", r.r.Cause(), r.r.holds)
				}
				// The member then takes no MP rest for the gap.
				r.w.Self.Sitting, r.w.Self.MP = false, 20
				if a, ok := r.decide(at(10 * time.Second)); ok {
					t.Errorf("Rule = %v %v in the gap with MP under its sit level, want none", a.Kind(), ok)
				}
				if !r.r.Withheld(at(11 * time.Second)) {
					t.Error("the gap does not withhold the MP rest")
				}
				if r.r.Withheld(at(time.Minute)) {
					t.Error("the gap holds past restGap")
				}
				return
			}
			if r.r.Cause() == "stand" {
				t.Error("a member without the party rules left its rest")
			}
		})
	}
}

// TestMemberWaitsForItsLeader is the cause leader: a member holds a rest
// above its sit levels while its leader has neither stood nor engaged, and
// stands before it recovered once the leader engaged.
func TestMemberWaitsForItsLeader(t *testing.T) {
	r := member(t, true, nil)
	r.w.Self.HP, r.w.Self.MP = 35, 100
	if a, ok := r.decide(at(time.Second)); !toggled(a, ok) || r.r.Cause() != "hp" {
		t.Fatalf("Rule = %v %v cause %q, want the sit for HP", a.Kind(), ok, r.r.Cause())
	}
	r.w.Self.HP, r.w.Self.Sitting = 60, true
	if a, ok := r.decide(at(10 * time.Second)); !ok || a.Kind() != 0 || r.r.Cause() != "leader" {
		t.Fatalf("Rule = %v %v cause %q, want the wait for its leader", a.Kind(), ok, r.r.Cause())
	}
	engaged := true
	r.r.hooks.LeaderEngaged = func(time.Time) bool { return engaged }
	if a, ok := r.decide(at(20 * time.Second)); !toggled(a, ok) || r.r.Cause() != "stand" {
		t.Fatalf("Rule = %v %v cause %q, want the stand with the leader engaged", a.Kind(), ok, r.r.Cause())
	}
	// Low HP keeps it seated whatever the leader does.
	r.r.resting, r.r.holds = true, holdHP
	r.w.Self.HP = 35
	if a, ok := r.decide(at(30 * time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("Rule = %v %v with HP under its sit level and the leader engaged, want the hold", a.Kind(), ok)
	}
}

// TestLeaderTakesNoMPRest: a leader of a healthy party takes no MP rest while
// its plain hit wins at its spot; with the party rules off, or with no spot
// held, it sits (the fight is judged by the spots, which hold none here).
func TestLeaderTakesNoMPRest(t *testing.T) {
	r := member(t, false, pvp)
	r.w.Party.LeaderID = selfID
	r.hooks.Slot = func() botclient.Command { return botclient.Command{Kind: botclient.CommandLead, Arg: "alpha"} }
	r.w.Self.MP = 20
	if !r.rest(nil).restsWithParty() || !r.r.restsByParty() {
		t.Fatal("the party rules are not the persona's")
	}
	bd := r.built()
	if r.r.partyCarries(&bd, t0) {
		t.Error("a leader with no spot held is carried by its party")
	}
	if a, ok := r.decide(at(time.Second)); !toggled(a, ok) {
		t.Errorf("Rule = %v %v, want the sit of a leader whose party carries nothing", a.Kind(), ok)
	}
}
