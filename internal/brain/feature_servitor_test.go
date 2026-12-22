package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// servitorRig is a brain with the combat, spots, rest and servitor entries of
// the table, a persona naming fs.
func servitorRig(t *testing.T, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"combat", "spots", "rest", "servitor"}, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestServitorEntry holds the entry to its form: the feature Servitor at the
// place servitor with the tag servitor; on, the rows "servitor" and "summon",
// combat's three order hooks and the spots' Servitor are supplied, and the
// value is read by the layers above through peek; off, none of them is.
func TestServitorEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "servitor" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureServitor || entry.wire == nil || !slices.Equal(entry.tags, []string{"servitor"}) {
		t.Fatalf("the table holds %+v for servitor, want the Servitor feature with a wire and the tag servitor", entry)
	}
	on := servitorRig(t, botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeatureServitor)
	if peek[*servitor.Servitor](on.b, "servitor") == nil {
		t.Fatal("the persona names servitor and the brain holds none")
	}
	for _, name := range []string{"servitor", "summon"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %s is supplied", name)
		}
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h.ServitorOrder == nil || h.ServitorLeading == nil || h.ServitorStop == nil {
		t.Errorf("combat's servitor hooks are not all set: %+v", h)
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h.Servitor == nil {
		t.Error("the spots' Servitor is not set by the servitor")
	}
	for _, name := range []string{"upkeepSent", "servitorSent"} {
		if _, ok := on.b.sends.hooks[name]; !ok {
			t.Errorf("the sent hook %s is not supplied", name)
		}
	}

	off := servitorRig(t, botclient.FeatureCombat, botclient.FeatureSpots)
	if peek[*servitor.Servitor](off.b, "servitor") != nil {
		t.Error("a brain whose set lacks servitor holds one")
	}
	for _, name := range []string{"servitor", "summon"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %s is supplied with the feature off", name)
		}
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h.ServitorOrder != nil || h.ServitorLeading != nil || h.ServitorStop != nil {
		t.Error("combat's servitor hooks are set with servitor off")
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h.Servitor != nil {
		t.Error("the spots' Servitor is set with servitor off")
	}
	if len(off.b.sends.hooks) != 0 && (off.b.sends.hooks["upkeepSent"].run != nil || off.b.sends.hooks["servitorSent"].run != nil) {
		t.Error("a sent hook of servitor is supplied with the feature off")
	}
}

// TestServitorSentHooks holds the two send hooks to their kinds: an order sent
// is recorded, so combat's hooks see it (no second 22 onto the same target).
func TestServitorSentHooks(t *testing.T) {
	r := servitorRig(t, botclient.FeatureCombat, botclient.FeatureServitor)
	w := r.b.world
	w.Apply(botclient.PetInfo{SummonType: botclient.SummonServitor, ObjectID: 0x10000123, TemplateID: 14111, CurHP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 0x20000001, NPCID: 20001, Attackable: true}, t0)
	w.Target = 0x20000001
	h := peek[*combat.Combat](r.b, "combat").Hooks()
	a, ok := h.ServitorOrder(0x20000001, t0)
	if !ok || a.Kind() != botclient.ActServitorAttack {
		t.Fatalf("ServitorOrder = %v (%v), want the attack order", ok, a.Kind())
	}
	if string(a.Payload()) != string(botwire.EncodeRequestActionUse(botwire.ActionServitorAttack)) {
		t.Errorf("the order's payload is % x", a.Payload())
	}
	hook := r.b.sends.hooks["servitorSent"]
	if !hook.reads(botclient.ActServitorAttack) || !hook.reads(botclient.ActServitorStop) || hook.reads(botclient.ActCast) {
		t.Errorf("servitorSent reads %v", hook.kinds)
	}
	hook.run(a, t0)
	if _, ok := h.ServitorOrder(0x20000001, t0.Add(time.Second)); ok {
		t.Error("a second order onto the same target within the retry")
	}
	r.b.cfg.Persona.ServitorLead = 5 * time.Second
	if !h.ServitorLeading(0x20000001, t0.Add(time.Second)) {
		t.Error("the lead does not follow the persona's ServitorLead")
	}
	if !r.b.sends.hooks["upkeepSent"].reads(botclient.ActCast) {
		t.Error("upkeepSent does not read casts")
	}
}

// warlockRig is a brain of the servitor feature for a level 40 Warlock (class
// 14) that knows the skills and has its servitor out beside it, with a
// datapack whose servitor buffs the bot can afford.
func warlockRig(t *testing.T, skills ...int32) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1<<botclient.FeatureCombat | 1<<botclient.FeatureSpots | 1<<botclient.FeatureServitor
	cfg.Persona.RebuffBefore, cfg.Persona.ServitorLines, cfg.Persona.Role = time.Minute, true, botclient.RoleDamage
	sk := make(map[datapack.SkillRef]datapack.Skill)
	known := make([]botclient.KnownSkill, len(skills))
	for i, id := range skills {
		known[i] = botclient.KnownSkill{ID: id, Level: 1}
		sk[datapack.SkillRef{ID: id, Level: 1}] = datapack.Skill{
			Type: "BUFF", Target: "SUMMON", CastRange: 400, MPConsume: 10,
			Effects: []datapack.Effect{{Name: "Buff", Time: 1200}},
		}
	}
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}, Skills: sk}, botclient.SupplyConfig{})
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Self.ClassID, w.Self.Level, w.Self.MP, w.Self.MaxMP = 14, 40, 100, 100
	w.Apply(botclient.SkillList{Skills: known}, t0)
	w.Apply(botclient.PetInfo{SummonType: botclient.SummonServitor, ObjectID: 0x10000123, TemplateID: 14111, CurHP: 100, MaxHP: 100}, t0)
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"combat", "spots", "servitor"}, e.place) {
			table = append(table, e)
		}
	}
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	r.b.publishBuild()
	return r
}

