package main

import (
	"flag"
	"fmt"
	"math"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// spotTableFlags are -spot-table and -spot-table-death-hours (FE3b, #1111).
type spotTableFlags struct {
	// on turns the shared spot table on.
	on bool
	// deathHours is the hours a death is priced at.
	deathHours float64
}

// addSpotTableFlags adds the spot table's flags to fs, off by default.
func addSpotTableFlags(fs *flag.FlagSet, o *spotTableFlags) {
	fs.BoolVar(&o.on, "spot-table", false, "gather what the bots met at a spot (solo hours and deaths to monsters by spot, level band and role, in memory only) and rank the spots by it: a spot's value an hour is scaled by 1 / (1 + deaths an hour * -spot-table-death-hours); default: off, the spots rank as before (docs/composition.md, FE3b)")
	fs.Float64Var(&o.deathHours, "spot-table-death-hours", botclient.DefaultDeathHours, "with -spot-table, the hours a death is priced at when it scales a spot's value; 0 gathers without scaling")
}

// validate rejects a negative, infinite or NaN price.
func (o *spotTableFlags) validate() error {
	if !(o.deathHours >= 0) || math.IsInf(o.deathHours, 1) {
		return fmt.Errorf("-spot-table-death-hours %g: want a finite number of hours, at least 0", o.deathHours)
	}
	return nil
}

// table is the spot table the flags ask for, nil when off.
func (o *spotTableFlags) table() *botclient.SpotTable {
	if !o.on {
		return nil
	}
	return botclient.NewSpotTable(o.deathHours)
}
