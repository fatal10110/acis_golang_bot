package botclient_test

// The dyes' specs (docs/new-brain.md section 2, package dyes): the visit to a
// Symbol Maker, seen from outside. The click and the Draw link are decoded;
// RequestHennaEquip and RequestHennaUnequip have no decoder in the suite and
// are compared raw with the encoders' bytes (see gearFrame).

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The dye specs' cast: the Symbol Maker in sight, the adena stack, and the
// symbols the specs draw with the dye and the price of each (hennas.xml).
const (
	dyeRule            = "dyes"
	dyeMaker     int32 = 0x20000060
	dyeAdenaObj  int32 = 0x30000001
	dyeAdenaItem int32 = 57
	dyeStrObj    int32 = 200
	dyeDexObj    int32 = 201
	dyeWithin          = 30 * time.Second
	dyeSlack           = 15 * time.Second
	dyeRich      int32 = 200000
)

// dyeSymbols are the symbols the specs draw: id to dye and draw price.
var dyeSymbols = map[int32]struct{ dye, price int32 }{
	1:  {botclient.DyeStr, 37000},
	6:  {botclient.DyeDex, 37000},
	37: {botclient.DyeStr2, 87000},
	42: {botclient.DyeDex2, 87000},
}

// dyeAdena is n adena as the bot's stack.
func dyeAdena(n int32) botclient.Item {
	return botclient.Item{ObjectID: dyeAdenaObj, TemplateID: dyeAdenaItem, Count: n}
}

// dyeStack is n of dye template tmpl as object obj.
func dyeStack(obj, tmpl, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: n, SubCategory: 5}
}

// dyeSpent is the InventoryUpdate after a draw or a removal: item left with
// its count, removed at 0.
func dyeSpent(item botclient.Item) botclient.InventoryUpdate {
	st := botclient.ItemModified
	if item.Count == 0 {
		st = botclient.ItemRemoved
	}
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: st, Item: item}}}
}

// dyePage is the Symbol Maker's page (data/html/symbolmaker/SymbolMaker.htm),
// with or without its Draw link.
func dyePage(link bool) botclient.NpcHtmlMessage {
	id := strconv.Itoa(int(dyeMaker))
	html := `<html><body>Symbol Maker:<br><center>`
	if link {
		html += `<a action="bypass -h npc_` + id + `_Draw">Draw a Symbol.</a><br>`
	}
	html += `<a action="bypass -h npc_` + id + `_RemoveList">Delete a Symbol.</a><br></center></body></html>`
	return botclient.NpcHtmlMessage{ObjectID: dyeMaker, HTML: html}
}

// dyeWindow is the draw window offering the symbols ids.
func dyeWindow(slots int32, ids ...int32) botclient.HennaEquipList {
	l := botclient.HennaEquipList{Adena: 1, MaxSlots: slots}
	for _, id := range ids {
		y := dyeSymbols[id]
		l.Symbols = append(l.Symbols, botclient.HennaRow{SymbolID: id, DyeID: y.dye, Dyes: 10, Price: y.price})
	}
	return l
}

// dyeInfo is the HennaInfo of a bot with slots slots wearing symbols, each
// usable by its class.
func dyeInfo(slots int32, symbols ...int32) botclient.HennaInfo {
	info := botclient.HennaInfo{MaxSlots: slots}
	for _, id := range symbols {
		info.Worn = append(info.Worn, botclient.WornSymbol{SymbolID: id, Active: id})
	}
	return info
}

// dyeBot enters a bot of class and level with the Symbol Maker in sight 200
// away, wearing worn (nil for none; a HennaInfo is sent unless slots is
// negative) and carrying items.
func dyeBot(t *testing.T, cfg botclient.BrainConfig, class, level, slots int32, worn []botclient.WornSymbol, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	burst := []botclient.Event{
		me(class, level, 0),
		botclient.ItemList{Items: items},
		botclient.NPCInfo{ObjectID: dyeMaker, NPCID: botclient.DyeMakerNPC, Pos: botclient.Point{X: 200}},
	}
	if slots >= 0 {
		burst = append(burst, botclient.HennaInfo{MaxSlots: slots, Worn: worn})
	}
	s.enter(burst...)
	return s
}

// dyeConfig is the default persona over game data with the dye tests'
// symbols and a maker spawned 5000 away.
func dyeConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Travel = botclient.DyeTravel(botclient.Point{X: 5000})
	return cfg
}

// dyeMetered is cfg counting its errands' give-ups in the registry returned.
func dyeMetered(cfg botclient.BrainConfig) (botclient.BrainConfig, *botmetrics.Registry) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg.Metrics = reg.NewBot()
	return cfg, reg
}

// dyeGiveUps are the give-ups of the dye errand so far, by step and reason.
func dyeGiveUps(reg *botmetrics.Registry, now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range reg.Collect(now).ErrandGiveUps {
		if strings.HasPrefix(k, "dyes/") && n > 0 {
			out[k] = n
		}
	}
	return out
}

// dyeWantGiveUps fails the spec unless the dye errand's give-ups are want.
func (s *spec) dyeWantGiveUps(reg *botmetrics.Registry, want map[string]uint64) {
	s.t.Helper()
	if got := dyeGiveUps(reg, s.now); !maps.Equal(got, want) {
		s.t.Fatalf("give-ups of the dyes = %v, want %v", got, want)
	}
}

