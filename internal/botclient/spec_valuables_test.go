package botclient_test

// The merchant's valuables round (docs/valuables/): the session's look at its
// private warehouse, the round's Trade ad lines, the whispers it answers, the
// trade it asks for and settles, and the deposit that ends it. The specs read
// the frames the round writes and the counters it moves, never the ledger.

import (
	"bytes"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	valuablesKeeper int32 = 0x20000021
	valuablesSword  int32 = 0x30000021
	valuablesStored int32 = 0x30000022
	valuablesBuyer  int32 = 0x10000007
)

// The Say2 channels of the round's lines, and the sword's first ad line: the
// default policy asks 170k for the fixture sword, whose reference price is
// 136k.
const (
	valuablesTradeChat  int32 = 8
	valuablesTell       int32 = 2
	valuablesFirstLine        = "WTS Sword of Watershadow 170k, pm me"
	valuablesKeeperLink       = "npc_536870945_"
)

// valuablesSpec is a merchant at the origin, its town, with the keeper spawned
// 300 east and one fixture sword in its bag.
type valuablesSpec struct {
	*spec
	reg   *botmetrics.Registry
	board *botclient.AdBoard
}

// valuablesConfig is the merchant's brain configuration: the default
// valuables policy, a registry town at the origin and an ad board.
func valuablesConfig(t *testing.T) (botclient.BrainConfig, *botmetrics.Registry) {
	t.Helper()
	reg := botmetrics.NewRegistry()
	cfg := specConfig()
	cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	cfg.Nav, cfg.Travel = botclient.FixtureNav(t), botclient.FixtureRound()
	cfg.Stores = botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg.Ads = botclient.NewAdBoard(botclient.DefaultAdRegionGap, botclient.DefaultAdProcessPerHour)
	cfg.Metrics = reg.NewBot()
	return cfg, reg
}

// valuablesSwordOf is a carried fixture sword of object obj.
func valuablesSwordOf(obj int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: botclient.ValuableSword, Count: 1, BodySlot: botclient.RightHandSlot}
}

// valuablesBag is the bag at the start: the sword and adena for the
// warehouse's fees.
func valuablesBag() botclient.ItemList {
	return botclient.ItemList{Items: []botclient.Item{valuablesSwordOf(valuablesSword), stack(100, adenaItem, 100000)}}
}

// enterValuables enters the world as the merchant: the sword in the bag and
// the keeper in sight. The frames the suite cannot decode (the warehouse
// requests) are passed over; valuablesRaw reads them.
func enterValuables(t *testing.T, cfg botclient.BrainConfig, reg *botmetrics.Registry, burst ...botclient.Event) *valuablesSpec {
	t.Helper()
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(append([]botclient.Event{
		me(0, 20, 0), valuablesBag(),
		botclient.NPCInfo{ObjectID: valuablesKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}},
	}, burst...)...)
	return &valuablesSpec{spec: s, reg: reg, board: cfg.Ads}
}

// newValuables is enterValuables over the default configuration.
func newValuables(t *testing.T) *valuablesSpec {
	t.Helper()
	cfg, reg := valuablesConfig(t)
	return enterValuables(t, cfg, reg)
}

// valuablesBypass is the keeper's link cmd as the bot asks for it.
func valuablesBypass(cmd string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: valuablesKeeperLink + cmd}
}

// looks plays the session's look at the private warehouse, which holds
// stored: the keeper selected and talked to, its private link asked for and
// the list answered.
func (v *valuablesSpec) looks(stored ...botclient.WarehouseItem) {
	v.t.Helper()
	v.until(time.Minute, botwire.ClientAction{})
	v.feed(botclient.MyTargetSelected{ObjectID: valuablesKeeper})
	v.until(time.Minute, botwire.ClientAction{})
	v.feed(botclient.KeeperPage(valuablesKeeper))
	if got := v.until(time.Minute, botwire.ClientRequestBypassToServer{}); got != botwire.ClientPacket(valuablesBypass("WithdrawP")) {
		v.t.Fatalf("the look asks for %#v, want the private withdrawal link", got)
	}
	v.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
}

// valuablesUnits is the length of text in UTF-16 units, as the server counts it.
func valuablesUnits(text string) int { return len(utf16.Encode([]rune(text))) }

