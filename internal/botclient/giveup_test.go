package botclient

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// giveUpCase drives one give-up site.
type giveUpCase struct {
	name string
	// drive takes the errand's brain to where it gives up, and there.
	brain func(t *testing.T) *Brain
	drive func(b *Brain)
	// want is the errand, step and reason recorded, none when empty.
	want []string
}

// runGiveUps checks each case records its give-ups, in want, one log record
// and one counter each.
func runGiveUps(t *testing.T, tests []giveUpCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.brain(t)
			var logs bytes.Buffer
			b.log = slog.New(slog.NewJSONHandler(&logs, nil))
			reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: GiveUpNames()})
			b.metrics = reg.NewBot()

			tt.drive(b)

			var got []string
			for line := range strings.Lines(logs.String()) {
				var r map[string]any
				if err := json.Unmarshal([]byte(line), &r); err != nil {
					t.Fatal(err)
				}
				if r["msg"] != "errand: gave up" {
					continue
				}
				got = append(got, strings.Join([]string{r["errand"].(string), r["step"].(string), r["reason"].(string)}, "/"))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("give-up records %q, want %q", got, tt.want)
			}
			counts := map[string]uint64{}
			for _, k := range tt.want {
				counts[k]++
			}
			if got := reg.Collect(t0).ErrandGiveUps; !maps.Equal(got, counts) {
				t.Errorf("give-up counters %v, want %v", got, counts)
			}
		})
	}
}

// spentVisit puts NPC npcID where the bot stands, as object obj, and returns a
// visit to it with every click spent.
func spentVisit(b *Brain, npcID, obj int32) npcVisit {
	at := b.world.Self.Position(t0)
	b.world.Apply(NPCInfo{ObjectID: obj, NPCID: npcID, Pos: at}, t0)
	return npcVisit{npcID: npcID, at: at, obj: obj, clicks: visitClicks}
}

// openVisit is a visit to NPC npcID, object obj, whose page is open and links
// links.
func openVisit(b *Brain, npcID, obj int32, links ...string) npcVisit {
	v := spentVisit(b, npcID, obj)
	v.clicks, v.opened = 1, true
	b.world.Dialog = Dialog{ObjectID: obj, Links: links}
	b.world.Target = obj
	return v
}

const giveUpObj, giveUpNPC = int32(900_001), int32(900)

// TestGiveUpTrip checks the gatekeeper trip's give-ups.
func TestGiveUpTrip(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newTravelBrain(t, 100_000) }
	page := func(dest destination) func(b *Brain) {
		return func(b *Brain) {
			b.trip.v, b.trip.dest = spentVisit(b, giveUpNPC, giveUpObj), dest
			b.tripPage(NpcHtmlMessage{ObjectID: giveUpObj}, at(time.Second))
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "no teleport", brain: brain, drive: func(b *Brain) {
			b.trip.v, b.trip.step = spentVisit(b, giveUpNPC, giveUpObj), tripGone
			b.ruleTravel(at(time.Second))
		}, want: []string{"trip/request/unanswered"}},
		{name: "approach", brain: brain, drive: func(b *Brain) {
			b.trip.v = spentVisit(b, giveUpNPC, giveUpObj)
			b.ruleTravel(at(time.Second))
		}, want: []string{"trip/talk/clicks"}},
		{name: "page without the list", brain: brain, drive: page(destination{}), want: []string{"trip/page/no_link"}},
		{name: "dungeon page without the teleport", brain: brain, drive: page(destination{cmd: "gk_dungeon"}), want: []string{"trip/page/no_link"}},
	})
}

