package loot

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// counts is the snapshot's counts of the three sets, by event, as the rig's
// registry holds them.
func (r *rig) counts() (all, scrolls, wanted map[string]uint64) {
	s := r.reg.Collect(t0)
	return s.LootEvents, s.LootScrolls, s.LootWanted
}

func story(dropped, queued, picked, timedOut, left uint64) map[string]uint64 {
	return map[string]uint64{"dropped": dropped, "queued": queued, "picked": picked, "timed_out": timedOut, "left": left, "mate": 0}
}

// withMate is story s with n items a party mate picked up.
func withMate(s map[string]uint64, n uint64) map[string]uint64 {
	s["mate"] = n
	return s
}

func (r *rig) wantCounts(all, scrolls, wanted map[string]uint64) {
	r.t.Helper()
	a, s, w := r.counts()
	for _, c := range []struct {
		name      string
		got, want map[string]uint64
	}{{"all", a, all}, {"scrolls", s, scrolls}, {"wanted", w, wanted}} {
		if !maps.Equal(c.got, c.want) {
			r.t.Errorf("%s counts %v, want %v", c.name, c.got, c.want)
		}
	}
}

// TestCountsAKillsDrops holds the story of an own kill's drops: a scroll and a
// stack of adena are dropped and queued, the scroll picked up and counted in
// the scroll set and the wanted set, the adena left when it decays.
func TestCountsAKillsDrops(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	r.kill(mobID, lies(itemB, adena, 20), at(0))
	r.wantCounts(story(2, 2, 0, 0, 0), story(1, 1, 0, 0, 0), story(1, 1, 0, 0, 0))

	r.feed(botclient.GetItem{ObjectID: itemA, PickerID: selfID}, at(time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemA}, at(time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemB}, at(10*time.Minute))
	r.wantCounts(story(2, 2, 1, 0, 1), story(1, 1, 1, 0, 0), story(1, 1, 1, 0, 0))
	if len(r.loot().counts) != 0 {
		t.Errorf("the loot holds %d records of items gone from the ground", len(r.loot().counts))
	}
}

// TestCountsLeftToAnother holds that an item another picks up is left, whether
// its GetItem or only its DeleteObject arrives, and that no event is counted
// twice.
func TestCountsLeftToAnother(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	r.kill(mobID, lies(itemB, recipeTpl, 20), at(0))
	r.feed(botclient.GetItem{ObjectID: itemA, PickerID: otherID}, at(time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemA}, at(time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemB}, at(2*time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemB}, at(3*time.Second))
	r.wantCounts(story(2, 2, 0, 0, 2), story(2, 2, 0, 0, 2), story(2, 2, 0, 0, 2))
}

// TestCountsDropsNotQueued holds that a drop the bot fought for but its policy
// leaves is dropped and not queued: the party's loot rule for a member of a
// finders keepers party, and a drop beyond the radius, so the counters tell the
// two causes of a scroll that never reached the bag apart (#1550).
func TestCountsDropsNotQueued(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Loot.LeaveFindersKeepers = true })
	r.w.Party = botclient.Party{LeaderID: mateID, Loot: partyLootFindersKeepers, Members: map[int32]*botclient.PartyMate{mateID: {}}}
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	if !r.loot().leavesLoot() {
		t.Fatal("the rig's bot is no finders keepers member")
	}
	r.wantCounts(story(1, 0, 0, 0, 0), story(1, 0, 0, 0, 0), story(1, 0, 0, 0, 0))
	r.feed(botclient.DeleteObject{ObjectID: itemA}, at(time.Minute))
	r.wantCounts(story(1, 0, 0, 0, 1), story(1, 0, 0, 0, 1), story(1, 0, 0, 0, 1))
}

