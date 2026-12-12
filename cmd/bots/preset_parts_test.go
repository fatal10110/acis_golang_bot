package main

import (
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// oldPreset is a preset as it was before it became a list of parts (#1119):
// a persona and six flags. oldPresets and oldPreset.brain are that catalog and
// preset.brain, kept as the oracle of TestPresetPartsBuildTheOldConfig until
// #1120 deletes them. The table does not read presets, so a part missing there
// shows.
type oldPreset struct {
	name    string
	persona func() botclient.Persona

	farms, store, walks, inviters, member, projects bool
}

var oldPresets = []oldPreset{
	{name: "farmer", persona: damagePersona, farms: true, walks: true, member: true, projects: true},
	{name: "support", persona: botclient.DefaultPersona, farms: true, walks: true, member: true, projects: true},
	{name: "town", persona: botclient.TownPersona, farms: true, walks: true, projects: true},
	{name: "merchant", persona: merchantPersona, farms: true, store: true, walks: true, member: true, projects: true},
	{name: "crafter", persona: crafterPersona, farms: true, inviters: true, walks: true},
	{name: "workshop", persona: botclient.WorkshopPersona, farms: true, walks: true},
	{name: "pvp", persona: pvpPersona, farms: true, walks: true, member: true, projects: true},
}

func (p oldPreset) brain(s shared) botclient.BrainConfig {
	cfg := botclient.BrainConfig{Persona: p.persona(), Travel: s.travel, CraftBoard: s.board, Ground: s.ground, Raises: s.raises, Challenges: s.challenges}
	cfg.Persona.ClanMember, cfg.Persona.ServitorLines = p.member, s.servitorLines
	if p.projects {
		cfg.Persona.Project = botclient.DefaultProjectPolicy()
	}
	if p.walks {
		cfg.Nav = s.nav
	}
	if s.travel != nil {
		cfg.Persona = s.travel.WithItemIndex(cfg.Persona)
	}
	if p.farms {
		cfg.Spots, cfg.Outcomes = s.spots, s.outcomes
	}
	if s.stores != nil {
		cfg.Market = s.stores
	}
	if p.store && s.stores != nil {
		cfg.Stores = s.stores
		cfg.Persona.Store.Budget = s.storeBudget
	}
	if p.name == presetWorkshop {
		cfg.Stores = s.stores
		if s.workshopBudget > 0 {
			cfg.Persona.Workshop.Budget = s.workshopBudget
		}
	}
	if cfg.Persona.Valuables.Enabled {
		cfg.Ads = s.ads
		if s.valuablesBudget > 0 {
			cfg.Persona.Valuables.Budget = s.valuablesBudget
		}
	}
	if p.inviters && len(s.clanInviters) > 0 {
		cfg.Persona.JoinClan = botclient.AcceptClanFrom(s.clanInviters...)
	}
	if p.name == presetPvP {
		cfg.Persona.SevenSigns = s.sevenSigns
	}
	applyPartyAndAuthority(&cfg, s.claims, s.auth)
	return cfg
}

// dataDiff returns the path of the first difference between the data of a and
// b, "" for none. Pointers must be the same one, so that a shared piece is not
// swapped for a copy; of functions only whether they are nil is compared, the
// rest being probed by the tests of the hooks.
func dataDiff(path string, a, b reflect.Value) string {
	switch a.Kind() {
	case reflect.Func:
		if a.IsNil() != b.IsNil() {
			return path
		}
	case reflect.Pointer:
		if a.Pointer() != b.Pointer() {
			return path
		}
	case reflect.Interface:
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				return path
			}
			return ""
		}
		if a.Elem().Type() != b.Elem().Type() {
			return path
		}
		return dataDiff(path, a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if d := dataDiff(path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i)); d != "" {
				return d
			}
		}
	case reflect.Slice, reflect.Array:
		if a.Kind() == reflect.Slice && a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return path
		}
		for i := range a.Len() {
			if d := dataDiff(path+"[]", a.Index(i), b.Index(i)); d != "" {
				return d
			}
		}
	case reflect.Map:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return path
		}
		for it := a.MapRange(); it.Next(); {
			v := b.MapIndex(it.Key())
			if !v.IsValid() {
				return path
			}
			if d := dataDiff(path+"[]", it.Value(), v); d != "" {
				return d
			}
		}
	default:
		if !a.Equal(b) {
			return path
		}
	}
	return ""
}

