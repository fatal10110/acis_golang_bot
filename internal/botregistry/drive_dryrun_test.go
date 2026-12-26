package botregistry

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// driveKillSeconds is the seconds a bot of the dry run takes for a kill: the measured average of the
// run 54a3822, 593,000 kills in about 24 hours by 1000 bots, 24.7 kills a bot an hour (146 s a kill,
// walking, resting and the fights between them counted), the same against every monster.
const driveKillSeconds = 146

// Every count of workshops that know a recipe is an estimate (the workshops less those that want the
// scroll), not the game database's. TestDriveDryRun is the drive's dry run on the data of the run 54a3822 (docs/recipe-drive.md): for each
// recipe of Create Item 4 armor, the workshops that know it (the run's workshops less those that want
// it on market-final.json), the source the drive picks for the 1000 bots of bots-final-live.json at the
// live server's rates (100, 1, 1000) and the level rule, the group it sends (the levels only) and the
// expected hours to find the scrolls two workshops still lack. It logs aggregates only, no name and no
// account, and asserts the plan is not empty. It skips without BOT_DATAPACK_XML (the server's
// aCis_datapack/data/xml) and BOT_DRIVE_RUN (the run's directory, /mnt/e/acis-bots/logs/run-54a3822).
func TestDriveDryRun(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_DRIVE_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_DRIVE_RUN not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	spots := dp.Spots()
	catalog := buildDriveCatalog(tm, spots, driveDryRates)
	if len(catalog) == 0 {
		t.Fatal("no recipe of the drive in the datapack")
	}
	var market struct {
		Wants []struct {
			ID        int32   `json:"id"`
			Workshops []int32 `json:"workshops"`
		} `json:"wants"`
	}
	readJSON(t, filepath.Join(run, "market-final.json"), &market)
	wanting := make(map[int32]int)
	for _, w := range market.Wants {
		wanting[w.ID] = len(w.Workshops)
	}
	var bots []struct {
		Preset string `json:"preset"`
		Live   struct {
			State    string           `json:"state"`
			ClassID  int32            `json:"class_id"`
			Level    int32            `json:"level"`
			Position botclient.Point  `json:"position"`
			Town     *botclient.Point `json:"town"`
			Build    struct {
				Role   string  `json:"role"`
				Skills []int32 `json:"skills"`
				Heals  []int32 `json:"heals"`
			} `json:"build"`
		} `json:"live"`
	}
	// The run's bots: the live snapshot (54a3822) or the final one (59b103b, the recipe night).
	botsFile := filepath.Join(run, "bots-final-live.json")
	if _, err := os.Stat(botsFile); err != nil {
		botsFile = filepath.Join(run, "bots-final.json")
	}
	readJSON(t, botsFile, &bots)

	// The fleet as the planner reads it: every bot of the run on the new brain.
	workshops := 0
	var cands []botparty.Candidate
	for i, b := range bots {
		if b.Preset == botparty.PresetWorkshop {
			workshops++
		}
		if b.Live.State != "online" || b.Live.Town == nil {
			continue
		}
		c := botparty.Candidate{
			Account: fmt.Sprintf("b%d", i), Character: fmt.Sprintf("C%d", i), Preset: b.Preset, ClassID: b.Live.ClassID, Level: b.Live.Level,
			Heals: len(b.Live.Build.Heals) > 0, HP: 1, Online: true, Attacks: b.Live.Build.Role == "damage" || b.Live.Build.Role == "",
			Spoils:   slices.Contains(b.Live.Build.Skills, 254),
			Position: partyPoint(b.Live.Position), DriveBrain: true,
		}
		town := partyPoint(*b.Live.Town)
		c.Town = &town
		tr := namedTraits(b.Preset)
		c.PlaysParty, c.SeatsHealer, c.PlaysSupport, c.KeepersOnly, c.ReceivesByTargets = true, tr.SeatsHealer, tr.PlaysSupport, tr.KeepersOnly, tr.ReceivesByTargets
		cands = append(cands, c)
	}
	var recipes []botparty.DriveRecipe
	for _, c := range catalog {
		if len(c.sources) == 0 {
			continue
		}
		knowers := workshops
		if n, ok := wanting[c.scroll]; ok {
			knowers = max(workshops-n, 0)
		}
		recipes = append(recipes, botparty.DriveRecipe{Scroll: c.scroll, Recipe: c.recipe, Knowers: knowers, Sources: c.sources})
	}
	// Each bot reports its kill time against the monsters of the board's watch (driveWatch, the rule
	// the organizer publishes by), on the spots that hold them, whatever its level over them (the
	// bot's rule in internal/brain/market/drive.go). What the dry run assumes: the kill time (the same
	// against every monster); the fight model and the walk are not applied, every spot holding the
	// monster is listed as walkable and passed.
	// The parts of the recipes some workshop knows (#1575): one entry each, ahead of the recipes.
	var partRecipes []botparty.DriveRecipe
	var partCatalog []driveCatalog
	for _, c := range catalog {
		knowers := workshops
		if n, ok := wanting[c.scroll]; ok {
			knowers = max(workshops-n, 0)
		}
		if c.part != 0 && len(c.partSources) > 0 && knowers > 0 {
			// The units one workshop wants (#1587): the parts of driveDryPieces pieces, none covered.
			partRecipes = append(partRecipes, botparty.DriveRecipe{Scroll: c.part, Recipe: c.recipe, Knowers: knowers, Part: true, Units: driveDryPieces * int(c.partCount), Sources: c.partSources})
			partCatalog = append(partCatalog, c)
		}
	}
	watch := driveWatch(slices.Concat(partRecipes, recipes))
	var kills []botparty.OrderKill
	for _, npc := range watch {
		var makers []string
		for _, sp := range driveSpots(spots, npc) {
			makers = append(makers, sp.Spot)
		}
		kills = append(kills, botparty.OrderKill{NPC: npc, Seconds: driveKillSeconds, Spots: makers})
	}
	for i := range cands {
		cands[i].OrderKills = slices.Clone(kills)
		if cands[i].Preset != botparty.PresetWorkshop {
			for _, r := range slices.Concat(partRecipes, recipes) {
				cands[i].Sells = append(cands[i].Sells, r.Scroll)
			}
		}
	}
	p := botparty.DefaultPolicy()
	p.FormPerPass = 0
	p.Drive.Bots = p.Size

	var open, done, planned int
	var hours []float64
	var lines []string
	for _, r := range recipes {
		name := tm.ItemNames()[r.Scroll]
		if r.Knowers >= botparty.DriveKnowers {
			done++
			continue
		}
		open++
		st, _ := botparty.PlanDrive(botparty.State{}, slices.Clone(cands), nil, []botparty.DriveRecipe{r}, p, t0)
		if len(st.Parties) == 0 {
			lines = append(lines, fmt.Sprintf("%d %q: %d of %d workshops know it (estimate), %d sources, no group of the fleet hunts it", r.Scroll, name, r.Knowers, workshops, len(r.Sources)))
			continue
		}
		pt := st.Parties[0]
		var levels []int32
		accounts := []string{pt.Leader.Account}
		for _, m := range pt.Members {
			accounts = append(accounts, m.Account)
		}
		for _, a := range accounts {
			for _, c := range cands {
				if c.Account == a {
					levels = append(levels, c.Level)
				}
			}
		}
		h := float64(botparty.DriveKnowers-r.Knowers) / pt.Worth
		planned++
		hours = append(hours, h)
		lines = append(lines, fmt.Sprintf("%d %q: %d of %d workshops know it (estimate); source npc %d level %d at %s; group levels %v; %.4f scrolls an hour; %.1f hours for %d",
			r.Scroll, name, r.Knowers, workshops, pt.Hunt.NPC, pt.Hunt.Level, pt.Hunt.Spot, levels, pt.Worth, h, botparty.DriveKnowers-r.Knowers))
	}
	slices.Sort(lines)
	t.Logf("parts of the known recipes:\n%s", strings.Join(partLines(t, tm, cands, partRecipes, partCatalog, p), "\n"))
	t.Logf("watch: %d monsters of the %d missing recipes' best %d sources each", len(watch), open, driveWatchSources)
	t.Logf("fleet: %d bots online, %d workshops; kill %d s; rates 100/1/1000; drive recipes %d: %d done (two workshops know them), %d missing, %d with a group",
		len(cands), workshops, driveKillSeconds, len(recipes), done, open, planned)
	t.Logf("recipes:\n%s", strings.Join(lines, "\n"))
	// The armor recipes of the drive's level with no spawned source (no spot holds a monster that
	// drops or spoils the scroll) are left out of the catalog: say which.
	inCatalog := make(map[int32]bool, len(catalog))
	for _, c := range catalog {
		inCatalog[c.scroll] = true
	}
	var unsourced []string
	for _, r := range tm.Recipes() {
		if gear, ok := tm.Gear()[r.Product.ItemID]; ok && r.Level == DriveLevel && r.ScrollID != 0 && armorPiece(gear.Tmpl()) && !inCatalog[r.ScrollID] {
			unsourced = append(unsourced, fmt.Sprintf("%d %q", r.ScrollID, tm.ItemNames()[r.ScrollID]))
		}
	}
	slices.Sort(unsourced)
	t.Logf("armor recipes of craft level %d with no spawned source, skipped: %d\n%s", DriveLevel, len(unsourced), strings.Join(unsourced, "\n"))
	if len(hours) > 0 {
		slices.Sort(hours)
		t.Logf("hours to the scrolls: min %.1f median %.1f max %.1f", hours[0], hours[len(hours)/2], hours[len(hours)-1])
	}
}

