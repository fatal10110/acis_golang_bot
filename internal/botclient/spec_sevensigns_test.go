package botclient_test

// The Seven Signs member's specs (docs/new-brain.md section 2, package
// sevensigns): the Dusk Priestess's visit, seen from outside. The sign-up
// walk's links are in spec_signs_test.go (a held link does not count, the cap
// of ten); these are what the visit ends with, who it starts for and the
// priest stop of a validation Dusk won (X19).

import (
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The rests of the errand, written out so a changed constant fails a spec: a
// member's visit ends with twelve hours, a priest shunned stays so ten minutes.
const (
	signsRestMember = 12 * time.Hour
	signsShunned    = 10 * time.Minute
)

// signsPriest is the Dusk Priestess's object id.
const signsPriest = botclient.SignsPriestObject

// signsStack is count of template id, carried as the item obj.
func signsStack(obj, id, count int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: count}
}

// signsVisit enters a member of cfg at its priest, carrying items, and plays
// the walk to her page: the click, the target and the talk. It decides at the
// default tick.
func signsVisit(t *testing.T, cfg botclient.BrainConfig, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	burst := []botclient.Event{me(1, 40, 0)}
	if len(items) > 0 {
		burst = append(burst, botclient.ItemList{Items: items})
	}
	s.enter(append(burst, botclient.NPCInfo{ObjectID: signsPriest, NPCID: botclient.SignsPriestNPC, Pos: botclient.Point{X: 100}})...)
	s.want(time.Minute, "signs", botwire.ClientAction{ObjectID: signsPriest})
	s.feed(botclient.MyTargetSelected{ObjectID: signsPriest})
	s.want(time.Minute, "signs", botwire.ClientAction{ObjectID: signsPriest})
	return s
}

// signsLinks plays the pages of steps on: each fed to the brain, its link the
// next frame of the signs rule.
func (s *spec) signsLinks(steps []signsStep) {
	s.t.Helper()
	for _, st := range steps {
		s.priestPage(st.page)
		s.want(10*time.Second, "signs", priestLinkFrame(st.link))
	}
}

// signsStep is a page the priest answers with, and the link taken on it.
type signsStep struct{ page, link string }

// signsSilent reports whether s plays d with no frame of the signs rule.
func (s *spec) signsSilent(d time.Duration) bool {
	s.t.Helper()
	return !s.does(d, func(rule string, _ botwire.ClientPacket) bool { return rule == "signs" })
}

// signsNext is the next frame of the signs rule within the bound: what the bot
// writes under no rule (its position reports) or another is passed over.
func (s *spec) signsNext(within time.Duration) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if rule, p := s.next(deadline.Sub(s.now)); rule == "signs" {
			return p
		}
	}
}

// signsWantNext fails the spec unless the next frame of the signs rule within
// the bound is want.
func (s *spec) signsWantNext(within time.Duration, want botwire.ClientPacket) {
	s.t.Helper()
	if got := s.signsNext(within); !reflect.DeepEqual(got, want) {
		s.t.Fatalf("next frame of the signs rule = %#v, want %#v", got, want)
	}
}

// signsMetered is cfg counting its give-ups in the registry returned.
func signsMetered(cfg botclient.BrainConfig) (botclient.BrainConfig, *botmetrics.Registry) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg.Metrics = reg.NewBot()
	return cfg, reg
}

// signsGiveUps are the give-ups of the Seven Signs errand so far, by step and
// reason.
func signsGiveUps(reg *botmetrics.Registry, now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range reg.Collect(now).ErrandGiveUps {
		if strings.HasPrefix(k, "signs/") && n > 0 {
			out[k] = n
		}
	}
	return out
}

// signsWalk is the sign-up's walk on a priest whose status page is status:
// the participation pages, the status read first, the greeting again, and the
// vote link its last page offers.
func signsWalk(status string) []signsStep {
	return []signsStep{
		{botclient.SignsGreetingPage, "SevenSigns 3 1"},
		{botclient.SignsAskPage, "SevenSigns 33 1"},
		{botclient.SignsSealsPage, "SevenSigns 20 1"},
		{status, "Chat 0"},
		{botclient.SignsGreetingPage, "SevenSigns 3 1"},
		{botclient.SignsAskPage, "SevenSigns 33 1"},
	}
}

