package botclient

// ToggleNeverCovered is toggleNeverCovered for the new brain's training
// package: whether no level of the class's row covers the combat toggle skill,
// which the trainer then does not teach (#1325).
func ToggleNeverCovered(class, skill int32) bool { return toggleNeverCovered(class, skill) }
