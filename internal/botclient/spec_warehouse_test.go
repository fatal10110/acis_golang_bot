package botclient_test

// The warehouse's specs (docs/new-brain.md section 2, package warehouse): the
// clan (and private) warehouse errand, seen from outside. The two request
// frames (SendWareHouseDepositList, SendWareHouseWithDrawList) have no decoder
// in the suite, so a spec reads them raw, as the market's do, and compares
// their bytes with the encoder's, which round-trips against the shared
// module's decoders (botwire client_fields_test.go). Every silence or count
// this file asserts filters the raw frames by rule, never through a helper
// that skips what it cannot decode.

import (
	"bytes"
	"maps"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The warehouse's cast: the keeper in sight, the items carried and stored, and
// the clan the bot is in.
const (
	whKeeper  int32  = 0x20000050
	whSkins   int32  = 1867
	whShirt   int32  = 1146
	whSword   int32  = 2369
	whClan    int32  = 77
	whPrivate uint16 = 1
)

// The pacing the errand keeps, written out so a changed constant fails a spec:
// the least time between two opens, and how long an open or a request waits
// for its answer.
const (
	whOpenGap      = 60 * time.Second
	whReplyTimeout = 5 * time.Second
)

// The system messages that answer an open or a request with a refusal
// (serverpackets/systemmessage.go), and the one that says the warehouse is
// empty.
const (
	whMsgSlotsFull    int32 = 129
	whMsgTrading      int32 = 142
	whMsgNoAdena      int32 = 279
	whMsgEmpty        int32 = 282
	whMsgWeight       int32 = 422
	whMsgNoRight      int32 = 709
	whMsgClanLevel    int32 = 710
	whMsgOverCapacity int32 = 1036
	whMsgLeaderOnly   int32 = 1039
)

// whLook is the request a spec asks last, to see the status of the ones before:
// a look into the clan warehouse.
var whLook = botclient.WarehouseRequest{Look: true}

// whAsks hands out reqs, one per ask, and records the status each ask saw: the
// result of the transactions before it.
type whAsks struct {
	reqs  []botclient.WarehouseRequest
	asked int
	seen  []botclient.WarehouseStatus
}

func (w *whAsks) want(_ *botclient.World, st botclient.WarehouseStatus, _ time.Time) botclient.WarehouseRequest {
	w.seen = append(w.seen, st)
	if len(w.reqs) == 0 {
		return botclient.WarehouseRequest{}
	}
	w.asked++
	r := w.reqs[0]
	w.reqs = w.reqs[1:]
	return r
}

// last is the status the latest ask saw.
func (w *whAsks) last() botclient.WarehouseStatus {
	if len(w.seen) == 0 {
		return botclient.WarehouseStatus{}
	}
	return w.seen[len(w.seen)-1]
}

// whConfig is a bot that asks asks for its warehouse requests, with the keeper
// 30005 spawned 300 east.
func whConfig(t *testing.T, asks *whAsks) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.AutoShots = false
	cfg.Persona.Warehouse.Want = asks.want
	cfg.Travel, cfg.Nav = botclient.FixtureRound(), botclient.FixtureNav(t)
	return cfg
}

// whItems are the items of the history: 1000 adena, ten animal skins and a shirt.
func whItems() []botclient.Item {
	return []botclient.Item{
		{ObjectID: 100, TemplateID: 57, Count: 1000},
		{ObjectID: 102, TemplateID: whSkins, Count: 10, SubCategory: 5},
		{ObjectID: 104, TemplateID: whShirt, Count: 1, Category: 1, SubCategory: 1},
	}
}

// whSelf is a level 40 fighter, of clan 77 when inClan.
func whSelf(inClan bool) botclient.UserInfo {
	u := me(1, 40, 0)
	if inClan {
		u.ClanID = whClan
	}
	return u
}

// whBot enters a bot carrying items with the keeper in sight, and plays it to
// the keeper's page: the click, the target and the talk. The page itself is
// the spec's to feed.
func whBot(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(self, botclient.ItemList{Items: items},
		botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}})
	s.whWant(time.Minute, botwire.ClientAction{ObjectID: whKeeper})
	s.feed(botclient.MyTargetSelected{ObjectID: whKeeper})
	s.whWant(time.Minute, botwire.ClientAction{ObjectID: whKeeper})
	return s
}

