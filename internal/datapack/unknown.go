package datapack

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/zone"
)

// namedUnknown is how many unknown names UnknownNames spells out: an
// attribute new in every row of a table would else make a message of
// thousands of lines.
const namedUnknown = 10

// UnknownNames is the error of those problems that are an element or an
// attribute the server's loaders do not read, in a table bots use: the sign
// of a datapack of another server release, which would be read wrong. It
// names the file and the name, each pair once. Rows left out, unresolved
// values and the names in a zone file bots do not read are no reason to
// stop: with none but those it is nil.
func UnknownNames(problems []sharedxml.Problem) error {
	type name struct{ file, element, attr string }
	seen := map[name]bool{}
	var named []string
	for _, p := range problems {
		if p.Kind != sharedxml.UnknownElement && p.Kind != sharedxml.UnknownAttribute || unusedZoneFile(p.File) {
			continue
		}
		n := name{p.File, p.Element, p.Attr}
		if seen[n] {
			continue
		}
		seen[n] = true
		if len(seen) <= namedUnknown {
			named = append(named, p.String())
		}
	}
	if len(seen) == 0 {
		return nil
	}
	if more := len(seen) - len(named); more > 0 {
		named = append(named, fmt.Sprintf("and %d more", more))
	}
	return fmt.Errorf("datapack: names this build does not read, is the datapack of another server release? (docs/home.md): %s", strings.Join(named, "; "))
}

// unusedZoneFile reports whether path is a zone file bots take no zones
// from. The server's loader reads every file of the zones directory, so it
// reports their names too; every other table it is asked for, bots use.
func unusedZoneFile(path string) bool {
	if filepath.Base(filepath.Dir(path)) != "zones" {
		return false
	}
	typ, ok := zone.ParseType(strings.TrimSuffix(filepath.Base(path), ".xml"))
	return ok && typ != waterFile && !slices.Contains(combatFiles, typ)
}
