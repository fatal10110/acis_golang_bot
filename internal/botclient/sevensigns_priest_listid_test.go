package botclient

import (
	"testing"
	"time"
)

// TestSevenSignsPriestListID checks that the trip names multisell 500 by
// its wire id, the hash 52469 the server sends and expects (#882), and
// trades nothing off a page carrying the raw number 500.
func TestSevenSignsPriestListID(t *testing.T) {
	if priestListID != 52469 {
		t.Fatalf("priestListID = %d, want 52469", priestListID)
	}
	b := priestBrain(t, ancientAA(6000), priestAdena(10000))
	s := &b.signs
	validated(s)
	s.v = npcVisit{npcID: 31085, at: Point{X: 200}, obj: priestObj}
	b.handleOne(t, NpcHtmlMessage{ObjectID: priestObj, HTML: duskPriest2a}, t0)
	a, ok := b.ruleSigns(at(time.Second))
	if !ok || a.kind != actBypass {
		t.Fatalf("ruleSigns = %d %v, want the multisell bypass", a.kind, ok)
	}
	if sent, err := b.send(a, at(time.Second)); err != nil || !sent {
		t.Fatalf("send = %v, %v", sent, err)
	}
	raw := priestShopPage
	raw.ListID = 500
	b.handleOne(t, raw, at(2*time.Second))
	if a, ok := b.ruleSigns(at(2 * time.Second)); ok && a.kind == actMultiSellChoose {
		t.Fatalf("ruleSigns chose %x off list 500", a.payload)
	}
	b.handleOne(t, priestShopPage, at(3*time.Second))
	if a, ok := b.ruleSigns(at(3 * time.Second)); !ok || a.kind != actMultiSellChoose {
		t.Fatalf("ruleSigns = %d %v, want a MultiSellChoose on list 52469", a.kind, ok)
	}
}
