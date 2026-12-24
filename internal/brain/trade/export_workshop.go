package trade

// TakesHandover reports whether the workshop would claim posted hand-over e (takesHandover): a
// crafting one's when it takes its rows, a project's when it can register the scroll now, a sale's
// when it buys the scroll and the adena past its workshop tier's floor pays the price, a customer
// sale's when it wants the item at that price. The workshop's rotation reads it to cut its hunting
// spell for a sale and to keep off the farm path. Off: false.
func (t *Trade) TakesHandover(e Handover) bool { return t.on() && t.takesHandover(e) }