// Features: sevensigns.
//
// An accepted sign-up makes the bot a member: the visit ends, and the priest
// is not visited again for twelve hours, then once more (a member reads the
// period anew).
func TestSpecSignsAcceptedRests(t *testing.T) {
	s := signsVisit(t, signed(t))
	s.signsLinks(append(signsWalk(botclient.SignsSealStatusPage),
		signsStep{botclient.SignsSealsPage, "SevenSigns 19 1 1"},
		signsStep{botclient.SignsAvaricePage, "SevenSigns 4 1 1"}))
	s.priestPage(botclient.SignsAcceptedPage)
	if !s.signsSilent(signsRestMember - time.Hour) {
		t.Fatal("the priest visited again within the member's rest")
	}
	s.signsWantNext(2*time.Hour, botwire.ClientAction{ObjectID: signsPriest})
}

// Features: sevensigns.
//
// The sign-up votes the seal Dusk holds on the status page; with none held,
// the seal of the persona's choice (Gnosis when unset); never Strife.
func TestSpecSignsVote(t *testing.T) {
	strifeOnly := `<html><body>Dusk Priestess:<br>[Seal of Avarice: Lords of Dawn]<br>[Seal of Gnosis: Nothingness]<br>` +
		`[Seal of Strife: Revolutionaries of Dusk]<br>` + fmt.Sprintf(`<a action="bypass -h npc_%d_Chat 0">Go back.</a>`, signsPriest) + `</body></html>`
	gnosisOnly := strings.NewReplacer("Avarice: Lords of Dawn", "Avarice: Nothingness", "Gnosis: Nothingness", "Gnosis: Revolutionaries of Dusk",
		"Strife: Revolutionaries of Dusk", "Strife: Lords of Dawn").Replace(strifeOnly)
	tests := []struct {
		name   string
		status string
		seal   botclient.Seal
		want   string
	}{
		{"Dusk holds Avarice and Strife: Avarice", botclient.SignsSealStatusPage, botclient.SealGnosis, "SevenSigns 19 1 1"},
		{"Dusk holds the preferred seal", botclient.SignsSealStatusPage, botclient.SealAvarice, "SevenSigns 19 1 1"},
		{"Dusk holds Gnosis, Avarice preferred: Gnosis", gnosisOnly, botclient.SealAvarice, "SevenSigns 19 1 2"},
		{"Dusk holds none: Gnosis unset", botclient.SignsNonePage, 0, "SevenSigns 19 1 2"},
		{"Dusk holds none: the preferred Avarice", botclient.SignsNonePage, botclient.SealAvarice, "SevenSigns 19 1 1"},
		{"Dusk holds Strife only: never Strife", strifeOnly, 0, "SevenSigns 19 1 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := signed(t)
			cfg.Persona.SevenSigns.Seal = tt.seal
			s := signsVisit(t, cfg)
			s.signsLinks(signsWalk(tt.status))
			s.priestPage(botclient.SignsSealsPage)
			s.want(10*time.Second, "signs", priestLinkFrame(tt.want))
		})
	}
}

// Features: sevensigns.
//
// The priest's answer to the participation ends the visit: a member already,
// or a refusal. A refusal (a castle's clan, no first profession) is given up
// for the cycle, seven days, and counted; a member's rest is twelve hours.
func TestSpecSignsAnswersRest(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		again  bool // the priest is visited again within 13 hours
		gaveUp map[string]uint64
	}{
		{"already a member", botclient.SignsMemberPage, true, map[string]uint64{}},
		{"a castle's clan", botclient.SignsDeniedPage, false, map[string]uint64{"signs/page/refused": 1}},
		{"no first profession", botclient.SignsFirstClassPage, false, map[string]uint64{"signs/page/refused": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg := signsMetered(signed(t))
			s := signsVisit(t, cfg)
			s.signsLinks([]signsStep{
				{botclient.SignsGreetingPage, "SevenSigns 3 1"},
				{botclient.SignsAskPage, "SevenSigns 33 1"},
			})
			s.priestPage(tt.answer)
			if !s.signsSilent(time.Minute) {
				t.Fatal("the visit goes on after the answer")
			}
			if got := signsGiveUps(reg, s.now); !maps.Equal(got, tt.gaveUp) {
				t.Fatalf("give-ups = %v, want %v", got, tt.gaveUp)
			}
			if again := !s.signsSilent(13 * time.Hour); again != tt.again {
				t.Fatalf("a visit within 13 hours = %v, want %v", again, tt.again)
			}
		})
	}
}