// dyeWantTalk fails the spec unless the next frame of the dyes is a click on
// the Symbol Maker.
func (s *spec) dyeWantTalk(within time.Duration) {
	s.t.Helper()
	f := s.gearFrame(dyeRule, within)
	p, err := botwire.DecodeClientPacket(f.Frame)
	if a, ok := p.(botwire.ClientAction); err != nil || !ok || a.ObjectID != dyeMaker {
		s.t.Fatalf("next frame of the dyes = %#v (%v), want a click on the maker", p, err)
	}
}

// dyeWantLink fails the spec unless the next frame of the dyes is the page's
// Draw link.
func (s *spec) dyeWantLink() {
	s.t.Helper()
	f := s.gearFrame(dyeRule, dyeWithin)
	p, err := botwire.DecodeClientPacket(f.Frame)
	want := botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(dyeMaker)) + "_Draw"}
	if err != nil || p != want {
		s.t.Fatalf("next frame of the dyes = %#v (%v), want %#v", p, err, want)
	}
}

// dyeWantDraw fails the spec unless the next frame of the dyes draws symbol.
func (s *spec) dyeWantDraw(symbol int32) {
	s.t.Helper()
	s.gearWantRaw(dyeRule, dyeWithin, botwire.EncodeRequestHennaEquip(symbol))
}

// dyeWantRemoval fails the spec unless the next frame of the dyes removes
// symbol.
func (s *spec) dyeWantRemoval(symbol int32) {
	s.t.Helper()
	s.gearWantRaw(dyeRule, dyeWithin, botwire.EncodeRequestHennaUnequip(symbol))
}

// dyeToWindow takes a bot to the open draw window: the click, the page, the
// Draw link and the window offering symbols.
func (s *spec) dyeToWindow(slots int32, offered ...int32) {
	s.t.Helper()
	s.dyeWantTalk(dyeWithin)
	s.feed(dyePage(true))
	s.dyeWantLink()
	s.feed(dyeWindow(slots, offered...))
}

// Features: dyes.
//
// TestSpecDyesDrawsTheTable has a warrior with two free slots and the dyes of
// its table draw both symbols: it talks to the maker, follows the page's Draw
// link, and sends one draw per answer, the second only once the server's
// HennaInfo and the inventory update behind it came. With both worn it is
// done, and goes back to the maker no more.
func TestSpecDyesDrawsTheTable(t *testing.T) {
	s := dyeBot(t, dyeConfig(), 1, 30, 2, nil,
		dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10), dyeStack(dyeDexObj, botclient.DyeDex, 10))
	s.dyeToWindow(2, 1, 6)
	s.dyeWantDraw(1)
	s.gearQuiet(dyeRule, 4*time.Second)
	s.feed(dyeInfo(2, 1), dyeSpent(dyeStack(dyeStrObj, botclient.DyeStr, 0)))
	s.dyeWantDraw(6)
	s.gearQuiet(dyeRule, 4*time.Second)
	s.feed(dyeInfo(2, 1, 6), dyeSpent(dyeStack(dyeDexObj, botclient.DyeDex, 0)))
	s.gearQuiet(dyeRule, 10*time.Minute)
}

// Features: dyes.
//
// TestSpecDyesSettlesOnTheAnswer has the bot draw its next symbol only once
// the answer to the last one is in: the HennaInfo and then the inventory
// update settle it at once; the update first, or the HennaInfo alone, leave
// the next draw to wait out the reply timeout.
func TestSpecDyesSettlesOnTheAnswer(t *testing.T) {
	spent := dyeSpent(dyeStack(dyeStrObj, botclient.DyeStr, 0))
	for _, tt := range []struct {
		name   string
		answer []botclient.Event
		// slow is whether the next draw waits out the reply timeout.
		slow bool
	}{
		{name: "HennaInfo, then the update", answer: []botclient.Event{dyeInfo(2, 1), spent}},
		{name: "the update, then HennaInfo", answer: []botclient.Event{spent, dyeInfo(2, 1)}, slow: true},
		{name: "HennaInfo alone", answer: []botclient.Event{dyeInfo(2, 1)}, slow: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := dyeBot(t, dyeConfig(), 1, 30, 2, nil,
				dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10), dyeStack(dyeDexObj, botclient.DyeDex, 10))
			s.dyeToWindow(2, 1, 6)
			s.dyeWantDraw(1)
			drawn := s.now
			s.feed(tt.answer...)
			s.dyeWantDraw(6)
			if took := s.now.Sub(drawn); tt.slow != (took >= 4*time.Second) {
				t.Fatalf("the next draw came %s after the last, want it after the reply timeout: %v", took, tt.slow)
			}
		})
	}
}

