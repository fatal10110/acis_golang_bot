package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// The specs of #1604, the new brain's: a dead bot in no party waits for a
// player in reach to raise it, and bots raise dead strangers.

func init() {
	registerSpecs(
		TestSpecBystanderDeathWaits,
		TestSpecBystanderDeathWithNobodyRestarts,
		TestSpecBystanderGoneRestartsEarly,
		TestSpecBystanderRaiseIsAccepted,
		TestSpecBystanderAfterTheRestartHoldsNoRetry,
		TestSpecStrangerIsRaised,
		TestSpecStrangerIsLeft,
		TestSpecStrangerRaisesAreBounded,
		TestSpecStrangerScrollKeepsOne,
		TestSpecStrangerAfterTheParty,
		TestSpecStrangerCastIsNotInterrupted,
		TestSpecStrangerBehindAWallIsLeft,
		TestSpecBystanderWaitsOnceOutOfTheZone,
		TestSpecStrangerOnceFoughtOrHelping,
		TestSpecStrangerNearestFirst,
		TestSpecStrangerOfferedAlready,
		TestSpecStrangerBesideADeadlyMonsterIsLeft,
		TestSpecStrangerAfterACutWalk,
		TestSpecStrangerWalkIsHeld,
		TestSpecStrangerWalkEnds,
		TestSpecStrangerScrollOnReuse,
	)
}

const (
	passerID    = int32(0x30000050)
	passerName  = "Passer"
	passerPetID = int32(0x20000050)
	// The raise's other numbers: the Scroll of Resurrection and the Blessed one.
	scrollItemID, blessedItemID = int32(737), int32(3936)
)

// passer is another player at at, alive or dead.
func passer(at botclient.Point, dead bool) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: passerID, Name: passerName, Pos: at, Dead: dead}
}

// nearBy is a passer's position well inside the reach.
var nearBy = botclient.Point{X: 200}

// soloBot is a level 20 bot in no party that has played past its entry, the
// events of seen in its sight.
func soloBot(t *testing.T, cfg botclient.BrainConfig, seen ...botclient.Event) *logged {
	t.Helper()
	if !onNewBrain(t) {
		t.Skip("the bystander wait is the new brain's")
	}
	l := newLogged(t, cfg)
	l.enter(append([]botclient.Event{me(0, 20, 0)}, seen...)...)
	l.settle()
	return l
}

// restarts counts the restart requests of the next d.
func (l *logged) restarts(d time.Duration) int {
	l.t.Helper()
	return countFrames[botwire.ClientRequestRestartPoint](l.framesFor(d))
}

// restartRecord is the one "bot: restart" record, which must carry reason and
// wait_s.
func (l *logged) restartRecord(reason string, waitS float64) {
	l.t.Helper()
	r := l.record("bot: restart")
	if r["reason"] != reason || r["wait_s"] != waitS {
		l.t.Fatalf("restart record = %v, want reason %q and wait_s %v", r, reason, waitS)
	}
}

// Features: death.
//
// A solo bot that dies with a living player in reach asks for no restart before
// the minute is over, and asks on the first decision after.
func TestSpecBystanderDeathWaits(t *testing.T) {
	l := soloBot(t, specConfig(), passer(nearBy, false))
	died := l.now
	l.feed(sessionDie(true))
	if n := l.restarts(59 * time.Second); n != 0 {
		t.Fatalf("%d restarts inside the wait", n)
	}
	l.want(3*time.Second, "dead", sessionRestart)
	if d := l.now.Sub(died); d < time.Minute {
		t.Fatalf("restart %s after the death, want a minute or more", d)
	}
	l.restartRecord("bystander_elapsed", 60)
}

