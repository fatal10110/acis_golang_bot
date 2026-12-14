package geodata

import (
	"errors"
	"fmt"
	"log/slog"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// LoadDoors reads doors.xml at path into the static door templates with the
// server's loader. A door with a footprint corner out of the world is left
// out, as on the server, and logged. A name the loader does not read fails
// the load, naming the file and the name (datapack.UnknownNames): bots plan
// their routes around these doors.
func LoadDoors(path string, log *slog.Logger) (*door.Table, error) {
	var problems []sharedxml.Problem
	table, err := sharedxml.LoadDoors(path, sharedxml.OnProblem(func(p sharedxml.Problem) {
		problems = append(problems, p)
		var out *sharedxml.OutOfWorldDoorError
		if errors.As(p.Err, &out) {
			log.Error("geodata: skipping out-of-world door", "door_id", out.ID, "file", p.File)
			return
		}
		log.Warn("geodata: doors", "problem", p.String())
	}))
	if unknown := datapack.UnknownNames(problems); unknown != nil {
		return nil, fmt.Errorf("geodata: %w", errors.Join(err, unknown))
	}
	if err != nil {
		return nil, fmt.Errorf("geodata: %w", err)
	}
	return table, nil
}