// Features: sevensigns.
//
// A link the priest never answers ends the visit: it is given up as
// unanswered, and the priest is left alone for ten minutes, then visited
// again.
func TestSpecSignsUnansweredShun(t *testing.T) {
	cfg, reg := signsMetered(signed(t))
	s := signsVisit(t, cfg)
	s.priestPage(botclient.SignsGreetingPage)
	s.want(10*time.Second, "signs", priestLinkFrame("SevenSigns 3 1"))
	if !s.signsSilent(signsShunned - time.Minute) {
		t.Fatal("the visit went on after a link the priest never answered")
	}
	if got, want := signsGiveUps(reg, s.now), map[string]uint64{"signs/link/unanswered": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
	s.signsWantNext(2*time.Minute, botwire.ClientAction{ObjectID: signsPriest})
}

// Features: sevensigns.
//
// A visit starts for a member with a first profession and a Dusk Priestess in
// reach, and for no other: not a listed member, a character with no first
// profession, a priestess whose spawn is out of the bot's reach.
func TestSpecSignsVisitStarts(t *testing.T) {
	tests := []struct {
		name  string
		setup func(cfg *botclient.BrainConfig)
		class int32
		spawn int32 // the priestess's spawn when she is out of sight; 0 keeps her in sight
		want  bool
	}{
		{name: "a listed member, the priestess in sight", class: 1, want: true},
		{name: "the name's case is ignored", class: 1, want: true, setup: func(c *botclient.BrainConfig) { c.Persona.SevenSigns.Members = []string{"BOT1"} }},
		{name: "not listed", class: 1, setup: func(c *botclient.BrainConfig) { c.Persona.SevenSigns.Members = []string{"other"} }},
		{name: "no member list", class: 1, setup: func(c *botclient.BrainConfig) { c.Persona.SevenSigns = botclient.SevenSignsPolicy{} }},
		{name: "no first profession", class: 0},
		{name: "the spawn in reach: walks to it", class: 1, spawn: 3500, want: true},
		{name: "the spawn out of reach", class: 1, spawn: 4500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := signed(t)
			if tt.setup != nil {
				tt.setup(&cfg)
			}
			burst := []botclient.Event{me(tt.class, 40, 0)}
			if tt.spawn == 0 {
				burst = append(burst, botclient.NPCInfo{ObjectID: signsPriest, NPCID: botclient.SignsPriestNPC, Pos: botclient.Point{X: 100}})
			} else {
				botclient.SetSignsPriestAt(cfg.Travel, tt.spawn)
			}
			s := newSpec(t, cfg)
			s.enter(burst...)
			if got := !s.signsSilent(5 * time.Minute); got != tt.want {
				t.Fatalf("a visit within five minutes = %v, want %v", got, tt.want)
			}
		})
	}
}

// Features: sevensigns.
//
// A bot in combat makes no visit; once the fight is over it does.
func TestSpecSignsNotInCombat(t *testing.T) {
	s := newSpec(t, signed(t))
	s.enter(me(1, 40, 0), botclient.NPCInfo{ObjectID: signsPriest, NPCID: botclient.SignsPriestNPC, Pos: botclient.Point{X: 100}},
		botclient.AutoAttackStart{ObjectID: selfID})
	if !s.signsSilent(30 * time.Second) {
		t.Fatal("a visit in combat")
	}
	s.feed(botclient.AutoAttackStop{ObjectID: selfID})
	s.signsWantNext(time.Minute, botwire.ClientAction{ObjectID: signsPriest})
}

// The priest stop's cast: the stones and Ancient Adena a member brings, the
// list the priest shows and the id the server names it by (the hash of
// "500", never the number: #882).
const (
	signsListID     int32 = 52469
	signsAdenaItem  int32 = 57
	signsSoulPacks  int32 = 1835
	signsGreaterRow int32 = 34
	signsCPRow      int32 = 33
)

// signsStopConfig is a Seven Signs member stocking 40 CP Potions, refilled
// below half of it, with no adena reserve.
func signsStopConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := signed(t)
	p := &cfg.Persona
	p.PvP.CPStock, p.Supply.Refill, p.Supply.Extra, p.Shop.KeepAdena = 40, 50, nil, 0
	return cfg
}