// Features: death.
//
// With nobody living in reach other than its killer the bot restarts as before:
// at once. The wait also leaves a death with karma and one in a combat zone as
// they were, and a wait of 0 is none.
func TestSpecBystanderDeathWithNobodyRestarts(t *testing.T) {
	hit := botclient.Attack{AttackerID: passerID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 50}}}
	for _, tt := range []struct {
		name   string
		config func(*botclient.BrainConfig)
		seen   []botclient.Event
		before []botclient.Event
	}{
		{name: "nobody in sight"},
		{name: "out of reach", seen: []botclient.Event{passer(botclient.Point{X: 1600}, false)}},
		{name: "a dead player", seen: []botclient.Event{passer(nearBy, true)}},
		{name: "a monster", seen: []botclient.Event{monster(passerPetID, 20001, nearBy)}},
		{name: "only the killer", seen: []botclient.Event{passer(nearBy, false)}, before: []botclient.Event{hit}},
		{name: "only the killer's summon", seen: []botclient.Event{passer(nearBy, false)}, before: []botclient.Event{
			botclient.NPCInfo{ObjectID: passerPetID, NPCID: 12077, Summon: true, Attackable: true, Title: passerName, Pos: nearBy},
			botclient.Attack{AttackerID: passerPetID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 50}}},
		}},
		{name: "karma", seen: []botclient.Event{passer(nearBy, false)}, before: []botclient.Event{botclient.UserInfo{ObjectID: selfID, Name: "bot1", Level: 20, HP: 100, MaxHP: 100, Karma: 100}}},
		{name: "a combat zone", seen: []botclient.Event{passer(nearBy, false)}, before: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}}},
		{name: "no wait", config: func(cfg *botclient.BrainConfig) { cfg.Persona.Recover.BystanderWait = 0 }, seen: []botclient.Event{passer(nearBy, false)}},
		{name: "no reach", config: func(cfg *botclient.BrainConfig) { cfg.Persona.Recover.BystanderReach = 0 }, seen: []botclient.Event{passer(botclient.Point{}, false)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			if tt.config != nil {
				tt.config(&cfg)
			}
			l := soloBot(t, cfg, tt.seen...)
			l.feed(tt.before...)
			l.feed(sessionDie(true))
			l.want(3*time.Second, "dead", sessionRestart)
			l.restartRecord("no_party", 300)
		})
	}
}

// Features: death.
//
// The bot restarts early once everyone in reach has left or died.
func TestSpecBystanderGoneRestartsEarly(t *testing.T) {
	for _, tt := range []struct {
		name string
		gone botclient.Event
	}{
		{"leaves", botclient.DeleteObject{ObjectID: passerID}},
		{"dies", botclient.Die{ObjectID: passerID}},
		{"walks out of reach", passer(botclient.Point{X: 1600}, false)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := soloBot(t, specConfig(), passer(nearBy, false))
			l.feed(sessionDie(true))
			if n := l.restarts(20 * time.Second); n != 0 {
				t.Fatalf("%d restarts with a player in reach", n)
			}
			l.feed(tt.gone)
			l.want(3*time.Second, "dead", sessionRestart)
			l.restartRecord("bystander_gone", 60)
		})
	}
}

// Features: death.
//
// A raise offered during the wait is accepted, the bot asks for no restart, and
// its revival is logged with who raised it.
func TestSpecBystanderRaiseIsAccepted(t *testing.T) {
	l := soloBot(t, specConfig(), passer(nearBy, false))
	l.feed(sessionDie(true))
	if n := l.restarts(20 * time.Second); n != 0 {
		t.Fatalf("%d restarts inside the wait", n)
	}
	l.feed(botclient.ConfirmDlg{MessageID: 1510, Name: passerName, RequesterID: passerID})
	l.want(3*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: 1510, Accept: true, RequesterID: passerID})
	l.feed(botclient.Revive{ObjectID: selfID})
	if n := l.restarts(2 * time.Minute); n != 0 {
		t.Fatalf("%d restarts after the revival", n)
	}
	if r := l.record("bot: resurrected"); r["reviver"] != passerName || r["party"] != false {
		t.Fatalf("resurrected record = %v", r)
	}
	// The next death is counted afresh: with nobody in reach it never waited.
	l.feed(botclient.DeleteObject{ObjectID: passerID}, sessionDie(true))
	l.want(3*time.Second, "dead", sessionRestart)
	l.restartRecord("no_party", 300)
}

// Features: death.
//
// Out of the combat zone again, the bot waits.
func TestSpecBystanderWaitsOnceOutOfTheZone(t *testing.T) {
	l := soloBot(t, specConfig(), passer(nearBy, false))
	l.feed(botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}, botclient.SystemMessage{ID: botclient.MsgLeftCombatZone})
	l.feed(sessionDie(true))
	if n := l.restarts(20 * time.Second); n != 0 {
		t.Fatalf("%d restarts out of the combat zone", n)
	}
}