// TestServitorHandlers holds the five handlers the entry registers to their
// lists, and to the effect of the event each answers: a refusal (1864) holds the
// orders, the bot's own servitor buff cast and its cancel set and drop the
// buff's time, a servitor's death is counted once.
func TestServitorHandlers(t *testing.T) {
	r := warlockRig(t, 1140, 1139, 1141, 1144)
	b := r.b
	for _, name := range []string{"servitorRefused", "servitorBuffStarted", "servitorBuffCanceled", "servitorDied", "pet"} {
		if _, ok := b.lists.handlers[name]; !ok {
			t.Errorf("handler %q is not registered", name)
		}
	}
	arm := func(now time.Time, ev ...botclient.Event) {
		t.Helper()
		if end, err := b.QueueArm(ev, now); end || err != nil {
			t.Fatalf("the brain ended: %v", err)
		}
	}
	s := peek[*servitor.Servitor](b, "servitor")
	const servitorID = int32(0x10000123)
	// buff sends the next servitor buff due at now and reports its skill.
	buff := func(now time.Time) int32 {
		t.Helper()
		a, ok := s.Buff(now)
		if !ok {
			t.Fatalf("no servitor buff is due at %v", now)
		}
		if sent, err := b.send(a, now); !sent || err != nil {
			t.Fatalf("send buff: %v %v", sent, err)
		}
		return a.Skill()
	}
	step := 10 * time.Second // beyond the buffs' retry
	now := t0.Add(time.Second)
	first := buff(now)
	// The answered cast of the first buff on the servitor starts its time: the
	// next buff due is another skill.
	now = now.Add(step)
	arm(now, botclient.MagicSkillUse{CasterID: self, TargetID: servitorID, SkillID: first, Level: 1, HitTime: 4 * time.Second})
	now = now.Add(step)
	second := buff(now)
	if second == first {
		t.Fatalf("servitorBuffStarted: buff %d is due again after its cast started", first)
	}
	// The cast of the second is canceled before it hits: its record is dropped
	// and the same buff is due again.
	now = now.Add(step)
	arm(now, botclient.MagicSkillUse{CasterID: self, TargetID: servitorID, SkillID: second, Level: 1, HitTime: time.Minute})
	arm(now.Add(time.Second), botclient.MagicSkillCanceled{CasterID: self})
	now = now.Add(time.Minute) // past the buffs' retry
	if got := buff(now); got != second {
		t.Errorf("servitorBuffCanceled: buff %d is due, want %d again after its cast was canceled", got, second)
	}

	// A refusal (1864) holds the orders for two seconds and no longer.
	w := b.world
	w.Apply(botclient.NPCInfo{ObjectID: 0x20000001, NPCID: 20001, Attackable: true}, now)
	w.Target = 0x20000001
	h := peek[*combat.Combat](b, "combat").Hooks()
	arm(now, botclient.SystemMessage{ID: 1864})
	if _, ok := h.ServitorOrder(0x20000001, now.Add(time.Second)); ok {
		t.Error("servitorRefused: an order goes out within the hold")
	}
	if _, ok := h.ServitorOrder(0x20000001, now.Add(3*time.Second)); !ok {
		t.Error("servitorRefused: the hold outlasts its two seconds")
	}
}
