package botregistry

import (
	"encoding/json"
	"fmt"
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

// TestDriveDryRun is the drive's dry run on the data of the run 54a3822 (docs/recipe-drive.md): for each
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
	catalog := buildDriveCatalog(tm, spots, botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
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
	readJSON(t, filepath.Join(run, "bots-final-live.json"), &bots)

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
	watch := driveWatch(recipes)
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
			for _, r := range recipes {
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
			lines = append(lines, fmt.Sprintf("%d %q: %d of %d workshops know it, %d sources, no group of the fleet hunts it", r.Scroll, name, r.Knowers, workshops, len(r.Sources)))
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
		lines = append(lines, fmt.Sprintf("%d %q: %d of %d workshops know it; source npc %d level %d at %s; group levels %v; %.4f scrolls an hour; %.1f hours for %d",
			r.Scroll, name, r.Knowers, workshops, pt.Hunt.NPC, pt.Hunt.Level, pt.Hunt.Spot, levels, pt.Worth, h, botparty.DriveKnowers-r.Knowers))
	}
	slices.Sort(lines)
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
