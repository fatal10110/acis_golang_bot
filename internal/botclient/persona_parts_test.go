package botclient

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// literalDefaultPersona is DefaultPersona as the single literal it was before
// it was written as parts, the proof of #1122 that the parts add up to it. A
// change to a default may delete it with the test that reads it.
func literalDefaultPersona() Persona {
	return Persona{
		Role:                RoleSupport,
		Death:               restartToVillage,
		Recover:             defaultRecoverPolicy(),
		Lead:                defaultLeadPolicy(),
		Rooms:               defaultRoomPolicy(),
		JoinParty:           acceptParty,
		FleeOutrun:          true,
		FleeDistance:        600,
		BlacklistAfter:      4,
		BlacklistFor:        3 * time.Minute,
		PvP:                 PvPPolicy{FightFlagged: true},
		Potions:             healingPotions,
		AutoShots:           true,
		IdleChance:          0.1,
		IdleRadius:          250,
		Emotes:              []int32{2, 6, 7, 10, 11}, // greet, yes, bow, laugh, applaud
		TrainerReach:        8000,
		Spots:               defaultSpotPolicy(),
		RebuffBefore:        time.Minute,
		SongRebuffBefore:    10 * time.Second,
		FinisherMargin:      1.1,
		DebuffFloor:         50,
		AssistMin:           500 * time.Millisecond,
		AssistMax:           1500 * time.Millisecond,
		ServitorLead:        1500 * time.Millisecond,
		ServitorHealHP:      50,
		ServitorDeathWindow: 10 * time.Minute,
		Follow:              defaultFollowPolicy(),
		Party:               defaultPartyPolicy(),
		Newbie:              defaultNewbiePolicy(),
		ClassChange:         defaultClassChangePolicy(),
		Olympiad:            defaultOlympiadPolicy(),
		Dyes:                defaultDyePolicy(),
		Enchant:             defaultEnchantPolicy(),
		Travel:              defaultTravelPolicy(),
		Shop:                defaultShopPolicy(),
		Market:              defaultMarketPolicy(),
		Supply:              defaultSupplyPolicy(),
		Gear:                defaultGearPolicy(),
		Warehouse:           defaultWarehousePolicy(),
		Loot:                defaultLootPolicy(),
		Trade:               defaultTradePolicy(),
		Store:               defaultStorePolicy(),
		Chat:                defaultChatPolicy(),
	}
}

func TestDefaultPersonaPartsMatchLiteral(t *testing.T) {
	want := literalDefaultPersona()
	for f := Feature(1); f < featureEnd; f++ {
		want.Features |= featureSet(f)
	}
	if d := dataDiff("Persona", reflect.ValueOf(DefaultPersona()), reflect.ValueOf(want)); d != "" {
		t.Errorf("DefaultPersona differs at %s", d)
	}
}

// dataDiff returns the path of the first difference between a and b, "" for
// none. Functions are compared by their code, and pointers by what they point
// at.
func dataDiff(path string, a, b reflect.Value) string {
	switch a.Kind() {
	case reflect.Func:
		if a.Pointer() != b.Pointer() {
			return path
		}
	case reflect.Pointer, reflect.Interface:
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
			if d := dataDiff(fmt.Sprintf("%s[%d]", path, i), a.Index(i), b.Index(i)); d != "" {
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
			if d := dataDiff(fmt.Sprintf("%s[%v]", path, it.Key()), it.Value(), v); d != "" {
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

// Every feature is named by exactly one part, and no two parts set the same
// field, so parts can be left out on their own.
func TestDefaultPartsAreDisjoint(t *testing.T) {
	named := map[Feature]string{}
	names := map[string]Feature{}
	set := map[string]string{}
	for _, part := range defaultParts {
		for _, f := range part.features {
			if other, ok := named[f]; ok {
				t.Errorf("feature %s is in parts %q and %q", f, other, part.name)
			}
			named[f] = part.name
		}
		var p Persona
		part.apply(&p)
		for i, v := 0, reflect.ValueOf(p); i < v.NumField(); i++ {
			if v.Field(i).IsZero() {
				continue
			}
			field := v.Type().Field(i).Name
			if other, ok := set[field]; ok {
				t.Errorf("Persona.%s is set by parts %q and %q", field, other, part.name)
			}
			set[field] = part.name
		}
	}
	for f := Feature(1); f < featureEnd; f++ {
		if _, ok := named[f]; !ok {
			t.Errorf("feature %s is in no part", f)
		}
		if other, ok := names[f.String()]; ok || f.String() == "" {
			t.Errorf("feature %d has the name %q of feature %d", f, f, other)
		}
		names[f.String()] = f
	}
}

func TestComposePersonaUnitesFeatures(t *testing.T) {
	p := composePersona(huntingPart, suppliesPart)
	for f := Feature(1); f < featureEnd; f++ {
		want := slices.Contains(huntingPart.features, f) || slices.Contains(suppliesPart.features, f)
		if got := p.Features.Has(f); got != want {
			t.Errorf("Has(%s) = %t, want %t", f, got, want)
		}
	}
	if p.Shop.Reach == 0 || p.Market.MaxOverReference != 0 {
		t.Errorf("shop reach %d, market limit %d: want the supplies' values only", p.Shop.Reach, p.Market.MaxOverReference)
	}
}

// The table of rule rows by feature in docs/composition.md is the code's.
func TestRuleRowsByFeatureTable(t *testing.T) {
	rows := map[Feature][]string{}
	feature := map[string]Feature{}
	for _, r := range playRules {
		if r.feature == 0 || r.feature >= featureEnd {
			t.Errorf("rule %q has no feature", r.name)
		}
		rows[r.feature] = append(rows[r.feature], r.name)
		feature[r.name] = r.feature
	}
	for _, r := range storeRules {
		if r.feature != feature[r.name] {
			t.Errorf("store rule %q has feature %s, the play rule %s", r.name, r.feature, feature[r.name])
		}
	}
	var table strings.Builder
	table.WriteString("| Part | Feature | Rows | Rule rows |\n| --- | --- | --- | --- |\n")
	for _, part := range defaultParts {
		for _, f := range part.features {
			list := "none"
			if len(rows[f]) > 0 {
				list = strings.Join(rows[f], ", ")
			}
			fmt.Fprintf(&table, "| %s | %s | %d | %s |\n", part.name, f, len(rows[f]), list)
		}
	}
	doc, err := os.ReadFile("../../docs/composition.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(doc), "\r\n", "\n"), table.String()) {
		t.Errorf("docs/composition.md lacks the table of rule rows by feature; it is now:\n%s", table.String())
	}
}
