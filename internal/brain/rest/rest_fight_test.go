package rest

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// The rig's persona has MPReserve 50 and StandMP 90 (the build's), and knows
// Wind Strike, so its sit level is the reserve, 50, and its MP 100 at most.

// judged is a rest whose held fight is fixed: in is the input the spots would
// hold (held false: none), f the fight the model judges it as (packed false:
// it cannot judge). seen is the input the model was last asked about.
type judged struct {
	in     charmodel.FightInput
	held   bool
	f      charmodel.Fight
	packed bool
	seen   *charmodel.FightInput
}

// judge sets the seams of the rest of r to j.
func (r *rig) judge(j *judged) {
	rs := r.rest(nil)
	rs.held = func(*facts.Build, time.Time) (charmodel.FightInput, bool) { return j.in, j.held }
	rs.pack = func(in charmodel.FightInput) (charmodel.Fight, bool) {
		j.seen = &in
		return j.f, j.packed
	}
}

// plainRig is a damage dealer with open rest levels that rests on need and by
// its plain hit.
func plainRig(t *testing.T, mod func(*botclient.Persona)) *rig {
	t.Helper()
	r := newRig(t, func(p *botclient.Persona) {
		p.SitMP, p.StandMP, p.RestOnNeed, p.RestPlainHit = 0, 0, true, true
		if mod != nil {
			mod(p)
		}
	})
	r.know(windStrike)
	return r
}

// TestNeededStandMP is the MP percent a rest on need stands at: the reserve
// plus RestCover kills' MP, at least RestBand over the sit level 50, never over
// the build's level 90; the build's (0) where nothing judges the fight.
func TestNeededStandMP(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mod    func(*botclient.Persona)
		maxMP  int32
		j      judged
		wantMP int
	}{
		{"the reserve and two kills", nil, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 70},
		{"over the build's level", nil, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 30}}, 90},
		{"under the band", nil, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 0}}, 60},
		{"a wider band", func(p *botclient.Persona) { p.RestBand = 30 }, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 80},
		{"more kills to cover", func(p *botclient.Persona) { p.RestCover = 3 }, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 80},
		{"a bigger MP pool", nil, 200, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 60},
		{"a kill's MP rounded up", nil, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 0.6}}, 60},
		{"RestOnNeed off", func(p *botclient.Persona) { p.RestOnNeed = false }, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 0},
		{"a support role", func(p *botclient.Persona) { p.Role = botclient.RoleSupport }, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 0},
		{"a level of its own", func(p *botclient.Persona) { p.StandMP = 80 }, 100, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 0},
		{"no spot held", nil, 100, judged{packed: true, f: charmodel.Fight{MP: 10}}, 0},
		{"a fight nothing judges", nil, 100, judged{held: true}, 0},
		{"no maximum MP known", nil, 0, judged{held: true, packed: true, f: charmodel.Fight{MP: 10}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := plainRig(t, tc.mod)
			r.w.Self.MaxMP = tc.maxMP
			r.judge(&tc.j)
			bd := r.built()
			if got := r.r.neededStandMP(&bd, 50, t0); got != tc.wantMP {
				t.Errorf("neededStandMP = %d, want %d", got, tc.wantMP)
			}
		})
	}
}

// TestRestStandsAtNeed is the rule's use of that level: a rest the rule starts
// keeps the level it was priced at, and the bot stands there, not at the
// build's.
func TestRestStandsAtNeed(t *testing.T) {
	r := plainRig(t, nil)
	r.judge(&judged{held: true, packed: true, f: charmodel.Fight{MP: 10}})
	r.w.Self.MP = 40
	if a, ok := r.decide(at(time.Second)); !toggled(a, ok) || r.r.standMP != 70 {
		t.Fatalf("Rule = %v %v standMP %d, want the sit priced at 70", a.Kind(), ok, r.r.standMP)
	}
	r.w.Self.Sitting, r.w.Self.MP = true, 65
	if a, ok := r.decide(at(10 * time.Second)); !ok || a.Kind() != 0 || r.r.Cause() != "mp_band" {
		t.Fatalf("Rule = %v %v cause %q, want the hold under 70", a.Kind(), ok, r.r.Cause())
	}
	r.w.Self.MP = 75
	if a, ok := r.decide(at(20 * time.Second)); !toggled(a, ok) || r.r.Cause() != "stand" {
		t.Fatalf("Rule = %v %v cause %q, want the stand at 75", a.Kind(), ok, r.r.Cause())
	}
}