// Features: death.
//
// A player who comes into reach after the restart went out holds back no retry.
func TestSpecBystanderAfterTheRestartHoldsNoRetry(t *testing.T) {
	l := soloBot(t, specConfig())
	l.feed(sessionDie(true))
	l.want(3*time.Second, "dead", sessionRestart)
	l.feed(passer(nearBy, false))
	if n := l.restarts(botclient.SessionRestartRetry + 3*time.Second); n != 1 {
		t.Fatalf("%d retries of the unanswered restart, want 1", n)
	}
}

// raiser is a solo level 20 Cleric with Resurrection, settled.
func raiser(t *testing.T, cfg botclient.BrainConfig, seen ...botclient.Event) *logged {
	t.Helper()
	if !onNewBrain(t) {
		t.Skip("the raise of a stranger is the new brain's")
	}
	l := newLogged(t, cfg)
	l.enter(append([]botclient.Event{me(botclient.ClassCleric, 20, 0), knows(raiseSkill)}, seen...)...)
	l.settle()
	return l
}

// raiseSent counts the casts of Resurrection and the items used by rule "raise"
// in the next d.
func (l *logged) raiseSent(d time.Duration) (casts, reads int) {
	l.t.Helper()
	for _, p := range raiseFrames(l.t, l.played(d)) {
		switch p := p.(type) {
		case botwire.ClientRequestMagicSkillUse:
			if p.SkillID == raiseSkill {
				casts++
			}
		case botwire.ClientUseItem:
			reads++
		}
	}
	return casts, reads
}

// heldStrangers are held, none where the bot logged nothing at all.
func (l *logged) heldStrangers() []string {
	if l.log.Len() == 0 {
		return nil
	}
	return l.held()
}

// selectsAndCasts plays the raise of passer: its select and, once targeted, the
// cast.
func (l *logged) selectsAndCasts() {
	l.t.Helper()
	rule, p := l.next(5 * time.Second)
	if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != passerID {
		l.t.Fatalf("rule %q %#v, want the stranger's corpse selected", rule, p)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: passerID})
	l.want(5*time.Second, "raise", castOf(raiseSkill))
}

// Features: party.
//
// A bot raises a dead player of no party of its own that lies in reach, and
// raises it again after it died again.
func TestSpecStrangerIsRaised(t *testing.T) {
	l := raiser(t, specConfig(), passer(nearBy, false))
	l.feed(botclient.Die{ObjectID: passerID})
	l.selectsAndCasts()
	recs := l.recordsOf("bot: raise held")
	if len(recs) != 1 || recs[0]["reason"] != "raising" || recs[0]["stranger"] != true || recs[0]["name"] != passerName {
		t.Fatalf("raise held records = %v", recs)
	}
}

// Features: party.
//
// A blow ten minutes old is forgotten, and a raise the stranger cast is no
// blow.
func TestSpecStrangerOnceFoughtOrHelping(t *testing.T) {
	for _, tt := range []struct {
		name  string
		event botclient.Event
		pause time.Duration
	}{
		{"a blow long ago", botclient.Attack{AttackerID: passerID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, 11 * time.Minute},
		{"raised the bot", botclient.MagicSkillUse{CasterID: passerID, TargetID: selfID, SkillID: raiseSkill}, time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := raiser(t, specConfig(), passer(nearBy, false))
			l.feed(tt.event)
			l.framesFor(tt.pause)
			l.feed(botclient.Die{ObjectID: passerID})
			l.selectsAndCasts()
		})
	}
}

// Features: party.
//
// Of two strangers the nearer is raised first.
func TestSpecStrangerNearestFirst(t *testing.T) {
	far := botclient.CharInfo{ObjectID: passerID - 1, Name: "Far", Pos: botclient.Point{X: 390}, Dead: true}
	l := raiser(t, specConfig())
	l.feed(far, passer(nearBy, true))
	l.selectsAndCasts()
}

// Features: party.
//
// The server says an offer is open already: the corpse is left a minute.
func TestSpecStrangerOfferedAlready(t *testing.T) {
	l := raiser(t, specConfig())
	l.feed(passer(nearBy, true))
	l.selectsAndCasts()
	l.feed(botclient.SystemMessage{ID: 1513})
	if casts, _ := l.raiseSent(50 * time.Second); casts != 0 {
		t.Fatalf("%d casts with an offer open", casts)
	}
}