// whFrame plays s on to the next frame the warehouse wrote and returns it raw.
// What the bot writes between, under no rule (its position reports) or under
// another, is passed over.
func (s *spec) whFrame(within time.Duration) botclient.Sent {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if f.Rule == "warehouse" {
				return f
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no frame of the warehouse within %s", within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// whWant fails the spec unless the next frame of the warehouse within the
// bound decodes to want.
func (s *spec) whWant(within time.Duration, want botwire.ClientPacket) {
	s.t.Helper()
	f := s.whFrame(within)
	got, err := botwire.DecodeClientPacket(f.Frame)
	if err != nil || got != want {
		s.t.Fatalf("next frame of the warehouse = %#v (%v), want %#v", got, err, want)
	}
}

// whWantRaw fails the spec unless the next frame of the warehouse within the
// bound is exactly want.
func (s *spec) whWantRaw(within time.Duration, want []byte) {
	s.t.Helper()
	if f := s.whFrame(within); !bytes.Equal(f.Frame, want) {
		s.t.Fatalf("next frame of the warehouse = %x, want %x", f.Frame, want)
	}
}

// whSilent reports whether s plays d with no frame of the warehouse, whatever
// the frame is.
func (s *spec) whSilent(d time.Duration) bool {
	s.t.Helper()
	for _, f := range s.played(d) {
		if f.Rule == "warehouse" {
			return false
		}
	}
	return true
}

// whPage is a keeper's page with links cmds.
func whPage(cmds ...string) botclient.NpcHtmlMessage {
	html := `<html><body>Warehouse:<br>`
	for _, c := range cmds {
		html += `<a action="bypass -h npc_` + strconv.Itoa(int(whKeeper)) + `_` + c + `">link</a><br>`
	}
	return botclient.NpcHtmlMessage{ObjectID: whKeeper, HTML: html + `</body></html>`}
}

// whLink is the keeper's link cmd.
func whLink(cmd string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(whKeeper)) + "_" + cmd}
}

func whDeposit(rows ...botwire.WarehouseRow) []byte {
	return botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseDeposit, rows)
}

func whWithdraw(rows ...botwire.WarehouseRow) []byte {
	return botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseWithdraw, rows)
}

// whGiveUps are the give-ups of the warehouse errand so far, by step and reason.
func whGiveUps(reg *botmetrics.Registry, now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range reg.Collect(now).ErrandGiveUps {
		if strings.HasPrefix(k, "warehouse/") && n > 0 {
			out[k] = n
		}
	}
	return out
}

// whMetered is cfg counting its give-ups in the registry returned.
func whMetered(cfg botclient.BrainConfig) (botclient.BrainConfig, *botmetrics.Registry) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg.Metrics = reg.NewBot()
	return cfg, reg
}

// whAtDeposit is a clan bot at the keeper's page, whose requests are asks,
// the open link of its deposit sent.
func whAtDeposit(t *testing.T, cfg botclient.BrainConfig, items ...botclient.Item) *spec {
	t.Helper()
	s := whBot(t, cfg, whSelf(true), items...)
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("DepositC"))
	return s
}

// Features: warehouse.
//
// A clan deposit: the bot talks to the keeper, takes the clan deposit link,
// and sends one request of the rows its Want asked for, by the object ids and
// counts the deposit list shows. The InventoryUpdate that moves the rows is
// its success, which the next ask sees, and the next open waits for the
// minimum gap.
func TestSpecWarehouseDeposit(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{
		{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}},
		{Deposit: []botclient.WarehouseRow{{TemplateID: whShirt}}},
	}}
	items := whItems()
	s := whAtDeposit(t, whConfig(t, asks), items...)
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{
		{ObjectID: 102, TemplateID: whSkins, Count: 10}, {ObjectID: 104, TemplateID: whShirt, Count: 1},
	}})
	s.whWantRaw(10*time.Second, whDeposit(botwire.WarehouseRow{Object: 102, Item: whSkins, Count: 10}))
	opened := s.now
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: items[1]}, {State: botclient.ItemModified, Item: botclient.Item{ObjectID: 100, TemplateID: 57, Count: 970}},
	}})
	if !s.whSilent(opened.Add(whOpenGap - 5*time.Second).Sub(s.now)) {
		t.Fatal("a second open within the minimum gap")
	}
	s.whWant(30*time.Second, botwire.ClientAction{ObjectID: whKeeper})
	got := asks.last().Deposit
	if got.Outcome != botclient.WarehouseDone || len(got.Rows) != 1 || got.Rows[0] != (botclient.WarehouseRow{TemplateID: whSkins, Count: 10, Object: 102}) {
		t.Fatalf("the deposit the next ask saw = %+v, want done, moving the skins", got)
	}
	if asks.last().Known {
		t.Fatal("contents known with no withdrawal list seen")
	}
}

