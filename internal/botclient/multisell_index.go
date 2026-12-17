package botclient

import (
	"slices"
	"strconv"
	"strings"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// multisellList is a multisell list the dialog of a spawned NPC opens
// (indexMultisells): what a multisell source plans with. The offline
// index plans; a trip trusts only the MultiSellList the server sends.
type multisellList struct {
	// name is the list's file name without ".xml", what the bypass
	// "multisell <name>" sends, and id its wire id
	// (botwire.MultiSellListID), what MultiSellList carries and
	// MultiSellChoose sends back.
	name string
	id   int32
	// applyTaxes is the list's applyTaxes: its tax ingredients cost the
	// castle tax on top.
	applyTaxes bool
	// rows are its exchange rows in file order.
	rows []datapack.MultisellRow
	// reach are the spawned NPCs whose dialog opens it, by NPC id.
	reach []MultisellReach
}

// MultisellReach is how the dialog of one spawned NPC opens a list.
type MultisellReach struct {
	npc int32
	// bypasses are the dialog commands from the NPC's first chat page to
	// the list, each sent as npc_<objectId>_<command>; the last opens it.
	bypasses []string
	// minLevel and maxLevel bound the talker levels the path holds for, 0
	// for no bound: Multisell_Shadow picks its page by the talker's level.
	minLevel, maxLevel int
}

// MultisellSource is one row of a multisell list that makes an item.
type MultisellSource struct {
	list *multisellList
	// entry is the row's index in the list's file order.
	entry int
}

// multisellSources are the multisell rows that make item, in list file
// order then row order: nil when no list a spawned NPC opens makes it.
func (m *TravelMap) multisellSources(item int32) []MultisellSource {
	return m.multisells[item]
}

// multisellHops caps the pages a dialog path walks through before the
// command that opens a list. The shipped pages need two: the first chat
// page and a Link or Multisell_Shadow page.
const multisellHops = 3

// ChatDirs maps the NPC types whose first chat page the server reads
// from their type's html folder (npc/folk_chat.go folkChats) to it, for
// the types that open a gear multisell. A type absent here reads
// data/html/default (Folk, the blacksmiths of list 1001). The types whose
// first page comes from game state (a Seven Signs priest, a castle NPC)
// are left out of the index (indexMultisells).
var ChatDirs = map[string]string{
	"Merchant":   "merchant",
	"Fisherman":  "fisherman",
	"Trainer":    "trainer",
	"Adventurer": "adventurer_guildsman",
	"Folk":       "default",
}

// shadowPages are the pages Multisell_Shadow opens by the talker's level
// (npc/folk_bypass.go merchantMultisell): under 40, 40-45, 46-51 and 52
// on.
var shadowPages = []struct {
	page               string
	minLevel, maxLevel int
}{
	{"common/shadow_item-lowlevel.htm", 0, 39},
	{"common/shadow_item_mi_c.htm", 40, 45},
	{"common/shadow_item_hi_c.htm", 46, 51},
	{"common/shadow_item_b.htm", 52, 0},
}

// indexMultisells indexes, per product template, the rows of the
// multisell lists a spawned NPC's dialog opens, read from the html pages
// of dp.HTML as the bot plays them: a page of an NPC the list names
// links "multisell <name>" directly, or after Link and Chat steps, or a
// merchant's Multisell_Shadow opens the page of the talker's level band
// that links it. The inventory-only and newbie commands (exc_multisell,
// Exc_Multisell, Newbie_Exc_Multisell) do not count, nor does an
// unspawned NPC, a page without the link, or a list naming no NPC (which
// any NPC may open, but no page is read for it). nil without an html
// directory.
func indexMultisells(dp *datapack.Datapack, spawns map[int32][]Point) map[int32][]MultisellSource {
	if dp.HTML == nil {
		return nil
	}
	pages := MultisellPages{html: dp.HTML, cache: make(map[string]MultisellPage)}
	opens := make(map[int32]map[string]MultisellReach)
	out := make(map[int32][]MultisellSource)
	for _, ms := range dp.Multisells {
		npcs := slices.Clone(ms.NPCs)
		slices.Sort(npcs)
		npcs = slices.Compact(npcs)
		var reach []MultisellReach
		for _, npc := range npcs {
			if len(spawns[npc]) == 0 {
				continue
			}
			lists, ok := opens[npc]
			if !ok {
				lists = pages.opens(npc, dp.NPCs[npc].Type)
				opens[npc] = lists
			}
			if r, ok := lists[ms.Name]; ok {
				reach = append(reach, r)
			}
		}
		if len(reach) == 0 {
			continue
		}
		list := &multisellList{name: ms.Name, id: botwire.MultiSellListID(ms.Name), applyTaxes: ms.ApplyTaxes, rows: ms.Rows, reach: reach}
		for i, row := range ms.Rows {
			for _, p := range row.Products {
				src := MultisellSource{list: list, entry: i}
				if !slices.Contains(out[p.ItemID], src) {
					out[p.ItemID] = append(out[p.ItemID], src)
				}
			}
		}
	}
	return out
}

// MultisellPages reads the html pages the travel map walks (indexMultisells,
// servedShops, warehouseKeepers), each once.
type MultisellPages struct {
	html  *sharedxml.HTML
	cache map[string]MultisellPage
}

// MultisellPage is one page read: its dialog commands, and whether it
// read at all.
type MultisellPage struct {
	bypasses []string
	found    bool
}

// read reads page; a page that does not read (missing, or climbing out
// with "..") is not found and links nothing.
func (p MultisellPages) read(page string) MultisellPage {
	if pg, ok := p.cache[page]; ok {
		return pg
	}
	text, found := p.html.Get(page)
	pg := MultisellPage{bypasses: datapack.PageBypasses(text), found: found}
	p.cache[page] = pg
	return pg
}

// chatPage is chat page val of an NPC of template npc whose pages are in
// dir (npc/folk_chat.go chatPage): <npc>.htm for 0, else <npc>-<val>.htm;
// a page missing from data/html/default reads npcdefault.htm.
func (p MultisellPages) chatPage(dir string, npc int32, val int) string {
	name := strconv.Itoa(int(npc))
	if val != 0 {
		name += "-" + strconv.Itoa(val)
	}
	page := dir + "/" + name + ".htm"
	if dir == "default" && !p.read(page).found {
		return "npcdefault.htm"
	}
	return page
}

// opens walks the dialog of NPC template npc of type typ, breadth first
// from its first chat page through at most multisellHops pages, and
// returns, by list name, the shortest path to each multisell list it
// opens.
func (p MultisellPages) opens(npc int32, typ string) map[string]MultisellReach {
	dir, ok := ChatDirs[typ]
	if !ok {
		return nil
	}
	merchant := typ == "Merchant" || typ == "Fisherman"
	type step0 struct {
		page               string
		minLevel, maxLevel int
	}
	type step struct {
		page               string
		bypasses           []string
		minLevel, maxLevel int
	}
	var queue []step
	seen := make(map[step0]bool)
	visit := func(page string, path []string, minLevel, maxLevel int) {
		key := step0{page, minLevel, maxLevel}
		if seen[key] {
			return
		}
		seen[key] = true
		queue = append(queue, step{page: page, bypasses: path, minLevel: minLevel, maxLevel: maxLevel})
	}
	visit(p.chatPage(dir, npc, 0), nil, 0, 0)
	out := make(map[string]MultisellReach)
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, cmd := range p.read(at.page).bypasses {
			path := append(slices.Clip(at.bypasses), cmd)
			if name, ok := multisellName(cmd, merchant); ok {
				if _, done := out[name]; !done {
					out[name] = MultisellReach{npc: npc, bypasses: path, minLevel: at.minLevel, maxLevel: at.maxLevel}
				}
				continue
			}
			if len(path) >= multisellHops {
				continue
			}
			switch {
			case merchant && strings.EqualFold(strings.Fields(cmd)[0], "Multisell_Shadow"):
				if at.minLevel == 0 && at.maxLevel == 0 {
					for _, sp := range shadowPages {
						visit(sp.page, path, sp.minLevel, sp.maxLevel)
					}
				}
			case strings.HasPrefix(cmd, "Chat"):
				// The page number starts at the sixth character; one that
				// does not parse is page 0 (npc/dialog_command.go).
				val := 0
				if len(cmd) > len("Chat ") {
					if n, err := strconv.ParseInt(cmd[len("Chat "):], 10, 32); err == nil {
						val = int(n)
					}
				}
				visit(p.chatPage(dir, npc, val), path, at.minLevel, at.maxLevel)
			case strings.HasPrefix(cmd, "Link") && len(cmd) > len("Link "):
				visit(strings.TrimSpace(cmd[len("Link "):]), path, at.minLevel, at.maxLevel)
			}
		}
	}
	return out
}

// multisellName is the list cmd opens with every row shown, as the server
// reads it (npc/folk_bypass.go): "multisell <name>" at any NPC, and, at a
// merchant, "Multisell <name>" in any case. ok is false for every other
// command, the inventory-only and newbie ones included.
func multisellName(cmd string, merchant bool) (string, bool) {
	if merchant {
		words := strings.Fields(cmd)
		if len(words) >= 2 && strings.EqualFold(words[0], "Multisell") {
			return words[1], true
		}
		return "", false
	}
	if rest, ok := strings.CutPrefix(cmd, "multisell"); ok {
		if name := strings.TrimSpace(rest); name != "" {
			return name, true
		}
	}
	return "", false
}