// TestGiveUpDyes checks the Symbol Maker errand's give-ups.
func TestGiveUpDyes(t *testing.T) {
	brain := func(t *testing.T) *Brain {
		b := newDyeBrain(t, 1, 30, 2, nil, adenaStack(200000), dyeStack(200, dyeStr, 10))
		makerInSight(b)
		b.world.Apply(makerPage(makerObj), t0)
		b.dyes.v = npcVisit{npcID: makerNPC, at: Point{X: 200}, obj: makerObj, opened: true}
		return b
	}
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			set(b)
			b.ruleDyes(at(time.Second))
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: drive(func(b *Brain) { b.dyes.v = spentVisit(b, makerNPC, giveUpObj) }), want: []string{"dyes/talk/clicks"}},
		{name: "page without the draw link", brain: brain, drive: drive(func(b *Brain) { b.world.Dialog = Dialog{ObjectID: makerObj} }), want: []string{"dyes/page/no_link"}},
		{name: "no window", brain: brain, drive: drive(func(b *Brain) { b.dyes.asked, b.dyes.waitUntil = actBypass, t0 }), want: []string{"dyes/link/unanswered"}},
		{name: "draw unanswered", brain: brain, drive: drive(func(b *Brain) { b.dyes.asked, b.dyes.waitUntil = actHennaEquip, t0 }), want: []string{"dyes/request/unanswered"}},
		{name: "symbol not offered", brain: brain, drive: drive(func(b *Brain) { b.dyes.listed, b.dyes.list = true, drawWindow(8).Symbols }), want: []string{"dyes/list/not_offered"}},
		{name: "draw refused", brain: brain, drive: func(b *Brain) {
			b.dyes.asked = actHennaEquip
			b.dyeRefused(msgSymbolsFull, at(time.Second))
		}, want: []string{"dyes/request/refused"}},
	})
}

// TestGiveUpClass checks the class master errand's give-ups.
func TestGiveUpClass(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newClassBrain(t, 0, 20) }
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			set(b)
			b.class.from = b.world.Self.ClassID
			b.ruleClassChange(at(time.Second))
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: drive(func(b *Brain) { b.class.v = spentVisit(b, giveUpNPC, giveUpObj) }), want: []string{"class/talk/clicks"}},
		{name: "page without a link", brain: brain, drive: drive(func(b *Brain) { b.class.v = openVisit(b, giveUpNPC, giveUpObj) }), want: []string{"class/page/no_link"}},
		{name: "transfer unanswered", brain: brain, drive: drive(func(b *Brain) {
			b.class.v, b.class.asked = openVisit(b, giveUpNPC, giveUpObj), true
		}), want: []string{"class/link/unanswered"}},
	})
}

// TestGiveUpTrainer checks the trainer errand's give-ups.
func TestGiveUpTrainer(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newTrainerBrain(t, 500) }
	// bound runs the errand out of its time at step of a visit, or on the
	// walk to a spawn.
	bound := func(npc int32, step trainStep, walking bool) func(b *Brain) {
		return func(b *Brain) {
			b.train.npc, b.train.step, b.train.since = npc, step, t0
			if walking {
				b.train.walk = npcVisit{npcID: giveUpNPC}
			}
			b.giveUpTrain(at(trainerErrandFor))
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: func(b *Brain) {
			v := spentVisit(b, 30022, trainerObj)
			b.train.npc, b.train.v = trainerObj, v
			b.ruleTrain(at(time.Second))
		}, want: []string{"trainer/talk/clicks"}},
		{name: "page without the skill list", brain: brain, drive: func(b *Brain) {
			b.train.npc, b.train.v = trainerObj, spentVisit(b, 30022, trainerObj)
			b.trainEvent(NpcHtmlMessage{ObjectID: trainerObj}, at(time.Second))
		}, want: []string{"trainer/page/no_link"}},
		{name: "nobody at the spawn", brain: newTrainerWalkBrain, drive: func(b *Brain) {
			b.train.walk = npcVisit{npcID: 30022, at: b.world.Self.Position(t0)}
			b.trainerLeg(at(time.Minute))
		}, want: []string{"trainer/walk/not_at_spawn"}},
		{name: "bound: every trainer failed", brain: brain, drive: bound(0, trainTalk, false), want: []string{"trainer/start/timeout"}},
		{name: "bound: walking", brain: brain, drive: bound(0, trainTalk, true), want: []string{"trainer/walk/timeout"}},
		{name: "bound: no page", brain: brain, drive: bound(trainerObj, trainTalk, false), want: []string{"trainer/talk/timeout"}},
		{name: "bound: no list", brain: brain, drive: bound(trainerObj, trainOpen, false), want: []string{"trainer/link/timeout"}},
		{name: "bound: no skill cost", brain: brain, drive: bound(trainerObj, trainPick, false), want: []string{"trainer/list/timeout"}},
		{name: "bound: skill not learned", brain: brain, drive: bound(trainerObj, trainLearn, false), want: []string{"trainer/request/timeout"}},
	})
}