// Features: warehouse.
//
// A withdrawal asks for what the fresh list shows and no more, then the
// deposit of the same request opens at once, with no gap, on a second talk. The
// next ask sees both results and the contents the withdrawal list showed, less
// what moved.
func TestSpecWarehouseWithdrawThenDeposit(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{
		Withdraw: []botclient.WarehouseRow{{TemplateID: whSkins, Count: 25}, {TemplateID: 9999, Count: 1}},
		Deposit:  []botclient.WarehouseRow{{TemplateID: whShirt}},
	}, whLook}}
	s := whBot(t, whConfig(t, asks), whSelf(true), whItems()[0], whItems()[2])
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("WithdrawC"))
	skins := botclient.WarehouseItem{ObjectID: 0x10000300, TemplateID: whSkins, Count: 20, SubCategory: 5}
	sword := botclient.WarehouseItem{ObjectID: 0x10000301, TemplateID: whSword, Count: 1}
	s.feed(botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{skins, sword}})
	s.whWantRaw(10*time.Second, whWithdraw(botwire.WarehouseRow{Object: skins.ObjectID, Item: whSkins, Count: 20}))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 105, TemplateID: whSkins, Count: 20}}}})
	s.whWant(10*time.Second, botwire.ClientAction{ObjectID: whKeeper})
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("DepositC"))
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{{ObjectID: 104, TemplateID: whShirt, Count: 1}}})
	s.whWantRaw(10*time.Second, whDeposit(botwire.WarehouseRow{Object: 104, Item: whShirt, Count: 1}))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: whItems()[2]}}})
	s.whWant(2*whOpenGap, botwire.ClientAction{ObjectID: whKeeper})
	st := asks.last()
	if st.Withdraw.Outcome != botclient.WarehouseDone || st.Deposit.Outcome != botclient.WarehouseDone {
		t.Fatalf("results = %+v / %+v, want both done", st.Withdraw, st.Deposit)
	}
	wantContents := []botclient.WarehouseItem{sword, {TemplateID: whShirt, Count: 1}}
	if !st.Known || len(st.Contents) != 2 || st.Contents[0] != wantContents[0] || st.Contents[1] != wantContents[1] {
		t.Fatalf("contents = %v %+v, want %+v", st.Known, st.Contents, wantContents)
	}
}

// Features: warehouse.
//
// The system message that says the warehouse is empty is no failure: the
// withdrawal ends as empty, the contents are known to be none, and the
// deposit of the request goes on.
func TestSpecWarehouseEmpty(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{
		Withdraw: []botclient.WarehouseRow{{TemplateID: whSkins}}, Deposit: []botclient.WarehouseRow{{TemplateID: whShirt}},
	}, whLook}}
	s := whBot(t, whConfig(t, asks), whSelf(true), whItems()[0], whItems()[2])
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("WithdrawC"))
	s.feed(botclient.SystemMessage{ID: whMsgEmpty})
	s.whWant(10*time.Second, botwire.ClientAction{ObjectID: whKeeper})
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("DepositC"))
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{{ObjectID: 104, TemplateID: whShirt, Count: 1}}})
	s.whWantRaw(10*time.Second, whDeposit(botwire.WarehouseRow{Object: 104, Item: whShirt, Count: 1}))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: whItems()[2]}}})
	s.whWant(2*whOpenGap, botwire.ClientAction{ObjectID: whKeeper})
	// Only the deposited shirt is in a warehouse that was empty.
	if st := asks.last(); st.Withdraw.Outcome != botclient.WarehouseEmpty || !st.Known || len(st.Contents) != 1 || st.Contents[0].TemplateID != whShirt || st.Deposit.Outcome != botclient.WarehouseDone {
		t.Fatalf("status = %+v, want an empty warehouse made known, the shirt in it, and the deposit done", st)
	}
}

