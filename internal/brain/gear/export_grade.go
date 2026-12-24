package gear

// What the market's demand reads down into gear that was unexported (#1500).

// NextGrade is the grade of the next grade jump and whether the bot's level is in its window:
// within GearPolicy.SaveBefore levels below the level that grade's Expertise comes at
// (nextGrade). Off: 0, false.
func (g *Gear) NextGrade() (int32, bool) {
	if !g.on() {
		return 0, false
	}
	return g.nextGrade()
}