// TestGiveUpSigns checks the Dusk Priestess errand's give-ups.
func TestGiveUpSigns(t *testing.T) {
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			set(b)
			b.ruleSigns(at(time.Second))
		}
	}
	open := func(b *Brain, links ...string) {
		for i, l := range links {
			links[i] = npcBypass(giveUpObj, l)
		}
		b.signs.v = openVisit(b, 31085, giveUpObj, links...)
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: newSignsBrain, drive: drive(func(b *Brain) { b.signs.v = spentVisit(b, 31085, giveUpObj) }), want: []string{"signs/talk/clicks"}},
		{name: "link unanswered", brain: newSignsBrain, drive: drive(func(b *Brain) {
			b.signs.v, b.signs.bypasses = spentVisit(b, 31085, giveUpObj), 1
		}), want: []string{"signs/link/unanswered"}},
		{name: "bypass cap", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b, signsBack)
			b.signs.page, b.signs.bypasses = signsSealStatus, signsBypasses
		}), want: []string{"signs/page/bypass_cap"}},
		{name: "status page without a way back", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.page = signsSealStatus
		}), want: []string{"signs/page/no_link"}},
		{name: "sign-up denied", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.page = signsDenied
		}), want: []string{"signs/page/refused"}},
		{name: "signed up", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.page = signsAccepted
		})},
		{name: "stop without its link", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.step = priestExchanging
		}), want: []string{"signs/page/no_link"}},
		{name: "priest lost", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.step, b.world.Target = priestExchanged, 0
		}), want: []string{"signs/talk/lost"}},
		{name: "trade refused", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.step, b.signs.trip.step = priestTrip, msRefused
		}), want: []string{"signs/request/refused"}},
		{name: "trade done", brain: newSignsBrain, drive: drive(func(b *Brain) {
			open(b)
			b.signs.step, b.signs.trip.step, b.signs.row = priestTrip, msListed, len(priestRows)
		})},
	})
}

// TestGiveUpShadow checks the shadow weapon rental's give-ups.
func TestGiveUpShadow(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newShadowBrain(t) }
	// drive starts from an open page of the merchant, the offer's trip
	// not begun.
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			b.shadow.v = openVisit(b, shadowNPC, giveUpObj)
			b.shadow.offer = shadowOffer{item: shadowSword, src: b.cfg.Travel.multisells[shadowSword][0]}
			set(b)
			b.ruleShadow(at(time.Second))
		}
	}
	listed := func(rows ...MultiSellEntry) func(b *Brain) {
		return func(b *Brain) { b.shadow.trip = multisellTrip{step: msListed, list: rows} }
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: drive(func(b *Brain) { b.shadow.v = spentVisit(b, shadowNPC, giveUpObj) }), want: []string{"shadow/talk/clicks"}},
		{name: "no list at this level", brain: brain, drive: drive(func(b *Brain) { b.world.Self.Level = 20 }), want: []string{"shadow/page/not_offered"}},
		{name: "page without the link", brain: brain, drive: drive(func(*Brain) {}), want: []string{"shadow/page/no_link"}},
		{name: "link unanswered", brain: brain, drive: drive(func(b *Brain) {
			b.shadow.v.opened, b.shadow.trip = false, multisellTrip{step: msPath, hop: 1}
		}), want: []string{"shadow/link/unanswered"}},
		{name: "merchant lost", brain: brain, drive: drive(func(b *Brain) {
			b.shadow.trip.step, b.world.Target = msTalk, 0
		}), want: []string{"shadow/list/lost"}},
		{name: "row not listed", brain: brain, drive: drive(listed()), want: []string{"shadow/list/not_offered"}},
		{name: "row not affordable", brain: brain, drive: drive(listed(MultiSellEntry{
			ID: 1, Products: []MultiSellItem{{ItemID: shadowSword, Count: 1}},
			Ingredients: []MultiSellItem{{ItemID: adenaID, Count: 1_000_000_000}},
		})), want: []string{"shadow/list/unaffordable"}},
		{name: "refused", brain: brain, drive: drive(func(b *Brain) { b.shadow.trip.step = msRefused }), want: []string{"shadow/request/refused"}},
		{name: "rented", brain: brain, drive: drive(func(b *Brain) { b.shadow.trip = multisellTrip{step: msListed, chooses: 1} })},
	})
}