// TestCountsTimedOut holds that a clicked item the bot gives up after
// Loot.Timeout is timed out, once, and left when it later decays: the record
// stays until the item leaves the ground.
func TestCountsTimedOut(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	if r.pick(at(time.Second)) != itemA {
		t.Fatal("the drop was not clicked")
	}
	r.loot().Rule(at(time.Second + r.p.Loot.Timeout))
	r.loot().Rule(at(time.Second + r.p.Loot.Timeout + time.Second))
	r.wantCounts(story(1, 1, 0, 1, 0), story(0, 0, 0, 0, 0), story(0, 0, 0, 0, 0))
	r.feed(botclient.DeleteObject{ObjectID: itemA}, at(time.Minute))
	r.wantCounts(story(1, 1, 0, 1, 1), story(0, 0, 0, 0, 0), story(0, 0, 0, 0, 0))
}

// TestCountsMatePicksUp holds that an item a party mate picks up is counted as
// the mate's, not as left: a scroll the party takes is no loss of the queue or
// of the party's loot rule, however many members counted its drop. A stranger's
// pickup stays left.
func TestCountsMatePicksUp(t *testing.T) {
	r := newRig(t, nil)
	r.w.Party = botclient.Party{LeaderID: mateID, Members: map[int32]*botclient.PartyMate{mateID: {}}}
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	r.kill(mobID, lies(itemB, recipeTpl, 20), at(0))
	r.feed(botclient.GetItem{ObjectID: itemA, PickerID: mateID}, at(time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemA}, at(time.Second))
	r.feed(botclient.GetItem{ObjectID: itemB, PickerID: otherID}, at(2*time.Second))
	r.wantCounts(withMate(story(2, 2, 0, 0, 1), 1), withMate(story(2, 2, 0, 0, 1), 1), withMate(story(2, 2, 0, 0, 1), 1))
}

// TestCountsGroundItems holds that a ground item the policy takes is queued,
// not dropped, and the wanted flag follows the party keeper's hook.
func TestCountsGroundItems(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundAny })
	r.hooks.KeeperTakes = func(it GroundItem) bool { return it.TemplateID == stem }
	r.see(lies(itemA, recipeTpl, 20), at(0))
	r.see(lies(itemB, stem, 20), at(0))
	r.see(lies(itemC, adena, 20), at(0))
	r.loot().Rule(at(lootGrace))
	r.wantCounts(story(0, 3, 0, 0, 0), story(0, 1, 0, 0, 0), story(0, 2, 0, 0, 0))
}

// TestCountsMetricsOffAndEnd holds that the loot counts without metrics, and
// that End logs the session's scrolls once, the items still lying counted as
// left, and writes nothing for a session that met no scroll or wanted item.
func TestCountsMetricsOffAndEnd(t *testing.T) {
	r := newRig(t, nil)
	r.metrics = nil
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	r.loot().End(at(time.Second))
	if r.log.Len() != 0 {
		t.Errorf("a session with no scroll logged %q", r.log.String())
	}

	r = newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	r.kill(mobID, lies(itemB, adena, 20), at(0))
	r.loot().End(at(time.Second))
	got := r.log.String()
	for _, want := range []string{"scrolls=\"dropped=1 queued=1 picked=0 timed_out=0 left=1 mate=0\"", "all=\"dropped=2 queued=2 picked=0 timed_out=0 left=2 mate=0\""} {
		if !strings.Contains(got, want) {
			t.Errorf("the session line is %q, want it to hold %s", got, want)
		}
	}
	r.wantCounts(story(2, 2, 0, 0, 2), story(1, 1, 0, 0, 1), story(1, 1, 0, 0, 1))
}

// TestCountsTeleportLeaves holds that the bot's own warp leaves every item in
// sight behind, counted once, and forgets them.
func TestCountsTeleportLeaves(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 9000}}, at(time.Second))
	r.wantCounts(story(1, 1, 0, 0, 1), story(1, 1, 0, 0, 1), story(1, 1, 0, 0, 1))
	if len(r.loot().counts) != 0 {
		t.Errorf("%d records after the warp", len(r.loot().counts))
	}
}
