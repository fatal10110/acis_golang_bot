package botclient

// TransferTier is transferTier for the new brain's classchange package: the
// level from which class has its next transfer, and the class master's command
// for that transfer's menu.
func TransferTier(class int32) (level int32, menuCmd string) { return transferTier(class) }
