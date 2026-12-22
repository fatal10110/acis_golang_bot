package servitor

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Travel is the travel map, nil for none: with none there is no summon
	// skill to price, no servitor template and no skill data.
	Travel *botclient.TravelMap
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Combat answers what the bot may fight, who attacks it, what it casts and
	// casts it; nil is combat off: no cast is ready, so no summon, heal or
	// buff goes out and nothing may be fought.
	Combat *combat.Combat
	// Spots is the spot the bot farms, which a servitor's second death leaves;
	// nil is spots off: no spot to leave.
	Spots *spots.Spots
	// Rest holds the summon off while its gap holds an MP rest; nil is rest
	// off: never held.
	Rest *rest.Rest
	// Log is the brain's log; nil logs nothing.
	Log *slog.Logger
}

// Servitor is the servitor state of one bot: the orders it gave, the summons,
// buffs and deaths of its servitors and the summon the gate opened.
type Servitor struct {
	w      *botclient.World
	p      *botclient.Persona
	travel *botclient.TravelMap
	build  func() facts.Build
	combat *combat.Combat
	rest   *rest.Rest
	log    *slog.Logger

	// farm and died are the spots' answers, fields so a test needs no spot
	// registry.
	farm func() spots.Farm
	died func(now time.Time)

	orders orders
	upkeep upkeep
	// ready is the summon skill level the bot can cast now (Gate): what the
	// summon rule casts and the model counts a servitor by.
	ready datapack.SkillRef
	// petLogged is whether a pet's window was logged this session.
	petLogged bool
}

// New is the servitor of the bot in d.World.
func New(d Deps) *Servitor {
	s := &Servitor{
		w: d.World, p: d.Persona, travel: d.Travel, build: d.Build, combat: d.Combat, rest: d.Rest, log: d.Log,
		farm: d.Spots.Farm, died: d.Spots.Died,
	}
	return s
}

// Ready is the summon skill level the gate opened at the last decision, the
// zero value for none. Off: none.
func (s *Servitor) Ready() datapack.SkillRef {
	if s == nil {
		return datapack.SkillRef{}
	}
	return s.ready
}

// Gate sets the summon skill level the bot can cast now (summonGate): the
// first of the kit's Summons the bot knows, of a SUMMON skill of an XP penalty
// under expPenaltyMax, whose crystals it carries for the cast plus one upkeep
// step. A line lists its first-profession Crystal D summon after its own, so a
// bot holding only Crystal D falls back on it (owner answer 1, D51). The zero
// value for none, without a travel map, or for a kit without Summons (every
// row before #761: the rules that read it do nothing, D24). It runs before the
// first rule of every decision. Off: nothing.
func (s *Servitor) Gate(time.Time) {
	if s == nil {
		return
	}
	s.ready = s.summonFrom(s.build().Kit.Summons)
}

// Pet logs, once a session, a pet's window: the bot keeps servitors only, so a
// pet's packets change nothing (World.applyServitor). Off: nothing.
func (s *Servitor) Pet(e botclient.PetInfo) {
	if s == nil || e.SummonType == botclient.SummonServitor || s.petLogged {
		return
	}
	s.petLogged = true
	if s.log != nil {
		s.log.Info("pet ignored: the bot keeps servitors only", "summonType", e.SummonType, "npc", e.TemplateID)
	}
}

// live is the bot's servitor while it is out and alive, else nil: no order goes
// to a dead or absent servitor, so a bot without one sends none (D24).
func (s *Servitor) live() *botclient.Servitor {
	if v := s.w.Servitor; v != nil && !v.Dead {
		return v
	}
	return nil
}

// below reports whether cur is under pct percent of maxV; never for an unknown
// maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// dist2 is the squared distance of a and b on the ground plane.
func dist2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
