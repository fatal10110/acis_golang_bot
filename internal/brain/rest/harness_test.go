package rest

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	// windStrike is the nuke the bot casts, mysticClass a human mystic.
	windStrike  = int32(1177)
	mysticClass = int32(10)
)

// rig is a rest as the kernel builds it: a world at t0 with a bot of 100 HP
// and MP standing, the persona's levels (SitHP 40, SitMP 30, MPReserve 50,
// StandHP 90, StandMP 90, as the rest specs' restConfig has them), the one
// sit/stand toggle and the build fact the persona compiles to.
type rig struct {
	t     *testing.T
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	stand *kit.SitStand
	build kit.BuildCache
	hooks Hooks
	// r is built by value on first use, so a test sets hooks first.
	r *Rest
}

// newRig is a damage dealer of the default persona that casts Wind Strike.
func newRig(t *testing.T, mod func(*botclient.Persona)) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.IdleChance, p.Role = 0, botclient.RoleDamage
	p.AttackSkills = []int32{windStrike}
	p.SitHP, p.SitMP, p.MPReserve, p.StandHP, p.StandMP = 40, 30, 50, 90, 90
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 20, mysticClass
	cfg := &botclient.BrainConfig{Persona: p}
	return &rig{t: t, w: w, p: &cfg.Persona, cfg: cfg, stand: &kit.SitStand{}}
}

// rest is the value of the rig, built on the first call, over combat c (nil
// for combat off).
func (r *rig) rest(c *combat.Combat) *Rest {
	if r.r == nil {
		r.r = New(Deps{
			World: r.w, Persona: r.p, Cfg: r.cfg, Stand: r.stand, Combat: c, Hooks: r.hooks,
			Build: func() facts.Build { return r.built() },
		})
	}
	return r.r
}

// built is the bot's build now.
func (r *rig) built() facts.Build {
	return r.build.Get(r.w.Self.ClassID, r.w.Self.Level, r.p, r.cfg)
}

// know gives the bot the skills at level 1.
func (r *rig) know(skills ...int32) {
	known := make([]botclient.KnownSkill, len(skills))
	for i, id := range skills {
		known[i] = botclient.KnownSkill{ID: id, Level: 1}
	}
	r.w.Apply(botclient.SkillList{Skills: known}, t0)
}

// decide is a decision of the rule at now: the rule's frame and whether it
// matched. The kernel's sent hook opens the toggle's window for a toggle.
func (r *rig) decide(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.rest(nil).Rule(now)
	if a.Kind() == botclient.ActSitStand {
		r.stand.Sent(now)
	}
	return a, ok
}
