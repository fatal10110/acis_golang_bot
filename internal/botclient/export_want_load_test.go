package botclient

import "time"

// BoardWantFull reports whether a want of item on r at now is marked past its workshop's load
// (WantPiece.Full), and whether the board holds a want of it at all.
func BoardWantFull(r *StoreRegistry, item int32, now time.Time) (full, wanted bool) {
	v, _ := r.Snapshot(0, now)
	for _, w := range v.wants {
		if w.item == item {
			full, wanted = full || w.full, true
		}
	}
	return full, wanted
}

// BoardMarkWant has owner want units of item at price on r, marked past its load or not.
func BoardMarkWant(r *StoreRegistry, owner, item int32, units int32, price int64, full bool, now time.Time) {
	r.SetWants(owner, []WantPiece{{item: item, units: units, price: price, full: full}})
	BoardLedger(r, now)
}