// Features: dyes.
//
// TestSpecDyesRemovesBeforeItDraws has a treasure hunter that wears its first
// profession's symbols, which its class no longer uses, remove both first,
// one per answer, then follow the Draw link and fill all three slots with its
// second profession's table: 42, 37 and 42 again.
func TestSpecDyesRemovesBeforeItDraws(t *testing.T) {
	inactive := []botclient.WornSymbol{{SymbolID: 1}, {SymbolID: 6}}
	s := dyeBot(t, dyeConfig(), 8, 40, 3, inactive,
		dyeAdena(1000000), dyeStack(dyeStrObj, botclient.DyeStr2, 10), dyeStack(dyeDexObj, botclient.DyeDex2, 20))
	s.dyeWantTalk(dyeWithin)
	s.feed(dyePage(true))
	s.dyeWantRemoval(1)
	s.gearQuiet(dyeRule, 4*time.Second)
	s.feed(botclient.HennaInfo{MaxSlots: 3, Worn: []botclient.WornSymbol{{SymbolID: 6}}}, dyeSpent(dyeAdena(990000)))
	s.dyeWantRemoval(6)
	s.feed(botclient.HennaInfo{MaxSlots: 3}, dyeSpent(dyeAdena(980000)))
	s.dyeWantLink()
	s.feed(dyeWindow(3, 37, 42))
	s.dyeWantDraw(42)
	s.feed(dyeInfo(3, 42), dyeSpent(dyeStack(dyeDexObj, botclient.DyeDex2, 10)))
	s.dyeWantDraw(37)
	s.feed(dyeInfo(3, 42, 37), dyeSpent(dyeStack(dyeStrObj, botclient.DyeStr2, 0)))
	s.dyeWantDraw(42)
	s.feed(dyeInfo(3, 42, 37, 42), dyeSpent(dyeStack(dyeDexObj, botclient.DyeDex2, 0)))
	s.gearQuiet(dyeRule, 10*time.Minute)
}

// Features: dyes.
//
// TestSpecDyesStartsWhenWorthIt has the bot go to the maker only with work it
// can pay for: the dyes of a symbol of its table and the fee past its
// reserve, or a worn symbol to remove and the removal's fee. A base class
// with no slot, slots all taken, nine dyes of ten, a fee the reserve leaves
// short and a bot not yet told its symbols have none.
func TestSpecDyesStartsWhenWorthIt(t *testing.T) {
	both := []botclient.Item{dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10), dyeStack(dyeDexObj, botclient.DyeDex, 10)}
	for _, tt := range []struct {
		name         string
		class, slots int32
		worn         []botclient.WornSymbol
		items        []botclient.Item
		want         bool
	}{
		{name: "the dyes and the fee in hand", class: 1, slots: 2, items: both, want: true},
		{
			name: "the dyes of one symbol", class: 1, slots: 2, want: true,
			items: []botclient.Item{dyeAdena(dyeRich), dyeStack(dyeDexObj, botclient.DyeDex, 10)},
		},
		{
			name: "nine dyes of ten", class: 1, slots: 2,
			items: []botclient.Item{dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 9)},
		},
		{
			name: "a fee the reserve leaves short", class: 1, slots: 2,
			items: []botclient.Item{dyeAdena(37000), dyeStack(dyeStrObj, botclient.DyeStr, 10)},
		},
		{name: "a base class", class: 0, slots: 0, items: both},
		{name: "every slot taken", class: 1, slots: 2, items: both, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}, {SymbolID: 6, Active: 6}}},
		{
			name: "a symbol to remove", class: 2, slots: 3, worn: []botclient.WornSymbol{{SymbolID: 1}},
			items: []botclient.Item{dyeAdena(dyeRich)}, want: true,
		},
		{
			name: "a removal's fee short", class: 2, slots: 3, worn: []botclient.WornSymbol{{SymbolID: 1}},
			items: []botclient.Item{dyeAdena(1000)},
		},
		{name: "no HennaInfo yet", class: 1, slots: -1, items: both},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := dyeBot(t, dyeConfig(), tt.class, 30, tt.slots, tt.worn, tt.items...)
			if tt.want {
				s.dyeWantTalk(dyeWithin)
				return
			}
			s.gearQuiet(dyeRule, time.Minute)
		})
	}
}

// Features: dyes.
//
// TestSpecDyesWearsThePersonasTable has the bot draw the symbols of the
// persona's dye table for its class in place of the build's, skip a symbol
// its class may not use, and draw nothing for a class the table has no entry
// for.
func TestSpecDyesWearsThePersonasTable(t *testing.T) {
	both := []botclient.Item{
		dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10), dyeStack(dyeDexObj, botclient.DyeDex, 10),
		dyeStack(0x30000003, botclient.DyeStr2, 10),
	}
	for _, tt := range []struct {
		name  string
		table map[int32][]int32
		draws []int32 // the symbols drawn in order, none for no visit
	}{
		{name: "one symbol of the build's two", table: map[int32][]int32{1: {6}}, draws: []int32{6}},
		{name: "in the table's order", table: map[int32][]int32{1: {6, 1}}, draws: []int32{6, 1}},
		{name: "a symbol of the second profession", table: map[int32][]int32{1: {37, 6}}, draws: []int32{6}},
		{name: "no entry for the class", table: map[int32][]int32{2: {37}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := dyeConfig()
			cfg.Persona.Dyes.Symbols = tt.table
			s := dyeBot(t, cfg, 1, 30, 2, nil, both...)
			if len(tt.draws) == 0 {
				s.gearQuiet(dyeRule, time.Minute)
				return
			}
			s.dyeToWindow(2, 1, 6)
			var worn []int32
			for _, id := range tt.draws {
				s.dyeWantDraw(id)
				worn = append(worn, id)
				s.feed(dyeInfo(2, worn...), dyeSpent(dyeStack(0x30000010+id, dyeSymbols[id].dye, 5)))
			}
			s.gearQuiet(dyeRule, 10*time.Minute)
		})
	}
}

