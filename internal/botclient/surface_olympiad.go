package botclient

// What the new brain's olympiad package takes from kept code that stays unexported
// here (docs/new-brain/olympiad.md): the profession tier of a class, which the
// mode's third-profession rule and the registration's check read. A name, no logic
// of its own.

// ClassTier is classTier: class id's profession tier, 0 for a base class and 1 to
// 3 for the first to third profession (the depth of its parent chain in the
// profession table).
func ClassTier(id int32) int { return classTier(id) }