// Features: warehouse.
//
// Each system message that refuses an open or a request ends the transaction:
// no frame follows, the refusal and its message are what the next ask sees,
// and the give-up is counted.
func TestSpecWarehouseRefused(t *testing.T) {
	tests := []struct {
		msg       int32
		deposit   bool
		atRequest bool // the request is refused, else the open
	}{
		{whMsgNoRight, false, false},
		{whMsgClanLevel, true, false},
		{whMsgTrading, true, true},
		{whMsgOverCapacity, true, true},
		{whMsgNoAdena, true, true},
		{whMsgSlotsFull, false, true},
		{whMsgWeight, false, true},
		{whMsgLeaderOnly, false, true},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(int(tt.msg)), func(t *testing.T) {
			req := botclient.WarehouseRequest{Withdraw: []botclient.WarehouseRow{{TemplateID: whSkins}}}
			link := "WithdrawC"
			list := botclient.Event(botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: 0x10000300, TemplateID: whSkins, Count: 20}}})
			if tt.deposit {
				req = botclient.WarehouseRequest{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}
				link = "DepositC"
				list = botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: 102, TemplateID: whSkins, Count: 10}}}
			}
			asks := &whAsks{reqs: []botclient.WarehouseRequest{req, whLook}}
			cfg, reg := whMetered(whConfig(t, asks))
			s := whBot(t, cfg, whSelf(true), whItems()...)
			s.feed(botclient.KeeperPage(whKeeper))
			s.whWant(10*time.Second, whLink(link))
			want := "warehouse/link/refused"
			if tt.atRequest {
				s.feed(list)
				if f := s.whFrame(10 * time.Second); f.Frame[0] != opcode.GameClientSendWarehouseDeposit && f.Frame[0] != opcode.GameClientSendWarehouseWithdraw {
					t.Fatalf("frame %x, want the request", f.Frame)
				}
				want = "warehouse/request/refused"
			}
			s.feed(botclient.SystemMessage{ID: tt.msg})
			if !s.whSilent(whOpenGap - 5*time.Second) {
				t.Fatal("the warehouse went on after a refusal, or opened again within the gap")
			}
			s.whWant(whOpenGap, botwire.ClientAction{ObjectID: whKeeper})
			res := asks.last().Withdraw
			if tt.deposit {
				res = asks.last().Deposit
			}
			if res.Outcome != botclient.WarehouseRefused || res.Msg != tt.msg {
				t.Fatalf("result = %+v, want refused by %d", res, tt.msg)
			}
			if got := whGiveUps(reg, s.now); !maps.Equal(got, map[string]uint64{want: 1}) {
				t.Fatalf("give-ups = %v, want %s", got, want)
			}
		})
	}
}

// Features: warehouse.
//
// An open or a request the keeper never answers is a silent refusal: after the
// reply timeout the request ends as timed out, counted, and every unanswered
// one in a row doubles the gap to the next open.
func TestSpecWarehouseTimeoutBackoff(t *testing.T) {
	req := botclient.WarehouseRequest{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}
	asks := &whAsks{reqs: []botclient.WarehouseRequest{req, req, req}}
	cfg, reg := whMetered(whConfig(t, asks))
	s := whAtDeposit(t, cfg, whItems()...)
	list := botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{{ObjectID: 102, TemplateID: whSkins, Count: 10}}}
	sent := whDeposit(botwire.WarehouseRow{Object: 102, Item: whSkins, Count: 10})
	opened := s.now
	s.feed(list)
	s.whWantRaw(10*time.Second, sent)
	// Unanswered: no frame of the errand until the gap, doubled once (the
	// open is what the gap is counted from), then the second try.
	if !s.whSilent(opened.Add(2*whOpenGap - 3*time.Second).Sub(s.now)) {
		t.Fatal("the errand went on after an unanswered request, or opened again within the doubled gap")
	}
	s.whWant(10*time.Second, botwire.ClientAction{ObjectID: whKeeper})
	if got, want := whGiveUps(reg, s.now), map[string]uint64{"warehouse/request/unanswered": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("DepositC"))
	opened = s.now
	s.feed(list)
	s.whWantRaw(10*time.Second, sent)
	// A second timeout in a row: four gaps from the open.
	if !s.whSilent(opened.Add(4*whOpenGap - 3*time.Second).Sub(s.now)) {
		t.Fatal("opened again within the gap of two timeouts in a row")
	}
	s.whWant(10*time.Second, botwire.ClientAction{ObjectID: whKeeper})
	if st := asks.last().Deposit; st.Outcome != botclient.WarehouseTimeout {
		t.Fatalf("the result the next ask saw = %+v, want a timeout", st)
	}
}