// TestGiveUpExchange checks the exchange errand's give-ups.
func TestGiveUpExchange(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newShadowBrain(t) }
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			b.exchange.v = openVisit(b, shadowNPC, giveUpObj)
			b.exchange.offer = exchangeOffer{item: shadowSword, src: b.cfg.Travel.multisells[shadowSword][0]}
			set(b)
			b.ruleExchange(at(time.Second))
		}
	}
	listed := func(rows ...MultiSellEntry) func(b *Brain) {
		return func(b *Brain) { b.exchange.trip = multisellTrip{step: msListed, list: rows} }
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: drive(func(b *Brain) { b.exchange.v = spentVisit(b, shadowNPC, giveUpObj) }), want: []string{"exchange/talk/clicks"}},
		{name: "not the list's NPC", brain: brain, drive: drive(func(b *Brain) { b.exchange.v = openVisit(b, giveUpNPC, giveUpObj) }), want: []string{"exchange/page/not_offered"}},
		{name: "page without the link", brain: brain, drive: drive(func(*Brain) {}), want: []string{"exchange/page/no_link"}},
		{name: "link unanswered", brain: brain, drive: drive(func(b *Brain) {
			b.exchange.v.opened, b.exchange.trip = false, multisellTrip{step: msPath, hop: 1}
		}), want: []string{"exchange/link/unanswered"}},
		{name: "NPC lost", brain: brain, drive: drive(func(b *Brain) {
			b.exchange.trip.step, b.world.Target = msTalk, 0
		}), want: []string{"exchange/list/lost"}},
		{name: "row not listed", brain: brain, drive: drive(listed()), want: []string{"exchange/list/not_offered"}},
		{name: "row not affordable", brain: brain, drive: drive(listed(MultiSellEntry{
			ID: 1, Products: []MultiSellItem{{ItemID: shadowSword, Count: 1}},
			Ingredients: []MultiSellItem{{ItemID: adenaID, Count: 1_000_000_000}},
		})), want: []string{"exchange/list/unaffordable"}},
		{name: "refused", brain: brain, drive: drive(func(b *Brain) { b.exchange.trip.step = msRefused }), want: []string{"exchange/request/refused"}},
		{name: "traded", brain: brain, drive: drive(func(b *Brain) { b.exchange.trip = multisellTrip{step: msListed, chooses: 1} })},
	})
}

// TestGiveUpShop checks the merchant errand's give-ups.
func TestGiveUpShop(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newShopBrain(t) }
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			b.shop.v = openVisit(b, giveUpNPC, giveUpObj)
			set(b)
			b.ruleShop(at(time.Second))
		}
	}
	// unanswered leaves step waiting past its time, with a list still to
	// open after it, so the visit goes on.
	unanswered := func(step shopStep) func(b *Brain) {
		return func(b *Brain) {
			b.shop.v.opened, b.shop.step, b.shop.sell, b.shop.lists, b.shop.asked = false, step, true, []int32{1, 2}, 1
			b.shop.v.clicks = 0
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: drive(func(b *Brain) {
			b.shop.v, b.shop.sell = spentVisit(b, giveUpNPC, giveUpObj), true
		}), want: []string{"shop/talk/clicks"}},
		{name: "page with none of the links", brain: brain, drive: drive(func(b *Brain) { b.shop.sell = true }), want: []string{"shop/page/no_link"}},
		{name: "sell window unanswered", brain: brain, drive: drive(unanswered(shopAskSell)), want: []string{"shop/link/unanswered"}},
		{name: "buy window unanswered", brain: brain, drive: drive(unanswered(shopAskBuy)), want: []string{"shop/link/unanswered"}},
		{name: "sale unanswered", brain: brain, drive: drive(unanswered(shopSelling)), want: []string{"shop/request/unanswered"}},
		{name: "purchase unanswered", brain: brain, drive: drive(unanswered(shopBuying)), want: []string{"shop/request/unanswered"}},
		{name: "done", brain: brain, drive: drive(func(b *Brain) { b.shop.asked = 1 })},
	})
}