// potionTravelMap is a travel map of a datapack with one healing potion, so
// that the item index changes a persona.
func potionTravelMap() *botclient.TravelMap {
	ref := datapack.SkillRef{ID: 2031, Level: 1}
	return botclient.NewTravelMap(&datapack.Datapack{
		EtcItems:  map[int32]datapack.EtcItem{1060: {Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{ref}}},
		Skills:    map[datapack.SkillRef]datapack.Skill{ref: {Effects: []datapack.Effect{{Name: "HealOverTime", StackType: "hp_recover", StackOrder: 1}}}},
		Spawnlist: &datapack.Spawnlist{},
	}, botclient.DefaultSupplyConfig())
}

// TestPresetPartNames: has tells parts apart by name, so no two share one.
func TestPresetPartNames(t *testing.T) {
	seen := map[string]bool{}
	for _, x := range []part{farms, store, walks, inviters, clanMember, projects} {
		if seen[x.name] {
			t.Errorf("two parts named %q", x.name)
		}
		seen[x.name] = true
	}
}

// TestPresetPartsBuildTheOldConfig: every preset's parts build the
// BrainConfig its flags built, over every combination of the shared pieces and
// settings preset.brain reads (#1119).
func TestPresetPartsBuildTheOldConfig(t *testing.T) {
	var got, want []string
	for _, p := range presets {
		got = append(got, p.name)
	}
	for _, p := range oldPresets {
		want = append(want, p.name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("presets %v, want %v", got, want)
	}

	claims := botclient.NewPartyClaims()
	potions := potionTravelMap()
	if p := potions.WithItemIndex(botclient.DefaultPersona()).Potions; slices.Equal(p, botclient.DefaultPersona().Potions) {
		t.Fatalf("potions %v: the travel map does not change them", p)
	}
	travels := []*botclient.TravelMap{nil, {}, potions}

	// toggles each set one piece or setting of shared; a mask picks them.
	stores, ads := botclient.NewStoreRegistry(nil, nil, 5, 150), botclient.NewAdBoard(0, 30)
	auth, nav := botclient.NewAuthority(botclient.AuthorityConfig{}), &botclient.Nav{}
	toggles := []func(*shared){
		func(s *shared) { s.stores = stores },
		func(s *shared) { s.ads = ads },
		func(s *shared) { s.auth = auth },
		func(s *shared) { s.nav = nav },
		func(s *shared) { s.storeBudget = 70000 },
		func(s *shared) { s.workshopBudget = 1234 },
		func(s *shared) { s.valuablesBudget = 900000 },
		func(s *shared) { s.clanInviters = []string{"Alden"} },
		func(s *shared) { s.sevenSigns = botclient.SevenSignsPolicy{Members: []string{"Alden"}, MaxMembers: 1} },
		func(s *shared) { s.servitorLines = true },
	}
	pieces := shared{
		spots: botclient.NewSpotRegistry(nil, 1), board: botclient.NewCraftBoard(), ground: botclient.NewGroundClaims(),
		raises: botclient.NewRaiseClaims(), challenges: botclient.NewChallengeHolds(), outcomes: botclient.NewOutcomeQueue(),
	}
	toggles = append(toggles, func(s *shared) {
		s.spots, s.board, s.ground, s.raises, s.challenges, s.outcomes = pieces.spots, pieces.board, pieces.ground, pieces.raises, pieces.challenges, pieces.outcomes
	})

	for i, p := range presets {
		t.Run(p.name, func(t *testing.T) {
			// The flags the code outside brain reads are the old ones too.
			o := oldPresets[i]
			flags := [5]bool{p.farms, p.store, p.walks, p.inviters, p.member}
			if want := [5]bool{o.farms, o.store, o.walks, o.inviters, o.member}; flags != want || p.has(projects) != o.projects {
				t.Errorf("farms, store, walks, inviters, member %v, projects %v; want %v, %v", flags, p.has(projects), want, o.projects)
			}
			for tr, travel := range travels {
				for mask := range 1 << len(toggles) {
					sh := shared{claims: claims, travel: travel}
					for bit, set := range toggles {
						if mask&(1<<bit) != 0 {
							set(&sh)
						}
					}
					old, cfg := oldPresets[i].brain(sh), p.brain(sh)
					if d := dataDiff("BrainConfig", reflect.ValueOf(old), reflect.ValueOf(cfg)); d != "" {
						t.Fatalf("travel %d, toggles %011b: %s differs", tr, mask, d)
					}
				}
			}
		})
	}
}
