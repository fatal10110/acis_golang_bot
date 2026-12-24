package trade

import "time"

// What the recipe project reads of the hand-over that stays private here (docs/new-brain/project.md).

// HandoverTarget is the board workshops of town, by owner, that could register the open project's
// scroll and cover its chain over inventory inv and private warehouse stock stock (handoverTarget).
// Off: none.
func (t *Trade) HandoverTarget(town int, inv, stock StockByItem, now time.Time) []int32 {
	if !t.on() {
		return nil
	}
	return t.handoverTarget(town, inv, stock, now)
}