// signsShopPage is multisell 500 as a priestess of an owned castle at a 10 %
// tax shows it, on the list id listID: the soul crystal pack row, and the CP
// Potion rows for 240 and 600 Ancient Adena plus the tax on 200 and 500 adena
// as the last ingredient (multisell.Entry.prepare).
func signsShopPage(listID int32) botclient.MultiSellList {
	row := func(id, product, count, ancient, tax int32) botclient.MultiSellEntry {
		e := botclient.MultiSellEntry{
			ID: id, Stackable: true,
			Products:    []botclient.MultiSellItem{{ItemID: product, Type2: 5, Count: count}},
			Ingredients: []botclient.MultiSellItem{{ItemID: botclient.SignsAncientAdena, Type2: 4, Count: ancient}},
		}
		if tax > 0 {
			e.Ingredients = append(e.Ingredients, botclient.MultiSellItem{ItemID: signsAdenaItem, Type2: 4, Count: tax})
		}
		return e
	}
	return botclient.MultiSellList{
		ListID: listID, Page: 1, Finished: true, PageSize: 40,
		Entries: []botclient.MultiSellEntry{
			row(1, signsSoulPacks, 100, 10, 0),
			row(signsCPRow, botclient.SignsCPPotion, 1, 240, 20),
			row(signsGreaterRow, botclient.SignsGreaterCP, 1, 600, 50),
		},
	}
}

// signsChoose is the choice of row entry, amount units, on multisell 500.
func signsChoose(entry, amount int32) botwire.ClientMultiSellChoose {
	return botwire.ClientMultiSellChoose{ListID: signsListID, EntryID: entry, Amount: amount}
}

// signsChanged is the inventory update that changes item.
func signsChanged(it botclient.Item) botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: it}}}
}

// signsLink plays s on to the next frame of the signs rule and fails the spec
// unless it is a link to link.
func (s *spec) signsLink(link string) {
	s.t.Helper()
	s.signsWantNext(10*time.Second, priestLinkFrame(link))
}

// Features: sevensigns.
//
// The priest stop of a validation Dusk won: a member holding 30 Red Seal
// Stones and 2400 Ancient Adena, short of CP Potions, exchanges the stones for
// Ancient Adena, talks to the priestess again, opens multisell 500 and buys 4
// Greater CP Potions (2700 Ancient Adena buys 4 of the 10 the stock lacks)
// and then 1 CP Potion for the 300 left: one choice an answer, the list named
// by its wire id, each at the row's entry id. Then the stop is over.
func TestSpecSignsPriestStop(t *testing.T) {
	stones := signsStack(801, botclient.SignsRedStone, 30)
	ancient := func(n int32) botclient.Item { return signsStack(802, botclient.SignsAncientAdena, n) }
	coins := func(n int32) botclient.Item { return signsStack(803, signsAdenaItem, n) }
	s := signsVisit(t, signsStopConfig(t), stones, ancient(2400), coins(10000))
	s.priestPage(botclient.SignsValidation2a)
	s.signsLink("SevenSigns 16")
	s.priestPage(botclient.SignsExchangePage)
	s.signsLink("SevenSigns 17 4")
	s.feed(botclient.NpcHtmlMessage{ObjectID: signsPriest, HTML: botclient.SignsExchangedAck},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: signsStack(801, botclient.SignsRedStone, 0)}, {State: botclient.ItemModified, Item: ancient(2700)}}})
	s.signsWantNext(10*time.Second, botwire.ClientAction{ObjectID: signsPriest})
	s.priestPage(botclient.SignsValidation2c)
	s.signsLink("multisell 500")
	s.feed(signsShopPage(signsListID))
	s.signsWantNext(10*time.Second, signsChoose(signsGreaterRow, 4))
	// Another item's change is no answer; the Greater CP Potions are.
	s.feed(signsChanged(coins(9000)))
	if s.does(2*time.Second, func(rule string, p botwire.ClientPacket) bool {
		_, choose := p.(botwire.ClientMultiSellChoose)
		return rule == "signs" && choose
	}) {
		t.Fatal("a second choice before the first was answered")
	}
	s.feed(signsChanged(signsStack(804, botclient.SignsGreaterCP, 4)), signsChanged(ancient(300)), signsChanged(coins(9800)))
	s.signsWantNext(10*time.Second, signsChoose(signsCPRow, 1))
	s.feed(signsChanged(signsStack(805, botclient.SignsCPPotion, 1)), signsChanged(ancient(60)))
	if !s.signsSilent(signsRestMember - time.Hour) {
		t.Fatal("the stop went on or came again within its rest")
	}
}