// Features: dyes.
//
// TestSpecDyesLeavesAFightAlone has the bot go to the maker only out of
// combat, and on once the fight is over.
func TestSpecDyesLeavesAFightAlone(t *testing.T) {
	s := dyeBot(t, dyeConfig(), 1, 30, 2, nil,
		dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID})
	s.gearQuiet(dyeRule, time.Minute)
	s.feed(botclient.AutoAttackStop{ObjectID: selfID})
	s.dyeWantTalk(dyeWithin)
}

// Features: dyes.
//
// TestSpecDyesKeepsToTheMakersNearby has the bot visit a maker that is out of
// sight only within the persona's reach of its spawn (it sets out for the
// spawn then), and any maker in sight whatever its spawn.
func TestSpecDyesKeepsToTheMakersNearby(t *testing.T) {
	items := []botclient.Item{dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10)}
	for _, tt := range []struct {
		name    string
		sight   bool
		reach   int32
		visited bool
		// walks is whether the bot sets out for the spawn, on ground it can walk.
		walks bool
	}{
		{name: "in sight, far from the spawn", sight: true, reach: 0, visited: true},
		{name: "out of sight, within the reach", reach: 6000, walks: true},
		{name: "out of sight, past the reach", reach: 4000},
		{name: "out of sight, no reach", reach: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := dyeConfig()
			cfg.Persona.Dyes.Reach = tt.reach
			if !tt.sight {
				// Ground to walk on, so a visit that starts shows as a frame.
				cfg.Nav = botclient.FixtureNav(t)
			}
			s := newSpec(t, cfg)
			burst := []botclient.Event{me(1, 30, 0), botclient.ItemList{Items: items}, botclient.HennaInfo{MaxSlots: 2}}
			if tt.sight {
				burst = append(burst, botclient.NPCInfo{ObjectID: dyeMaker, NPCID: botclient.DyeMakerNPC, Pos: botclient.Point{X: 200}})
			}
			s.enter(burst...)
			if tt.visited {
				s.dyeWantTalk(dyeWithin)
				return
			}
			if tt.walks {
				s.gearFrame(dyeRule, dyeWithin)
				return
			}
			s.gearQuiet(dyeRule, time.Minute)
		})
	}
}

// Features: dyes.
//
// TestSpecDyesBacksOff has the bot leave the makers alone for the persona's
// RetryAfter after a visit that could not finish, count the give-up under the
// step it stood at and the reason, and visit again once the wait has passed:
// each refusal the server answers a draw with, a draw or a Draw link it
// leaves unanswered, a page without the link, a window that does not offer
// the symbol, and a maker whose page never opens.
func TestSpecDyesBacksOff(t *testing.T) {
	retry := specConfig().Persona.Dyes.RetryAfter
	for _, tt := range []struct {
		name string
		// play drives the visit from the bot's entering to the cause.
		play func(s *spec)
		// want is the give-up counted, by step and reason.
		want string
	}{
		{name: "CantDrawSymbol", want: "dyes/request/refused", play: func(s *spec) {
			s.dyeToWindow(2, 1, 6)
			s.dyeWantDraw(1)
			s.feed(botclient.SystemMessage{ID: botclient.DyeMsgCantDraw})
		}},
		{name: "SymbolsFull", want: "dyes/request/refused", play: func(s *spec) {
			s.dyeToWindow(2, 1, 6)
			s.dyeWantDraw(1)
			s.feed(botclient.SystemMessage{ID: botclient.DyeMsgSymbolsFull})
		}},
		{name: "YouNotEnoughAdena", want: "dyes/request/refused", play: func(s *spec) {
			s.dyeToWindow(2, 1, 6)
			s.dyeWantDraw(1)
			s.feed(botclient.SystemMessage{ID: botclient.DyeMsgNotEnoughAdena})
		}},
		{name: "NotEnoughItems", want: "dyes/request/refused", play: func(s *spec) {
			s.dyeToWindow(2, 1, 6)
			s.dyeWantDraw(1)
			s.feed(botclient.SystemMessage{ID: botclient.DyeMsgNotEnoughItems})
		}},
		{name: "a draw left unanswered", want: "dyes/request/unanswered", play: func(s *spec) {
			s.dyeToWindow(2, 1, 6)
			s.dyeWantDraw(1)
		}},
		{name: "a Draw link left unanswered", want: "dyes/link/unanswered", play: func(s *spec) {
			s.dyeWantTalk(dyeWithin)
			s.feed(dyePage(true))
			s.dyeWantLink()
		}},
		{name: "a page without the link", want: "dyes/page/no_link", play: func(s *spec) {
			s.dyeWantTalk(dyeWithin)
			s.feed(dyePage(false))
		}},
		{name: "a window without the symbols", want: "dyes/list/not_offered", play: func(s *spec) {
			s.dyeToWindow(2, 42)
		}},
		{name: "a page that never opens", want: "dyes/talk/clicks", play: func(s *spec) {
			// The visit clicks on, at most six clicks in all (visitClicks).
			clicks := 0
			for _, f := range s.played(dyeSlack) {
				if f.Rule == dyeRule {
					clicks++
				}
			}
			if clicks == 0 || clicks > 6 {
				s.t.Fatalf("the visit clicked %d times, want 1 to 6", clicks)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg := dyeMetered(dyeConfig())
			s := dyeBot(t, cfg, 1, 30, 2, nil,
				dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10), dyeStack(dyeDexObj, botclient.DyeDex, 10))
			tt.play(s)
			s.gearQuiet(dyeRule, 2*dyeSlack)
			s.dyeWantGiveUps(reg, map[string]uint64{tt.want: 1})
			s.gearQuiet(dyeRule, retry-3*dyeSlack)
			s.dyeWantTalk(2 * dyeSlack)
		})
	}
}

