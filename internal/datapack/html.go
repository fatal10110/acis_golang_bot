package datapack

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// pageBypass is an html page's NPC dialog link: a bypass action, with or
// without -h, whose command follows npc_%objectId%_ up to the closing
// quote. The client sends that command back as npc_<objectId>_<command>.
var pageBypass = regexp.MustCompile(`bypass\s+(?:-h\s+)?npc_%objectId%_([^"]*)"`)

// LoadPageBypasses reads the html page at page, a path under htmlDir such
// as "merchant/30084.htm" (what a Link command names after data/html/),
// and returns the NPC dialog commands its links send, in page order, each
// trimmed of spaces: "Multisell_Shadow", "Link common/duals_01.htm",
// "multisell 1001". A page path climbing out with "..", which the server
// refuses (npc/dialog_command.go ParseDialogCommand), fails; a missing page
// fails with an error wrapping fs.ErrNotExist.
func LoadPageBypasses(htmlDir, page string) ([]string, error) {
	if strings.Contains(page, "..") {
		return nil, fmt.Errorf("datapack: html page %q climbs out of the html directory", page)
	}
	data, err := os.ReadFile(filepath.Join(htmlDir, filepath.FromSlash(page)))
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	var out []string
	for _, m := range pageBypass.FindAllSubmatch(data, -1) {
		if cmd := strings.TrimSpace(string(m[1])); cmd != "" {
			out = append(out, cmd)
		}
	}
	return out, nil
}