// tradeLine plays v on to the next Trade line the bot says within the bound
// and returns its text and when it was said; it fails the spec on a line by
// another rule or one with a target.
func (v *valuablesSpec) tradeLine(within time.Duration) (string, time.Time) {
	v.t.Helper()
	deadline := v.now.Add(within)
	for {
		rule, p := v.next(deadline.Sub(v.now))
		if say, ok := p.(botwire.ClientSay2); ok && say.Channel == valuablesTradeChat {
			if rule != "valuables" || say.Target != "" {
				v.t.Fatalf("Trade line by rule %q to %q, want rule valuables, no target", rule, say.Target)
			}
			return say.Text, v.now
		}
	}
}

// rawFrame plays v on to the next frame the suite cannot decode within the
// bound and returns it with the rule that wrote it: the warehouse requests.
func (v *valuablesSpec) rawFrame(within time.Duration) botclient.Sent {
	v.t.Helper()
	deadline := v.now.Add(within)
	for {
		for len(v.sent) > 0 {
			f := v.sent[0]
			v.sent = v.sent[1:]
			if _, err := botwire.DecodeClientPacket(f.Frame); err != nil {
				return f
			}
		}
		due := v.d.Due()
		if due.IsZero() || due.After(deadline) {
			v.t.Fatalf("no warehouse request within %s", within)
		}
		v.now = due
		if _, err := v.d.Wake(due); err != nil {
			v.t.Fatalf("wake: %v", err)
		}
		v.sent = append(v.sent, v.d.Sent()...)
	}
}

// wantRequest fails the spec unless the next warehouse request, within the
// bound, is the valuables rule's op over rows.
func (v *valuablesSpec) wantRequest(within time.Duration, op byte, rows ...botwire.WarehouseRow) {
	v.t.Helper()
	f := v.rawFrame(within)
	if want := botwire.EncodeWarehouseRequest(op, rows); f.Rule != "valuables" || !bytes.Equal(f.Frame, want) {
		v.t.Fatalf("warehouse request = rule %q %x, want rule valuables %x", f.Rule, f.Frame, want)
	}
}

var (
	valuablesDeposit  = byte(opcode.GameClientSendWarehouseDeposit)
	valuablesWithdraw = byte(opcode.GameClientSendWarehouseWithdraw)
)

// snap is the process counters at the bot's clock.
func (v *valuablesSpec) snap() *botmetrics.Snapshot { return v.reg.Collect(v.now) }

// valuablesBuyerAt is where the buyer stands: in reach of the invite, inside the
// round's area.
var valuablesBuyerAt = botclient.Point{Y: 500}

// valuablesLines plays v for d and returns the Trade lines the bot says, with
// when each was said.
func (v *valuablesSpec) valuablesLines(d time.Duration) (texts []string, at []time.Time) {
	v.t.Helper()
	for _, f := range v.played(d) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil {
			if say, ok := p.(botwire.ClientSay2); ok && say.Channel == valuablesTradeChat {
				texts, at = append(texts, say.Text), append(at, f.At)
			}
		}
	}
	return texts, at
}

// buyerSees puts the buyer in sight, in reach of the round's invite.
func (v *valuablesSpec) buyerSees() {
	v.feed(botclient.CharInfo{ObjectID: valuablesBuyer, Name: "buyer", Pos: valuablesBuyerAt, RunSpeed: 100, Running: true})
}

// whispers has the player of object id and name whisper text to the bot.
func (v *valuablesSpec) whispers(id int32, name, text string) {
	v.feed(botclient.CreatureSay{ObjectID: id, Type: botclient.ChatTell, Name: name, Text: text})
}

// replyTo plays v on to the bot's next whisper and returns it with the rule
// that wrote it; it fails the spec when none comes within the bound.
func (v *valuablesSpec) replyTo(within time.Duration) (string, botwire.ClientSay2) {
	v.t.Helper()
	deadline := v.now.Add(within)
	for {
		rule, p := v.next(deadline.Sub(v.now))
		if say, ok := p.(botwire.ClientSay2); ok && say.Channel == valuablesTell {
			return rule, say
		}
	}
}

// wantReply fails the spec unless the bot whispers text to name within the
// bound, written by rule chat.
func (v *valuablesSpec) wantReply(within time.Duration, name, text string) {
	v.t.Helper()
	rule, say := v.replyTo(within)
	if want := (botwire.ClientSay2{Text: text, Channel: valuablesTell, Target: name}); rule != "chat" || say != want {
		v.t.Fatalf("whisper = rule %q %#v, want rule chat %#v", rule, say, want)
	}
}

// inRound plays the look and the round's first line, the buyer in sight.
func (v *valuablesSpec) inRound() {
	v.t.Helper()
	v.looks()
	if line, _ := v.tradeLine(5 * time.Minute); line != valuablesFirstLine {
		v.t.Fatalf("first line %q, want %q", line, valuablesFirstLine)
	}
	v.buyerSees()
}