// TestGiveUpWarehouse checks the warehouse errand's give-ups.
func TestGiveUpWarehouse(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newWarehouseBrain(t, &whWants{}) }
	withdraw := WarehouseRequest{Withdraw: []WarehouseRow{{TemplateID: greaterPotion, Count: 1}}}
	deposit := WarehouseRequest{Deposit: []WarehouseRow{{TemplateID: greaterPotion, Count: 1}}}
	// running starts from the keeper's open page, linking nothing.
	running := func(b *Brain, req WarehouseRequest, step whStep) {
		b.wh.running, b.wh.req, b.wh.step = true, req, step
		b.wh.v = openVisit(b, keeperNPC, giveUpObj)
	}
	stepped := func(req WarehouseRequest, step whStep, set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			running(b, req, step)
			set(b)
			b.stepWarehouse(at(time.Second))
		}
	}
	none := func(*Brain) {}
	answered := func(req WarehouseRequest, step whStep, msg int32) func(b *Brain) {
		return func(b *Brain) {
			running(b, req, step)
			b.wh.chats = []string{"Chat 1"}
			b.warehouseEvent(SystemMessage{ID: msg}, at(time.Second))
		}
	}
	// listed has the deposit's list open, the bot holding adena adena, the
	// list potions potions of its request.
	listed := func(adena, potions int32) func(b *Brain) {
		return func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{adenaStack(adena)}}, t0)
			if potions > 0 {
				b.wh.list = []WarehouseItem{{ObjectID: 7, TemplateID: greaterPotion, Count: potions}}
			}
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: stepped(withdraw, whTalk, func(b *Brain) { b.wh.v = spentVisit(b, keeperNPC, keeperObj) }), want: []string{"warehouse/talk/clicks"}},
		{name: "list unanswered", brain: brain, drive: stepped(withdraw, whOpening, none), want: []string{"warehouse/link/unanswered"}},
		{name: "request unanswered", brain: brain, drive: stepped(withdraw, whSent, none), want: []string{"warehouse/request/unanswered"}},
		{name: "no clan link", brain: brain, drive: stepped(withdraw, whTalk, func(b *Brain) { b.wh.firstPage = true }), want: []string{"warehouse/page/no_link"}},
		{name: "no private link", brain: brain, drive: stepped(WarehouseRequest{Private: true, Look: true}, whTalk, func(b *Brain) { b.wh.firstPage = true }), want: []string{"warehouse/page/no_link"}},
		{name: "chat refused", brain: brain, drive: answered(withdraw, whTalk, msgAlreadyTrading), want: []string{"warehouse/link/refused"}},
		{name: "open refused", brain: brain, drive: answered(withdraw, whOpening, warehouseRefusals[0]), want: []string{"warehouse/link/refused"}},
		{name: "request refused", brain: brain, drive: answered(withdraw, whSent, warehouseRefusals[0]), want: []string{"warehouse/request/refused"}},
		{name: "deposit refused at the list", brain: brain, drive: stepped(deposit, whListed, func(b *Brain) {
			listed(1000, 1)(b)
			b.world.Trade.PartnerID = 7
		}), want: []string{"warehouse/list/refused"}},
		{name: "deposit not affordable", brain: brain, drive: stepped(deposit, whListed, listed(0, 1)), want: []string{"warehouse/list/unaffordable"}},
		{name: "nothing to deposit", brain: brain, drive: stepped(deposit, whListed, listed(1000, 0))},
		{name: "warehouse full", brain: brain, drive: stepped(deposit, whListed, func(b *Brain) {
			listed(100_000, 1)(b)
			st := b.wh.statusOf(b.wh.req)
			st.Known = true
			for i := range int32(clanWarehouseSlots) {
				st.Contents = append(st.Contents, WarehouseItem{ObjectID: 1000 + i, TemplateID: 5000 + i, Count: 1})
			}
		}), want: []string{"warehouse/list/full"}},
		{name: "deposit refused before the visit", brain: brain, drive: func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{{ObjectID: 7, TemplateID: greaterPotion, Count: 1}}}, t0)
			b.wh.queue.put(sourceValuables, WarehouseRequest{Private: true, Deposit: deposit.Deposit})
			b.startWarehouse(at(time.Second))
		}, want: []string{"warehouse/start/unaffordable"}},
		{name: "deposit refused by an open trade before the visit", brain: brain, drive: func(b *Brain) {
			b.world.Trade.PartnerID = 7
			b.wh.queue.put(sourceValuables, WarehouseRequest{Private: true, Deposit: deposit.Deposit})
			b.startWarehouse(at(time.Second))
		}, want: []string{"warehouse/start/refused"}},
		{name: "no keeper", brain: brain, drive: func(b *Brain) {
			b.world.Apply(DeleteObject{ObjectID: keeperObj}, t0)
			b.cfg.Travel.spawns = nil
			b.wh.queue.put(sourceValuables, WarehouseRequest{Private: true, Look: true})
			b.startWarehouse(at(time.Second))
		}, want: []string{"warehouse/start/no_npc"}},
	})
}

