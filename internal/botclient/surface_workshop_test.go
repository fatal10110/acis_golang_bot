package botclient

import "testing"

// TestStockOf: the stock a workshop set is read back as a copy, per owner, none for another.
func TestStockOf(t *testing.T) {
	r := NewStoreRegistry([]Point{{}}, nil, 5, 50)
	var c StockCount
	c.SetItem(1869)
	c.SetCount(7)
	r.SetStock(11, []StockCount{c})
	got := r.StockOf(11)
	if len(got) != 1 || got[0].Item() != 1869 || got[0].Count() != 7 {
		t.Fatalf("stock %+v, want 7 of 1869", got)
	}
	got[0].SetCount(1)
	if r.StockOf(11)[0].Count() != 7 {
		t.Error("the stock read back is not a copy")
	}
	if r.StockOf(12) != nil {
		t.Error("another owner has a stock")
	}
}