// Features: dyes.
//
// TestSpecDyesDrawsWhatTheWindowOffers has the bot draw, of the symbols of its
// table it can pay for, the first one the draw window offers: the server
// leaves out a symbol it does not let the class draw.
func TestSpecDyesDrawsWhatTheWindowOffers(t *testing.T) {
	cfg, reg := dyeMetered(dyeConfig())
	s := dyeBot(t, cfg, 1, 30, 2, nil,
		dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10), dyeStack(dyeDexObj, botclient.DyeDex, 10))
	s.dyeToWindow(2, 6)
	s.dyeWantDraw(6)
	s.feed(dyeInfo(2, 6), dyeSpent(dyeStack(dyeDexObj, botclient.DyeDex, 0)))
	// Symbol 1 is not offered: the visit ends, counted as a give-up.
	s.gearQuiet(dyeRule, dyeSlack)
	s.dyeWantGiveUps(reg, map[string]uint64{"dyes/list/not_offered": 1})
}

// Features: dyes.
//
// TestSpecDyesRemovalRefused has the bot back off a removal the server
// refuses, as it does a draw.
func TestSpecDyesRemovalRefused(t *testing.T) {
	cfg, reg := dyeMetered(dyeConfig())
	s := dyeBot(t, cfg, 2, 40, 3, []botclient.WornSymbol{{SymbolID: 1}}, dyeAdena(dyeRich))
	s.dyeWantTalk(dyeWithin)
	s.feed(dyePage(true))
	s.dyeWantRemoval(1)
	s.feed(botclient.SystemMessage{ID: botclient.DyeMsgNotEnoughAdena})
	s.dyeWantGiveUps(reg, map[string]uint64{"dyes/request/refused": 1})
	s.gearQuiet(dyeRule, 5*time.Minute)
}

// Features: dyes.
//
// TestSpecDyesTeleported has a bot wearing two symbols its class cannot use,
// the first removed and the second's removal due, teleported: a loading-screen
// teleport ends the visit, so no removal goes out from the town it lands in,
// and the next one, to a maker in sight there, starts at once (the maker is
// not shunned). A fast teleport corrects the position in place, and the visit
// goes on (#1310).
func TestSpecDyesTeleported(t *testing.T) {
	inactive := []botclient.WornSymbol{{SymbolID: 1}, {SymbolID: 6}}
	afterFirst := func(t *testing.T) *spec {
		t.Helper()
		s := dyeBot(t, dyeConfig(), 8, 40, 3, inactive, dyeAdena(1000000))
		s.dyeWantTalk(dyeWithin)
		s.feed(dyePage(true))
		s.dyeWantRemoval(1)
		s.feed(botclient.HennaInfo{MaxSlots: 3, Worn: []botclient.WornSymbol{{SymbolID: 6}}}, dyeSpent(dyeAdena(990000)))
		return s
	}
	t.Run("loading screen", func(t *testing.T) {
		s := afterFirst(t)
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 20000}})
		landed := me(8, 40, 0)
		landed.Pos = botclient.Point{X: 20000}
		s.feed(landed)
		s.gearQuiet(dyeRule, 5*time.Minute)
		// A maker of the town it landed in.
		s.feed(botclient.NPCInfo{ObjectID: dyeMaker, NPCID: botclient.DyeMakerNPC, Pos: botclient.Point{X: 20200}})
		s.dyeWantTalk(dyeWithin)
		s.feed(dyePage(true))
		s.dyeWantRemoval(6)
	})
	t.Run("corrected in place", func(t *testing.T) {
		s := afterFirst(t)
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 100}, Fast: true})
		s.dyeWantRemoval(6)
	})
}

const (
	// dyeGearFloor is the adena the gear tier never spends, GearPolicy.KeepAdena
	// of the default persona (the Shop's reserve is below it): a draw, or a
	// purchase for one, only pays from the adena past it.
	dyeGearFloor int32 = 10000
	// dyeShotsBought is what the shop's visit spends on the 500 soulshots a
	// bot of the dye tests is short of, at 8 each, before the gear tier.
	dyeShotsBought int32 = 500 * 8
)

// dmItems are 20 of each dye of the model's symbols, as stacks of object
// 400 plus the symbol: a symbol may be drawn into both slots.
func dmItems(adena int32) []botclient.Item {
	items := []botclient.Item{dyeAdena(adena)}
	for _, id := range botclient.DyeModelSymbols() {
		dye, _ := botclient.DyeModelSymbol(id)
		items = append(items, dyeStack(400+id, dye, 20))
	}
	return items
}

