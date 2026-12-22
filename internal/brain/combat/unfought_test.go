package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestUnfought: hit only by what the bot may not fight, it runs from the
// hardest hitter of those. A creature it blacklisted is one; one the policy
// refuses (the Fight hook) only while the bot has karma, and then a refused
// summon too; with no karma a refused player is left alone and a refused
// summon is held off, not fled (docs/pvp/karma.md, docs/pvp/targets.md).
func TestUnfought(t *testing.T) {
	now := at(time.Second)
	const strangerID2 = int32(0x10000099)
	refuse := Hooks{Fight: func(int32, *botclient.Object, time.Time) bool { return false }}
	for _, tt := range []struct {
		name      string
		karma     int32
		blacklist bool
		player    bool
		summon    bool
		wantFlee  bool
	}{
		{name: "karma: a monster refused", karma: 1, wantFlee: true},
		{name: "karma: a player refused", karma: 1, player: true, wantFlee: true},
		{name: "karma: a summon refused", karma: 1, summon: true, wantFlee: true},
		{name: "no karma: a player refused is left alone", player: true},
		{name: "no karma: a monster refused is left alone"},
		{name: "no karma: a blacklisted monster", blacklist: true, wantFlee: true},
		{name: "no karma: a blacklisted player", blacklist: true, player: true, wantFlee: true},
		{name: "no karma: a blacklisted summon is held off", blacklist: true, summon: true},
		{name: "karma: a blacklisted summon is fled", karma: 1, blacklist: true, summon: true, wantFlee: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fighting(t, 90, botclient.ClassKit{}, refuse)
			r.w.Target = 0
			r.w.Self.Karma = tt.karma
			id := mobID
			if tt.player {
				id = strangerID2
				r.w.Apply(botclient.CharInfo{ObjectID: id, Name: "Stranger", Pos: scenePoint(openGround, 6, 0)}, t0)
				r.hit(id, 5, t0)
			}
			if tt.summon {
				r.w.Objects[id].Summon = true
			}
			if tt.blacklist {
				r.c.blacklist.Set(id, at(time.Hour))
			}
			a, ok := r.c.RuleAttacked(now)
			if !ok {
				t.Fatal("no match")
			}
			if tt.wantFlee {
				fleesFrom(t, a)
				if r.c.fleeing.from != id {
					t.Errorf("fleeing from %#x, want %#x", r.c.fleeing.from, id)
				}
				return
			}
			if a.Kind() != botclient.ActHold || r.c.fleeing.from != 0 {
				t.Errorf("= %v fleeing from %#x, want the turn held and no flee", a.Kind(), r.c.fleeing.from)
			}
		})
	}
	t.Run("the hardest hitter of several", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, refuse)
		r.w.Target = 0
		r.w.Self.Karma = 1
		r.mob(mob2ID, scenePoint(openGround, 7, 0))
		r.hit(mob2ID, 9, t0)
		r.mob(mob3ID, scenePoint(openGround, 8, 0))
		r.hit(mob3ID, 9, t0)
		fleesFrom(t, mustAct(t, r.c, now))
		if r.c.fleeing.from != mob2ID {
			t.Errorf("fleeing from %#x, want the hardest hitter %#x (the lower id on a tie)", r.c.fleeing.from, mob2ID)
		}
	})
	t.Run("one that is dead or not hitting now is not fled from", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, refuse)
		r.w.Target = 0
		r.w.Self.Karma = 1
		r.w.Objects[mobID].Dead = true
		if a, ok := r.c.RuleAttacked(now); !ok || a.Kind() != botclient.ActHold {
			t.Errorf("dead: = %v (%v), want the turn held", a.Kind(), ok)
		}
		r.w.Objects[mobID].Dead = false
		if a, ok := r.c.RuleAttacked(now.Add(time.Hour)); !ok || a.Kind() != botclient.ActHold {
			t.Errorf("not hitting now: = %v (%v), want the turn held", a.Kind(), ok)
		}
	})
}

// mustAct is RuleAttacked's action, the rule matching.
func mustAct(t *testing.T, c *Combat, now time.Time) Action {
	t.Helper()
	a, ok := c.RuleAttacked(now)
	if !ok {
		t.Fatal("no match")
	}
	return a
}