// TestGiveUpOlympiad checks the Olympiad registration errand's give-ups.
func TestGiveUpOlympiad(t *testing.T) {
	entry := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			set(b)
			b.ruleOlympiadEntry(at(time.Second))
		}
	}
	answer := func(asked string, msg int32) func(b *Brain) {
		return func(b *Brain) {
			b.oly.asked = asked
			b.olympiadAnswer(msg, at(time.Second))
		}
	}
	page := func(asked string) func(b *Brain) {
		return func(b *Brain) {
			b.oly.v, b.oly.asked = openVisit(b, olympiadManager, giveUpObj), asked
			b.olympiadPage(NpcHtmlMessage{ObjectID: giveUpObj}, at(time.Second))
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: olyBrain, drive: entry(func(b *Brain) { b.oly.v = spentVisit(b, olympiadManager, giveUpObj) }), want: []string{"olympiad/talk/clicks"}},
		{name: "page without a link", brain: olyBrain, drive: entry(func(b *Brain) { b.oly.v = openVisit(b, olympiadManager, giveUpObj) }), want: []string{"olympiad/page/no_link"}},
		{name: "unanswered", brain: olyBrain, drive: entry(func(b *Brain) {
			b.oly.v, b.oly.asked = openVisit(b, olympiadManager, giveUpObj), olympiadRegister
		}), want: []string{"olympiad/link/unanswered"}},
		{name: "registration refused", brain: olyBrain, drive: answer(olympiadRegister, msgOnlyNoblesJoin), want: []string{"olympiad/link/refused"}},
		{name: "unregistration refused", brain: olyBrain, drive: answer(olympiadUnregister, msgOlympiadNotRunning), want: []string{"olympiad/link/refused"}},
		{name: "registration refused by a page", brain: olyBrain, drive: page(olympiadRegister), want: []string{"olympiad/link/refused"}},
		{name: "unregistration refused by a page", brain: olyBrain, drive: page(olympiadUnregister), want: []string{"olympiad/link/refused"}},
		{name: "registered", brain: olyBrain, drive: answer(olympiadRegister, msgRegisteredClassed)},
	})
}

// TestGiveUpNewbie checks the Newbie Guide errand's give-ups.
func TestGiveUpNewbie(t *testing.T) {
	brain := func(t *testing.T) *Brain { return newNewbieBrain(t, 8) }
	drive := func(set func(b *Brain)) func(b *Brain) {
		return func(b *Brain) {
			set(b)
			b.ruleNewbie(at(time.Second))
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "approach", brain: brain, drive: drive(func(b *Brain) { b.newbie.v = spentVisit(b, giveUpNPC, giveUpObj) }), want: []string{"newbie/talk/clicks"}},
		{name: "page without the buff link", brain: brain, drive: drive(func(b *Brain) { b.newbie.v = openVisit(b, giveUpNPC, giveUpObj) }), want: []string{"newbie/page/no_link"}},
	})
}

