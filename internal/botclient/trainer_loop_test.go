package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// Gludio's two trainers of the human fighter lines, Audiberti and Leona
// (data/xml/npcs/30000-30999.xml teachTo 1 and 4 among others;
// spawnlist/19_21.xml), the class trainers within TrainerReach of the
// bots of #1049.
const (
	gludioAudiberti int32 = 30325
	gludioLeona     int32 = 30326
	leonaObj              = int32(0x20000020)
	audibertiObj          = int32(0x20000021)
)

// newGludioFighter is the recorded case of #1049: a level 27 Warrior with
// SP for a wanted skill, both Gludio trainers of its class known to its
// travel map, the persona's one wanted skill Power Strike (3), its log
// kept in logs.
func newGludioFighter(t *testing.T, logs *bytes.Buffer) *Brain {
	t.Helper()
	p := DefaultPersona()
	p.IdleChance = 0
	p.Buffs = []Buff{}
	p.Newbie.MaxLevel = 0
	p.LearnSkills = map[int32][]int32{classWarrior: {3}, classKnight: {3}}
	b, _ := newTestBrain(t, p)
	b.log = slog.New(slog.NewTextHandler(logs, nil))
	s := &b.world.Self
	s.ClassID, s.Level, s.SP = classWarrior, 27, 100000
	b.cfg.Travel = &TravelMap{trainers: map[int32][]int32{
		classWarrior: {gludioAudiberti, gludioLeona},
		classKnight:  {gludioAudiberti, gludioLeona},
	}}
	return b
}

// inSight puts both Gludio trainers in sight within visitArrive.
func inSight(b *Brain) {
	b.world.Apply(NPCInfo{ObjectID: leonaObj, NPCID: gludioLeona, Pos: Point{X: 250}}, t0)
	b.world.Apply(NPCInfo{ObjectID: audibertiObj, NPCID: gludioAudiberti, Pos: Point{X: 260, Y: 100}}, t0)
}

// TestTrainerErrandBounded reproduces #1049: a trainer errand that never
// reaches its trainer's list (the page never opens, the skill list link
// goes unanswered, the walk to a spawn finds no way) shuns each trainer
// for visitShunFor and, before the bound, took the next try once the shun
// ran out, every 10 minutes for as long as the level lasted. The errand
// now gives up at trainerErrandFor until the next level, with an INFO line,
// and rule "train" decides nothing more at that level.
func TestTrainerErrandBounded(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain)
		// answer is the server's answer, the next second, to action a.
		answer func(a Action) []Event
		// walks: the errand only walks, each walk failing in its first
		// decision, so rule "train" decides nothing, and the walk's
		// template stays shunned past the give-up.
		walks bool
	}{
		{
			name:  "the page never opens",
			setup: inSight,
			answer: func(a Action) []Event {
				if a.kind == actSelect {
					return []Event{MyTargetSelected{ObjectID: a.object}}
				}
				return nil
			},
		},
		{
			name:  "the skill list never comes",
			setup: inSight,
			answer: func(a Action) []Event {
				switch a.kind {
				case actSelect:
					return []Event{MyTargetSelected{ObjectID: a.object}}
				case actTalk:
					return []Event{NpcHtmlMessage{ObjectID: a.object, HTML: trainerPage(a.object)}}
				}
				return nil
			},
		},
		{
			// Both spawns inside the walled pocket: no route there.
			name: "the walk finds no way",
			setup: func(b *Brain) {
				walkOn(t, b)
				b.persona.TrainerReach = 1 << 20
				b.cfg.Travel.spawns = map[int32][]Point{
					gludioLeona:     {scenePoint(geotest.PocketInside, 0, 0)},
					gludioAudiberti: {scenePoint(geotest.PocketInside, 1, 0)},
				}
			},
			answer: func(Action) []Event { return nil },
			walks:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			b := newGludioFighter(t, &logs)
			tt.setup(b)
			var next []Event
			trains, late := 0, 0
			for sec := 1; sec <= 3600; sec++ {
				now := at(time.Duration(sec) * time.Second)
				if err := b.handle(next, now); err != nil {
					t.Fatalf("at %ds: handle: %v", sec, err)
				}
				next = nil
				rule, a := b.decide(now)
				if rule == "train" {
					trains++
					// Past the first shun: the next try of a looping errand.
					if now.Sub(t0) > visitShunFor {
						late++
					}
				}
				if a.kind == actHold {
					continue
				}
				if _, err := b.send(a, now); err != nil {
					t.Fatalf("at %ds: send: %v", sec, err)
				}
				if rule == "train" {
					next = tt.answer(a)
				}
			}
			if trains == 0 && !tt.walks {
				t.Fatal("the errand never ran")
			}
			if late != 0 {
				t.Fatalf("rule train decided %d times past the first shun, want none", late)
			}
			if tr := &b.train; tr.doneLevel != 27 || tr.needSP != 0 || !tr.since.IsZero() || tr.npc != 0 || tr.walk.active() {
				t.Fatalf("train = done %d needSP %d since %v npc %d walk %+v, want given up at 27 until the next level",
					tr.doneLevel, tr.needSP, tr.since, tr.npc, tr.walk)
			}
			line := logs.String()
			if strings.Count(line, "trainer: giving up until the next level") != 1 || !strings.Contains(line, "level=27") {
				t.Fatalf("log = %q, want one give-up line at level 27", line)
			}
			// The next level makes a visit due again.
			b.world.Self.Level = 28
			if b.train.since = (time.Time{}); !b.startVisit(at(3601*time.Second)) && !tt.walks {
				t.Fatal("no visit due at the next level")
			}
		})
	}
}

