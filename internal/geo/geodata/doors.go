package geodata

import (
	"errors"
	"fmt"
	"log/slog"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/door"
)

// LoadDoors reads doors.xml at path into the static door templates with the
// server's loader. A door with a footprint corner out of the world is left
// out, as on the server, and logged; a name the loader does not read is
// logged too.
func LoadDoors(path string, log *slog.Logger) (*door.Table, error) {
	table, err := sharedxml.LoadDoors(path, sharedxml.OnProblem(func(p sharedxml.Problem) {
		var out *sharedxml.OutOfWorldDoorError
		if errors.As(p.Err, &out) {
			log.Error("geodata: skipping out-of-world door", "door_id", out.ID, "file", p.File)
			return
		}
		log.Warn("geodata: doors", "problem", p.String())
	}))
	if err != nil {
		return nil, fmt.Errorf("geodata: %w", err)
	}
	return table, nil
}
