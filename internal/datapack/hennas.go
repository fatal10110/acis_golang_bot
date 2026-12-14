package datapack

import (
	"fmt"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/henna"
)

// Henna is one dye symbol (hennas.xml <henna>): the dye a draw takes, the
// draw price, the base stats it changes and the classes that may wear it.
type Henna = henna.Henna

// LoadHennas reads hennas.xml at path with the server's loader: every symbol
// by its id, a later symbol of the same id replacing the earlier one.
func LoadHennas(path string, opts ...sharedxml.Option) (map[int32]Henna, error) {
	table, err := sharedxml.LoadHennas(path, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	out := make(map[int32]Henna, table.Len())
	for _, h := range table.All() {
		out[int32(h.SymbolID)] = h
	}
	return out, nil
}