// Features: party.
//
// The server cut its walk to a stranger's corpse out of range: the bot does not
// walk there itself, and asks no more from where it stands.
func TestSpecStrangerAfterACutWalk(t *testing.T) {
	l := raiser(t, specConfig())
	l.feed(passer(botclient.Point{X: 600}, true))
	l.selectsAndCasts()
	l.feed(botclient.SystemMessage{ID: castTooFar})
	if casts, _ := l.raiseSent(time.Minute); casts != 0 {
		t.Fatalf("%d casts after the server cut the walk", casts)
	}
	if got := l.held(); !slices.Equal(got, []string{"raising", "walk_cut", "blocked"}) {
		t.Fatalf("raise held reasons = %v", got)
	}
}

// Features: party.
//
// A stranger's corpse beside an aggressive monster far over the bot is left.
func TestSpecStrangerBesideADeadlyMonsterIsLeft(t *testing.T) {
	const npc = 90001
	cfg := specConfig()
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		NPCs:      map[int32]datapack.NPC{npc: {ID: npc, Type: "Monster", Level: 60, AggroRange: 500}},
		Spawnlist: &datapack.Spawnlist{},
	}, botclient.DefaultSupplyConfig())
	l := raiser(t, cfg)
	l.feed(monster(0x20000001, npc, botclient.Point{X: 250}), passer(nearBy, true))
	if casts, _ := l.raiseSent(20 * time.Second); casts != 0 {
		t.Fatalf("%d casts beside a deadly monster", casts)
	}
	if got := l.heldStrangers(); len(got) != 0 {
		t.Fatalf("raise held reasons = %v", got)
	}
}

// Features: party.
//
// A corpse the bot must not raise: one that would flag it, one out of reach or
// that it fights or fought, and any at all while it is in combat or in a combat
// zone.
func TestSpecStrangerIsLeft(t *testing.T) {
	flagged := passer(nearBy, true)
	flagged.PvPFlag = 1
	karma := passer(nearBy, true)
	karma.Karma = 100
	hit := func(from, to int32) botclient.Attack {
		return botclient.Attack{AttackerID: from, Hits: []botclient.AttackHit{{TargetID: to, Damage: 5}}}
	}
	pet := botclient.NPCInfo{ObjectID: passerPetID, NPCID: 12077, Summon: true, Attackable: true, Title: passerName, Pos: nearBy}
	supportFlagged := func(cfg *botclient.BrainConfig) { cfg.Persona.PvP.SupportFlagged = true }
	dead := passer(nearBy, true)
	for _, tt := range []struct {
		name   string
		config func(*botclient.BrainConfig)
		events []botclient.Event // before the pause
		then   []botclient.Event // after it
	}{
		{name: "flagged", config: supportFlagged, then: []botclient.Event{flagged}},
		{name: "karma", config: supportFlagged, then: []botclient.Event{karma}},
		{name: "a flag that lapsed on the corpse", events: []botclient.Event{flagged}, then: []botclient.Event{dead}},
		{name: "out of reach", then: []botclient.Event{passer(botclient.Point{X: 1600}, true)}},
		{name: "hit the bot", events: []botclient.Event{passer(nearBy, false), hit(passerID, selfID)}, then: []botclient.Event{dead}},
		{name: "cast on the bot", events: []botclient.Event{passer(nearBy, false), botclient.MagicSkillUse{CasterID: passerID, TargetID: selfID, SkillID: 1177}}, then: []botclient.Event{dead}},
		{name: "was hit by the bot", events: []botclient.Event{passer(nearBy, false), hit(selfID, passerID)}, then: []botclient.Event{dead}},
		{name: "its summon hit the bot", events: []botclient.Event{passer(nearBy, false), pet, hit(passerPetID, selfID)}, then: []botclient.Event{botclient.DeleteObject{ObjectID: passerPetID}, dead}},
		{name: "the bot in combat", then: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}, dead}},
		{name: "a combat zone", then: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}, dead}},
		{name: "no reach", config: func(cfg *botclient.BrainConfig) { cfg.Persona.Recover.BystanderReach = 0 }, then: []botclient.Event{passer(botclient.Point{}, true)}},
		{name: "claimed by another bot", then: []botclient.Event{dead}},
		{name: "in a duel", then: []botclient.Event{botclient.ExDuelReady{}, dead}},
		{name: "little HP", then: []botclient.Event{botclient.StatusUpdate{ObjectID: selfID, Set: botwire.StatusHP | botwire.StatusMaxHP, HP: 40, MaxHP: 100}, dead}},
		{name: "too little MP", then: []botclient.Event{botclient.StatusUpdate{ObjectID: selfID, Set: botwire.StatusMP | botwire.StatusMaxMP, MP: 1, MaxMP: 100}, dead}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Raises = botclient.NewRaiseClaims()
			if tt.config != nil {
				tt.config(&cfg)
			}
			l := raiser(t, cfg)
			l.feed(tt.events...)
			// Past the attacker window: what is left of the fight is the bot's memory.
			l.framesFor(time.Minute)
			if tt.name == "claimed by another bot" {
				cfg.Raises.Claim(passerID, selfID+7, l.now)
			}
			l.feed(tt.then...)
			if casts, reads := l.raiseSent(20 * time.Second); casts != 0 || reads != 0 {
				t.Fatalf("raised: %d casts, %d reads", casts, reads)
			}
			// What holds a corpse it would raise is logged, once.
			want := map[string][]string{"claimed by another bot": {"claimed"}, "too little MP": {"mp"}}[tt.name]
			if got := l.heldStrangers(); !slices.Equal(got, want) {
				t.Fatalf("raise held reasons = %v, want %v", got, want)
			}
		})
	}
}

