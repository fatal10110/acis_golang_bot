package botclient_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// The causes of the rest rule's decisions (#1068) and the two rests of it that
// had no reason: the town spell's, and a pvp party's.

// causeRegistry counts every cause of rule rest, by the presets of presets.
func causeRegistry(presets ...string) *botmetrics.Registry {
	return botmetrics.NewRegistryWithNames(botmetrics.Names{
		Rules: botclient.RuleNames(), Presets: presets, RestCauses: botclient.RestCauseNames(),
	})
}

// causes are the rest causes counted so far, by "preset/cause". They always
// add up to the rest decisions the rule counter holds for the preset.
func causes(t *testing.T, reg *botmetrics.Registry, at time.Time) map[string]uint64 {
	t.Helper()
	snap := reg.Collect(at)
	var total, rest uint64
	for _, n := range snap.RestCausesByPreset {
		total += n
	}
	for key, n := range snap.RulesByPreset {
		if len(key) > 5 && key[len(key)-5:] == "/rest" {
			rest += n
		}
	}
	if total != rest {
		t.Fatalf("the causes add up to %d, the decisions of rule rest to %d: %v of %v", total, rest, snap.RestCausesByPreset, snap.RulesByPreset)
	}
	return snap.RestCausesByPreset
}

// Features: rest, party.
//
// Each decision of rule rest is counted by what holds the bot: HP or MP under
// its sit level, HP or MP between its levels, the wait of a party member for
// its leader, the stand-up; and the causes of a preset add up to its rest
// decisions.
func TestSpecRestCauses(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, reg *botmetrics.Registry) *spec
		want []string
	}{
		{"HP under the sit level", func(t *testing.T, reg *botmetrics.Registry) *spec {
			s := causeSpec(t, reg, restConfig())
			s.feed(vitals(35, 100))
			s.sits()
			s.keepsPosture(5 * time.Second)
			return s
		}, []string{"other/hp"}},
		{"MP under the sit level", func(t *testing.T, reg *botmetrics.Registry) *spec {
			s := causeSpec(t, reg, restConfig())
			s.feed(vitals(100, 20))
			s.sits()
			s.keepsPosture(5 * time.Second)
			return s
		}, []string{"other/mp"}},
		{"HP held between its levels", func(t *testing.T, reg *botmetrics.Registry) *spec {
			s := causeSpec(t, reg, restConfig())
			s.feed(vitals(35, 100))
			s.sits()
			s.feed(vitals(60, 100))
			s.keepsPosture(5 * time.Second)
			return s
		}, []string{"other/hp", "other/hp_band"}},
		{"MP held between its levels, then the stand", func(t *testing.T, reg *botmetrics.Registry) *spec {
			s := causeSpec(t, reg, restConfig())
			s.feed(vitals(100, 20))
			s.sits()
			s.feed(vitals(100, 60))
			s.keepsPosture(5 * time.Second)
			s.feed(vitals(100, 95))
			s.stands()
			return s
		}, []string{"other/mp", "other/mp_band", "other/stand"}},
		{"a party member waiting for its leader", func(t *testing.T, reg *botmetrics.Registry) *spec {
			cfg := restConfig()
			cfg.Metrics = reg.NewBot()
			s := restMember(t, cfg, true)
			s.feed(vitals(35, 100))
			s.sits()
			s.feed(vitals(60, 100))
			s.keepsPosture(5 * time.Second)
			return s
		}, []string{"other/hp", "other/leader"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := causeRegistry()
			s := tc.run(t, reg)
			if got := slices.Sorted(maps.Keys(causes(t, reg, s.now))); !slices.Equal(got, tc.want) {
				t.Errorf("rest causes %q, want %q", got, tc.want)
			}
		})
	}
}

// causeSpec is a spec of cfg counting into a bot of reg.
func causeSpec(t *testing.T, reg *botmetrics.Registry, cfg botclient.BrainConfig) *spec {
	t.Helper()
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), knows(botclient.SkillWindStrike))
	return s
}

