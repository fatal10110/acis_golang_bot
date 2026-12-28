package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
)

// RecipeBookItemList is one page of the bot's recipe book: dwarven or
// common, the bot's max MP, and the recipe ids in book order.
type RecipeBookItemList struct {
	Dwarven bool
	MaxMP   int32
	Recipes []int32
}

// Outcomes of a craft a RecipeItemMakeInfo reports
// (serverpackets/recipe.go RecipeMakeInfo*).
const (
	RecipeMadeNone    int32 = -1
	RecipeMadeFailed  int32 = wireconst.RecipeMakeInfoFailed
	RecipeMadeSuccess int32 = wireconst.RecipeMakeInfoSuccess
)

// RecipeItemMakeInfo is the craft window of RecipeID after a craft: its
// page, the bot's MP and max MP, and Status, the craft's outcome
// (RecipeMade*). A failed craft is told apart by the system message ahead
// of it (craftFailure).
type RecipeItemMakeInfo struct {
	RecipeID  int32
	Dwarven   bool
	MP, MaxMP int32
	Status    int32
}

func (RecipeBookItemList) IsEvent() {}

func (RecipeItemMakeInfo) IsEvent() {}

func recipeBookItemListEvent(p gameserver.RecipeBookItemList) Event {
	return RecipeBookItemList{Dwarven: !p.Common, MaxMP: p.MaxMP, Recipes: rowsOf(p.Recipes, func(id int32) int32 { return id })}
}

func recipeItemMakeInfoEvent(p gameserver.RecipeItemMakeInfo) Event {
	return RecipeItemMakeInfo{RecipeID: p.RecipeID, Dwarven: !p.Common, MP: p.MP, MaxMP: p.MaxMP, Status: p.Status}
}

// EncodeRequestRecipeBookOpen asks for the dwarven or the common page of
// the recipe book (clientpackets/recipe.go: any page but 0 is common).
func EncodeRequestRecipeBookOpen(dwarven bool) []byte {
	return clientFrame(gameclient.EncodeRequestRecipeBookOpen, gameclient.RequestRecipeBookOpen{Dwarven: dwarven})
}

// EncodeRequestRecipeBookDestroy deletes recipeID from the recipe book. The server answers with a
// system message and the recipe's page, refuses it while the manufacture store is open and drops an
// unknown recipe without a word (network/recipe.go destroyRecipe).
func EncodeRequestRecipeBookDestroy(recipeID int32) []byte {
	return clientFrame(gameclient.EncodeRequestRecipeBookDestroy, gameclient.RequestRecipeBookDestroy{RecipeID: recipeID})
}

// EncodeRequestRecipeItemMakeSelf crafts recipeID for the bot itself.
func EncodeRequestRecipeItemMakeSelf(recipeID int32) []byte {
	return clientFrame(gameclient.EncodeRequestRecipeItemMakeSelf, gameclient.RequestRecipeItemMakeSelf{RecipeID: recipeID})
}