// Features: party.
//
// A corpse behind a wall is left: the bot walks no route of its own to a
// stranger.
func TestSpecStrangerBehindAWallIsLeft(t *testing.T) {
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	self := me(botclient.ClassCleric, 20, 0)
	self.Pos = scene(geotest.UInside, 0, 0)
	if !onNewBrain(t) {
		t.Skip("the raise of a stranger is the new brain's")
	}
	l := newLogged(t, cfg)
	l.enter(self, knows(raiseSkill))
	l.settle()
	l.feed(passer(scene(geotest.UBehind, 0, 0), true))
	if got := raiseFrames(t, l.played(20*time.Second)); len(got) != 0 {
		t.Fatalf("raise frames for a corpse behind a wall: %#v", got)
	}
	if got := l.held(); !slices.Equal(got, []string{"blocked"}) {
		t.Fatalf("raise held reasons = %v, want [blocked]", got)
	}
}

// Features: party.
//
// A dead player may decline or be away, and the server says neither: the bot
// casts at one corpse twice and then leaves it, until it is seen alive again.
func TestSpecStrangerRaisesAreBounded(t *testing.T) {
	l := raiser(t, specConfig(), passer(nearBy, false))
	l.feed(botclient.Die{ObjectID: passerID})
	l.selectsAndCasts()
	if casts, _ := l.raiseSent(5 * time.Minute); casts != 1 {
		t.Fatalf("%d more casts at the corpse, want 1", casts)
	}
	l.feed(passer(nearBy, false))
	l.framesFor(5 * time.Second)
	l.feed(botclient.Die{ObjectID: passerID})
	if casts, _ := l.raiseSent(5 * time.Minute); casts != 2 {
		t.Fatalf("%d casts after the player was alive again, want 2", casts)
	}
}

// Features: party.
//
// A scroll is read on a stranger only while one more stays for the party, only
// the plain one, and once a corpse.
func TestSpecStrangerScrollKeepsOne(t *testing.T) {
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		reads int
	}{
		{"the last scroll", []botclient.Item{{ObjectID: 1, TemplateID: scrollItemID, Count: 1}}, 0},
		{"two", []botclient.Item{{ObjectID: 1, TemplateID: scrollItemID, Count: 2}}, 1},
		{"one and a blessed one", []botclient.Item{{ObjectID: 1, TemplateID: scrollItemID, Count: 1}, {ObjectID: 2, TemplateID: blessedItemID, Count: 1}}, 1},
		{"blessed ones only", []botclient.Item{{ObjectID: 2, TemplateID: blessedItemID, Count: 2}}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !onNewBrain(t) {
				t.Skip("the raise of a stranger is the new brain's")
			}
			l := newLogged(t, specConfig())
			l.enter(me(0, 20, 0), botclient.ItemList{Items: tt.items}, passer(nearBy, false))
			l.settle()
			l.feed(botclient.Die{ObjectID: passerID}, botclient.MyTargetSelected{ObjectID: passerID})
			if _, reads := l.raiseSent(5 * time.Minute); reads != tt.reads {
				t.Fatalf("%d scrolls read, want %d", reads, tt.reads)
			}
			// A scroll kept back is logged as such.
			if got := l.heldStrangers(); tt.reads == 0 && !slices.Equal(got, []string{"last_scroll"}) {
				t.Fatalf("raise held reasons = %v, want last_scroll", got)
			}
		})
	}
}

