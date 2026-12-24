package valuables

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	rolfeID = keeperID + 1

	adenaObj = int32(0x30000010)
)

// page is keeper obj's page with the links cmds.
func page(obj int32, cmds ...string) botclient.NpcHtmlMessage {
	html := `<html><body>Warehouse:<br>`
	for _, c := range cmds {
		html += `<a action="bypass -h npc_` + strconv.Itoa(int(obj)) + `_` + c + `">link</a><br>`
	}
	return botclient.NpcHtmlMessage{ObjectID: obj, HTML: html + `</body></html>`}
}

// feed applies ev to the world and hands it to the warehouse, as the kernel does.
func (r *rig) feed(ev botclient.Event, now time.Time) {
	r.world.Apply(ev, now)
	r.wh.Event(ev, now)
}

// stepRound is roundStep with the send hook: the action it returns goes out at now, as the kernel's
// send hooks tell the warehouse.
func (r *rig) stepRound(now time.Time) (Action, bool) { return r.sent(r.v.roundStep, now) }

// stepRule is Rule with the send hook.
func (r *rig) stepRule(now time.Time) (Action, bool) { return r.sent(r.v.Rule, now) }

func (r *rig) sent(f func(time.Time) (Action, bool), now time.Time) (Action, bool) {
	a, ok := f(now)
	if ok && a.Kind() != botclient.ActHold {
		r.wh.Sent(a, now)
	}
	return a, ok
}

// keepersNear puts both keepers in sight within the bot's reach: no walk to a keeper is needed.
func (r *rig) keepersNear() {
	r.world.Apply(botclient.NPCInfo{ObjectID: keeperID, NPCID: keeperTp, Pos: Point{X: 30}}, t0)
	r.world.Apply(botclient.NPCInfo{ObjectID: rolfeID, NPCID: rolfeTp, Pos: Point{X: 60}}, t0)
}

// wantKind fails the test unless a is the decision of kind k on object obj.
func wantKind(t *testing.T, what string, a Action, ok bool, k botclient.ActionKind, obj int32) {
	t.Helper()
	if !ok || a.Kind() != k || obj != 0 && a.Object() != obj {
		t.Fatalf("%s: %v %v on %d, want kind %v on %d", what, a.Kind(), ok, a.Object(), k, obj)
	}
}

// atKeeper plays the select (unless the keeper is still the target) and the talk of a keeper visit
// the round's step started, a second apart from now, and returns the time after it: the next step
// reads the keeper's page.
func (r *rig) atKeeper(t *testing.T, step func(time.Time) (Action, bool), obj int32, now time.Time) time.Time {
	t.Helper()
	a, ok := step(now)
	if ok && a.Kind() == botclient.ActSelect {
		wantKind(t, "the click on the keeper", a, ok, botclient.ActSelect, obj)
		now = now.Add(time.Second)
		r.feed(botclient.MyTargetSelected{ObjectID: obj}, now)
		a, ok = step(now)
	}
	wantKind(t, "the talk", a, ok, botclient.ActTalk, obj)
	return now.Add(time.Second)
}

// look plays the session's look at the private warehouse holding stored, from now on, until the rule
// lets go, and returns the time after it.
func (r *rig) look(t *testing.T, now time.Time, stored ...botclient.WarehouseItem) time.Time {
	t.Helper()
	now = r.atKeeper(t, r.stepRule, keeperID, now)
	r.feed(page(keeperID, "DepositP", "WithdrawP"), now)
	a, ok := r.stepRule(now)
	wantKind(t, "the look's private link", a, ok, botclient.ActBypass, keeperID)
	now = now.Add(time.Second)
	r.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored}, now)
	if a, ok := r.stepRule(now); ok {
		t.Fatalf("the look is done: %v %v, want the rule let go", a.Kind(), ok)
	}
	return now
}

// roundDepositRig is a bot with the sword and adena in its bag, both keepers in reach, its round
// ended and the closing at the deposit's door.
func roundDepositRig(t *testing.T, both bool) *rig {
	t.Helper()
	r := newRig(t, item(swordObj, sword), botclient.Item{ObjectID: adenaObj, TemplateID: adenaTp, Count: 100000})
	r.world.Apply(botclient.NPCInfo{ObjectID: keeperID, NPCID: keeperTp, Pos: Point{X: 30}}, t0)
	if both {
		r.world.Apply(botclient.NPCInfo{ObjectID: rolfeID, NPCID: rolfeTp, Pos: Point{X: 60}}, t0)
	}
	r.v.Sync(t0)
	r.v.round = session{anchor: Point{}, phase: roundSettle}
	return r
}

