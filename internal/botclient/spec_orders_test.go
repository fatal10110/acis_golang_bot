package botclient_test

// The orders of the brain (docs/brain-orders.md): what one feature must do
// before another, on one event, one decision or one frame. Each spec names
// the features whose order it pins, and runs for a brain that plays them all.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	orderWolf  int32 = 0x20000002 // a second wolf, behind the bot
	orderLevel int32 = 10
)

// The server's system messages the orders are about.
const (
	msgNotEnoughMP   = 24
	msgInvalidTarget = 109
	msgSpoilSuccess  = 612
)

// knows is the skill list of the given skills.
func knows(ids ...int32) botclient.SkillList {
	var l botclient.SkillList
	for _, id := range ids {
		l.Skills = append(l.Skills, botclient.KnownSkill{ID: id, Level: 1})
	}
	return l
}

// hitBy is the monster id starting to hit the bot.
func hitBy(id int32) []botclient.Event {
	return []botclient.Event{
		botclient.AutoAttackStart{ObjectID: selfID},
		botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}},
		vitals(90, 100),
	}
}

func castOf(skill int32) botwire.ClientRequestMagicSkillUse {
	return botwire.ClientRequestMagicSkillUse{SkillID: skill}
}

// frameOf plays s on to its next cast of skill, and fails the spec when none
// comes within the bound.
func (s *spec) castWithin(within time.Duration, skill int32) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if _, p := s.next(deadline.Sub(s.now)); p == botwire.ClientPacket(castOf(skill)) {
			return
		}
	}
}

// framesFor plays s on for d and returns every frame written.
func (s *spec) framesFor(d time.Duration) []botwire.ClientPacket {
	s.t.Helper()
	sent, err := s.d.PlayUntil(s.now.Add(d))
	if err != nil {
		s.t.Fatalf("play: %v", err)
	}
	s.now = s.now.Add(d)
	var out []botwire.ClientPacket
	for _, f := range append(s.sent, sent...) {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatal(err)
		}
		out = append(out, p)
	}
	s.sent = nil
	return out
}

// casts counts the casts of skill among frames.
func casts(frames []botwire.ClientPacket, skill int32) int {
	n := 0
	for _, p := range frames {
		if p == botwire.ClientPacket(castOf(skill)) {
			n++
		}
	}
	return n
}

// fighting is a bot of cfg that was hit by firstWolf, selected it and is
// about to take its next decision on it.
func fighting(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{self, monster(firstWolf, 20001, botclient.Point{X: 30})}, more...)...)
	s.feed(hitBy(firstWolf)...)
	s.want(firstSoon, "attacked", botwire.ClientAction{ObjectID: firstWolf})
	s.feed(botclient.MyTargetSelected{ObjectID: firstWolf})
	return s
}

// answered is the server starting the bot's cast of skill on target.
func answered(skill, target int32) botclient.MagicSkillUse {
	return botclient.MagicSkillUse{CasterID: selfID, TargetID: target, SkillID: skill, Level: 1, HitTime: time.Second, Reuse: 8 * time.Second}
}

// Features: spoil, cast refusal.
//
// A Sweeper the server refused for its cost is held by the sweep rule too,
// which then leaves the decision to the fight. That takes the cast still in
// flight when the refusal reaches the spoil, so before the refusal ends it.
func TestSpecOrderSpoilBeforeCastRefused(t *testing.T) {
	s := fighting(t, specConfig(), me(botclient.DwarvenFighterID, orderLevel, 0),
		knows(botclient.SkillSpoil, botclient.SkillSweeper), monster(orderWolf, 20001, botclient.Point{X: -30}))
	s.castWithin(firstSoon, botclient.SkillSpoil)
	s.feed(answered(botclient.SkillSpoil, firstWolf), botclient.SystemMessage{ID: msgSpoilSuccess})
	s.feed(hitBy(orderWolf)...)
	s.feed(botclient.Die{ObjectID: firstWolf, Sweepable: true})
	s.castWithin(firstSoon, botclient.SkillSweeper)
	s.feed(botclient.SystemMessage{ID: msgNotEnoughMP})
	s.want(firstSoon, "attacked", botwire.ClientAction{ObjectID: orderWolf})
}

