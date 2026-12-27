package charmodel

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scorerFighter casts and swings at speed 333, so a skill takes its hit
// time.
var scorerFighter = Fighter{
	Profile: Profile{MaxMP: 100, PAtk: 100, MAtk: 100, PAtkSpd: 333, MAtkSpd: 333, Accuracy: 50},
	Level:   20,
}

// scorerTarget is a monster of hp.
func scorerTarget(hp float64) Fighter {
	return Fighter{Profile: Profile{MaxHP: hp, PDef: 100, MDef: 100, Evasion: 50}, Level: 20, CON: 40, MEN: 25}
}

// spell is a one second magic skill of power and reuse that costs mp.
func spell(power float64, reuse time.Duration, mp int) datapack.Skill {
	return datapack.Skill{Type: "MDAM", Magic: true, Power: power, HitTime: time.Second, ReuseDelay: reuse, MPConsume: mp}
}

func TestStepFight(t *testing.T) {
	const big, small = 1, 2
	bigNuke, smallNuke := spell(100, 30*time.Second, 0), spell(40, 0, 0)
	dBig := MagicDamage(100, 100, 100, NoShot)
	dSmall := MagicDamage(100, 100, 40, NoShot)
	// The plain hit and its interval.
	swing := swingInterval(scorerFighter.Profile)
	dPlain := hitDamage(scorerFighter.Profile, Attack{}, scorerTarget(1).Profile)

	// The charge skills: a charger up to 3, and a blast that needs and
	// spends 2 charges, so its hit is scaled by .8 + .2*2.
	const charge, blast = 3, 4
	charger := Move{ID: charge, ChargeToMax: true, Skill: datapack.Skill{Type: "BUFF", Target: "SELF", HitTime: time.Second, NumCharges: 1, MaxCharges: 3}}
	blaster := Move{ID: blast, Charges: 2, Skill: datapack.Skill{Type: "CHARGEDAM", Power: 100, HitTime: time.Second, NumCharges: 2, Charges: datapack.ChargeCond{Min: 2}}}
	dBlast := PhysicalSkillDamage(100, 100, 100, false) * 1.2

	for _, tt := range []struct {
		name  string
		hp    float64
		moves []Move
		// charges are held at the start.
		charges int
		order   Order
		casts   []int32
		// time is the expected kill time, 0 not checked.
		time time.Duration
		mp   float64
	}{
		{
			name:  "a long reuse skill is cast once and the rest fill",
			hp:    dBig + 3*dSmall,
			moves: []Move{{ID: big, Skill: bigNuke}, {ID: small, Skill: smallNuke}},
			order: InOrder,
			casts: []int32{big, small, small, small},
			time:  4 * time.Second,
		},
		{
			name:  "the row's order holds a stronger skill back",
			hp:    3 * dSmall,
			moves: []Move{{ID: small, Skill: smallNuke}, {ID: big, Skill: bigNuke}},
			order: InOrder,
			casts: []int32{small, small, small},
			time:  3 * time.Second,
		},
		{
			name:  "greedy takes the most damage a cast second",
			hp:    dBig + dSmall,
			moves: []Move{{ID: small, Skill: smallNuke}, {ID: big, Skill: bigNuke}},
			order: Greedy,
			casts: []int32{big, small},
			time:  2 * time.Second,
		},
		{
			name:  "the killing cast lands whole",
			hp:    1.5 * dSmall,
			moves: []Move{{ID: small, Skill: smallNuke}},
			order: InOrder,
			casts: []int32{small, small},
			time:  2 * time.Second,
		},
		{
			name: "plain hits count by the share of them needed",
			hp:   1.5 * dPlain,
			time: swing + swing/2,
		},
		{
			name:  "no cast without its MP, plain hits after",
			hp:    3 * dSmall,
			moves: []Move{{ID: small, Skill: spell(40, 0, 40)}},
			order: InOrder,
			casts: []int32{small, small},
			mp:    80,
		},
		{
			name:  "MPAbove holds a cast at or under it",
			hp:    3 * dSmall,
			moves: []Move{{ID: small, Skill: spell(40, 0, 40), MPAbove: 60}},
			order: InOrder,
			casts: []int32{small},
			mp:    40,
		},
		{
			name:  "MPBelow holds a cast until MP is under it",
			hp:    4 * dSmall,
			moves: []Move{{ID: big, Skill: smallNuke, MPBelow: 50}, {ID: small, Skill: spell(40, 0, 25)}},
			order: InOrder,
			casts: []int32{small, small, small, big},
			mp:    75,
		},
		{
			name: "a not-charged condition stops a cast once that many are held",
			hp:   2 * dSmall,
			moves: []Move{
				{ID: charge, Skill: datapack.Skill{Type: "BUFF", Target: "SELF", HitTime: time.Second, NumCharges: 1, MaxCharges: 3, Charges: datapack.ChargeCond{Min: 2, Not: true}}},
				{ID: small, Skill: smallNuke},
			},
			order: InOrder,
			casts: []int32{charge, charge, small, small},
			time:  4 * time.Second,
		},
		{
			name:  "MinTargetHP stops once the target is under it",
			hp:    4 * dSmall,
			moves: []Move{{ID: big, Skill: smallNuke, MinTargetHP: 50}, {ID: small, Skill: smallNuke}},
			order: InOrder,
			casts: []int32{big, big, big, small},
		},
		{
			name:  "a charge gated skill follows its charge-up, in order",
			hp:    2 * dBlast,
			moves: []Move{blaster, charger},
			order: InOrder,
			casts: []int32{charge, charge, blast, charge, charge, blast},
			time:  6 * time.Second,
		},
		{
			name:  "greedy charges when nothing deals damage",
			hp:    2 * dBlast,
			moves: []Move{charger, blaster},
			order: Greedy,
			casts: []int32{charge, charge, blast, charge, charge, blast},
			time:  6 * time.Second,
		},
		{
			name:    "charges held at the start need no charge-up",
			hp:      dBlast,
			moves:   []Move{blaster, charger},
			charges: 2,
			order:   InOrder,
			casts:   []int32{blast},
			time:    time.Second,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := StepFight(scorerFighter, scorerTarget(tt.hp), tt.moves, tt.charges, tt.order)
			if !got.Killed || !slices.Equal(got.Casts, tt.casts) {
				t.Errorf("killed %v casting %v, want %v", got.Killed, got.Casts, tt.casts)
			}
			if tt.time != 0 && (got.Time-tt.time).Abs() > time.Millisecond {
				t.Errorf("time %v, want %v", got.Time, tt.time)
			}
			if got.MP != tt.mp {
				t.Errorf("MP %v, want %v", got.MP, tt.mp)
			}
		})
	}
}