// TestRoundMarks holds a keeper whose pages link no private warehouse in a round: it is marked, with
// no open sent, and the request is queued again in the same decision at the next unmarked keeper
// within RoundReach of the anchor with the same rows; with none left the round lets go with the
// valuables carried (docs/valuables/round.md "Back to the anchor"). The withdrawal's step is the
// deposit's (stepPrivate).
func TestRoundMarks(t *testing.T) {
	t.Run("another keeper next", func(t *testing.T) {
		r := roundDepositRig(t, true)
		now := r.atKeeper(t, r.stepRound, keeperID, t0)
		r.feed(page(keeperID, "Chat 0"), now)
		a, ok := r.stepRound(now)
		wantKind(t, "marked: the next keeper at once", a, ok, botclient.ActSelect, rolfeID)
		if !r.wh.NoPrivate(keeperTp) || r.wh.NoPrivate(rolfeTp) || !r.book.NoPrivate()[keeperTp] {
			t.Errorf("marks %v, want the first keeper's alone, in the Bot's map too", r.book.NoPrivate())
		}
		if r.v.round.phase != roundDeposit || !r.wh.Running() {
			t.Errorf("phase %d running %v, want the deposit running at the next keeper", r.v.round.phase, r.wh.Running())
		}
		now = r.atKeeper(t, r.stepRound, rolfeID, now.Add(time.Second))
		r.feed(page(rolfeID, "DepositP", "WithdrawP"), now)
		a, ok = r.stepRound(now)
		wantKind(t, "the private deposit link", a, ok, botclient.ActBypass, rolfeID)
		now = now.Add(time.Second)
		r.feed(botclient.WarehouseDepositList{Type: 1, Adena: 100000, Items: []botclient.WarehouseItem{{ObjectID: swordObj, TemplateID: sword, Count: 1}}}, now)
		a, ok = r.stepRound(now)
		want := botwire.EncodeWarehouseRequest(byte(opcode.GameClientSendWarehouseDeposit), []botwire.WarehouseRow{{Object: swordObj, Item: sword, Count: 1}})
		wantKind(t, "the deposit request", a, ok, botclient.ActWarehouseDeposit, rolfeID)
		if string(a.Payload()) != string(want) {
			t.Errorf("deposit payload %x, want the sword's row %x", a.Payload(), want)
		}
	})
	t.Run("none left", func(t *testing.T) {
		r := roundDepositRig(t, false)
		now := r.atKeeper(t, r.stepRound, keeperID, t0)
		r.feed(page(keeperID, "Chat 0"), now)
		if a, ok := r.stepRound(now); ok {
			t.Fatalf("marked, none left: %v %v, want the rule let go", a.Kind(), ok)
		}
		if !r.wh.NoPrivate(keeperTp) || r.wh.Running() || r.v.round.phase != roundIdle {
			t.Errorf("marked %v running %v phase %d, want the keeper marked and the round over", r.wh.NoPrivate(keeperTp), r.wh.Running(), r.v.round.phase)
		}
		if e := r.book.Entry(swordKey()); e == nil || e.Carried() != 1 {
			t.Errorf("sword %+v, want carried", e)
		}
	})
}

