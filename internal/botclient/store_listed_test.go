package botclient

import (
	"reflect"
	"testing"
)

// TestSellCandidates: the rows the server kept listed from the last
// session are candidates again (a new list replaces the kept one,
// privatestore FillSell): a listed item missing from the candidates is
// added at its reference price, a stack listed in part counts its listed
// units, and a manage list with nothing listed is taken as it is.
func TestSellCandidates(t *testing.T) {
	shoes := StoreItem{ObjectID: 10, TemplateID: 37, Count: 1, Price: 2650, ReferencePrice: 2650}
	skins := StoreItem{ObjectID: 11, TemplateID: 1867, Count: 30, Price: 5, ReferencePrice: 5}
	listedShoes := StoreItem{ObjectID: 10, TemplateID: 37, Count: 1, Price: 2915, ReferencePrice: 2650}
	listedSkins := StoreItem{ObjectID: 11, TemplateID: 1867, Count: 20, Price: 7, ReferencePrice: 5}
	tests := []struct {
		name               string
		candidates, listed []StoreItem
		want               []StoreItem
	}{
		{name: "nothing listed", candidates: []StoreItem{shoes, skins}, want: []StoreItem{shoes, skins}},
		{name: "an item listed whole", candidates: []StoreItem{skins}, listed: []StoreItem{listedShoes}, want: []StoreItem{skins, shoes}},
		{name: "a stack listed in part", candidates: []StoreItem{skins}, listed: []StoreItem{listedSkins}, want: []StoreItem{{ObjectID: 11, TemplateID: 1867, Count: 50, Price: 5, ReferencePrice: 5}}},
		{name: "a listed row of no unit", candidates: []StoreItem{skins}, listed: []StoreItem{{ObjectID: 10, TemplateID: 37, ReferencePrice: 2650}}, want: []StoreItem{skins}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := PrivateStoreManageListSell{OwnerID: selfID, Candidates: tt.candidates, Listed: tt.listed}
			if got := sellCandidates(e); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("sellCandidates = %+v, want %+v", got, tt.want)
			}
			if len(tt.candidates) > 0 && tt.candidates[0] != e.Candidates[0] {
				t.Fatalf("candidates changed: %+v", e.Candidates)
			}
		})
	}
}

// TestProductListedLastSession: a product the last session listed and no
// customer bought, which the server keeps listed and leaves out of the
// candidates, is listed again: the second session of a workshop whose
// product did not sell is not an empty opening (#799, live: the manage
// list showed the Leather Shoes under listed only).
func TestProductListedLastSession(t *testing.T) {
	b := newProductBrain(t)
	b.store.kind, b.store.products, b.store.step = storeSell, true, storeAskManage
	listed := pdCand(pdSword)
	listed.Price = 6000
	var cands []StoreItem
	for _, c := range pdManage.Candidates {
		if c.ObjectID != pdSword.ObjectID {
			cands = append(cands, c)
		}
	}
	b.storeManageList(PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: cands, Listed: []StoreItem{listed}})
	for _, r := range b.productRows() {
		if r.Object == pdSword.ObjectID {
			return
		}
	}
	t.Fatalf("rows %+v: the sword listed last session is not listed again", b.productRows())
}
