package warehouse

// Queued reports whether source s has a private request queued, waiting for its turn:
// the market's chainPending asks it of the chain's source, which Ahead (the sources
// before s) cannot tell. Off: false.
func (w *Warehouse) Queued(s Source) bool {
	return w != nil && s < sources && !empty(w.queue[s])
}
