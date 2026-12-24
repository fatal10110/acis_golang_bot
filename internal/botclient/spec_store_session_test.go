package botclient_test

// The private store's specs of how an open store's session ends by the bot's
// own account: its deadline, an attack, and a call away to follow a leader.
// The bot quits the store, waits for the server to show it closed, stands up
// and hands back to the play rules.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// storeDeadlineConfig is a merchant whose sessions last storeSession.
func storeDeadlineConfig(sessionMax time.Duration) botclient.BrainConfig {
	return storeConfig(1000, func(c *botclient.BrainConfig) {
		c.Persona.Store.SessionMin, c.Persona.Store.SessionMax = sessionMax, sessionMax
	})
}

// storeQuitsAndStands plays an open store's end: the quit within the bound,
// by rule "store", the server showing the store closed and the stand-up
// toggle by the same rule once it does, and the server confirming it.
func (s *spec) storeQuitsAndStands(within time.Duration) {
	s.t.Helper()
	frames, ok := s.storePlayTo(within, storeQuit)
	if !ok {
		s.t.Fatalf("no quit within %s", within)
	}
	if rule, _ := storeWrote(frames, storeQuit); rule != storeRule {
		s.t.Fatalf("quit written by rule %q, want %q", rule, storeRule)
	}
	s.storeShown(0)
	frames, ok = s.storePlayTo(10*time.Second, storeStand)
	if !ok {
		s.t.Fatal("the bot did not stand up from its closed store")
	}
	if rule, _ := storeWrote(frames, storeStand); rule != storeRule {
		s.t.Fatalf("stand-up written by rule %q, want %q", rule, storeRule)
	}
	s.storeStands()
}

// Features: store.
//
// A store session reaches its deadline, a length between SessionMin and
// SessionMax from the manage window: nothing is sent before it, and past it
// the bot quits the store, stands up once the server shows it closed, and
// opens none in the town it stands in. A SessionMax of 0 sets no deadline.
func TestSpecStoreDeadline(t *testing.T) {
	t.Run("a deadline", func(t *testing.T) {
		cfg := storeDeadlineConfig(storeSession)
		s := storeOpens(t, cfg, storeBoth(), storeCarried()...)
		if frames := s.raw(storeSession - time.Minute); storeSome(frames) {
			t.Fatalf("the bot wrote %d store frames before its deadline", len(frames))
		}
		s.storeQuitsAndStands(2 * time.Minute)
		if frames := s.raw(30 * time.Minute); storeSome(frames) {
			t.Fatalf("the bot wrote %d store frames in the town it left a store in", len(frames))
		}
		if cfg.Stores.Open() != 0 {
			t.Fatalf("%d stores open after the quit", cfg.Stores.Open())
		}
	})
	t.Run("no deadline", func(t *testing.T) {
		s := storeOpens(t, storeDeadlineConfig(0), storeBoth(), storeCarried()...)
		if frames := s.raw(3 * time.Hour); storeSome(frames) {
			t.Fatalf("the bot wrote %d store frames, want its store held open", len(frames))
		}
	})
}

// Features: store, combat.
//
// An open store quits when its owner is attacked: in combat, hit, or walked up
// to by a monster or a flagged or karma player. A customer walking up, a
// summon and a monster that cannot attack are not an attack. The bot stands
// up once the server shows the store closed.
func TestSpecStoreAttacked(t *testing.T) {
	const intruder int32 = 0x10000777
	walksUp := func(id int32) botclient.MoveToPawn {
		return botclient.MoveToPawn{ObjectID: id, TargetID: selfID, Distance: 30, Origin: botclient.Point{X: 200}}
	}
	player := func(edit func(*botclient.CharInfo)) []botclient.Event {
		c := botclient.CharInfo{ObjectID: intruder, Name: "Walker", Pos: botclient.Point{X: 200}, RunSpeed: 100, Running: true}
		edit(&c)
		return []botclient.Event{c, walksUp(intruder)}
	}
	npc := func(edit func(*botclient.NPCInfo)) []botclient.Event {
		n := monster(intruder, 20001, botclient.Point{X: 200})
		edit(&n)
		return []botclient.Event{n, walksUp(intruder)}
	}
	for _, tt := range []struct {
		name string
		evs  []botclient.Event
		quit bool
	}{
		{"hit by a monster", attacked(100), true},
		{"the combat stance", []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}, true},
		{"a monster walks up", npc(func(*botclient.NPCInfo) {}), true},
		{"a flagged player walks up", player(func(c *botclient.CharInfo) { c.PvPFlag = 1 }), true},
		{"a karma player walks up", player(func(c *botclient.CharInfo) { c.Karma = 5 }), true},
		{"a customer walks up", player(func(*botclient.CharInfo) {}), false},
		{"a summon walks up", npc(func(n *botclient.NPCInfo) { n.Summon = true }), false},
		{"a harmless NPC walks up", npc(func(n *botclient.NPCInfo) { n.Attackable = false }), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := storeOpens(t, storeConfig(1000, nil), storeBoth(), storeCarried()...)
			s.feed(tt.evs...)
			if !tt.quit {
				if frames := s.raw(time.Minute); storeSome(frames) {
					t.Fatalf("the bot wrote %d store frames, want its store held open", len(frames))
				}
				return
			}
			s.storeQuitsAndStands(10 * time.Second)
		})
	}
}

// Features: store, party.
//
// A merchant whose party leader it follows (a bot in a party) leaves its
// store: an opening under way and an open store quit by rule "store", and a
// store the server shows that the bot did not open quits too. It opens none
// while it follows.
func TestSpecStoreLeavesOnACall(t *testing.T) {
	joins := func(s *spec) {
		s.feed(leader)
		s.joined(botclient.Point{X: 50})
	}
	for _, tt := range []struct {
		name  string
		start func(t *testing.T) *spec
	}{
		{"an opening under way", func(t *testing.T) *spec { return storeAsks(t, storeConfig(1000, nil), storeCarried()...) }},
		{"an open store", func(t *testing.T) *spec {
			return storeOpens(t, storeConfig(1000, nil), storeBoth(), storeCarried()...)
		}},
		{"a store the bot did not open", func(t *testing.T) *spec {
			s := newSpec(t, storeConfig(1000, nil))
			s.enter(me(0, 10, 0), botclient.ItemList{Items: storeCarried()})
			s.storeShown(1)
			if frames := s.raw(10 * time.Minute); storeSome(frames) {
				t.Fatalf("the bot wrote %d store frames in a store it holds, want none", len(frames))
			}
			return s
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.start(t)
			joins(s)
			frames, ok := s.storePlayTo(10*time.Second, storeQuit)
			if !ok {
				t.Fatalf("no quit once called away, %d frames", len(frames))
			}
			if rule, _ := storeWrote(frames, storeQuit); rule != storeRule {
				t.Fatalf("quit written by rule %q, want %q", rule, storeRule)
			}
			s.storeShown(0)
			if frames := s.raw(5 * time.Minute); storeCount(frames, storeManage) != 0 {
				t.Fatal("the bot asked for a manage window while it follows its leader")
			}
		})
	}
}
