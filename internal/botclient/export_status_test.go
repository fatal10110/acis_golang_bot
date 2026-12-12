package botclient

// The seam of the status board: what a test reads of a brain.

// Status reads the snapshot the brain's link holds. White-box tests call it;
// a spec reads Driver.Bot().Status().
func (b *Brain) Status() Status { return b.cfg.link.board.load() }
