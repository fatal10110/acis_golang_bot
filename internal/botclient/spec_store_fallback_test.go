package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecStoreKeptFallback)
	registerSpecs(TestSpecTradeKeptFallback)
}

// keptSword is the permanent C sword a fighter wearing a shadow sword carries for
// the rental's expiry, at the reference price keptReference.
const (
	keptObject    int32 = 602
	keptReference int32 = 1000
)

// keptFallback is the worn shadow sword and the sword carried for it, which gear
// keeps and does not put on.
func keptFallback() (worn, kept botclient.Item) {
	worn = botclient.ShadowWorn(1000)
	kept = botclient.Item{ObjectID: keptObject, TemplateID: botclient.ShadowCSword, Count: 1, BodySlot: worn.BodySlot}
	return worn, kept
}

// Features: store, gear.
//
// A merchant wearing a shadow sword carries the permanent sword it replaced,
// which no NPC shop sells, and an animal skin. Its store lists the skin and
// leaves out the sword the gear rule falls back to at the shadow's expiry
// (#1685), though the manage window offers both. The present brain lists the
// sword.
func TestSpecStoreKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of the fallback weapon from the store is the new brain's only")
	}
	cfg := storeConfig(100_000, nil)
	botclient.AddShadowGear(cfg.Travel)
	botclient.SetPrice(cfg.Travel, botclient.ShadowCSword, keptReference)
	worn, kept := keptFallback()
	skin := storeGoods()[0]
	s := newSpec(t, cfg)
	s.enter(me(0, 10, 0), msExpertise(2), botclient.ItemList{Items: []botclient.Item{worn, kept, skin}})
	if _, ok := s.storePlayTo(time.Minute, storeManage); !ok {
		t.Fatal("the merchant never asked for its manage window")
	}
	offered := storeCandidates(kept, skin)
	offered[0].Price, offered[0].ReferencePrice = keptReference, keptReference
	list := storeList(botwire.StoreRow{Object: skin.ObjectID, Count: skin.Count, Price: 7})
	if rule, _ := storeWrote(s.storeListed(offered, list), list); rule != storeRule {
		t.Fatalf("list written by rule %q, want %q", rule, storeRule)
	}
}

// Features: trade, gear.
//
// With neither a store nor a workshop, where the trade judges loot itself, a
// fighter wearing a shadow sword is asked to trade while it carries the permanent
// sword it replaced, listed first in the trade window, and a stack of loot. It
// offers the stack: the sword it falls back to is not loot (#1685). The present
// brain offers the sword.
func TestSpecTradeKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of the fallback weapon from a trade is the new brain's only")
	}
	cfg := specConfig()
	cfg.Persona.Features &^= botclient.FeatureSet(1)<<botclient.FeatureStore | botclient.FeatureSet(1)<<botclient.FeatureWorkshop
	cfg.Travel = &botclient.TravelMap{}
	botclient.AddShadowGear(cfg.Travel)
	botclient.SetMarketPrices(cfg.Travel, map[int32]int32{tradeTmpl: 400, botclient.ShadowCSword: keptReference})
	worn, kept := keptFallback()
	s := tradeSeller(t, cfg, 100, worn, kept, tradeStack)
	s.feed(msExpertise(2))
	s.accepts()
	s.opensTrade(botclient.TradeItem{ObjectID: kept.ObjectID, TemplateID: kept.TemplateID, Count: 1}, tradeRows[1])
	s.offers()
}