// valuablesNever fails the spec if the bot writes a frame of the valuables rule that
// match takes within d.
func (v *valuablesSpec) valuablesNever(d time.Duration, what string, match func(botwire.ClientPacket) bool) {
	v.t.Helper()
	for _, f := range v.played(d) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && match(p) {
			v.t.Fatalf("%s: frame %#v by rule %q within %s", what, p, f.Rule, d)
		}
	}
}

// ledger is the bot's valuables ledger, as the panel shows it.
func (v *valuablesSpec) ledger() []botclient.LedgerEntry { return v.d.Bot().Status().Ledger }

// deposit plays the round's closing visit to the keeper: its steps and the
// request that deposits rows, the private list holding list.
func (v *valuablesSpec) deposit(within time.Duration, list []botclient.WarehouseItem, rows ...botwire.WarehouseRow) {
	v.t.Helper()
	v.until(within, botwire.ClientAction{})
	v.feed(botclient.MyTargetSelected{ObjectID: valuablesKeeper})
	v.until(time.Minute, botwire.ClientAction{})
	v.feed(botclient.KeeperPage(valuablesKeeper))
	v.want(time.Minute, "valuables", valuablesBypass("DepositP"))
	v.feed(botclient.WarehouseDepositList{Type: 1, Adena: 100000, Items: list})
	v.wantRequest(time.Minute, valuablesDeposit, rows...)
}

// Features: valuables.
//
// No look at the private warehouse, and so no round, until the merchant can:
// its policy on, a registry town, a keeper's spawn within reach, and a keeper
// page with the private link.
func TestSpecValuablesNoLook(t *testing.T) {
	far := botclient.Point{X: 100000}
	tests := []struct {
		name   string
		config func(*botclient.BrainConfig)
		burst  []botclient.Event
		// looks is what a look is expected to do with the setup: the control.
		looks bool
	}{
		{name: "as it is", config: func(*botclient.BrainConfig) {}, looks: true},
		{name: "the policy off", config: func(c *botclient.BrainConfig) { c.Persona.Valuables = botclient.ValuablePolicy{} }},
		{name: "outside a registry town", config: func(c *botclient.BrainConfig) {
			c.Stores = botclient.NewStoreRegistry([]botclient.Point{far}, nil, 5, 150)
		}},
		{name: "no keeper within reach", config: func(c *botclient.BrainConfig) {
			c.Stores = botclient.NewStoreRegistry([]botclient.Point{far}, nil, 5, 150)
		}, burst: []botclient.Event{func() botclient.UserInfo { u := me(0, 20, 0); u.Pos = far; return u }()}},
		{name: "no travel map", config: func(c *botclient.BrainConfig) { c.Travel = nil }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := valuablesConfig(t)
			tc.config(&cfg)
			v := enterValuables(t, cfg, reg, tc.burst...)
			if got := v.rulesFor(3 * time.Minute)["valuables"] > 0; got != tc.looks {
				t.Fatalf("the rule valuables wrote frames = %v, want %v", got, tc.looks)
			}
		})
	}
}

// Features: valuables.
//
// A keeper whose page has no private warehouse link is marked: the merchant
// asks for none from him and runs no round with the sword it carries.
func TestSpecValuablesKeeperMarked(t *testing.T) {
	v := newValuables(t)
	v.until(time.Minute, botwire.ClientAction{})
	v.feed(botclient.MyTargetSelected{ObjectID: valuablesKeeper})
	v.until(time.Minute, botwire.ClientAction{})
	v.feed(botclient.NpcHtmlMessage{ObjectID: valuablesKeeper, HTML: "<html><body>Warehouse keeper</body></html>"})
	if lines, _ := v.valuablesLines(10 * time.Minute); len(lines) != 0 {
		t.Fatalf("Trade lines %q from a merchant with no private warehouse", lines)
	}
	if n := v.snap().ValuablesAds; n != 0 {
		t.Fatalf("%d ad lines counted, want none", n)
	}
}

// Features: valuables.
//
// Once the look is done and a minute has passed since the keeper opened the
// private warehouse, the round says its first Trade line: the sword with its
// first ask, within a line's length.
func TestSpecValuablesFirstLine(t *testing.T) {
	v := newValuables(t)
	v.looks()
	listed := v.now
	line, at := v.tradeLine(5 * time.Minute)
	if line != valuablesFirstLine {
		t.Fatalf("first line %q, want %q", line, valuablesFirstLine)
	}
	if n := valuablesUnits(line); n > 100 {
		t.Fatalf("the line is %d UTF-16 units, the server takes 100", n)
	}
	if wait := at.Sub(listed); wait < 55*time.Second || wait > 90*time.Second {
		t.Fatalf("the line came %s after the look, want about a minute (the open gap)", wait)
	}
	if s := v.snap(); s.ValuablesAds != 1 || s.ValuablesHeld != 1 {
		t.Fatalf("ads %d, held %d; want 1 and 1", s.ValuablesAds, s.ValuablesHeld)
	}
}