// Features: sevensigns.
//
// Only the validation greetings that link both multisell 500 and the stone
// exchange (2a, 2c) start the stop, and only for a member short of CP
// Potions holding stones or Ancient Adena; any other page ends the visit with
// no link.
func TestSpecSignsPriestPages(t *testing.T) {
	stones := signsStack(801, botclient.SignsRedStone, 3)
	ancient := signsStack(802, botclient.SignsAncientAdena, 600)
	coins := signsStack(803, signsAdenaItem, 1000)
	fullStock := signsStack(804, botclient.SignsGreaterCP, 10)
	tests := []struct {
		name  string
		page  string
		items []botclient.Item
		link  string // "" when the visit ends with none
	}{
		{"2a: exchange the stones", botclient.SignsValidation2a, []botclient.Item{stones}, "SevenSigns 16"},
		{"2c: exchange the stones", botclient.SignsValidation2c, []botclient.Item{stones}, "SevenSigns 16"},
		{"2c, Ancient Adena only: the shop", botclient.SignsValidation2c, []botclient.Item{ancient}, "multisell 500"},
		{"2a, neither: nothing", botclient.SignsValidation2a, []botclient.Item{coins}, ""},
		{"2a, the stock full: nothing", botclient.SignsValidation2a, []botclient.Item{stones, fullStock}, ""},
		{"2b, Dusk lost", botclient.SignsValidation2b, []botclient.Item{stones}, ""},
		{"3, a member of Dawn", botclient.SignsValidation3, []botclient.Item{stones}, ""},
		{"4, not a member", botclient.SignsValidation4, []botclient.Item{stones}, ""},
		{"recruitment", botclient.SignsRecruitPage, []botclient.Item{stones}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := signsVisit(t, signsStopConfig(t), tt.items...)
			s.priestPage(tt.page)
			if tt.link != "" {
				s.signsLink(tt.link)
			} else if !s.signsSilent(30 * time.Second) {
				t.Fatal("a link on a page that starts no stop")
			}
		})
	}
}

// Features: sevensigns.
//
// A choice the server drops in silence (no inventory change of its product
// within the answer wait) talks to the priestess again, opens the list through
// her greeting and chooses again, once; a second silent drop ends the stop,
// not due again within its rest.
func TestSpecSignsPriestSilentDrop(t *testing.T) {
	s := signsVisit(t, signsStopConfig(t), signsStack(802, botclient.SignsAncientAdena, 6000), signsStack(803, signsAdenaItem, 10000))
	s.priestPage(botclient.SignsValidation2a)
	s.signsLink("multisell 500")
	s.feed(signsShopPage(signsListID))
	s.signsWantNext(10*time.Second, signsChoose(signsGreaterRow, 10))
	s.signsWantNext(30*time.Second, botwire.ClientAction{ObjectID: signsPriest})
	s.priestPage(botclient.SignsValidation2a)
	s.signsLink("multisell 500")
	s.feed(signsShopPage(signsListID))
	s.signsWantNext(10*time.Second, signsChoose(signsGreaterRow, 10))
	if !s.signsSilent(signsRestMember - time.Hour) {
		t.Fatal("the stop went on after a second silent drop, or came again within its rest")
	}
}

// Features: sevensigns.
//
// A list page named by the raw number 500 is not the priest's list, which the
// server names by the hash of "500": nothing is chosen off it, and the list
// by its wire id is traded.
func TestSpecSignsPriestListID(t *testing.T) {
	s := signsVisit(t, signsStopConfig(t), signsStack(802, botclient.SignsAncientAdena, 6000), signsStack(803, signsAdenaItem, 10000))
	s.priestPage(botclient.SignsValidation2a)
	s.signsLink("multisell 500")
	s.feed(signsShopPage(500))
	if s.does(time.Second, func(_ string, p botwire.ClientPacket) bool { _, c := p.(botwire.ClientMultiSellChoose); return c }) {
		t.Fatal("a choice off a list named 500")
	}
	s.feed(signsShopPage(signsListID))
	s.signsWantNext(10*time.Second, signsChoose(signsGreaterRow, 10))
}