// dmWindow is the draw window offering every symbol of the model's.
func dmWindow(slots int32) botclient.HennaEquipList {
	l := botclient.HennaEquipList{Adena: 1, MaxSlots: slots}
	for _, id := range botclient.DyeModelSymbols() {
		dye, price := botclient.DyeModelSymbol(id)
		l.Symbols = append(l.Symbols, botclient.HennaRow{SymbolID: id, DyeID: dye, Dyes: 10, Price: price})
	}
	return l
}

// Features: dyes.
//
// TestSpecDyesDrawsWhatTheModelValues has a bot with no persona table draw
// the symbols the character model values: of the symbols its class may use
// that raise a stat its kit's dyes pay with, the one that adds most, a
// wizard's INT ones and a knight's CON ones, one per free slot, only while
// the adena past the gear's reserve pays its draw and the symbols before it.
// A symbol worn counts towards the slots; a persona's table is the bot's
// choice and the model leaves it alone.
func TestSpecDyesDrawsWhatTheModelValues(t *testing.T) {
	nuke := []botclient.KnownSkill{
		{ID: botclient.GearModelSpellcraft, Level: 1, Passive: true},
		{ID: botclient.GearModelWindStrike, Level: 1},
	}
	// The dyes are carried (dmItems), so a draw costs its price and the gear
	// floor stays: the adena the bound is made of.
	_, draw7 := botclient.DyeModelSymbol(7)
	for _, tt := range []struct {
		name   string
		class  int32
		role   botclient.Role
		skills []botclient.KnownSkill
		adena  int32
		worn   []int32
		table  map[int32][]int32
		draws  []int32
	}{
		{name: "a wizard", class: 11, role: botclient.RoleDamage, skills: nuke, adena: 1000000, draws: []int32{7, 7}},
		{name: "a wizard with a symbol worn", class: 11, role: botclient.RoleDamage, skills: nuke, adena: 1000000, worn: []int32{7}, draws: []int32{7}},
		{name: "a wizard, adena for two draws", class: 11, role: botclient.RoleDamage, skills: nuke, adena: 2*draw7 + dyeGearFloor, draws: []int32{7, 7}},
		{name: "a wizard, an adena short of two draws", class: 11, role: botclient.RoleDamage, skills: nuke, adena: 2*draw7 + dyeGearFloor - 1, draws: []int32{7}},
		{name: "a wizard, adena for one draw", class: 11, role: botclient.RoleDamage, skills: nuke, adena: draw7 + dyeGearFloor, draws: []int32{7}},
		{name: "a wizard, an adena short of one draw", class: 11, role: botclient.RoleDamage, skills: nuke, adena: draw7 + dyeGearFloor - 1},
		// The knight's CON symbols: the gain of the model, not the cheapest or
		// the lowest id, picks 16 for a damage dealer (3 for the support).
		{name: "a knight in the damage role", class: 4, role: botclient.RoleDamage, adena: 1000000, draws: []int32{16, 16}},
		{name: "a knight", class: 4, role: botclient.RoleSupport, adena: 1000000, draws: []int32{3, 3}},
		{name: "a knight with the persona's table", class: 4, role: botclient.RoleSupport, adena: 1000000, table: map[int32][]int32{4: {1, 2}}, draws: []int32{1, 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Gear.Classes = nil
			cfg.Persona.Role = tt.role
			cfg.Persona.Dyes.Symbols = tt.table
			if cfg.Persona.Gear.KeepAdena != dyeGearFloor {
				t.Fatalf("the default persona's gear floor is %d, the specs' bounds are made of %d", cfg.Persona.Gear.KeepAdena, dyeGearFloor)
			}
			cfg.Travel = botclient.DyeModelTravel(botclient.Point{X: 5000})
			s := newSpec(t, cfg)
			self := me(tt.class, 20, 0)
			hp, mp := botclient.GearModelVitals(tt.class, 20)
			self.HP, self.MaxHP, self.MP, self.MaxMP, self.RunSpeed = hp, hp, mp, mp, 120
			worn := slices.Clone(gmRobes())
			info := botclient.HennaInfo{MaxSlots: 2}
			for _, id := range tt.worn {
				info.Worn = append(info.Worn, botclient.WornSymbol{SymbolID: id, Active: id})
			}
			s.enter(self, botclient.ItemList{Items: append(worn, dmItems(tt.adena)...)}, botclient.SkillList{Skills: tt.skills}, info,
				botclient.NPCInfo{ObjectID: dyeMaker, NPCID: botclient.DyeMakerNPC, Pos: botclient.Point{X: 200}})
			if len(tt.draws) == 0 {
				s.gearQuiet(dyeRule, time.Minute)
				return
			}
			s.dyeWantTalk(dyeWithin)
			s.feed(dyePage(true))
			s.dyeWantLink()
			s.feed(dmWindow(2))
			now, adena := tt.worn, tt.adena
			for i, id := range tt.draws {
				s.dyeWantDraw(id)
				// The server takes the draw's price and ten of the dye.
				dye, price := botclient.DyeModelSymbol(id)
				now, adena = append(slices.Clone(now), id), adena-price
				s.feed(dyeInfo(2, now...), dyeSpent(dyeStack(400+id, dye, 20-10*int32(i+1))), dyeSpent(dyeAdena(adena)))
			}
			s.gearQuiet(dyeRule, 10*time.Minute)
		})
	}
}

