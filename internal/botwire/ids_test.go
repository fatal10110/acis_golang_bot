package botwire

// Game data the codec tests use as field values, copied from the brain's
// constants in botclient (the file of each is named): the wire carries them
// as plain numbers.
const (
	adenaID             int32 = 57   // travel.go: the adena item template
	lesserHealingPotion int32 = 1060 // shop.go
	spiritshotNoGrade   int32 = 2509 // shop.go
	skillShield         int32 = 1040 // trainer.go
	skillMight          int32 = 1068 // trainer.go

	clanWarehouseType uint16 = 2 // warehouse.go: a clan warehouse list
)