// Features: valuables.
//
// The round's lines are paced by AdEvery and capped by AdLines and by
// RoundWait from the first.
func TestSpecValuablesAdPacing(t *testing.T) {
	tests := []struct {
		name   string
		policy func(*botclient.ValuablePolicy)
		// lines is how many lines the round says.
		lines int
	}{
		{name: "AdLines", policy: func(p *botclient.ValuablePolicy) { p.RoundWait = time.Hour; p.Grace = 0 }, lines: 3},
		{name: "RoundWait", policy: func(p *botclient.ValuablePolicy) {
			p.AdLines, p.AdEvery, p.RoundWait = 20, time.Minute, 5*time.Minute
		}, lines: 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := valuablesConfig(t)
			tc.policy(&cfg.Persona.Valuables)
			v := enterValuables(t, cfg, reg)
			v.looks()
			lines, at := v.valuablesLines(20 * time.Minute)
			if len(lines) != tc.lines {
				t.Fatalf("%d lines in 20 minutes, want %d", len(lines), tc.lines)
			}
			p := cfg.Persona.Valuables
			for i := 1; i < len(at); i++ {
				if gap := at[i].Sub(at[i-1]); gap < p.AdEvery {
					t.Errorf("line %d came %s after the line before, AdEvery is %s", i+1, gap, p.AdEvery)
				}
				if at[i].Sub(at[0]) >= p.RoundWait {
					t.Errorf("line %d came %s after the first, RoundWait is %s", i+1, at[i].Sub(at[0]), p.RoundWait)
				}
			}
			if n := v.snap().ValuablesAds; n != uint64(tc.lines) {
				t.Errorf("%d ads counted, want %d", n, tc.lines)
			}
		})
	}
}

// Features: valuables.
//
// The ad board of the process holds the round's start: no line in a region
// within the region gap of another bot's, none past the process's lines an
// hour. The merchant says its line the moment the board is free.
func TestSpecValuablesAdBoard(t *testing.T) {
	tests := []struct {
		name  string
		board func() *botclient.AdBoard
		// after is the earliest the line may come.
		after time.Duration
	}{
		{name: "free", board: func() *botclient.AdBoard {
			return botclient.NewAdBoard(botclient.DefaultAdRegionGap, botclient.DefaultAdProcessPerHour)
		}},
		{name: "a line in the region", board: func() *botclient.AdBoard {
			b := botclient.NewAdBoard(10*time.Minute, botclient.DefaultAdProcessPerHour)
			b.Claim(0, specStart)
			return b
		}, after: 10 * time.Minute},
		{name: "a line in another region", board: func() *botclient.AdBoard {
			b := botclient.NewAdBoard(10*time.Minute, botclient.DefaultAdProcessPerHour)
			b.Claim(1, specStart)
			return b
		}},
		{name: "the hour's lines said", board: func() *botclient.AdBoard {
			b := botclient.NewAdBoard(botclient.DefaultAdRegionGap, 1)
			b.Claim(1, specStart)
			return b
		}, after: time.Hour},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := valuablesConfig(t)
			cfg.Ads = tc.board()
			v := enterValuables(t, cfg, reg)
			v.looks()
			lines, at := v.valuablesLines(2*time.Hour + 10*time.Minute)
			if len(lines) == 0 {
				t.Fatal("no line in two hours")
			}
			if at[0].Sub(specStart) < tc.after || at[0].Sub(specStart) > tc.after+3*time.Minute {
				t.Fatalf("first line at %s, want from %s on, within 3 minutes of it", at[0].Sub(specStart), tc.after)
			}
		})
	}
}