// corpseConfig is a bot that raises a servitor from a corpse, whose monsters'
// corpses last long enough to outlast a refused cast's hold.
func corpseConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.CorpseSummons = []int32{botclient.SkillSummonCursedMan}
	cfg.Travel = botclient.FixtureTravelMap()
	botclient.SetCorpseTime(cfg.Travel, 20001, 2*time.Minute)
	botclient.SetCorpseSummon(cfg.Travel, botclient.SkillSummonCursedMan)
	return cfg
}

// Features: corpse casts, cast refusal.
//
// A corpse the server says is no corpse (109) is dropped while the cast on it
// is in flight, which the refusal ends: the corpse reads the message first.
// Kept, it would be asked for again after the refusal's hold.
func TestSpecOrderCorpseBeforeCastRefused(t *testing.T) {
	s := fighting(t, corpseConfig(), me(botclient.DwarvenFighterID, orderLevel, 0), knows(botclient.SkillSummonCursedMan))
	s.feed(botclient.Die{ObjectID: firstWolf})
	s.castWithin(firstSoon, botclient.SkillSummonCursedMan)
	s.feed(botclient.SystemMessage{ID: msgInvalidTarget})
	if got := casts(s.framesFor(30*time.Second), botclient.SkillSummonCursedMan); got != 0 {
		t.Fatalf("%d more casts on the refused corpse", got)
	}
}

// Features: corpse casts, spoil.
//
// A monster the bot spoiled leaves its corpse to no corpse cast, also when it
// died with nothing to sweep: the corpse reads the spoil mark before the
// spoil forgets it.
func TestSpecOrderCorpseBeforeSpoilOnDie(t *testing.T) {
	s := fighting(t, corpseConfig(), me(botclient.DwarvenFighterID, orderLevel, 0),
		knows(botclient.SkillSpoil, botclient.SkillSweeper, botclient.SkillSummonCursedMan))
	s.castWithin(firstSoon, botclient.SkillSpoil)
	s.feed(answered(botclient.SkillSpoil, firstWolf), botclient.SystemMessage{ID: msgSpoilSuccess})
	s.feed(botclient.Die{ObjectID: firstWolf})
	if got := casts(s.framesFor(30*time.Second), botclient.SkillSummonCursedMan); got != 0 {
		t.Fatalf("%d corpse casts on the spoiled corpse", got)
	}
}

// Features: once-per-target skills, cast end.
//
// A skill a target takes once is recorded from the server's answer to the
// cast in flight, so before that answer ends the cast.
func TestSpecOrderOnceCastBeforeCastEnd(t *testing.T) {
	s := fighting(t, specConfig(), me(botclient.SorcererID, 40, 0), knows(botclient.SkillSurrenderToFire))
	s.castWithin(firstSoon, botclient.SkillSurrenderToFire)
	s.feed(answered(botclient.SkillSurrenderToFire, firstWolf))
	if got := casts(s.framesFor(30*time.Second), botclient.SkillSurrenderToFire); got != 0 {
		t.Fatalf("cast %d more times on the same target", got)
	}
}

// Features: caster stop, cast end.
//
// The server stops a walking caster where it casts from. The bot stands there
// too, which takes the cast still in flight when its answer is read.
func TestSpecOrderStandCasterBeforeCastEnd(t *testing.T) {
	s := fighting(t, specConfig(), me(botclient.DwarvenFighterID, orderLevel, 0),
		knows(botclient.SkillSpoil))
	s.castWithin(firstSoon, botclient.SkillSpoil)
	stop := botclient.Point{X: -40, Y: 25}
	use := answered(botclient.SkillSpoil, firstWolf)
	use.CasterPos = stop
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: -400}}, use)
	s.want(20*time.Second, "attacked", botwire.ClientAction{ObjectID: firstWolf, Origin: botwire.Point{X: stop.X, Y: stop.Y}})
}
