package botclient

// The seam of the spec of the demand orders a bot publishes
// (spec_status_orders_test.go).

// OrdersComputed is how many answers of the demand orders r's current ledger
// has computed: those that missed its shared memo.
func OrdersComputed(r *StoreRegistry) int64 { return r.Ledger().memo.computes.Load() }
