package botclient

// What the new brain's market package (internal/brain/market, #1163) takes from kept
// code that stays unexported here: the store types of the world model, the kinds of
// the market board's listings, the server messages a workshop order is answered by and
// the craft level a project's chain is planned at. Constants and a type alias; no
// logic of their own.

// The private store types of UserInfo and CharInfo a market visit looks for
// (storeTypeSell, storeTypeBuy, storeTypeManufacture).
const (
	StoreTypeSell        = storeTypeSell
	StoreTypeBuy         = storeTypeBuy
	StoreTypeManufacture = storeTypeManufacture
)

// StoreKind is the kind of a market board listing (storeKind).
type StoreKind = storeKind

// The kinds of listing the board holds (storeSell, storeBuy, storeManufacture).
const (
	StoreKindSell        = storeSell
	StoreKindBuy         = storeBuy
	StoreKindManufacture = storeManufacture
)

// The system messages that tell a workshop order's outcome (recipe.go, combat_rules.go,
// warehouse.go).
const (
	MsgMissingS2S1ToCreate          = msgMissingS2S1ToCreate
	MsgNotEnoughAdena               = msgNotEnoughAdena
	MsgNotEnoughMP                  = msgNotEnoughMP
	MsgCantOperateStoreDuringCombat = msgCantOperateStoreDuringCombat
)

// ProjectCraftLevel is the craft level a recipe project's chain is planned at, and so a
// seen workshop's (projectCraftLevel).
const ProjectCraftLevel = projectCraftLevel