// TestWinsByPlainHit is the plain hit that needs no MP: the kit hits under the
// reserve, and the fight at the held spot judged with no kill step passes its
// margin (Die at least Margin kills), where something judges it.
func TestWinsByPlainHit(t *testing.T) {
	wins := judged{held: true, packed: true, in: charmodel.FightInput{Margin: 2}, f: charmodel.Fight{Kill: 10, Die: 30}}
	for _, tc := range []struct {
		name  string
		mod   func(*botclient.Persona)
		melee botclient.MeleePolicy
		party bool
		edit  func(*judged)
		want  bool
	}{
		{"a fight that lasts its margin", nil, botclient.MeleeUnderReserve, false, nil, true},
		{"a fight that lasts exactly its margin", nil, botclient.MeleeUnderReserve, false, func(j *judged) { j.f.Die = 20 }, true},
		{"a fight that falls short", nil, botclient.MeleeUnderReserve, false, func(j *judged) { j.f.Die = 19 }, false},
		{"a kill that never ends", nil, botclient.MeleeUnderReserve, false, func(j *judged) { j.f.Kill = 0 }, false},
		{"a fight nothing judges", nil, botclient.MeleeUnderReserve, false, func(j *judged) { j.packed = false }, false},
		{"no spot held", nil, botclient.MeleeUnderReserve, false, func(j *judged) { j.held = false }, false},
		{"RestPlainHit off", func(p *botclient.Persona) { p.RestPlainHit = false }, botclient.MeleeUnderReserve, false, nil, false},
		{"rests of its own level", func(p *botclient.Persona) { p.SitMP = 30 }, botclient.MeleeUnderReserve, false, nil, false},
		{"melee always", nil, botclient.MeleeAlways, true, nil, true},
		{"a healer alone", nil, botclient.MeleeAlone, false, nil, true},
		{"a healer in a party", nil, botclient.MeleeAlone, true, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := plainRig(t, tc.mod)
			j := wins
			j.in.Step = charmodel.Attack{MPCost: 7}
			if tc.edit != nil {
				tc.edit(&j)
			}
			r.judge(&j)
			if tc.party {
				r.w.Party.LeaderID = leaderID
				r.w.Party.Members = map[int32]*botclient.PartyMate{leaderID: {PartyMember: botclient.PartyMember{ObjectID: leaderID}}}
			}
			bd := r.built()
			bd.Kit.Melee = tc.melee
			if got := r.r.winsByPlainHit(&bd, t0); got != tc.want {
				t.Errorf("winsByPlainHit = %v, want %v", got, tc.want)
			}
			if j.seen != nil && j.seen.Step != (charmodel.Attack{}) {
				t.Errorf("the plain hit was judged with the step %+v", j.seen.Step)
			}
		})
	}
}