// Features: warehouse.
//
// A bot in no clan runs no clan errand: its Want is never asked and no frame
// of the warehouse is written, though a keeper stands in sight.
func TestSpecWarehouseNoClan(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}}}
	s := newSpec(t, whConfig(t, asks))
	s.enter(whSelf(false), botclient.ItemList{Items: whItems()},
		botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}})
	if !s.whSilent(5 * time.Minute) {
		t.Fatal("a clan errand of a bot in no clan")
	}
	if asks.asked != 0 {
		t.Fatalf("the Want was asked %d times for a bot in no clan", asks.asked)
	}
}

// Features: warehouse.
//
// No visit in combat; once it is over the errand starts.
func TestSpecWarehouseNotInCombat(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}}}
	s := newSpec(t, whConfig(t, asks))
	s.enter(whSelf(true), botclient.ItemList{Items: whItems()},
		botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}},
		botclient.AutoAttackStart{ObjectID: selfID})
	if !s.whSilent(30 * time.Second) {
		t.Fatal("a warehouse visit in combat")
	}
	s.feed(botclient.AutoAttackStop{ObjectID: selfID})
	s.whWant(time.Minute, botwire.ClientAction{ObjectID: whKeeper})
}

// Features: warehouse.
//
// A deposit is checked before the bot walks: a fee of 30 adena a row, the
// adena of the rows included, and something carried to deposit. A failed check
// writes no frame, is the result the next ask sees, and (the fee) is counted.
func TestSpecWarehouseDepositChecks(t *testing.T) {
	both := []botclient.WarehouseRow{{TemplateID: whSkins}, {TemplateID: whShirt}}
	tests := []struct {
		name    string
		rows    []botclient.WarehouseRow
		adena   int32
		outcome botclient.WarehouseOutcome
		gaveUp  map[string]uint64
	}{
		{name: "no adena for one row's fee", rows: both[:1], adena: 29, outcome: botclient.WarehouseShort, gaveUp: map[string]uint64{"warehouse/start/unaffordable": 1}},
		{name: "the fee of two rows", rows: both, adena: 59, outcome: botclient.WarehouseShort, gaveUp: map[string]uint64{"warehouse/start/unaffordable": 1}},
		{name: "adena for the fee of two rows", rows: both, adena: 60, outcome: botclient.WarehouseNone},
		{name: "adena deposited as well as the fee", rows: []botclient.WarehouseRow{{TemplateID: 57, Count: 100}}, adena: 129, outcome: botclient.WarehouseShort, gaveUp: map[string]uint64{"warehouse/start/unaffordable": 1}},
		{name: "nothing carried of the row", rows: []botclient.WarehouseRow{{TemplateID: 9999}}, adena: 1000, outcome: botclient.WarehouseNothing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asks := &whAsks{reqs: []botclient.WarehouseRequest{{Deposit: tt.rows}, whLook}}
			cfg, reg := whMetered(whConfig(t, asks))
			items := whItems()
			items[0].Count = tt.adena
			s := newSpec(t, cfg)
			s.enter(whSelf(true), botclient.ItemList{Items: items},
				botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}})
			if started := !s.whSilent(30 * time.Second); started != (tt.outcome == botclient.WarehouseNone) {
				t.Fatalf("started = %v, want %v", started, tt.outcome == botclient.WarehouseNone)
			}
			if tt.outcome != botclient.WarehouseNone {
				if got := whGiveUps(reg, s.now); !maps.Equal(got, tt.gaveUp) && tt.gaveUp != nil || tt.gaveUp == nil && len(got) != 0 {
					t.Fatalf("give-ups = %v, want %v", got, tt.gaveUp)
				}
				s.played(2 * whOpenGap)
				if got := asks.last().Deposit.Outcome; got != tt.outcome {
					t.Fatalf("the outcome the next ask saw = %d, want %d", got, tt.outcome)
				}
			}
		})
	}
}

