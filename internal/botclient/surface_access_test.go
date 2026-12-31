package botclient

import (
	"reflect"
	"testing"
)

// TestSurfaceMethods is the surface of kept code (docs/new-brain.md section 6): the
// methods the new brain calls exist under their exported names, with an accessor
// for each field it reads and a setter for each field it writes.
func TestSurfaceMethods(t *testing.T) {
	tests := []struct {
		typ     reflect.Type
		methods []string
	}{
		{reflect.TypeFor[*Action](), []string{"Gate", "Interrupts", "Item", "Kind", "Learn", "Object", "Opens", "Payload", "SetInterrupts", "SetItem", "SetKind", "SetLearn", "SetObject", "SetOpens", "SetPayload", "SetSkill", "SetWalk", "SetYes", "Skill", "Walk", "Yes"}},
		{reflect.TypeFor[*Authority](), []string{"Ask", "KnowsName"}},
		{reflect.TypeFor[*BrainConfig](), []string{"Account", "BurstSkips", "Chat", "Link", "Log", "Markers", "Preset", "Projects", "SetBurstSkips", "SetChat", "SetLog", "SetMarkers", "SetProjects", "SetValuables", "Valuables"}},
		{reflect.TypeFor[*Buff](), []string{"Fits", "FromTable"}},
		{reflect.TypeFor[*BuffPotion](), []string{"Lasts", "Stack"}},
		{reflect.TypeFor[*ChallengeHolds](), []string{"Claim", "Hold", "Sent"}},
		{reflect.TypeFor[*Channel](), []string{"AskedAt", "ListAsked", "Listed", "ListedAt", "SetAsked", "SetAskedAt", "SetListAsked"}},
		{reflect.TypeFor[*ChannelParty](), []string{"Due", "SetAskedAt"}},
		{reflect.TypeFor[*ChatLog](), []string{"Allows", "Record"}},
		{reflect.TypeFor[*ClassKind](), []string{"Fits"}},
		{reflect.TypeFor[*Command](), []string{"Loot"}},
		{reflect.TypeFor[*ConnLost](), []string{"Err"}},
		{reflect.TypeFor[*CorpseKit](), []string{"Any", "Has"}},
		{reflect.TypeFor[*DecodeSkipped](), []string{"Err", "Key", "Length"}},
		{reflect.TypeFor[*DemandPiece](), []string{"Item", "Pays", "Recipe", "SetItem", "SetMost", "SetPays", "SetRecipe", "SetUnits", "Units"}},
		{reflect.TypeFor[*Destination](), []string{"At", "Cmd", "Index", "Price", "SetAt", "SetCmd", "SetIndex", "SetPrice"}},
		{reflect.TypeFor[*Gatekeeper](), []string{"At", "Dests", "NPCID", "Seal", "SetAt", "SetDests", "SetNPCID", "SetSeal"}},
		{reflect.TypeFor[*GearClass](), []string{"EffectiveWeights", "Swaps", "WeaponRank"}},
		{reflect.TypeFor[*GearItem](), []string{"Grade", "Kind", "Part", "Tmpl"}},
		{reflect.TypeFor[*GradePiece](), []string{"SetItem", "SetMost", "SetPays"}},
		{reflect.TypeFor[*GroundClaims](), []string{"Claim", "Drop", "EndGive", "Give", "Giving", "GivingItems", "HeldByOther", "Keep", "KeepOrder", "Keeper", "Leave", "Left", "OrderItems", "Release", "Unkeep"}},
		{reflect.TypeFor[*InspectState](), []string{"Asked", "Deadline", "Due", "Replies", "SetAsked", "SetDeadline", "SetReplies", "SetWakeAt", "WakeAt"}},
		{reflect.TypeFor[*ItemDrop](), []string{"Each", "Item", "Spoil"}},
		{reflect.TypeFor[*LeadPolicy](), []string{"WithDefaults"}},
		{reflect.TypeFor[*Ledger](), []string{"HuntWorth"}},
		{reflect.TypeFor[*Mail](), []string{"Answer", "Cmd", "Deadline", "Inspect", "Queued"}},
		{reflect.TypeFor[*MarketBuyRow](), []string{"Item", "Price", "SetCount", "SetItem", "SetPrice", "SetWanted", "Wanted"}},
		{reflect.TypeFor[*MarketCraftRow](), []string{"Fee", "Recipe", "SetFee", "SetProduct", "SetRecipe"}},
		{reflect.TypeFor[*MarketDemand](), []string{"Customer"}},
		{reflect.TypeFor[*MarketHandover](), []string{"At", "Count", "Crafter", "Crafters", "Customer", "ID", "Item", "Price", "Recipe", "Rows", "State", "Town"}},
		{reflect.TypeFor[*MarketListing](), []string{"At", "Buy", "Craft", "CreateItem", "Kind", "MaxMP", "Owner", "Sell", "SetBuy", "SetCraft", "SetCreateItem", "SetKind", "SetMaxMP", "SetName", "SetOwner", "SetSell", "Town"}},
		{reflect.TypeFor[*MarketSellRow](), []string{"Count", "Enchant", "Item", "Price", "SetCount", "SetEnchant", "SetItem", "SetPrice"}},
		{reflect.TypeFor[*MarketView](), []string{"BuyRows", "Demand", "Handovers", "HuntTotals", "Listing", "Listings", "Roster", "Version", "Wants"}},
		{reflect.TypeFor[*MeleePolicy](), []string{"Allows"}},
		{reflect.TypeFor[*MultisellPage](), []string{"Bypasses"}},
		{reflect.TypeFor[*MultisellPages](), []string{"ChatPage", "Read", "SetCache", "SetHTML"}},
		{reflect.TypeFor[*MultisellReach](), []string{"Bypasses", "InBand", "NPC"}},
		{reflect.TypeFor[*MultisellSource](), []string{"Entry", "List"}},
		{reflect.TypeFor[*Nav](), []string{"Closed", "DoorChanges"}},
		{reflect.TypeFor[*Object](), []string{"Move"}},
		{reflect.TypeFor[*OlympiadPolicy](), []string{"Day", "Open"}},
		{reflect.TypeFor[*Pacer](), []string{"Allow", "LastSent", "Sent"}},
		{reflect.TypeFor[*PartyClaims](), []string{"CallFare", "Carries", "Carry", "Claim", "ClaimPending", "ClaimRoom", "DropFares", "Fare", "FareState", "HeldBy", "ListTurn", "OpenFares", "Purse", "Release", "ReleaseRoom", "SetPurse", "Settle", "SettleFare", "TakeFare"}},
		{reflect.TypeFor[*Persona](), []string{"Has", "OpenRestLevels", "Override"}},
		{reflect.TypeFor[*ProjectBook](), []string{"AddPlayed", "Drop", "Dropped", "Open", "SetOpen", "Status"}},
		{reflect.TypeFor[*ProjectInspection](), []string{"Clone"}},
		{reflect.TypeFor[*RaiseClaims](), []string{"Claim", "Release"}},
		{reflect.TypeFor[*RoomPolicy](), []string{"WithDefaults"}},
		{reflect.TypeFor[*RosterEntry](), []string{"Book", "BookIs", "CreateItem", "Owner", "SameHead", "SetBook", "SetCreateItem", "SetOwner", "SetSkip", "SetTown", "Skip", "Town"}},
		{reflect.TypeFor[*SelfState](), []string{"AheadLead", "Arrival", "CastEnd", "DeathPenaltyKnown", "Lag", "Move", "Moved", "SetAnswerLag", "SetCoolEnd"}},
		{reflect.TypeFor[*SevenSignsPolicy](), []string{"Member", "VotedSeal"}},
		{reflect.TypeFor[*SpotPolicy](), []string{"AggroAboveOf", "Fits", "FitsBand", "WideBand"}},
		{reflect.TypeFor[*SpotPointHit](), []string{"Member", "OK", "Point"}},
		{reflect.TypeFor[*SpotPoints](), []string{"Get", "Put"}},
		{reflect.TypeFor[*SpotRegistry](), []string{"Claim", "ClaimN", "ClaimOverN", "ClaimTiers", "FarmBesideN", "HasRoomFor", "Index", "LeaveBesideN", "OverCap", "Points", "ReleaseN", "Reweigh", "WithinLimit"}},
		{reflect.TypeFor[*StackEffect](), []string{"Kind", "Order"}},
		{reflect.TypeFor[*StatWeights](), []string{"Score"}},
		{reflect.TypeFor[*Step](), []string{"FromTable", "Passes", "Rank"}},
		{reflect.TypeFor[*StockCount](), []string{"SetCount", "SetItem"}},
		{reflect.TypeFor[*StoreRegistry](), []string{"Claim", "ClaimHandover", "ClaimHandoverUnits", "ClaimWant", "DoneHandover", "HasRoom", "Index", "Leave", "PostCraftHandover", "PostHandover", "PostHandoverFor", "PostItemSale", "PostItemSaleUnits", "Publish", "ReadyHandover", "Release", "ReleaseHunt", "ReleaseWant", "SetDemand", "SetNextGrade", "SetProjects", "SetRoster", "SetSources", "SetStock", "SetWants", "Snapshot", "Town", "TownPoint"}},
		{reflect.TypeFor[*Tell](), []string{"Clan", "Cmd", "Name", "Sender", "SetClan", "SetCmd", "SetName", "SetSender"}},
		{reflect.TypeFor[*Thresholds](), []string{"Override"}},
		{reflect.TypeFor[*Trade](), []string{"Added", "CancelAt", "Confirmed", "Offer", "Sale", "SetAdded", "SetCancelAt", "SetConfirmed", "SetOffer", "SetSale", "SetValuable", "Valuable"}},
		{reflect.TypeFor[*TradePolicy](), []string{"IsExempt"}},
		{reflect.TypeFor[*TravelMap](), []string{"AggroOf", "ArmorSetPieces", "ArmorSetSkills", "Arrows", "ArrowsOf", "BuffPotions", "CastRanges", "Cheapest", "Classes", "CorpseTime", "CraftItems", "CrystallizeWant", "Crystals", "Drops", "DualGear", "Dyes", "EffectRates", "Gate", "GatekeeperList", "Gear", "Grades", "Guards", "HealSps", "Heals", "Hennas", "Herbs", "HopDests", "IsDance", "IsSet", "ItemLabel", "ItemName", "ItemNames", "Keepers", "KillValues", "LevelOf", "LuxuryGear", "MaxChargesOf", "MonsterOf", "MultisellSources", "NoSell", "NpcSells", "Offensive", "Prices", "Products", "RaidBoss", "ReagentOf", "Recipes", "RefFighter", "RefMob", "RefStep", "RestartRegion", "ScrollSources", "Servitors", "SetFuncs", "Sets", "ShadowWeapons", "Shadows", "ShopGear", "Shops", "Shots", "SkillStackOf", "Skills", "SpawnedSold", "Spawns", "SpoilValues", "StackOf", "Stackable", "Trainers", "TripTaken", "UndeadOf", "UndeadSpot", "ValueScore", "Weapons", "Weights", "WhisperNames", "WorthCrystallizing", "Zones"}},
		{reflect.TypeFor[*ValuablePolicy](), []string{"Lowered", "Valuable"}},
		{reflect.TypeFor[*Verdict](), []string{"Ok"}},
		{reflect.TypeFor[*WantPiece](), []string{"Item", "Price", "SetItem", "SetPrice", "SetUnits"}},
		{reflect.TypeFor[*Worn](), []string{"Body", "PutEquipped", "Shield", "Weapon"}},
		{reflect.TypeFor[*WorkshopInspection](), []string{"Clone"}},
		{reflect.TypeFor[*World](), []string{"Attacking", "Gen", "GradePenalty", "HitBy", "HoldSkill", "LastHit", "MembersAlive", "Monster", "MotionOf", "Object", "SetHeldSwing", "SetSkillReady", "SkillReadyAt", "SpeedOf", "SwingLength"}},
		{reflect.TypeFor[*botLink](), []string{"Board", "Crafter", "Duels", "Leaders", "Listed", "Mail", "Order", "Party", "PartyLeft", "SetCrafter", "SetDuels", "SetLeaders", "SetListed", "SetOrder", "SetParty", "SetPartyLeft", "SetWorkshopHold", "WorkshopHold"}},
		{reflect.TypeFor[*ledgerIndex](), []string{"GradeGoal", "Sourced"}},
		{reflect.TypeFor[*line](), []string{"First", "Second"}},
		{reflect.TypeFor[*marketWant](), []string{"Owner"}},
		{reflect.TypeFor[*motion](), []string{"End", "To", "Wet"}},
		{reflect.TypeFor[*multisellList](), []string{"ID", "Name", "Reach", "Rows"}},
		{reflect.TypeFor[*PotionHeal](), []string{"Rate", "Total"}},
		{reflect.TypeFor[*Reagent](), []string{"Count", "Item"}},
		{reflect.TypeFor[*burstSkip](), []string{"Count", "Err", "Length"}},
		{reflect.TypeFor[*opcodeKey](), []string{"Op", "Sub"}},
		{reflect.TypeFor[*ShotItem](), []string{"Beginner", "Grade", "Kind"}},
		{reflect.TypeFor[*SpotTable](), []string{"Factors"}},
		{reflect.TypeFor[*statusBoard](), []string{"At", "Load", "SetAt", "Store"}},
		{reflect.TypeFor[*valueScore](), []string{"R", "Ref", "V", "W"}},
		{reflect.TypeFor[*wantTotal](), []string{"Found", "Over", "Price", "Room", "RoomLess"}},
	}
	for _, tt := range tests {
		for _, name := range tt.methods {
			if _, ok := tt.typ.MethodByName(name); !ok {
				t.Errorf("%s has no method %s", tt.typ, name)
			}
		}
	}
}