// Features: valuables.
//
// A round that says no line within FirstLineWait of its walk back (the board
// went to another bot in between) ends without counting: the ask stays, the
// carried swords go to the private warehouse.
func TestSpecValuablesFirstLineWait(t *testing.T) {
	cfg, reg := valuablesConfig(t)
	cfg.Ads = botclient.NewAdBoard(10*time.Minute, botclient.DefaultAdProcessPerHour)
	v := enterValuables(t, cfg, reg)
	stored := botclient.WarehouseItem{ObjectID: valuablesStored, TemplateID: botclient.ValuableSword, Count: 1}
	v.looks(stored)

	// The round's withdrawal of the stored sword: the board is lost meanwhile.
	v.until(2*time.Minute, botwire.ClientAction{})
	v.board.Claim(0, v.now)
	started := v.now
	v.feed(botclient.MyTargetSelected{ObjectID: valuablesKeeper})
	v.until(time.Minute, botwire.ClientAction{})
	v.feed(botclient.KeeperPage(valuablesKeeper))
	v.want(time.Minute, "valuables", valuablesBypass("WithdrawP"))
	v.feed(botclient.WarehouseWithdrawList{Type: 1, Items: []botclient.WarehouseItem{stored}})
	v.wantRequest(time.Minute, valuablesWithdraw, botwire.WarehouseRow{Object: valuablesStored, Item: botclient.ValuableSword, Count: 1})
	v.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: valuablesSwordOf(valuablesStored)}}})

	// FirstLineWait later, with no line said, the round closes and deposits both.
	v.deposit(3*time.Minute, []botclient.WarehouseItem{
		{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1},
		{ObjectID: valuablesStored, TemplateID: botclient.ValuableSword, Count: 1},
	}, botwire.WarehouseRow{Object: valuablesSword, Item: botclient.ValuableSword, Count: 1},
		botwire.WarehouseRow{Object: valuablesStored, Item: botclient.ValuableSword, Count: 1})
	if wait := v.now.Sub(started); wait < 2*time.Minute {
		t.Errorf("the round closed %s after it started, FirstLineWait is 2 minutes", wait)
	}
	v.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesSword)}, {State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesStored)},
	}})
	if s := v.snap(); s.ValuablesAds != 0 || s.ValuablesDeposits != 1 {
		t.Errorf("ads %d, deposits %d; want 0 and 1", s.ValuablesAds, s.ValuablesDeposits)
	}
	if got := v.ledger(); len(got) != 1 || got[0].Rounds != 0 || got[0].Ask != 170000 {
		t.Errorf("ledger %+v, want the sword with no round counted at its ask of 170000", got)
	}
}

// Features: valuables.
//
// A round that ran to its end counts: the unsold sword's ask falls RoundStep
// of the reference price, and the bot deposits it, paying the row's fee in
// the request.
func TestSpecValuablesRoundEnd(t *testing.T) {
	v := newValuables(t)
	v.inRound()
	first := v.now
	v.deposit(10*time.Minute, []botclient.WarehouseItem{{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1}},
		botwire.WarehouseRow{Object: valuablesSword, Item: botclient.ValuableSword, Count: 1})
	if wait := v.now.Sub(first); wait < 5*time.Minute {
		t.Errorf("the deposit came %s after the first line, RoundWait is 5 minutes", wait)
	}
	v.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesSword)}}})
	if s := v.snap(); s.ValuablesDeposits != 1 || s.ValuablesReleased != 0 {
		t.Errorf("deposits %d, released %d; want 1 and 0", s.ValuablesDeposits, s.ValuablesReleased)
	}
	// 170000 less 10 % of the 136000 reference.
	if got := v.ledger(); len(got) != 1 || got[0].Rounds != 1 || got[0].Ask != 156400 {
		t.Errorf("ledger %+v, want the sword at one round and an ask of 156400", got)
	}
	// Stored, it starts no round; the whispers meanwhile are answered.
	if lines, _ := v.valuablesLines(2 * time.Hour); len(lines) != 0 {
		t.Errorf("Trade lines %q after the deposit, want none", lines)
	}
}

// Features: valuables.
//
// A unit that fails MaxRounds unsold rounds is released to the store: the cap
// counts it and the round deposits nothing.
func TestSpecValuablesRoundCap(t *testing.T) {
	cfg, reg := valuablesConfig(t)
	cfg.Persona.Valuables.MaxRounds = 1
	v := enterValuables(t, cfg, reg)
	v.looks()
	v.valuablesLines(8 * time.Minute)
	v.valuablesNever(10*time.Minute, "a deposit of the released sword", func(p botwire.ClientPacket) bool {
		return p == botwire.ClientPacket(valuablesBypass("DepositP"))
	})
	if s := v.snap(); s.ValuablesReleased != 1 || s.ValuablesDeposits != 0 {
		t.Fatalf("released %d, deposits %d; want 1 and 0", s.ValuablesReleased, s.ValuablesDeposits)
	}
	if got := v.ledger(); len(got) != 1 || !got[0].Released {
		t.Fatalf("ledger %+v, want the sword released", got)
	}
}

