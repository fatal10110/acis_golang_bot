package rest

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// toggled reports whether the rule matched with the sit/stand toggle.
func toggled(a Action, ok bool) bool { return ok && a.Kind() == botclient.ActSitStand }

// TestRuleUnderMPReserve checks the rule for a caster: out of combat under
// MPReserve it sits, since fight would cast nothing there, and it stands only
// once MP is back above both StandMP and MPReserve. A bot that knows none of
// its attack skills keeps SitMP: no rule fires (botclient's
// TestRestUnderMPReserve).
func TestRuleUnderMPReserve(t *testing.T) {
	for _, tc := range []struct {
		name    string
		persona func(*botclient.Persona)
		skills  []int32
		mp      int32
		sitting bool
		resting bool
		match   bool
		toggle  bool
	}{
		{name: "mystic at 40% MP sits", skills: []int32{windStrike}, mp: 40, match: true, toggle: true},
		{name: "fighter at 40% MP does not sit", skills: []int32{3}, mp: 40},
		{name: "mystic at the reserve does not sit", skills: []int32{windStrike}, mp: 50},
		{name: "mystic without a reserve keeps SitMP", persona: func(p *botclient.Persona) { p.MPReserve = -1 }, skills: []int32{windStrike}, mp: 40},
		{name: "resting mystic stays seated above the reserve until StandMP", skills: []int32{windStrike}, mp: 60, sitting: true, resting: true, match: true},
		{
			name: "reserve above StandMP holds the stand", persona: func(p *botclient.Persona) { p.MPReserve, p.StandMP = 80, 70 },
			skills: []int32{windStrike}, mp: 75, sitting: true, resting: true, match: true,
		},
		{name: "recovered mystic stands", skills: []int32{windStrike}, mp: 95, sitting: true, resting: true, match: true, toggle: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, tc.persona)
			r.know(tc.skills...)
			r.w.Self.MP, r.w.Self.Sitting = tc.mp, tc.sitting
			if tc.resting {
				r.rest(nil).Keep()
				r.r.holds = holdMP
			}
			a, ok := r.decide(at(time.Second))
			if ok != tc.match || toggled(a, ok) != tc.toggle {
				t.Fatalf("Rule = %v %v, want a match %v and a toggle %v", a.Kind(), ok, tc.match, tc.toggle)
			}
		})
	}
}

