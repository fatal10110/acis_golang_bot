package datapack

import (
	"regexp"
	"strings"
)

// pageBypass is an html page's NPC dialog link: a bypass action, with or
// without -h, whose command follows npc_%objectId%_ up to the closing
// quote. The client sends that command back as npc_<objectId>_<command>.
var pageBypass = regexp.MustCompile(`bypass\s+(?:-h\s+)?npc_%objectId%_([^"]*)"`)

// PageBypasses returns the NPC dialog commands the links of an html page
// send, in page order, each trimmed of spaces: "Multisell_Shadow",
// "Link common/duals_01.htm", "multisell 1001". The page's text is what the
// server's page cache answers (Datapack.HTML).
func PageBypasses(page string) []string {
	var out []string
	for _, m := range pageBypass.FindAllStringSubmatch(page, -1) {
		if cmd := strings.TrimSpace(m[1]); cmd != "" {
			out = append(out, cmd)
		}
	}
	return out
}
