package e2e

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// leftRecords is a log handler that counts the bot's "bot: leaving after its
// leader" records, which tell rule "leave" from the supply trip's recall: both
// casts hold under rule "escape".
type leftRecords struct {
	slog.Handler
	n *atomic.Int32
}

func (h leftRecords) Handle(ctx context.Context, r slog.Record) error {
	if r.Message == "bot: leaving after its leader" {
		h.n.Add(1)
	}
	return h.Handler.Handle(ctx, r)
}

func (h leftRecords) WithAttrs(a []slog.Attr) slog.Handler {
	return leftRecords{Handler: h.Handler.WithAttrs(a), n: h.n}
}

// TestLiveBotPartyLeaderRecallNewBrain has the GM lead a bot whose party slot
// names it, so a bot-party leader, in the field by Talking Island, and teleport
// to the village in its sight: the member reads its Scroll of Escape under rule
// "leave" and lands in the village, still in the party (#1732). The present
// brain has no such rule: it waits for its supply trip.
func TestLiveBotPartyLeaderRecallNewBrain(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 10*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	arm := armPartyNewBrain
	account, _ := tg.Account("lbr"+arm.suffix, 1)
	var left atomic.Int32
	log := slog.New(leftRecords{Handler: slog.NewTextHandler(os.Stderr, nil), n: &left})
	f := runWatched(t, ctx, tg, account, botSetup{persona: arm.member(), brain: withTravel(travel), session: arm.session, log: log})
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
	bpOrder(t, ctx, b, botclient.CommandJoin, gm.Self.Name)
	joined := len(f.watch.Seen(0))
	inviteAfterErrand(t, ctx, gm.Client, b, name, field)
	if _, _, err := f.watch.Await(ctx, joined, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.PartySmallWindowAll)
		return ok
	}); err != nil {
		t.Fatalf("%s in the GM's party: %v", name, err)
	}
	t.Logf("%s in the party of %s, its slot's leader, at %v", name, gm.Self.Name, b.Status().Position)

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
	if n := left.Load(); n != 1 {
		t.Fatalf("%d records of %s leaving after its leader, want 1: the read was not rule leave's", n, name)
	}
	t.Logf("%s read its Scroll of Escape %v after the leader's teleport", name, time.Since(jumped).Round(time.Second))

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
			t.Fatalf("%s left the party", name)
		}
	}
	t.Logf("%s landed in the village at %v, still in the party", name, land)
}