// TestPlainHitStartsNoMPRest is the rule's use of it: no MP rest starts for a
// bot that wins with the plain hit, HP alone sits it with no hold of MP, and an
// MP rest already under way keeps its MP.
func TestPlainHitStartsNoMPRest(t *testing.T) {
	j := &judged{held: true, packed: true, in: charmodel.FightInput{Margin: 2}, f: charmodel.Fight{Kill: 10, Die: 30}}
	r := plainRig(t, nil)
	r.judge(j)
	r.w.Self.MP = 20
	if a, ok := r.decide(at(time.Second)); ok {
		t.Fatalf("Rule = %v %v for low MP with the plain hit winning, want none", a.Kind(), ok)
	}
	r.w.Self.HP = 35
	if a, ok := r.decide(at(2 * time.Second)); !toggled(a, ok) || r.r.holds != holdHP {
		t.Fatalf("Rule = %v %v holds %v, want the sit for HP alone", a.Kind(), ok, r.r.holds)
	}
	// HP back, MP still low: the rest stands, MP joined nothing.
	r.w.Self.HP, r.w.Self.Sitting = 100, true
	if a, ok := r.decide(at(10 * time.Second)); !toggled(a, ok) || r.r.Cause() != "stand" {
		t.Fatalf("Rule = %v %v cause %q, want the stand with only HP held", a.Kind(), ok, r.r.Cause())
	}

	// An MP rest started when the plain hit lost keeps its MP once it wins.
	r = plainRig(t, nil)
	lost := *j
	lost.f.Die = 5
	r.judge(&lost)
	r.w.Self.MP = 20
	if a, ok := r.decide(at(time.Second)); !toggled(a, ok) || r.r.holds != holdMP {
		t.Fatalf("Rule = %v %v holds %v, want the sit for MP", a.Kind(), ok, r.r.holds)
	}
	r.judge(j)
	r.w.Self.Sitting, r.w.Self.MP = true, 30
	if a, ok := r.decide(at(10 * time.Second)); !ok || a.Kind() != 0 || r.r.holds&holdMP == 0 {
		t.Fatalf("Rule = %v %v holds %v, want the MP rest under way kept", a.Kind(), ok, r.r.holds)
	}
}

// TestHeldFightWithoutSpots and TestCrew: with spots off nothing is held and
// no crew is there; the crew is the hook's of the spots when party sets it.
func TestHeldFightWithoutSpots(t *testing.T) {
	r := plainRig(t, nil)
	bd := r.built()
	if _, ok := r.rest(nil).heldFight(&bd, t0); ok {
		t.Error("a fight is held with spots off")
	}
	if c := r.r.crew(t0); len(c.Healers) != 0 || len(c.Attackers) != 0 {
		t.Errorf("crew = %+v with spots off, want none", c)
	}
	sp := spots.New(spots.Deps{})
	r.r.spots = sp
	if c := r.r.crew(t0); len(c.Healers) != 0 {
		t.Errorf("crew = %+v with no hook, want none", c)
	}
	want := spots.Crew{Healers: []charmodel.CrewHealer{{MP: 5}}}
	sp.Hooks().Crew = func(time.Time) spots.Crew { return want }
	if c := r.r.crew(t0); len(c.Healers) != 1 || c.Healers[0].MP != 5 {
		t.Errorf("crew = %+v, want the hook's", c)
	}
	if _, ok := r.r.heldFight(&bd, t0); ok {
		t.Error("a fight is held by spots that hold no spot")
	}
}

// TestPaidHeals is the HP a healer's MP pays for with its best heal.
func TestPaidHeals(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    charmodel.CrewHealer
		want float64
	}{
		{"whole casts only", charmodel.CrewHealer{MP: 25, Heals: []charmodel.Heal{{Power: 100, MPCost: 10}}}, 200},
		{"the heal that restores most", charmodel.CrewHealer{MP: 40, Heals: []charmodel.Heal{
			{Power: 100, MPCost: 10}, {Power: 500, MPCost: 20}, {Power: 50, MPCost: 5},
		}}, 1000},
		{"dry", charmodel.CrewHealer{MP: 5, Heals: []charmodel.Heal{{Power: 100, MPCost: 10}}}, 0},
		{"no heal", charmodel.CrewHealer{MP: 50}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := paidHeals(tc.h); got != tc.want {
				t.Errorf("paidHeals = %v, want %v", got, tc.want)
			}
		})
	}
}
