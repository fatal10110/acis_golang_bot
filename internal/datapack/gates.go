package datapack

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// residenceFiles are the datapack files that list a residence's gates: the
// clan halls' and the castles'. Their ids do not overlap (Zone.ResidenceID).
var residenceFiles = []string{"clanHalls.xml", "castles.xml"}

// LoadResidenceGates reads the door names of each residence's <gates> from
// xmlDir's clanHalls.xml and castles.xml, by residence id. The server opens a
// siege hall's gates for its siege and closes them again (server
// clanhall/halls.go). A file the datapack does not have lists no gates.
func LoadResidenceGates(xmlDir string) (map[int][]string, error) {
	gates := map[int][]string{}
	for _, name := range residenceFiles {
		data, err := os.ReadFile(filepath.Join(xmlDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("datapack: residence gates: %w", err)
		}
		var list struct {
			Residences []struct {
				ID    int `xml:"id,attr"`
				Gates struct {
					Val string `xml:"val,attr"`
				} `xml:"gates"`
			} `xml:",any"`
		}
		if err := xml.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("datapack: %s: %w", name, err)
		}
		for _, r := range list.Residences {
			for door := range strings.SplitSeq(r.Gates.Val, ";") {
				if door = strings.TrimSpace(door); door != "" {
					gates[r.ID] = append(gates[r.ID], door)
				}
			}
		}
	}
	return gates, nil
}