// TestRulePerResource checks the hysteresis per resource (#976): the stand
// level holds the seat only for the resource the bot sat for. A fighter that
// sat for HP stands at StandHP whatever its MP; a mystic that sat for MP still
// stands only at StandMP; one that sat for both waits for both; MP under its
// sit level while seated holds the seat too.
func TestRulePerResource(t *testing.T) {
	type step struct {
		hp, mp int32
		toggle bool
	}
	for _, tc := range []struct {
		name   string
		skills []int32
		steps  []step
	}{
		{"a fighter that sat for HP stands at StandHP, MP 60", []int32{3}, []step{{35, 60, true}, {80, 60, false}, {90, 60, true}}},
		{"a mystic that sat for MP stands only at StandMP", []int32{windStrike}, []step{{100, 40, true}, {100, 60, false}, {100, 89, false}, {100, 90, true}}},
		{"a mystic that sat for HP above its reserve stands at StandHP", []int32{windStrike}, []step{{35, 60, true}, {90, 60, true}}},
		{"a mystic that sat for HP under its reserve waits for StandMP", []int32{windStrike}, []step{{35, 45, true}, {95, 60, false}, {95, 90, true}}},
		{"a fighter that sat for both waits for both", []int32{3}, []step{{35, 20, true}, {95, 60, false}, {60, 95, false}, {95, 95, true}}},
		{"MP under its sit level while seated for HP holds it", []int32{3}, []step{{35, 60, true}, {80, 25, false}, {95, 60, false}, {95, 90, true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.know(tc.skills...)
			for i, st := range tc.steps {
				// Seated once it sat; each decision past the toggle's settle.
				r.w.Self.HP, r.w.Self.MP, r.w.Self.Sitting = st.hp, st.mp, i > 0
				a, ok := r.decide(at(time.Duration(i+1) * 10 * time.Second))
				if !ok || toggled(a, ok) != st.toggle {
					t.Fatalf("step %d (HP %d MP %d): Rule = %v %v, want a match and a toggle %v", i, st.hp, st.mp, a.Kind(), ok, st.toggle)
				}
			}
		})
	}
}

// townPersona is a persona of the town spell: it hops and has no spot
// registry.
func townPersona(p *botclient.Persona) {
	p.Town = botclient.TownPolicy{HopMin: time.Hour, HopMax: 2 * time.Hour}
}

// TestLevelsTownSpell is the town spell's levels (#1370): the bot sits under
// its sit level only, with no reserve, and stands restBand over it; a rest
// another rule set keeps the build's levels there too, and a rest priced in the
// spell keeps none, so one seated when the spell ends stands at the build's.
func TestLevelsTownSpell(t *testing.T) {
	t.Run("sits under the sit level only", func(t *testing.T) {
		r := newRig(t, townPersona)
		r.know(windStrike)
		bd := r.built()
		if !r.rest(nil).townLife() {
			t.Fatal("not in the town spell: the case proves nothing")
		}
		if sit, stand := r.r.levels(&bd, t0, false); sit != 30 || stand != 40 {
			t.Errorf("levels = %d %d, want 30 40", sit, stand)
		}
		if sit, stand := r.r.levels(&bd, t0, true); sit != 30 || stand != 0 {
			t.Errorf("priced levels = %d %d, want 30 0", sit, stand)
		}
	})
	t.Run("a kept rest has the build's levels", func(t *testing.T) {
		r := newRig(t, townPersona)
		r.know(windStrike)
		r.rest(nil).Keep()
		bd := r.built()
		if sit, stand := r.r.levels(&bd, t0, false); sit != 50 || stand != 90 {
			t.Errorf("levels = %d %d, want 50 90", sit, stand)
		}
	})
	t.Run("a rest that outlasts the spell stands at the build's level", func(t *testing.T) {
		r := newRig(t, townPersona)
		r.know(windStrike)
		now := at(time.Second)
		rule := func(mp int32, sitting, want bool) {
			t.Helper()
			now = now.Add(5 * time.Second)
			r.w.Self.MP, r.w.Self.Sitting = mp, sitting
			if got := toggled(r.decide(now)); got != want {
				t.Fatalf("MP %d sitting %v: toggle %v, want %v", mp, sitting, got, want)
			}
		}
		rule(25, false, true) // sits under the sit level
		if r.r.standMP != 0 {
			t.Fatalf("standMP %d after a rest started in the town spell, want none", r.r.standMP)
		}
		r.p.Town = botclient.TownPolicy{} // the spell ends while the bot is seated
		if r.r.townLife() {
			t.Fatal("still in the town spell: the case proves nothing")
		}
		rule(50, true, false) // the reserve is not where it stands
		rule(89, true, false)
		rule(90, true, true)
	})
	t.Run("a rotating bot in its farming spell has the build's levels", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) {
			p.Town = botclient.TownPolicy{HopMin: time.Hour, HopMax: 2 * time.Hour, StayMin: time.Hour, StayMax: 2 * time.Hour}
		})
		r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
		if !r.rest(nil).townLife() {
			t.Fatal("a rotating bot starts in its town spell")
		}
		farming := true
		r.r.hooks.FarmSpell = func() bool { return farming }
		if r.r.townLife() {
			t.Error("in the town spell in its farming spell")
		}
	})
}

// TestLevelsOpenRest holds the rest levels of the persona that names none to
// the build's and that of one with its own to its own, which win.
func TestLevelsOpenRest(t *testing.T) {
	r := newRig(t, nil)
	r.know(windStrike)
	bd := r.built()
	if sit, stand := r.rest(nil).levels(&bd, t0, false); sit != 50 || stand != 90 {
		t.Errorf("levels = %d %d, want the reserve and StandMP", sit, stand)
	}
	// The rest under way keeps the level it was started with.
	r.r.standMP = 70
	if sit, stand := r.r.levels(&bd, t0, false); sit != 50 || stand != 70 {
		t.Errorf("levels = %d %d, want the level of the start", sit, stand)
	}
	// A sit level risen since the start is never stood under.
	r.r.standMP = 40
	if sit, stand := r.r.levels(&bd, t0, false); sit != 50 || stand != 50 {
		t.Errorf("levels = %d %d, want the sit level", sit, stand)
	}
}