// dyeWalksTo answers the dye errand's legs as the server does until the bot
// stands within near of at.
func (s *spec) dyeWalksTo(at botclient.Point, near int32) {
	s.t.Helper()
	for range 50 {
		f := s.gearFrame(dyeRule, dyeWithin)
		p, err := botwire.DecodeClientPacket(f.Frame)
		w, ok := p.(botwire.ClientMoveBackwardToLocation)
		if err != nil || !ok {
			s.t.Fatalf("frame of the dyes = %#v (%v), want a leg of the walk", p, err)
		}
		to := botclient.Point(w.To)
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(w.Origin), Dest: to})
		if botclient.Dist2D(to, at) <= float64(near) {
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: to})
			return
		}
	}
	s.t.Fatalf("the bot did not come within %d of %v", near, at)
}

// Features: dyes.
//
// TestSpecDyesWalksToAMakerOutOfSight has a bot with the dyes and the fee to
// draw, and no maker in sight, walk to the Symbol Maker's spawn within its
// reach, leg by leg, and visit it once it comes in sight there: the click,
// the page's Draw link and the draw.
func TestSpecDyesWalksToAMakerOutOfSight(t *testing.T) {
	spawn := botclient.Point{X: 5000}
	items := []botclient.Item{dyeAdena(dyeRich), dyeStack(dyeStrObj, botclient.DyeStr, 10)}
	cfg := dyeConfig()
	cfg.Persona.Dyes.Reach = 6000
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(1, 30, 0), botclient.ItemList{Items: items}, botclient.HennaInfo{MaxSlots: 2})
	s.dyeWalksTo(spawn, 300)
	s.feed(botclient.NPCInfo{ObjectID: dyeMaker, NPCID: botclient.DyeMakerNPC, Pos: spawn})
	s.dyeToWindow(2, 1, 6)
	s.dyeWantDraw(1)
}

// gmShopConfig is the shop specs' configuration (shopConfig) over game data
// that holds the gear templates (the Artisan's Sword, the Salamander Mail),
// the symbols of the dye tests, and a grocer that sells the dyes of their
// table too.
func gmShopConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := shopConfig(t)
	list := grocerBuyList
	list.Products = append(slices.Clone(list.Products),
		datapack.Product{ItemID: botclient.DyeStr, Price: botclient.DyePrice}, datapack.Product{ItemID: botclient.DyeDex, Price: botclient.DyePrice})
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, list)
	botclient.AddGear(cfg.Travel)
	botclient.AddDyes(cfg.Travel)
	return cfg
}

// Features: dyes, shop.
//
// TestSpecDyesKeepsThePlannedDyesOutOfTheJunk has the shop's sale leave the
// dyes of the symbols the bot is about to draw out of the junk it sells: the
// dyes of its table while a slot is free, and sell them once the slots are
// full, with the dyes of a symbol its table has no use for.
func TestSpecDyesKeepsThePlannedDyesOutOfTheJunk(t *testing.T) {
	str, dex := dyeStack(300, botclient.DyeStr, 10), dyeStack(301, botclient.DyeDex, 10)
	other := dyeStack(302, botclient.DyeStr2, 10)
	for _, tt := range []struct {
		name  string
		info  botclient.HennaInfo
		dyes  []botclient.Item
		keeps []botclient.Item
	}{
		{name: "the table's dyes, slots free", info: dyeInfo(2), dyes: []botclient.Item{str, dex}, keeps: []botclient.Item{str, dex}},
		{name: "one slot free, the symbol drawn next", info: dyeInfo(2, 6), dyes: []botclient.Item{str, dex}, keeps: []botclient.Item{str}},
		{name: "every slot taken", info: dyeInfo(2, 1, 6), dyes: []botclient.Item{str, dex}},
		{name: "the dyes of a symbol not in the table", info: dyeInfo(2), dyes: []botclient.Item{other}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listed := append(junk(5), tt.dyes...)
			var sold []botclient.Item
			for _, it := range listed {
				if !slices.ContainsFunc(tt.keeps, func(k botclient.Item) bool { return k.ObjectID == it.ObjectID }) {
					sold = append(sold, it)
				}
			}
			s := newSpec(t, gmShopConfig(t))
			s.enter(me(1, 30, 0), carrying(append([]botclient.Item{adena(5000), potions(20), spirits(100)}, listed...)...), tt.info, grocerInSight)
			s.sells(listed, sold)
		})
	}
}