// Features: rest.
//
// The causes are counted by the preset the bot plays, as the rules are.
func TestSpecRestCausesByPreset(t *testing.T) {
	reg := causeRegistry("farmer", "pvp")
	cfg := restConfig()
	cfg.Metrics = reg.NewBot()
	s := newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, brain func(botclient.Sender) botclient.Stepped) botclient.Stepped {
		return brain(out)
	}, func(c *botclient.BotConfig) { c.Preset = "pvp" })
	s.enter(me(0, 20, 0), knows(botclient.SkillWindStrike))
	s.feed(vitals(100, 20))
	s.sits()
	s.keepsPosture(5 * time.Second)
	if got := slices.Sorted(maps.Keys(causes(t, reg, s.now))); !slices.Equal(got, []string{"pvp/mp"}) {
		t.Errorf("rest causes %q, want pvp/mp", got)
	}
}

// townSpell is a bot of the town persona in its town spell (it hops and has
// no spot registry), with the levels restConfig has: it sits under 30 % MP, or
// under 50 % where it knows an attack, and stands at 90.
func townSpell() botclient.BrainConfig {
	cfg := restConfig()
	p := &cfg.Persona
	p.Newbie.MaxLevel = 0
	p.IdleChance = 0
	p.Town = botclient.TownPolicy{HopMin: time.Hour, HopMax: 2 * time.Hour, MaxPrice: 50000, Reach: 8000}
	return cfg
}

// Features: rest.
//
// In its town spell a bot has no fight to keep an MP reserve for, and refills
// standing: it sits under its sit level only, and stands restBand (10 points)
// over it. The same bot out of the town spell holds its reserve and StandMP.
func TestSpecRestTownSpell(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cfg    func() botclient.BrainConfig
		mp     int32
		sits   bool
		stands int32 // the MP at which a seated bot stands, 0 for none within 90
	}{
		{"town spell, MP under the reserve and over the sit level", townSpell, 40, false, 0},
		{"town spell, MP under the sit level", townSpell, 25, true, 40},
		{"the same bot out of town, under the reserve", restConfig, 40, true, 90},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, tc.cfg())
			s.enter(me(0, 20, 0), knows(botclient.SkillWindStrike))
			s.feed(vitals(100, tc.mp))
			if !tc.sits {
				s.keepsPosture(20 * time.Second)
				return
			}
			s.sits()
			s.feed(vitals(100, tc.stands-1))
			s.keepsPosture(8 * time.Second)
			s.feed(vitals(100, tc.stands))
			s.stands()
		})
	}
}

// Features: rest, party.
//
// The party rules reach a persona that fights players (a pvp preset): its
// leader takes no MP rest while the party is healthy and its member stands with
// its leader, as any damage dealer's. A level of its own still keeps them off.
func TestSpecRestPartyPvP(t *testing.T) {
	pvp := func(p *botclient.Persona) { p.PvP = botclient.PvPPolicy{Hunt: true, Arenas: true, Siege: true} }
	mystic := crewMember(abelID, "Abel", botclient.ClassHumanMystic, 300)
	t.Run("a leader of a healthy party", func(t *testing.T) {
		cfg := restLead(t)
		pvp(&cfg.Persona)
		s := leads(t, cfg, strongRogue(), mystic)
		s.keepsPosture(2 * time.Second)
		s.feed(vitals(100, 19))
		s.keepsPosture(8 * time.Second)
	})
	t.Run("a leader with a level of its own", func(t *testing.T) {
		cfg := restLead(t)
		pvp(&cfg.Persona)
		cfg.Persona.SitMP = 20
		s := leads(t, cfg, strongRogue(), mystic)
		s.keepsPosture(2 * time.Second)
		s.feed(vitals(100, 19))
		s.sits()
	})
	t.Run("a member stands with its leader", func(t *testing.T) {
		cfg := partyRogue()
		cfg.Persona.Buffs = nil
		pvp(&cfg.Persona)
		s := behind(t, cfg, true, botclient.SkillWindStrike)
		s.feed(leaderPosture(botclient.WaitSitting), vitals(100, 19))
		s.sits()
		s.feed(leaderPosture(botclient.WaitStanding))
		s.keepsPosture(3 * time.Second)
		s.feed(vitals(100, 20))
		s.stands()
	})
}