// Features: party.
//
// A dead member of the bot's party comes before a stranger, the nearer one too.
func TestSpecStrangerAfterTheParty(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raise of a stranger is the new brain's")
	}
	l := clericBehindLeader(t)
	l.feed(passer(botclient.Point{X: 10}, true), botclient.Die{ObjectID: leaderID}, leaderDown)
	rule, p := l.next(5 * time.Second)
	if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != leaderID {
		t.Fatalf("rule %q %#v, want the leader's corpse selected", rule, p)
	}
}

// Features: party.
//
// Nothing moves the bot out of the cast on a stranger: its party leader walking
// off is followed only after it.
func TestSpecStrangerCastIsNotInterrupted(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raise of a stranger is the new brain's")
	}
	l := clericBehindLeader(t)
	l.feed(passer(nearBy, true))
	l.selectsAndCasts()
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: passerID, SkillID: raiseSkill, Level: 1, HitTime: 6 * time.Second, Reuse: 2 * time.Minute},
		botclient.CharInfo{ObjectID: leaderID, Name: leaderName, Pos: botclient.Point{X: 1200}})
	if n := countFrames[botwire.ClientMoveBackwardToLocation](l.framesFor(5 * time.Second)); n != 0 {
		t.Fatalf("%d moves during the cast", n)
	}
	if n := countFrames[botwire.ClientMoveBackwardToLocation](l.framesFor(10 * time.Second)); n == 0 {
		t.Fatal("the bot did not follow after the cast")
	}
}

// walkingRaiser is a member behind a player leader that asked the raise of
// passer, dead at x, and was answered with the server's walk to it: a Cleric by
// its skill, else a bot that reads one of its two scrolls. Its leader has hit a
// wolf.
func walkingRaiser(t *testing.T, cleric bool, x int32) *logged {
	t.Helper()
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := newLogged(t, cfg)
	self, has := me(botclient.ClassCleric, 20, 0), botclient.Event(knows(raiseSkill))
	if !cleric {
		self, has = me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: scrollItemID, Count: 2}}}
	}
	l.enter(self, has, leader, passer(botclient.Point{X: x}, false))
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	l.feed(botclient.Die{ObjectID: passerID})
	if rule, p := l.next(5 * time.Second); rule != "raise" {
		t.Fatalf("rule %q %#v, want the corpse selected", rule, p)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: passerID})
	rule, p := l.next(5 * time.Second)
	if _, read := p.(botwire.ClientUseItem); rule != "raise" || read == cleric {
		t.Fatalf("rule %q %#v, want the raise", rule, p)
	}
	// Past the select the wolf is the leader's: the assist is due.
	l.feed(botclient.MoveToPawn{ObjectID: selfID, TargetID: passerID, Distance: 400},
		wolf(followFoe, 200), followStrikes(leaderID, followFoe))
	return l
}

// fights plays d with the leader hitting its wolf, and reports whether the bot
// went for it, and how many raises it sent.
func (l *logged) fights(d time.Duration) (went bool, raises int) {
	l.t.Helper()
	for end := l.now.Add(d); l.now.Before(end); {
		l.feed(followStrikes(leaderID, followFoe))
		for _, f := range l.played(time.Second) {
			p, err := botwire.DecodeClientPacket(f.Frame)
			if err != nil {
				l.t.Fatal(err)
			}
			switch p := p.(type) {
			case botwire.ClientAction:
				went = went || p.ObjectID == followFoe
			case botwire.ClientRequestMagicSkillUse:
				if p.SkillID == raiseSkill {
					raises++
				}
			case botwire.ClientUseItem:
				raises++
			}
		}
	}
	return went, raises
}