// Features: valuables.
//
// With the budget spent there is no round: the carried valuables go to the
// private warehouse in an errand of their own, and no line is said.
func TestSpecValuablesBudgetSpent(t *testing.T) {
	cfg, reg := valuablesConfig(t)
	cfg.Persona.Valuables.Budget = 0
	v := enterValuables(t, cfg, reg)
	v.looks()
	v.deposit(5*time.Minute, []botclient.WarehouseItem{{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1}},
		botwire.WarehouseRow{Object: valuablesSword, Item: botclient.ValuableSword, Count: 1})
	v.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesSword)}}})
	if lines, _ := v.valuablesLines(10 * time.Minute); len(lines) != 0 {
		t.Fatalf("Trade lines %q with the budget spent", lines)
	}
	if n := v.snap().ValuablesDeposits; n != 1 {
		t.Fatalf("%d deposits, want 1", n)
	}
}

// Features: valuables.
//
// A whisper in the round gets one reply, delayed, by rule chat: the price it
// asks, the agreement to its offer, a counter down to the floor, and a no.
func TestSpecValuablesHaggle(t *testing.T) {
	const quote = "Sword of Watershadow 170k, trade me"
	tests := []struct {
		name string
		// offers are what the buyer whispers, one a step; replies the answers.
		offers  []string
		replies []string
	}{
		{name: "asks the price", offers: []string{"how much?"}, replies: []string{"WTS Sword of Watershadow 170k, trade me"}},
		{name: "offers the ask", offers: []string{"sword 170k"}, replies: []string{"ok 170k, trade me"}},
		{
			name: "offers under the ask, counters, then agrees", offers: []string{"sword 140k", "sword 140k", "sword 140k"},
			replies: []string{"155k lowest", "148k lowest", "ok 140k, trade me"},
		},
		{name: "offers half the floor", offers: []string{"sword 68k"}, replies: []string{"136k lowest"}},
		{
			name: "offers under the floor", offers: []string{"sword 100k", "sword 100k", "sword 100k"},
			replies: []string{"136k lowest", "136k lowest", "sorry, no"},
		},
		{name: "offers less than half the floor", offers: []string{"sword 50k"}, replies: []string{quote}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := newValuables(t)
			v.inRound()
			for i, offer := range tc.offers {
				v.whispers(valuablesBuyer, "buyer", offer)
				v.wantReply(30*time.Second, "buyer", tc.replies[i])
			}
		})
	}
}

// Features: valuables.
//
// The responder answers no marked name, and stops at RepliesPerPartner a
// partner and Replies a round.
func TestSpecValuablesReplyCaps(t *testing.T) {
	t.Run("a bot's name", func(t *testing.T) {
		v := newValuables(t)
		v.inRound()
		v.whispers(0x10000009, "BuyerBot", "how much?")
		v.valuablesNever(time.Minute, "a reply to a marked name", func(p botwire.ClientPacket) bool {
			say, ok := p.(botwire.ClientSay2)
			return ok && say.Channel == valuablesTell
		})
		if n := v.snap().ValuablesReplies; n != 0 {
			t.Fatalf("%d replies counted, want none", n)
		}
	})
	t.Run("a partner", func(t *testing.T) {
		v := newValuables(t)
		v.inRound()
		for range 7 {
			v.whispers(valuablesBuyer, "buyer", "how much?")
			v.played(20 * time.Second)
		}
		if n := v.snap().ValuablesReplies; n != 4 {
			t.Fatalf("%d replies to one partner, want RepliesPerPartner 4", n)
		}
	})
	t.Run("the round", func(t *testing.T) {
		cfg, reg := valuablesConfig(t)
		cfg.Persona.Valuables.Replies = 3
		v := enterValuables(t, cfg, reg)
		v.inRound()
		for i := range int32(6) {
			v.whispers(0x10000010+i, "buyer"+string(rune('a'+i)), "how much?")
			v.played(20 * time.Second)
		}
		if n := v.snap().ValuablesReplies; n != 3 {
			t.Fatalf("%d replies in the round, want Replies 3", n)
		}
	})
}

// Features: valuables.
//
// After the round the merchant answers a whisper that names the sword or asks
// a price for AnswerAfter, with no offer; a later one gets the canned reply of rule chat alone.
func TestSpecValuablesAfterRound(t *testing.T) {
	v := newValuables(t)
	v.inRound()
	v.deposit(10*time.Minute, []botclient.WarehouseItem{{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1}},
		botwire.WarehouseRow{Object: valuablesSword, Item: botclient.ValuableSword, Count: 1})
	v.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesSword)}}})
	v.whispers(valuablesBuyer, "buyer", "sword?")
	v.wantReply(30*time.Second, "buyer", "Sword of Watershadow not now, wts again soon")
	v.played(time.Hour)
	v.whispers(valuablesBuyer, "buyer", "sword?")
	v.wantReply(30*time.Second, "buyer", "not now")
}