// TestTrainHeldByParty checks a bot whose party needs it holds no trainer
// errand (#1049): a leader whose party carries a stranded member and farms
// no spot yet, and a member its party carries; a visit under way is
// dropped. A leader carrying nobody, or farming its spot, and a member not
// carried still visit.
func TestTrainHeldByParty(t *testing.T) {
	carryLead := func(b *Brain, carried bool) {
		claims := NewPartyClaims()
		if carried {
			claims.carry("Mate", true, 0)
		}
		b.cfg.PartyClaims = claims
		b.cfg.link = newSlotLink(standing{})
		b.setPartySlot(lead("Mate"))
		b.world.Apply(leadWindow(mate(slotMateID, 15)), t0)
		b.world.Party.Members[slotMateID].Name = "Mate"
	}
	tests := []struct {
		name      string
		setup     func(t *testing.T, b *Brain)
		wantTrain bool
	}{
		{name: "no party", wantTrain: true},
		{name: "leader carrying nobody", setup: func(_ *testing.T, b *Brain) { carryLead(b, false) }, wantTrain: true},
		{name: "leader carrying a stranded member, no spot", setup: func(_ *testing.T, b *Brain) { carryLead(b, true) }},
		{name: "leader carrying, farming its spot", setup: func(_ *testing.T, b *Brain) {
			carryLead(b, true)
			b.spot.held = true
		}, wantTrain: true},
		{name: "member not carried", setup: func(t *testing.T, b *Brain) {
			joinMember(t, b, joinSlot, memberParty, Point{X: -300})
		}, wantTrain: true},
		{name: "member carried", setup: func(t *testing.T, b *Brain) {
			joinMember(t, b, joinSlot, memberParty, Point{X: -300})
			b.partyStrand.carried = true
		}},
		{name: "member carried mid-visit", setup: func(t *testing.T, b *Brain) {
			joinMember(t, b, joinSlot, memberParty, Point{X: -300})
			b.partyStrand.carried = true
			b.train.npc, b.train.since = trainerObj, t0
			b.train.v = npcVisit{npcID: 30022, at: Point{X: 300}, obj: trainerObj}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTrainerBrain(t, 500)
			if tt.setup != nil {
				tt.setup(t, b)
			}
			rule, a := b.decide(at(time.Second))
			if train := rule == "train"; train != tt.wantTrain {
				t.Fatalf("decide = %q %d, want train %v", rule, a.kind, tt.wantTrain)
			}
			if !tt.wantTrain && (b.train.npc != 0 || !b.train.since.IsZero() || b.train.doneLevel != 0) {
				t.Fatalf("train = %+v, want no visit, still due", b.train)
			}
		})
	}
}

// TestTrainerBoundPerLevel checks the errand's bound starts again on a new
// level: an errand begun at level 27 and still running when the bot reaches
// 28 does not give up at 28 on the time it spent at 27.
func TestTrainerBoundPerLevel(t *testing.T) {
	var logs bytes.Buffer
	b := newGludioFighter(t, &logs)
	inSight(b)
	b.train.since, b.train.sinceLevel = t0, 27
	b.world.Self.Level = 28
	now := at(trainerErrandFor + time.Minute)
	if rule, _ := b.decide(now); rule != "train" {
		t.Fatalf("rule = %q, want train at the new level", rule)
	}
	if tr := &b.train; tr.doneLevel != 0 || !tr.since.Equal(now) || tr.sinceLevel != 28 {
		t.Fatalf("train = done %d since %v level %d, want the bound started again at 28",
			tr.doneLevel, tr.since, tr.sinceLevel)
	}
	if strings.Contains(logs.String(), "giving up") {
		t.Fatalf("log = %q, want no give-up", logs.String())
	}
}