// TestGiveUpMarket checks the private store and workshop visit's give-ups.
func TestGiveUpMarket(t *testing.T) {
	const seller = int32(700)
	brain := func(t *testing.T) *Brain {
		b := newMarketBrain(t)
		b.world.Apply(sellStore(seller, 0), t0)
		return b
	}
	visit := func(set func(m *marketVisit)) func(b *Brain) {
		return func(b *Brain) {
			b.market.v = npcVisit{obj: seller}
			set(&b.market)
			b.ruleMarket(at(time.Second))
		}
	}
	// workshop drives an order visit's decision.
	workshop := func(set func(m *marketVisit)) func(b *Brain) {
		return func(b *Brain) {
			b.market.v, b.market.workshop, b.market.listed = npcVisit{obj: seller}, true, true
			set(&b.market)
			b.orderAction(at(time.Second))
		}
	}
	// ordered drives the answer to an order in flight.
	ordered := func(set func(m *marketVisit), ev Event) func(b *Brain) {
		return func(b *Brain) {
			b.market.v, b.market.workshop, b.market.listed = npcVisit{obj: seller}, true, true
			b.market.step = marketOrdering
			set(&b.market)
			b.orderEvent(ev, at(time.Second))
		}
	}
	answer := RecipeShopItemInfo{CrafterID: seller}
	runGiveUps(t, []giveUpCase{
		{name: "listing gone", brain: brain, drive: visit(func(m *marketVisit) { m.v = npcVisit{obj: 999, at: Point{X: 100}} }), want: []string{"market/walk/lost"}},
		{name: "store gone", brain: brain, drive: visit(func(m *marketVisit) { m.v.obj = 999 }), want: []string{"market/talk/lost"}},
		{name: "sold out to the bot", brain: brain, drive: visit(func(m *marketVisit) { m.v.obj, m.step = 999, marketBuying })},
		{name: "list never came", brain: brain, drive: visit(func(m *marketVisit) { m.step, m.waitUntil = marketAsked, t0 }), want: []string{"market/list/unanswered"}},
		{name: "purchase unanswered", brain: brain, drive: visit(func(m *marketVisit) { m.step, m.waitUntil = marketBuying, t0 }), want: []string{"market/request/unanswered"}},
		{name: "purchase answered", brain: brain, drive: visit(func(m *marketVisit) { m.step = marketBuying })},
		{name: "nothing to buy", brain: brain, drive: visit(func(m *marketVisit) { m.list = &PrivateStoreListSell{OwnerID: seller} })},
		{name: "clicks", brain: brain, drive: visit(func(m *marketVisit) { m.clicks = visitClicks }), want: []string{"market/talk/clicks"}},
		{name: "inventory never came", brain: brain, drive: workshop(func(m *marketVisit) { m.invUntil = t0 }), want: []string{"market/request/unanswered"}},
		{name: "workshop gone", brain: brain, drive: workshop(func(*marketVisit) {}), want: []string{"market/list/lost"}},
		{name: "crafter out of MP", brain: brain, drive: workshop(func(m *marketVisit) {
			m.picked, m.mpUntil, m.next.MPCost = true, t0, 100
		}), want: []string{"market/list/timeout"}},
		{name: "order unanswered", brain: brain, drive: ordered(func(m *marketVisit) { m.outcome = orderSilent }, answer), want: []string{"market/request/unanswered"}},
		{name: "order not affordable", brain: brain, drive: ordered(func(m *marketVisit) { m.outcome = orderNoAdena }, answer), want: []string{"market/request/unaffordable"}},
		{name: "materials missing twice", brain: brain, drive: ordered(func(m *marketVisit) {
			m.outcome, m.missing, m.next.ID = orderMissing, 5, 5
		}, answer), want: []string{"market/request/refused"}},
		{name: "in combat", brain: brain, drive: ordered(func(*marketVisit) {}, SystemMessage{ID: msgCantOperateStoreDuringCombat}), want: []string{"market/request/refused"}},
	})
}

// TestApproachSaysWhy checks which of its three causes an approach that
// fails reports.
func TestApproachSaysWhy(t *testing.T) {
	tests := []struct {
		name  string
		brain func(t *testing.T) *Brain
		visit func(b *Brain) npcVisit
		at    time.Duration
		want  giveUpReason
	}{
		{"not at its spawn", func(t *testing.T) *Brain { return newNewbieBrain(t, 8) }, func(b *Brain) npcVisit {
			return npcVisit{npcID: giveUpNPC, at: b.world.Self.Position(t0)}
		}, visitLook + time.Second, reasonNotAtSpawn},
		{"walk unreachable", newTrainerWalkBrain, func(*Brain) npcVisit {
			return npcVisit{npcID: giveUpNPC, at: scenePoint(geotest.PocketInside, 0, 0)}
		}, time.Second, reasonUnreachable},
		{"clicks ran out", func(t *testing.T) *Brain { return newNewbieBrain(t, 8) }, func(b *Brain) npcVisit {
			return spentVisit(b, giveUpNPC, giveUpObj)
		}, time.Second, reasonClicks},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.brain(t)
			v := tt.visit(b)
			if a, ok := b.approach(&v, at(tt.at)); ok || v.why != tt.want {
				t.Fatalf("approach = %d %v, why %v, want a failure for %v", a.kind, ok, v.why, tt.want)
			}
		})
	}
}
