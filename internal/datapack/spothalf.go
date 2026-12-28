package datapack

// Half is the half of the in-game day a maker's monsters are spawned in.
type Half uint8

const (
	// AllDay is a maker the day and night switch leaves alone.
	AllDay Half = iota
	// DayOnly is a maker the server keeps on by day alone, NightOnly by night.
	DayOnly
	NightOnly
)

// half is m's half. The server's on_day_night_spawn maker alone reads the time
// of day: its memo IsNight 1 keeps it on by night, 0 by day.
func (m *Maker) half() Half {
	v, ok := m.Params["IsNight"]
	switch {
	case m.AIType != "on_day_night_spawn" || !ok:
		return AllDay
	case v == "1":
		return NightOnly
	}
	return DayOnly
}
