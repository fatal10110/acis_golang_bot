package datapack

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/fatal10110/acis_golang/shared/commons/textfmt"
	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/multisell"
)

// Multisell is one multisell list (multisell/<name>.xml): the NPCs that
// open it and its exchange rows.
type Multisell struct {
	// Name is the file name without ".xml", the list's identity on the
	// server (which keys the list by a hash of it).
	Name string
	// ApplyTaxes is the list's applyTaxes attribute (false when absent):
	// on such a list every tax ingredient costs its count plus the castle
	// tax on it (model/multisell/multisell.go).
	ApplyTaxes bool
	// NPCs are the template ids of <npcs><npc>, in file order; nil for none.
	NPCs []int32
	// Rows are its <item> rows in file order.
	Rows []MultisellRow
}

// MultisellRow is one <item> of a multisell list: what the player gives and
// what the player gets.
type MultisellRow = multisell.Entry

// MultisellItem is one <ingredient> or <production>: an item template and
// its count. TaxIngredient marks an ingredient the castle tax is charged
// in, only on an ApplyTaxes list.
type MultisellItem = multisell.Ingredient

// LoadMultisells reads every *.xml multisell file directly under dir with
// the server's loader: every list in file name order. The server keys a
// list by a hash of its file name and keeps no name, so the names are the
// files' here; two files of one hash fail the load.
func LoadMultisells(dir string, opts ...sharedxml.Option) ([]Multisell, error) {
	// No item table: the views hold ids and counts, and a template
	// attached to an ingredient would keep every item template alive.
	table, err := sharedxml.LoadMultiSellLists(dir, nil, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	paths, err := xmlFiles(dir, "multisell")
	if err != nil {
		return nil, err
	}
	if table.Len() != len(paths) {
		return nil, fmt.Errorf("datapack: %s: %d multisell files make %d lists", dir, len(paths), table.Len())
	}
	out := make([]Multisell, 0, len(paths))
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".xml")
		list, ok := table.Get(textfmt.LegacyStringHash(name))
		if !ok {
			return nil, fmt.Errorf("datapack: %s: no list of this name's hash", path)
		}
		out = append(out, Multisell{Name: name, ApplyTaxes: list.ApplyTaxes, NPCs: list.NPCIDs, Rows: list.Entries})
	}
	return out, nil
}
