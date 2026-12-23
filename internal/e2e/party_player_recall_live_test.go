package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// playerRecallBound is how soon after its leader's teleport the member's
// recall must start: leaderRecallDelay plus decision and frame slack, far
// short of Recover.LeaderWait (5 minutes) it waited before #941.
const playerRecallBound = 30 * time.Second

const (
	// skillEscapeScroll is the recall a Scroll of Escape casts (item skill
	// 2013).
	skillEscapeScroll int32 = 2013
	// townRadius is how far from a town's gatekeeper the bot counts as in
	// it (botclient storeTownRadius).
	townRadius = 3000
)

// errandDecline is how long inviteAfterErrand keeps asking: a bot declines an
// invitation while an errand is under way (a trainer or merchant visit, a
// supply trip, a gatekeeper trip: #1092), and a bot just recalled to a town
// often starts one.
const errandDecline = 3 * time.Minute

// inviteAfterErrand invites the player named name into c's party until it
// accepts. After a decline it waits for b's errand to end (Status().Errand),
// then runs back, which puts the bot where the scenario wants it again (the
// errand walked it into the town), and asks again, for errandDecline.
func inviteAfterErrand(t *testing.T, ctx context.Context, c *Client, b *botclient.Bot, name string, back func()) {
	t.Helper()
	deadline := time.Now().Add(errandDecline)
	for {
		errand := b.Status().Errand
		r := invite(t, ctx, c, name)
		if r == 1 {
			return
		}
		t.Logf("%s declined on errand %q", name, errand)
		for b.Status().Errand != "" && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(2 * time.Second):
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s answered %d for %v, errand %q, want 1", name, r, errandDecline, b.Status().Errand)
		}
		back()
	}
}

// TestLivePlayerPartyRecall has the GM, a player-style leader (no bot
// party slot names it), lead a bot carrying a Scroll of Escape in the field
// by Talking Island and teleport to the village in its sight: the bot
// reads the scroll within playerRecallBound, not after LeaderWait, lands
// in the village and stays in the party (#941).
func TestLivePlayerPartyRecall(t *testing.T) {
	t.Parallel()
	livePlayerPartyRecall(t, armPresent)
}

// TestLivePlayerPartyRecallHunterParty is TestLivePlayerPartyRecall for the hunter in a party on the present brain (#1162).
func TestLivePlayerPartyRecallHunterParty(t *testing.T) {
	t.Parallel()
	livePlayerPartyRecall(t, armPartyPresent)
}

// TestLivePlayerPartyRecallNewBrain is TestLivePlayerPartyRecallHunterParty on the new brain (internal/brain): the same persona,
// character, steps and assertions, a bot of an account of its own.
func TestLivePlayerPartyRecallNewBrain(t *testing.T) {
	t.Parallel()
	livePlayerPartyRecall(t, armPartyNewBrain)
}

// livePlayerPartyRecall is the scenario of TestLivePlayerPartyRecall for the bot of arm.
func livePlayerPartyRecall(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 10*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account(recallGroup(arm), 1)
	f := runWatched(t, ctx, tg, account, botSetup{persona: arm.member(), brain: withTravel(travel), session: arm.session})
	b, name := f.bot, f.name

	field := func() {
		gmTeleport(t, ctx, gm, villageFar)
		recallBot(t, ctx, tg, gm, name)
		botLanded(t, ctx, gm, b, gm.Pos())
		if err := gm.Select(ctx, f.id); err != nil {
			t.Fatal(err)
		}
	}
	field()
	gmGive(t, ctx, gm, f, scrollOfEscape, 1)
	joined := len(f.watch.Seen(0))
	inviteAfterErrand(t, ctx, gm.Client, b, name, field)
	if _, _, err := f.watch.Await(ctx, joined, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.PartySmallWindowAll)
		return ok
	}); err != nil {
		t.Fatalf("%s in the GM's party: %v", name, err)
	}
	t.Logf("%s in the GM's party at %v", name, b.Status().Position)

	from := len(f.watch.Seen(0))
	jumped := time.Now()
	gmTeleport(t, ctx, gm, villageGround)

	rctx, stop := context.WithTimeout(ctx, playerRecallBound)
	_, _, err := f.watch.Await(rctx, from, func(ev botclient.Event) bool {
		m, ok := ev.(botclient.MagicSkillUse)
		return ok && m.CasterID == f.id && m.SkillID == skillEscapeScroll
	})
	stop()
	if err != nil {
		t.Fatalf("%s read no Scroll of Escape within %v of its leader's teleport: %v", name, playerRecallBound, err)
	}
	t.Logf("%s read its Scroll of Escape %v after the GM's teleport", name, time.Since(jumped).Round(time.Second))

	lctx, stop := context.WithTimeout(ctx, 2*time.Minute)
	_, seen, err := f.watch.Await(lctx, from, teleportOf(f.id))
	stop()
	if err != nil {
		t.Fatalf("%s never landed: %v", name, err)
	}
	land := seen.Event.(botclient.TeleportToLocation).Pos
	if d := dist(land, villageGround); d > townRadius {
		t.Fatalf("%s landed at %v, %.0f from the village, want within %d", name, land, d, townRadius)
	}
	for _, s := range f.watch.Seen(from) {
		if _, ok := s.Event.(botclient.PartySmallWindowDeleteAll); ok {
			t.Fatalf("%s left the GM's party", name)
		}
	}
	t.Logf("%s landed in the village at %v, still in the party", name, land)
}

// recallGroup is the account group of the scenario for arm: "pr" for the zero arm, as it was; the
// rooms' scenarios hold the accounts of "pr" and a suffix, so the hunter's arms take another.
func recallGroup(arm supplyArm) string {
	if arm.suffix == "" {
		return "pr"
	}
	return "ppr" + arm.suffix
}