// TestHoldAfterRequest holds the cut-off of a round whose private request already went out
// (docs/valuables/round-end.md "Cut-off"): called away after the deposit frame, the bot does not
// move until the answer or the reply timeout, then lets go (and the follow's legs run).
func TestHoldAfterRequest(t *testing.T) {
	sent := func(t *testing.T) (*rig, time.Time) {
		r := roundDepositRig(t, false)
		now := r.atKeeper(t, r.stepRound, keeperID, t0)
		r.feed(page(keeperID, "DepositP", "WithdrawP"), now)
		a, ok := r.stepRound(now)
		wantKind(t, "the private deposit link", a, ok, botclient.ActBypass, keeperID)
		now = now.Add(time.Second)
		r.feed(botclient.WarehouseDepositList{Type: 1, Adena: 100000, Items: []botclient.WarehouseItem{{ObjectID: swordObj, TemplateID: sword, Count: 1}}}, now)
		a, ok = r.stepRound(now)
		wantKind(t, "the deposit request", a, ok, botclient.ActWarehouseDeposit, keeperID)
		return r, now
	}
	called := func(t *testing.T, r *rig, now time.Time) {
		t.Helper()
		r.followed = buyerID
		a, ok := r.stepRound(now)
		if !ok || a.Kind() == botclient.ActMove || r.v.round.phase != roundHold {
			t.Fatalf("called after the request: %v %v phase %d, want the turn held, no move", a.Kind(), ok, r.v.round.phase)
		}
		if r.book.Round().Open() {
			t.Error("the round is still open after the cut-off")
		}
	}
	t.Run("the answer ends it", func(t *testing.T) {
		r, now := sent(t)
		called(t, r, now)
		now = now.Add(2 * time.Second)
		if a, ok := r.stepRound(now); !ok || a.Kind() == botclient.ActMove {
			t.Fatalf("waiting for the answer: %v %v, want the turn held", a.Kind(), ok)
		}
		r.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: item(swordObj, sword)}}}, now)
		if a, ok := r.stepRound(now); ok || r.v.round.phase != roundIdle || r.wh.Running() {
			t.Fatalf("answered: %v %v phase %d running %v, want the rule let go", a.Kind(), ok, r.v.round.phase, r.wh.Running())
		}
	})
	t.Run("the reply timeout ends it", func(t *testing.T) {
		r, now := sent(t)
		called(t, r, now)
		if a, ok := r.stepRound(now.Add(4 * time.Second)); !ok || a.Kind() == botclient.ActMove {
			t.Fatalf("before the timeout: %v %v, want the turn held", a.Kind(), ok)
		}
		if a, ok := r.stepRound(now.Add(10 * time.Second)); ok || r.v.round.phase != roundIdle {
			t.Fatalf("past the timeout: %v %v phase %d, want the rule let go", a.Kind(), ok, r.v.round.phase)
		}
	})
}

// TestRoundOver holds the round's end (docs/valuables/round-end.md step 4): RoundWait after the
// first line, put off once up to Grace while a trade is open or a whisperer with an agreed price is
// in sight, at once with the budget spent.
func TestRoundOver(t *testing.T) {
	rows := func() (*rig, time.Time) {
		r := newRig(t, item(swordObj, sword))
		r.v.Sync(t0)
		r.book.OpenRound(Point{}, t0)
		r.book.Round().SetAds(1)
		r.book.Round().SetFirst(t0)
		return r, t0.Add(r.persona.Valuables.RoundWait)
	}
	agree := func(r *rig) {
		r.buyerAt(80)
		deals := map[botclient.WhisperDeal]botclient.WhisperPrice{botclient.NewWhisperDeal(buyerID, swordKey()): botclient.NewWhisperPrice(136000, 0, true)}
		r.book.Talk().SetDeals(deals)
	}
	tests := []struct {
		name         string
		setup        func(r *rig)
		after        func(r *rig) time.Duration // when to ask, past the end
		over         bool
		wantExtended bool
	}{
		{name: "before the end", after: func(*rig) time.Duration { return -time.Second }},
		{name: "at the end", after: func(*rig) time.Duration { return 0 }, over: true},
		{name: "an agreed buyer in sight puts it off", setup: agree, after: func(*rig) time.Duration { return 0 }, wantExtended: true},
		{name: "an open trade puts it off", setup: func(r *rig) {
			r.world.Apply(botclient.TradeStart{PartnerID: buyerID}, t0)
		}, after: func(*rig) time.Duration { return 0 }, wantExtended: true},
		{name: "the agreed buyer leaves sight", setup: func(r *rig) {
			agree(r)
			r.world.Apply(botclient.DeleteObject{ObjectID: buyerID}, t0)
		}, after: func(*rig) time.Duration { return 0 }, over: true},
		{name: "past Grace", setup: agree, after: func(r *rig) time.Duration { return r.persona.Valuables.Grace }, over: true},
		{
			name: "the budget spent ends it at once", setup: func(r *rig) { r.v.AddSold(r.persona.Valuables.Budget) },
			after: func(*rig) time.Duration { return -time.Minute }, over: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, end := rows()
			if tt.setup != nil {
				tt.setup(r)
			}
			over, counted := r.v.roundOver(end.Add(tt.after(r)))
			if over != tt.over || !counted {
				t.Errorf("over %v counted %v, want over %v counted", over, counted, tt.over)
			}
			if got := r.book.Round().Extended(); got != tt.wantExtended {
				t.Errorf("extended %v, want %v", got, tt.wantExtended)
			}
		})
	}
}