// TestStepFightOverTime checks a DamOverTime skill: it ticks while other
// casts go and a new cast replaces the one running, so greedy casts it
// again only when what that adds beats another skill, and the row's order
// casts it whenever it is off reuse.
func TestStepFightOverTime(t *testing.T) {
	const poison, other = 1, 2
	over := datapack.Skill{
		Type: "POISON", Magic: true, HitTime: time.Second, MagicLevel: 20,
		Effects: []datapack.Effect{{Name: "DamOverTime", Count: 10, Time: 1, Value: 500, EffectPower: -1}},
	}
	// perSec is its expected tick; the other spell hits for three of them.
	perSec := 500 * LandRate(over, scorerFighter, scorerTarget(1)) / 100
	direct := spell(3*perSec/MagicDamage(100, 100, 1, NoShot), 0, 0)
	moves := []Move{{ID: poison, Skill: over}, {ID: other, Skill: direct}}
	for _, tt := range []struct {
		order Order
		casts []int32
		time  time.Duration
	}{
		{Greedy, []int32{poison, other, other}, 3 * time.Second},
		{InOrder, []int32{poison, poison, poison, poison, poison, poison, poison}, 7 * time.Second},
	} {
		got := StepFight(scorerFighter, scorerTarget(6*perSec), moves, 0, tt.order)
		if !got.Killed || !slices.Equal(got.Casts, tt.casts) || (got.Time-tt.time).Abs() > time.Millisecond {
			t.Errorf("order %d: killed %v at %v casting %v, want %v at %v", tt.order, got.Killed, got.Time, got.Casts, tt.casts, tt.time)
		}
	}
}

// TestStepFightNoDamage checks a fight that deals none ends at stepLimit.
func TestStepFightNoDamage(t *testing.T) {
	f := scorerFighter
	f.Profile.PAtk = 0
	got := StepFight(f, scorerTarget(100), nil, 0, Greedy)
	if got.Killed || got.Time < stepLimit || len(got.Casts) != 0 {
		t.Errorf("StepFight = %+v, want no kill at %v", got, stepLimit)
	}
}