// Features: warehouse.
//
// A keeper whose pages link no clan warehouse (the private links only, and no
// chat page to look further in) is marked as having none: the request ends as
// unreachable and counted, and the next ask, no other keeper being left, finds
// none to walk to.
func TestSpecWarehouseKeeperWithoutLink(t *testing.T) {
	req := botclient.WarehouseRequest{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}
	asks := &whAsks{reqs: []botclient.WarehouseRequest{req, req}}
	cfg, reg := whMetered(whConfig(t, asks))
	s := whBot(t, cfg, whSelf(true), whItems()...)
	s.feed(whPage("DepositP", "WithdrawP"))
	if !s.whSilent(whOpenGap - 10*time.Second) {
		t.Fatal("a link or a click after a page with no clan warehouse link")
	}
	if got, want := whGiveUps(reg, s.now), map[string]uint64{"warehouse/page/no_link": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
	s.played(2 * whOpenGap)
	if asks.asked != 2 || asks.last().Deposit.Outcome != botclient.WarehouseUnreachable {
		t.Fatalf("asked %d, the outcome the last ask saw = %+v, want the first request unreachable", asks.asked, asks.last().Deposit)
	}
	if got, want := whGiveUps(reg, s.now), map[string]uint64{"warehouse/page/no_link": 1, "warehouse/start/no_npc": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
}

// Features: warehouse.
//
// With no keeper in sight and none spawned within the bot's reach, the request
// ends unreachable at once, counted as no NPC, and nothing is written.
func TestSpecWarehouseNoKeeper(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}, whLook}}
	cfg, reg := whMetered(whConfig(t, asks))
	cfg.Persona.Warehouse.Reach = 100 // the keeper spawns 300 east
	s := newSpec(t, cfg)
	s.enter(whSelf(true), botclient.ItemList{Items: whItems()})
	if !s.whSilent(30 * time.Second) {
		t.Fatal("a frame with no keeper to walk to")
	}
	if got, want := whGiveUps(reg, s.now), map[string]uint64{"warehouse/start/no_npc": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
	s.played(2 * whOpenGap)
	if got := asks.last().Deposit.Outcome; got != botclient.WarehouseUnreachable {
		t.Fatalf("the outcome the next ask saw = %d, want unreachable", got)
	}
}

// Features: warehouse.
//
// A keeper whose first page links only a chat page is followed to it: the link
// goes out, and the clan link on the second page is the open.
func TestSpecWarehouseChatPage(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}}}
	s := whBot(t, whConfig(t, asks), whSelf(true), whItems()...)
	s.feed(whPage("Chat 1"))
	s.whWant(10*time.Second, whLink("Chat 1"))
	s.feed(whPage("DepositC", "WithdrawC"))
	s.whWant(10*time.Second, whLink("DepositC"))
}

// Features: warehouse.
//
// A private request goes to the keeper's private warehouse: the private
// deposit link, and the request on the list of the private type; the clan
// links are not taken, and a clan list is not the one it waits for.
func TestSpecWarehousePrivate(t *testing.T) {
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{
		Private: true, Reach: 1000, Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}},
	}}}
	s := whBot(t, whConfig(t, asks), whSelf(true), whItems()...)
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("DepositP"))
	item := botclient.WarehouseItem{ObjectID: 102, TemplateID: whSkins, Count: 10}
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{item}})
	if !s.whSilent(2 * time.Second) {
		t.Fatal("a request on a clan list answering a private open")
	}
	s.feed(botclient.WarehouseDepositList{Type: whPrivate, Items: []botclient.WarehouseItem{item}})
	s.whWantRaw(10*time.Second, whDeposit(botwire.WarehouseRow{Object: 102, Item: whSkins, Count: 10}))
}