// TestCloseWaitsForRequests holds the closing's wait (docs/valuables/round-end.md step 5): no keeper
// packet while the bot's own trade request, a prompt of a player's or a trade window is pending.
func TestCloseWaitsForRequests(t *testing.T) {
	waits := []struct {
		name  string
		setup func(r *rig, now time.Time)
	}{
		{"its own request", func(r *rig, now time.Time) { r.v.round.request = now }},
		{"a player's request", func(r *rig, now time.Time) {
			r.world.Apply(botclient.SendTradeRequest{SenderID: buyerID}, now)
		}},
		{"a trade window", func(r *rig, now time.Time) { r.world.Apply(botclient.TradeStart{PartnerID: buyerID}, now) }},
	}
	for _, tt := range waits {
		t.Run(tt.name, func(t *testing.T) {
			r := roundDepositRig(t, false)
			tt.setup(r, t0)
			if a, ok := r.stepRound(t0.Add(time.Second)); !ok || a.Kind() != 0 || r.wh.Running() || r.v.round.phase != roundSettle {
				t.Fatalf("pending: %v %v running %v phase %d, want the turn held with no packet", a.Kind(), ok, r.wh.Running(), r.v.round.phase)
			}
		})
	}
	t.Run("its own request expires", func(t *testing.T) {
		r := roundDepositRig(t, false)
		r.v.round.request = t0
		now := t0.Add(botclient.TradeRequestTimeout)
		a, ok := r.stepRound(now)
		wantKind(t, "the request timed out: the deposit", a, ok, botclient.ActSelect, keeperID)
	})
}

// TestOffRoundRelease holds the off-round release withdrawal (docs/valuables/round-end.md "Off-round
// errands"): with a released valuable stored and budget left it withdraws the released one without a
// round, then lets go: no ad line, no round counted, no deposit.
func TestOffRoundRelease(t *testing.T) {
	r := newRig(t, botclient.Item{ObjectID: adenaObj, TemplateID: adenaTp, Count: 100000})
	r.keepersNear()
	r.persona.Valuables.MaxRounds = 1
	step := r.stepRule
	now := r.look(t, t0, botclient.WarehouseItem{ObjectID: swordObj, TemplateID: sword, Count: 1})
	r.v.Sync(now)
	e := r.book.Entry(swordKey())
	if e == nil || e.Stored() != 1 {
		t.Fatalf("sword %+v, want one stored", e)
	}
	e.SetRounds(1)
	r.v.EndStale(now)
	r.book.CapEntries(r.persona.Valuables, r.cfg.Travel.Stackable())
	if !r.book.Released(swordKey()) {
		t.Fatal("the sword is not released")
	}
	now = now.Add(time.Minute)
	now = r.atKeeper(t, step, keeperID, now)
	r.feed(page(keeperID, "DepositP", "WithdrawP"), now)
	a, ok := step(now)
	wantKind(t, "the withdrawal's private link", a, ok, botclient.ActBypass, keeperID)
	now = now.Add(time.Second)
	r.feed(botclient.WarehouseWithdrawList{Type: 1, Items: []botclient.WarehouseItem{{ObjectID: swordObj, TemplateID: sword, Count: 1}}}, now)
	a, ok = step(now)
	want := botwire.EncodeWarehouseRequest(byte(opcode.GameClientSendWarehouseWithdraw), []botwire.WarehouseRow{{Object: swordObj, Item: sword, Count: 1}})
	wantKind(t, "the release withdrawal", a, ok, botclient.ActWarehouseWithdraw, keeperID)
	if string(a.Payload()) != string(want) {
		t.Fatalf("withdraw payload %x, want the released sword's row %x", a.Payload(), want)
	}
	r.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: item(swordObj, sword)}}}, now)
	if a, ok := step(now); ok || r.v.round.phase != roundIdle || r.wh.Running() {
		t.Fatalf("withdrawn: %v %v phase %d running %v, want the rule let go", a.Kind(), ok, r.v.round.phase, r.wh.Running())
	}
	if r.book.Round().Open() || !r.book.LastStart().IsZero() {
		t.Error("the release withdrawal opened a round")
	}
}