// Features: party.
//
// The server walks a raiser into cast range before it casts, longer than the
// cast timeout from near the reach: the bot holds its turn for the walk and
// asks no second time, so its party's fight waits for the cast.
func TestSpecStrangerWalkIsHeld(t *testing.T) {
	for _, tt := range []struct {
		name         string
		cleric       bool
		x            int32
		walk         time.Duration
		skill, onUse int32
	}{
		{"a skill", true, 1450, 10 * time.Second, raiseSkill, raiseSkill},
		{"a scroll", false, 1000, 5 * time.Second, 2014, 2014},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !onNewBrain(t) {
				t.Skip("the raise of a stranger is the new brain's")
			}
			l := walkingRaiser(t, tt.cleric, tt.x)
			if went, raises := l.fights(tt.walk); went || raises != 0 {
				t.Fatalf("on the walk: went for the wolf %v, %d raises, want the turn held", went, raises)
			}
			l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: passerID, SkillID: tt.skill, Level: 1, HitTime: 3 * time.Second, Reuse: time.Minute})
			if went, _ := l.fights(10 * time.Second); !went {
				t.Fatal("the bot did not assist after the cast")
			}
		})
	}
}

// Features: party.
//
// The walk is given up once the server answers the raise (1513, another offer
// open; 748, the walk cut), an attacker comes, or nothing was cast past its end.
func TestSpecStrangerWalkEnds(t *testing.T) {
	for _, tt := range []struct {
		name  string
		event []botclient.Event
		d     time.Duration
	}{
		{"another offer open", []botclient.Event{botclient.SystemMessage{ID: 1513}}, 4 * time.Second},
		{"the walk cut", []botclient.Event{botclient.SystemMessage{ID: 748}}, 4 * time.Second},
		{"an attacker", []botclient.Event{followStrikes(followFoe, selfID)}, 4 * time.Second},
		{"the combat stance", []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}, 4 * time.Second},
		{"no cast past the walk", nil, 10 * time.Second},
		// The bot moved off: that move's end is no end of this walk, so the
		// time the reach takes is.
		{"past the time the reach takes", []botclient.Event{botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{Y: 30000}}}, 17 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !onNewBrain(t) {
				t.Skip("the raise of a stranger is the new brain's")
			}
			l := walkingRaiser(t, false, 1000)
			if went, _ := l.fights(4 * time.Second); went {
				t.Fatal("went for the wolf on the walk")
			}
			if tt.event != nil {
				l.feed(tt.event...)
			}
			if went, raises := l.fights(tt.d); !went || raises != 0 {
				t.Fatalf("went for the wolf %v, %d raises, want the fight and no second read", went, raises)
			}
		})
	}
	// A member of the bot's party that dies on the walk comes first: the walk has
	// spent neither the cast nor the skill's reuse.
	for _, tt := range []struct {
		name   string
		cleric bool
	}{{"the leader dies, by skill", true}, {"the leader dies, by scroll", false}} {
		t.Run(tt.name, func(t *testing.T) {
			if !onNewBrain(t) {
				t.Skip("the raise of a stranger is the new brain's")
			}
			l := walkingRaiser(t, tt.cleric, 1000)
			if went, _ := l.fights(4 * time.Second); went {
				t.Fatal("went for the wolf on the walk")
			}
			l.feed(botclient.Die{ObjectID: leaderID}, leaderDown)
			rule, p := l.next(2 * time.Second)
			if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != leaderID {
				t.Fatalf("rule %q %#v, want the leader's corpse selected", rule, p)
			}
		})
	}
}

// Features: party.
//
// A bot with a scroll to spare whose read is on reuse says so, not that it
// keeps its last one.
func TestSpecStrangerScrollOnReuse(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raise of a stranger is the new brain's")
	}
	l := newLogged(t, specConfig())
	l.enter(me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: scrollItemID, Count: 2}}}, passer(nearBy, false))
	l.settle()
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2014, Reuse: time.Minute}, botclient.Die{ObjectID: passerID})
	if _, reads := l.raiseSent(10 * time.Second); reads != 0 {
		t.Fatalf("%d scrolls read on reuse", reads)
	}
	if got := l.heldStrangers(); !slices.Equal(got, []string{"reuse"}) {
		t.Fatalf("raise held reasons = %v, want [reuse]", got)
	}
}