// dyeBuys is what the shop buys of the dyes of the table (the Str and Dex
// dyes) in a visit of a bot with the dye plan of a level 30 fighter, two free
// slots and the adena, carrying the dyes: the grocer's buy window opened and
// answered with sells.
func dyeBuys(t *testing.T, adenaCount int32, carried []botclient.Item, sells []datapack.Product) []botwire.BuyRow {
	t.Helper()
	cfg := gmShopConfig(t)
	list := grocerBuyList
	list.Products = sells
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, list)
	botclient.AddGear(cfg.Travel)
	botclient.AddDyes(cfg.Travel)
	scrap := junk(1)
	s := newSpec(t, cfg)
	s.enter(me(1, 30, 0), carrying(append([]botclient.Item{adena(adenaCount), potions(20), spirits(100)}, append(scrap, carried...)...)...), dyeInfo(2), grocerInSight)
	click := botwire.ClientAction{ObjectID: grocerID}
	// The visit sells its junk, then talks again to buy.
	s.selectsMerchant()
	s.talksToMerchant()
	s.feed(merchantPage(grocerID, grocerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)})
	s.feed(sellWindow(scrap...))
	s.wantShop(5*time.Second, sale(scrap...))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: scrap[0]}}},
		botclient.NpcHtmlMessage{ObjectID: grocerID, HTML: `<html><body>Thank you.</body></html>`})
	s.wantShop(5*time.Second, click)
	s.feed(merchantPage(grocerID, grocerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)})
	s.feed(buyWindow(int64(adenaCount), grocerList, sells...))
	p, ok := s.shops(5 * time.Second).(botwire.ClientRequestBuyItem)
	if !ok {
		t.Fatalf("the shop's next frame is not a purchase")
	}
	var rows []botwire.BuyRow
	for _, r := range p.Rows {
		if r.Item == botclient.DyeStr || r.Item == botclient.DyeDex {
			rows = append(rows, r)
		}
	}
	return rows
}

// Features: dyes, shop.
//
// TestSpecDyesBoughtForTheSymbolsItPays has the shop buy the ten dyes of each
// symbol of the table the bot draws next, only for a symbol the adena past
// the gear's reserve pays in full, the draw's price and the dyes it lacks,
// keeping the draw's fee for the Symbol Maker; a symbol is bought for with the
// dyes it has in hand counted, and no dye is bought of a merchant that does
// not sell it.
func TestSpecDyesBoughtForTheSymbolsItPays(t *testing.T) {
	// The adena a bot needs before the visit buys the dyes of n symbols: the
	// soulshots the supplies tier buys first, the gear floor, and each
	// symbol's ten dyes and draw.
	const symbol = 10*botclient.DyePrice + 37000
	const before = dyeShotsBought + dyeGearFloor
	sells := append(slices.Clone(grocerBuyList.Products),
		datapack.Product{ItemID: botclient.DyeStr, Price: botclient.DyePrice}, datapack.Product{ItemID: botclient.DyeDex, Price: botclient.DyePrice})
	str, dex := []botwire.BuyRow{row(botclient.DyeStr, 10)}, []botwire.BuyRow{row(botclient.DyeDex, 10)}
	for _, tt := range []struct {
		name    string
		adena   int32
		carried []botclient.Item
		sells   []datapack.Product
		want    []botwire.BuyRow
	}{
		{name: "both symbols paid", adena: 2*symbol + before, sells: sells, want: append(slices.Clone(str), dex...)},
		{name: "an adena short of the second", adena: 2*symbol + before - 1, sells: sells, want: str},
		{name: "the first symbol alone", adena: symbol + before, sells: sells, want: str},
		{name: "the second's dyes paid, not its draw", adena: 2*10*botclient.DyePrice + dyeGearFloor, sells: sells, want: str},
		{name: "an adena short of the first", adena: symbol + before - 1, sells: sells},
		{name: "the floor and the draw, the soulshots' adena short", adena: symbol + dyeGearFloor, sells: sells},
		{
			name: "the dyes of the first in hand", adena: symbol + 37000 + before, sells: sells,
			carried: []botclient.Item{dyeStack(300, botclient.DyeStr, 10)}, want: dex,
		},
		{
			name: "an adena short of the second, the first in hand", adena: symbol + 37000 + before - 1, sells: sells,
			carried: []botclient.Item{dyeStack(300, botclient.DyeStr, 10)},
		},
		{name: "a dye the merchant does not sell", adena: 2*symbol + before, sells: grocerBuyList.Products},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := dyeBuys(t, tt.adena, tt.carried, tt.sells)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("the shop buys the dyes %v, want %v", got, tt.want)
			}
		})
	}
}

// Features: dyes, shop.
//
// TestSpecDyesMakeTheShopVisitDue has a bot that wants nothing else of the
// shop (potions and shots in the bag, no junk) go to the grocer for the dyes
// of the symbol it draws next only when the adena past the gear floor pays
// that symbol's ten dyes and its draw: an adena less and the shop stays quiet.
func TestSpecDyesMakeTheShopVisitDue(t *testing.T) {
	const symbol = 10*botclient.DyePrice + 37000
	for _, tt := range []struct {
		name  string
		adena int32
		due   bool
	}{
		{"the floor and the first symbol", symbol + dyeGearFloor, true},
		{"an adena short of it", symbol + dyeGearFloor - 1, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, gmShopConfig(t))
			// The 500 soulshots leave the supplies tier nothing to buy.
			s.enter(me(1, 30, 0), carrying(adena(tt.adena), potions(20), spirits(100), stack(120, 1835, 500)), dyeInfo(2), grocerInSight)
			if tt.due {
				s.selectsMerchant()
				return
			}
			s.gearQuiet("shop", 2*time.Minute)
		})
	}
}