// Features: valuables, trade.
//
// A whisperer in reach is asked for a trade: the bot walks to it, sends one
// TradeRequest, and asks no more after a refusal; one out of reach gets the
// whisper only.
func TestSpecValuablesInvite(t *testing.T) {
	t.Run("walks and asks", func(t *testing.T) {
		v := newValuables(t)
		v.inRound()
		v.whispers(valuablesBuyer, "buyer", "sword 170k")
		v.wantReply(30*time.Second, "buyer", "ok 170k, trade me")
		v.walksTo(botwire.ClientMoveBackwardToLocation{}, func(p botclient.Point) bool { return p.Y > 400 })
		v.want(30*time.Second, "valuables", botwire.ClientTradeRequest{ObjectID: valuablesBuyer})
	})
	t.Run("one request a partner", func(t *testing.T) {
		v := newValuables(t)
		v.inRound()
		v.whispers(valuablesBuyer, "buyer", "sword 170k")
		v.wantReply(30*time.Second, "buyer", "ok 170k, trade me")
		v.walksTo(botwire.ClientMoveBackwardToLocation{}, func(p botclient.Point) bool { return p.Y > 400 })
		v.want(30*time.Second, "valuables", botwire.ClientTradeRequest{ObjectID: valuablesBuyer})
		v.feed(botclient.SystemMessage{ID: 119})
		// Back at the anchor the round has the partner in reach again.
		v.walksTo(botwire.ClientMoveBackwardToLocation{}, func(p botclient.Point) bool { return p.Y < 100 })
		v.valuablesNever(2*time.Minute, "a second walk to the partner or request to it", func(p botwire.ClientPacket) bool {
			_, ask := p.(botwire.ClientTradeRequest)
			walk, ok := p.(botwire.ClientMoveBackwardToLocation)
			return ask || ok && walk.To.Y > 300
		})
	})
	t.Run("out of reach", func(t *testing.T) {
		v := newValuables(t)
		v.looks()
		v.tradeLine(5 * time.Minute)
		v.feed(botclient.CharInfo{ObjectID: valuablesBuyer, Name: "buyer", Pos: botclient.Point{Y: 3000}, RunSpeed: 100, Running: true})
		v.whispers(valuablesBuyer, "buyer", "sword 170k")
		v.wantReply(30*time.Second, "buyer", "ok 170k, trade me")
		v.valuablesNever(2*time.Minute, "a request to a partner out of reach", func(p botwire.ClientPacket) bool {
			_, ok := p.(botwire.ClientTradeRequest)
			return ok
		})
	})
}

// tradeOpen plays the round to a trade with the buyer open: the
// agreed price, the walk, the request, the window with the sword offered.
func (v *valuablesSpec) tradeOpen() botclient.TradeItem {
	v.t.Helper()
	v.inRound()
	v.whispers(valuablesBuyer, "buyer", "sword 170k")
	v.wantReply(30*time.Second, "buyer", "ok 170k, trade me")
	v.walksTo(botwire.ClientMoveBackwardToLocation{}, func(p botclient.Point) bool { return p.Y > 400 })
	v.want(30*time.Second, "valuables", botwire.ClientTradeRequest{ObjectID: valuablesBuyer})
	row := botclient.TradeItem{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1}
	v.feed(botclient.TradeStart{PartnerID: valuablesBuyer, Items: []botclient.TradeItem{row}})
	v.until(30*time.Second, botwire.ClientAddTradeItem{TradeID: 0, ObjectID: valuablesSword, Count: 1})
	v.feed(botclient.TradeOwnAdd{Item: row})
	return row
}