// driveDryRates are the live server's drop rates.
var driveDryRates = botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}

// driveDryPieces is how many pieces' parts the dry run prices.
const driveDryPieces = 3

// firstFind is the wait for a group's first find of a part: the monsters it kills until one gives the
// part, and the minutes that takes. perKill is the parts a kill gives after the level rule, over the
// server's rolls a kill (rolls), each giving one part at most, and perHour the group's parts an hour
// (Party.Worth). A kill gives several parts at high rates, so the wait is longer than 60/perHour. A
// spoil is one roll: its kills are the spoiled ones, and the chance to land is in perHour. No find:
// +Inf.
func firstFind(perKill, rolls, perHour float64) (kills, minutes float64) {
	if perKill <= 0 || rolls <= 0 || perHour <= 0 {
		return math.Inf(1), math.Inf(1)
	}
	hit := 1 - math.Pow(1-min(perKill/rolls, 1), rolls)
	return 1 / hit, 60 * perKill / (perHour * hit)
}

// partLines are, per known recipe whose part the drive hunts, the source, the group (the levels only),
// the wait for its first find (firstFind) and the expected hours for the parts of driveDryPieces
// pieces at the group's rate. The group is the one the planner forms for the part alone. A part with
// no group of the fleet says so.
func partLines(t *testing.T, tm *botclient.TravelMap, cands []botparty.Candidate, parts []botparty.DriveRecipe, cat []driveCatalog, p botparty.Policy) []string {
	t.Helper()
	var lines []string
	var hunted int
	for i, r := range parts {
		c := cat[i]
		name := tm.ItemNames()[tm.Recipes()[r.Recipe].Product.ItemID]
		st, _ := botparty.PlanDrive(botparty.State{}, slices.Clone(cands), nil, []botparty.DriveRecipe{r}, p, t0)
		if len(st.Parties) == 0 {
			lines = append(lines, fmt.Sprintf("%q recipe %d: part %d x%d, %d workshops know it (estimate), %d sources, no group of the fleet hunts it", name, r.Recipe, c.part, c.partCount, r.Knowers, len(r.Sources)))
			continue
		}
		hunted++
		pt := st.Parties[0]
		var levels []int32
		var top int32 // the highest attacker's level, which cuts the drops (DropShare)
		accounts := []string{pt.Leader.Account}
		for _, m := range pt.Members {
			accounts = append(accounts, m.Account)
		}
		for _, a := range accounts {
			for _, cd := range cands {
				if cd.Account == a {
					levels = append(levels, cd.Level)
					if cd.Attacks {
						top = max(top, cd.Level)
					}
				}
			}
		}
		kind, rolls, killed := "drop", math.Ceil(driveDryRates.Item), "kills"
		var perKill float64
		// A monster that both drops and spoils the part is told by its likelier kind.
		if i := slices.IndexFunc(r.Sources, func(s botparty.DriveSource) bool { return s.NPC == pt.Hunt.NPC }); i >= 0 {
			perKill = r.Sources[i].Finds * botparty.DropShare(top, pt.Hunt.Level)
			if r.Sources[i].Spoil {
				kind, rolls, killed = "spoil", math.Ceil(driveDryRates.Spoil), "spoiled kills"
			}
		}
		kills, minutes := firstFind(perKill, rolls, pt.Worth)
		need := float64(driveDryPieces * c.partCount)
		lines = append(lines, fmt.Sprintf("%q recipe %d: part %d x%d, %d workshops know it (estimate); %s source npc %d level %d at %s; group levels %v; %.2f parts an hour; first find after %.0f %s, %.1f minutes; %.2f hours for %d parts (%d pieces)",
			name, r.Recipe, c.part, c.partCount, r.Knowers, kind, pt.Hunt.NPC, pt.Hunt.Level, pt.Hunt.Spot, levels, pt.Worth, kills, killed, minutes, need/pt.Worth, int(need), driveDryPieces))
	}
	if hunted == 0 && len(parts) > 0 {
		t.Error("no group of the fleet hunts any part")
	}
	slices.Sort(lines)
	return lines
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