// TestStepFightOpener checks an Opener move is the fight's first cast only,
// is cast when it deals no damage, and never follows a cast that dealt some.
func TestStepFightOpener(t *testing.T) {
	const open, small = 1, 2
	nuke := spell(40, 0, 0)
	d := MagicDamage(100, 100, 40, NoShot)
	debuff := datapack.Skill{Type: "DEBUFF", HitTime: time.Second}
	for _, tt := range []struct {
		name  string
		moves []Move
		casts []int32
		time  time.Duration
	}{
		{"once, then the others", []Move{{ID: open, Skill: nuke, Opener: true}, {ID: small, Skill: nuke}}, []int32{open, small}, 2 * time.Second},
		{"cast with no damage", []Move{{ID: open, Skill: debuff, Opener: true}, {ID: small, Skill: nuke}}, []int32{open, small, small}, 3 * time.Second},
		{"one opener alone", []Move{{ID: open, Skill: debuff, Opener: true}, {ID: 3, Skill: debuff, Opener: true}, {ID: small, Skill: nuke}}, []int32{open, small, small}, 3 * time.Second},
		{"not after a damage cast", []Move{{ID: small, Skill: spell(40, time.Minute, 0)}, {ID: open, Skill: nuke, Opener: true}}, []int32{small}, 0},
	} {
		got := StepFight(scorerFighter, scorerTarget(2*d), tt.moves, 0, InOrder)
		// time 0 is not checked: the fight ends on plain hits.
		if !slices.Equal(got.Casts, tt.casts) || tt.time != 0 && got.Time != tt.time {
			t.Errorf("%s: casts %v in %v, want %v in %v", tt.name, got.Casts, got.Time, tt.casts, tt.time)
		}
	}
}

// TestLead checks the move a per-monster order casts first: the fastest of
// those that may lead, only where it is margin faster than the given order
// and within the MP budget.
func TestLead(t *testing.T) {
	small := Move{ID: 1, Skill: spell(40, 0, 0), Leads: true}
	mid := Move{ID: 2, Skill: spell(70, 30*time.Second, 0), Leads: true}
	big := Move{ID: 3, Skill: spell(100, 30*time.Second, 40), Leads: true}
	fixed := big
	fixed.Leads = false
	dSmall, dBig := MagicDamage(100, 100, 40, NoShot), MagicDamage(100, 100, 100, NoShot)
	for _, tt := range []struct {
		name   string
		hp     float64
		moves  []Move
		budget float64
		want   int
	}{
		{"the step that kills at once", dBig, []Move{small, big}, 100, 1},
		{"the fastest of two", dBig, []Move{small, big, mid}, 100, 1},
		{"a gain under the margin", 20 * dSmall, []Move{small, big}, 100, -1},
		{"over the MP budget", dBig, []Move{small, big}, 39, -1},
		{"at the MP budget", dBig, []Move{small, big}, 40, 1},
		{"a move that may not lead", dBig, []Move{small, fixed}, 100, -1},
		{"nothing may lead", dBig, []Move{fixed}, 100, -1},
		{"the first leads already", dBig, []Move{big, small}, 100, -1},
	} {
		if got := Lead(scorerFighter, scorerTarget(tt.hp), tt.moves, 0, .1, tt.budget); got != tt.want {
			t.Errorf("%s: lead %d, want %d", tt.name, got, tt.want)
		}
	}
	list := []string{"a", "b", "c", "d", "e"}
	if LeadWith(list, 1, 3); !slices.Equal(list, []string{"a", "d", "b", "c", "e"}) {
		t.Errorf("LeadWith = %v", list)
	}
}

// TestStepFightUnshot checks an Unshot move is played with no shot, its
// damage and its cast time, under either order.
func TestStepFightUnshot(t *testing.T) {
	shot := scorerFighter
	shot.Shot = Soulshot
	move := Move{ID: 1, Skill: spell(40, 0, 0)}
	unshot := move
	unshot.Unshot = true
	target := scorerTarget(3 * MagicDamage(100, 100, 40, NoShot))
	for _, order := range []Order{InOrder, Greedy} {
		want := StepFight(scorerFighter, target, []Move{move}, 0, order)
		got := StepFight(shot, target, []Move{unshot}, 0, order)
		if got.Time != want.Time || len(got.Casts) != len(want.Casts) {
			t.Errorf("order %d: unshot %v in %d casts, want %v in %d", order, got.Time, len(got.Casts), want.Time, len(want.Casts))
		}
		if charged := StepFight(shot, target, []Move{move}, 0, order); charged.Time >= want.Time {
			t.Errorf("order %d: charged %v, want under %v", order, charged.Time, want.Time)
		}
	}
}