// TestWhisperWhich holds the reply to a whisper naming several carried entries: the list of them and
// ", which?" (docs/valuables/whispers.md "Replies in a round").
func TestWhisperWhich(t *testing.T) {
	r := newRig(t, item(swordObj, sword), botclient.Item{ObjectID: swordObj2, TemplateID: sword, Count: 1, Enchant: 3})
	r.v.Sync(t0)
	r.book.OpenRound(Point{}, t0)
	r.v.Heard(botclient.CreatureSay{ObjectID: buyerID, Name: "Buyer", Text: "Sword of Watershadow?"}, t0)
	a, ok := r.v.Whisper(at(time.Minute), time.Time{})
	if !ok || a.Kind() != botclient.ActChatReply {
		t.Fatalf("reply %v %v, want a whisper", a.Kind(), ok)
	}
	want := botwire.EncodeSay2Tell("Buyer", "WTS Sword of Watershadow 136k, +3 Sword of Watershadow 136k, which?")
	if string(a.Payload()) != string(want) {
		t.Errorf("reply payload %q, want %q", utf16Text(a.Payload()), utf16Text(want))
	}
	if !r.v.WhisperSent(at(time.Minute)) {
		t.Fatal("the reply is not the responder's")
	}
	if len(r.book.Talk().Deals()) != 0 {
		t.Errorf("deals %v, want none: no price was agreed", r.book.Talk().Deals())
	}
}

// utf16Text is a payload's readable text.
func utf16Text(p []byte) string {
	var out []rune
	for i := 0; i+1 < len(p); i += 2 {
		if c := rune(p[i]) | rune(p[i+1])<<8; c >= 32 {
			out = append(out, c)
		}
	}
	return string(out)
}

// TestEndStaleCap holds the cap of a stale round (docs/valuables/release.md "Tests"): the round an
// earlier session left open, cut after its first line, steps its entries at the session's first
// decision, and the cap runs only once the session's look is done: it counts the stored units the
// look reads. The kernel calls Sync and EndStale before the first rule.
func TestEndStaleCap(t *testing.T) {
	r := newRig(t, botclient.Item{ObjectID: adenaObj, TemplateID: adenaTp, Count: 100000}, item(swordObj, sword))
	r.keepersNear()
	r.persona.Valuables.MaxRounds = 1
	r.book.OpenRound(Point{}, t0)
	r.book.Round().SetAds(1)
	r.book.Round().SetFirst(t0)
	// The next session's brain over the same value of the Bot.
	r.v = New(Deps{
		World: r.world, Persona: r.persona, Cfg: r.cfg, Book: r.book, Warehouse: r.wh, Metrics: r.cfg.Metrics,
		Gate: func(time.Time) bool { return true },
	})
	r.v.Wire()
	r.v.Sync(t0)
	r.v.EndStale(t0)
	e := r.book.Entry(swordKey())
	if r.book.Round().Open() || e == nil || e.Rounds() != 1 || e.Released() || !r.book.CapDue() {
		t.Fatalf("first decision: round open %v sword %+v cap due %v, want the round ended, the sword stepped, not released, the cap waiting", r.book.Round().Open(), e, r.book.CapDue())
	}
	// The look runs: the cap still waits for the stored units.
	now := r.atKeeper(t, r.stepRule, keeperID, t0)
	r.v.EndStale(now)
	if e.Released() || !r.book.CapDue() {
		t.Fatalf("look running: released %v cap due %v, want the cap waiting", e.Released(), r.book.CapDue())
	}
	r.feed(page(keeperID, "DepositP", "WithdrawP"), now)
	r.stepRule(now)
	now = now.Add(time.Second)
	r.feed(botclient.WarehouseWithdrawList{Type: 1}, now)
	if a, ok := r.stepRule(now); ok {
		t.Fatalf("the look is done: %v %v, want the rule let go", a.Kind(), ok)
	}
	r.v.EndStale(now)
	if !e.Released() || r.book.CapDue() {
		t.Errorf("look done: released %v cap due %v, want the cap run", e.Released(), r.book.CapDue())
	}
}