// TestRebuffStand is the stand level of a buffer's rest: the reserve plus one
// round of its rebuffs, bounded by RestBand over the sit level and the build's
// level; none, the build's, with the hook off or a round that is not priced.
func TestRebuffStand(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cost  func(kit []botclient.Buff, now time.Time) (int, bool)
		buffs bool
		want  int
	}{
		// The reserve 50 and the round's 20 of 100 MP, over the sit level 30
		// by more than the band, under StandMP.
		{"a round of 20 MP", func([]botclient.Buff, time.Time) (int, bool) { return 20, true }, true, 70},
		{"a round that is not priced", func([]botclient.Buff, time.Time) (int, bool) { return 0, false }, true, 0},
		{"a round with nothing in it", func([]botclient.Buff, time.Time) (int, bool) { return 0, true }, true, 0},
		{"no buffer", func([]botclient.Buff, time.Time) (int, bool) { return 20, true }, false, 0},
		{"no partybuffer", nil, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) {
				p.Role, p.RestForRebuff, p.SitMP, p.StandMP = botclient.RoleSupport, true, 0, 0
			})
			r.hooks.RebuffCost = tc.cost
			r.hooks.BuffsMembers = func() bool { return tc.buffs }
			bd := r.built()
			if _, stand := r.rest(nil).levels(&bd, t0, true); stand != tc.want {
				t.Errorf("stand = %d, want %d", stand, tc.want)
			}
		})
	}
}

// TestSitDownWithoutCombat holds a persona that names no combat to the plain
// sit, and a cast in flight to no sit.
func TestSitDownWithoutCombat(t *testing.T) {
	r := newRig(t, nil)
	r.w.Self.MP = 10
	// A cast in flight: the rest starts, the sit waits for its end.
	r.w.Apply(botclient.MagicSkillUse{CasterID: selfID, SkillID: windStrike, HitTime: 3 * time.Second}, t0)
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("Rule = %v %v, want a rest that sits nothing while the bot casts", a.Kind(), ok)
	}
	if a, ok := r.decide(at(5 * time.Second)); !toggled(a, ok) {
		t.Fatalf("Rule = %v %v, want the plain sit once the cast ended", a.Kind(), ok)
	}
	// The toggle's window is open: the rest holds, sending nothing.
	if a, ok := r.rest(nil).Rule(at(6 * time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("Rule = %v %v, want the hold of a rest with the toggle in flight", a.Kind(), ok)
	}
}

// TestKeep is a rest another rule set: it has the build's levels, the leader's
// standing ends none, and it is counted by its own cause.
func TestKeep(t *testing.T) {
	r := newRig(t, nil)
	r.know(windStrike)
	r.rest(nil).Keep()
	if !r.r.Resting() {
		t.Fatal("Keep started no rest")
	}
	r.w.Self.MP, r.w.Self.Sitting = 70, true
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != 0 || r.r.Cause() != "kept" {
		t.Fatalf("Rule = %v %v cause %q, want a hold by kept", a.Kind(), ok, r.r.Cause())
	}
	r.w.Self.MP = 90
	if a, ok := r.decide(at(10 * time.Second)); !toggled(a, ok) || r.r.Cause() != "stand" {
		t.Fatalf("Rule = %v %v cause %q, want the stand", a.Kind(), ok, r.r.Cause())
	}
}

// TestCauses holds the cause of each decision (#1068) and the names to the
// present list the dashboard counts by.
func TestCauses(t *testing.T) {
	if got, want := CauseNames(), botclient.RestCauseNames(); !slices.Equal(got, want) {
		t.Fatalf("CauseNames = %q, want botclient's %q", got, want)
	}
	for _, tc := range []struct {
		name  string
		steps [][2]int32 // HP and MP at each decision, seated from the second
		want  []string
	}{
		{"HP under the sit level", [][2]int32{{35, 100}, {35, 100}}, []string{"hp", "hp"}},
		{"MP under the sit level", [][2]int32{{100, 20}, {100, 20}}, []string{"mp", "mp"}},
		{"HP held between its levels", [][2]int32{{35, 100}, {60, 100}}, []string{"hp", "hp_band"}},
		{"MP held between its levels, then the stand", [][2]int32{{100, 20}, {100, 60}, {100, 95}}, []string{"mp", "mp_band", "stand"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.know(windStrike)
			var got []string
			for i, st := range tc.steps {
				r.w.Self.HP, r.w.Self.MP, r.w.Self.Sitting = st[0], st[1], i > 0
				if _, ok := r.decide(at(time.Duration(i+1) * 10 * time.Second)); !ok {
					t.Fatalf("step %d: no match", i)
				}
				got = append(got, r.r.Cause())
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("causes %q, want %q", got, tc.want)
			}
		})
	}
}