// Features: valuables, trade.
//
// The bot confirms a trade of its sword only once the buyer's adena is the
// agreed price, and the sale is counted when the trade settles.
func TestSpecValuablesTradeConfirm(t *testing.T) {
	tests := []struct {
		name string
		// paid are the adena stacks the buyer adds, one a step.
		paid []int32
		done bool
	}{
		{name: "short of the price", paid: []int32{100000}},
		{name: "the price", paid: []int32{170000}, done: true},
		{name: "the price in two parts", paid: []int32{100000, 70000}, done: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := newValuables(t)
			v.tradeOpen()
			confirmed := false
			for i, n := range tc.paid {
				v.feed(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900 + int32(i), TemplateID: adenaItem, Count: n}})
				confirmed = v.does(10*time.Second, func(rule string, p botwire.ClientPacket) bool {
					return rule == "prompt" && p == botwire.ClientPacket(botwire.ClientTradeDone{Confirm: true})
				})
			}
			if confirmed != tc.done {
				t.Fatalf("confirmed = %v after %v adena, want %v", confirmed, tc.paid, tc.done)
			}
			if !tc.done {
				return
			}
			v.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true})
			if got := v.snap().ValuablesSold[botmetrics.ViaTrade]; got != 1 {
				t.Fatalf("%d valuables sold by trade, want 1", got)
			}
		})
	}
}

// Features: valuables, trade.
//
// A sale that spends the valuables budget ends the round at once: the unsold
// sword is deposited within the minute, not at RoundWait.
func TestSpecValuablesTradeBudget(t *testing.T) {
	const second = valuablesStored
	cfg, reg := valuablesConfig(t)
	cfg.Persona.Valuables.Budget = 170000
	bag := botclient.ItemList{Items: []botclient.Item{valuablesSwordOf(valuablesSword), valuablesSwordOf(second), stack(100, adenaItem, 100000)}}
	v := enterValuables(t, cfg, reg, bag)
	v.looks()
	if line, _ := v.tradeLine(5 * time.Minute); line != "WTS 2x Sword of Watershadow 170k, pm me" {
		t.Fatalf("first line %q, want both swords in it", line)
	}
	v.buyerSees()
	v.whispers(valuablesBuyer, "buyer", "sword 170k")
	v.wantReply(30*time.Second, "buyer", "ok 170k, trade me")
	v.walksTo(botwire.ClientMoveBackwardToLocation{}, func(p botclient.Point) bool { return p.Y > 400 })
	v.want(30*time.Second, "valuables", botwire.ClientTradeRequest{ObjectID: valuablesBuyer})
	rows := []botclient.TradeItem{
		{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1},
		{ObjectID: second, TemplateID: botclient.ValuableSword, Count: 1},
	}
	v.feed(botclient.TradeStart{PartnerID: valuablesBuyer, Items: rows})
	add := v.until(30*time.Second, botwire.ClientAddTradeItem{}).(botwire.ClientAddTradeItem)
	if add.Count != 1 {
		t.Fatalf("offered %d swords, want the one the budget lets it sell", add.Count)
	}
	sold, left := rows[0], rows[1]
	if add.ObjectID == second {
		sold, left = left, sold
	}
	v.feed(botclient.TradeOwnAdd{Item: sold}, botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900, TemplateID: adenaItem, Count: 170000}})
	v.until(10*time.Second, botwire.ClientTradeDone{})
	v.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: valuablesSwordOf(sold.ObjectID)}}})
	if got := v.snap().ValuablesSold[botmetrics.ViaTrade]; got != 1 {
		t.Fatalf("%d valuables sold by trade, want 1", got)
	}
	sale := v.now
	v.deposit(time.Minute, []botclient.WarehouseItem{{ObjectID: left.ObjectID, TemplateID: botclient.ValuableSword, Count: 1}},
		botwire.WarehouseRow{Object: left.ObjectID, Item: botclient.ValuableSword, Count: 1})
	if wait := v.now.Sub(sale); wait > time.Minute {
		t.Errorf("the deposit came %s after the sale", wait)
	}
}

// Features: valuables.
//
// A bot called away by a commander's order ends its round at once as a
// cut-off, counted as run after its first line: no more lines, no deposit.
func TestSpecValuablesCalledAway(t *testing.T) {
	const gm int32 = 0x10000009
	cfg, reg := valuablesConfig(t)
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}, Clock: botclient.NewFakeClock(specStart)})
	v := enterValuables(t, cfg, reg)
	v.inRound()
	v.feed(botclient.CharInfo{ObjectID: gm, Name: "GM", Pos: botclient.Point{X: -50}})
	v.whispers(gm, "GM", "follow")
	v.valuablesNever(15*time.Minute, "the round after the order", func(p botwire.ClientPacket) bool {
		say, ok := p.(botwire.ClientSay2)
		return ok && say.Channel == valuablesTradeChat || p == botwire.ClientPacket(valuablesBypass("DepositP"))
	})
	if got := v.ledger(); len(got) != 1 || got[0].Rounds != 1 || got[0].Ask != 156400 {
		t.Fatalf("ledger %+v, want the sword with the round counted", got)
	}
}
