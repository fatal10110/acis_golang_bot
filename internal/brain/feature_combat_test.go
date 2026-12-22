package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
)

// combatRig is a brain with the combat feature alone, and the arms the spec
// driver steps.
func combatRig(t *testing.T) (*arms, *combat.Combat) {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1 << botclient.FeatureCombat
	cfg.Persona.BlacklistFor = time.Minute
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: 1177, Level: 1}}}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	var table []featureEntry
	for _, e := range features() {
		if e.place == "combat" {
			table = append(table, e)
		}
	}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, table)
	r.b.Start(t0)
	c := peek[*combat.Combat](r.b, "combat")
	if c == nil {
		t.Fatal("the persona names combat and the brain holds none")
	}
	return &arms{r: r, now: t0}, c
}

func attackOn(id int32) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActAttack)
	a.SetObject(id)
	a.SetPayload(botwire.EncodeAction(id, botclient.Point{}))
	return a
}

func castOnID(skill, id int32) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActCast)
	a.SetObject(id)
	a.SetSkill(skill)
	a.SetOpens(true)
	a.SetPayload(botwire.EncodeRequestMagicSkillUse(skill, false))
	return a
}

// TestCombatSentHooks: the frames a decision sends reach combat through the
// kernel's sent list, each for the kinds it declared.
func TestCombatSentHooks(t *testing.T) {
	a, c := combatRig(t)
	b := a.r.b
	const mob = int32(0x20000001)
	if ok, err := b.send(attackOn(mob), a.now); !ok || err != nil {
		t.Fatalf("send attack: %v %v", ok, err)
	}
	if c.EngagedOn() != mob || c.OpenedOn() != mob {
		t.Errorf("after the attack engaged %d opened %d, want the target", c.EngagedOn(), c.OpenedOn())
	}
	a.now = a.now.Add(time.Second)
	var move botclient.Action
	move.SetKind(botclient.ActMove)
	move.SetPayload(botwire.EncodeMoveBackwardToLocation(botclient.Point{X: 5}, botclient.Point{}))
	if ok, err := b.send(move, a.now); !ok || err != nil {
		t.Fatalf("send move: %v %v", ok, err)
	}
	if c.EngagedOn() != 0 {
		t.Error("a move leaves the attack in flight")
	}
	if ok, err := b.send(castOnID(1177, mob), a.now); !ok || err != nil {
		t.Fatalf("send cast: %v %v", ok, err)
	}
	if !c.CastPending(a.now.Add(time.Second)) {
		t.Error("the cast sent is not pending")
	}
	if s, o, _ := c.LastCast(); s != 1177 || o != mob {
		t.Errorf("LastCast = %d on %d, want the cast sent", s, o)
	}
}

// TestCombatOwnCastDerivedEvent: the bot's own MagicSkillUse is the derived
// event of its cast answered, which ends the wait; another's is not.
func TestCombatOwnCastDerivedEvent(t *testing.T) {
	a, c := combatRig(t)
	b := a.r.b
	const mob = int32(0x20000001)
	if ok, err := b.send(castOnID(1177, mob), a.now); !ok || err != nil {
		t.Fatalf("send cast: %v %v", ok, err)
	}
	other := botclient.MagicSkillUse{CasterID: mob, TargetID: self, SkillID: 1177}
	if end, err := b.QueueArm([]botclient.Event{other}, a.now.Add(time.Second)); end || err != nil {
		t.Fatalf("the brain ended: %v", err)
	}
	if !c.CastPending(a.now.Add(time.Second)) {
		t.Error("another creature's cast answered the bot's")
	}
	own := botclient.MagicSkillUse{CasterID: self, TargetID: mob, SkillID: 1177, HitTime: time.Second}
	if end, err := b.QueueArm([]botclient.Event{own}, a.now.Add(time.Second)); end || err != nil {
		t.Fatalf("the brain ended: %v", err)
	}
	if c.CastPending(a.now.Add(time.Second)) {
		t.Error("the bot's own MagicSkillUse left the cast pending")
	}
}

// TestCombatArmHandlers: the arm's inline writes the lists name: a refused
// click and a death end the attack in flight.
func TestCombatArmHandlers(t *testing.T) {
	a, c := combatRig(t)
	b := a.r.b
	const mob = int32(0x20000001)
	for _, ev := range []botclient.Event{botclient.ActionFailed{}, botclient.Die{ObjectID: mob}, botclient.TargetUnselected{ObjectID: self}, botclient.AutoAttackStop{ObjectID: self}} {
		if ok, err := b.send(attackOn(mob), a.now); !ok || err != nil {
			t.Fatalf("send attack: %v %v", ok, err)
		}
		if c.EngagedOn() != mob {
			t.Fatal("the attack is not in flight")
		}
		a.now = a.now.Add(time.Second)
		if end, err := b.QueueArm([]botclient.Event{ev}, a.now); end || err != nil {
			t.Fatalf("the brain ended: %v", err)
		}
		if c.EngagedOn() != 0 {
			t.Errorf("%T left the attack in flight", ev)
		}
	}
}

// TestCombatOffAddsNothing: a persona that does not name combat gets none of its
// handlers or hooks, and the kernel's walker is built only for a feature that
// wires it.
func TestCombatOffAddsNothing(t *testing.T) {
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1 << botclient.FeatureDeath
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	var table []featureEntry
	for _, e := range features() {
		if e.place == "combat" {
			table = append(table, e)
		}
	}
	b := newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, table)
	if peek[*combat.Combat](b, "combat") != nil {
		t.Error("a brain whose set lacks combat holds one")
	}
	for _, name := range []string{"engaged", "once", "castAt", "walk"} {
		if _, ok := b.lists.handlers[name]; ok {
			t.Errorf("handler %q is registered with the feature off", name)
		}
	}
	if len(b.sends.hooks) != 0 {
		t.Errorf("hooks %v are supplied with the feature off", b.sends.hooks)
	}
}

// TestKernelWalker: the first feature that asks builds the walker with the
// kernel's calls on it: its observe in the template, the walk's wake source,
// its sent hook and the question cleared before each decision.
func TestKernelWalker(t *testing.T) {
	a, _ := combatRig(t)
	b := a.r.b
	if b.kernelValues().walker == nil || b.walker() != b.kernelValues().walker {
		t.Fatal("the walker is not the brain's one")
	}
	for _, name := range []string{"walk"} {
		if _, ok := b.lists.handlers[name]; !ok {
			t.Errorf("handler %q is not registered", name)
		}
	}
	if _, ok := b.sends.hooks["walkSent"]; !ok {
		t.Error("the walker's sent hook is not supplied")
	}
	if _, ok := b.rules.calls["walkAsked"]; !ok {
		t.Error("the walker's decision call is not supplied")
	}
	if len(b.wakes) == 0 {
		t.Error("the walk's wake source is not supplied")
	}
	if stand := b.sitStand(); stand != &b.kernelValues().stand || b.sitStand() != stand {
		t.Error("the sit/stand toggle is not one")
	}
	if b.walkHooks() != &b.kernelValues().late {
		t.Error("the walker's late hooks are not the kernel's")
	}
}
