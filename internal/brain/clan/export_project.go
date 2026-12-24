package clan

// What the recipe project reads and writes of the member's visit (docs/new-brain/project.md).

// DepositProject is the recipe of the project whose stock the member's visit deposits, 0 for none: it
// is read inside Hooks.ProjectTo, which the rule calls before it clears the visit. Off: 0.
func (c *Clan) DepositProject() int32 {
	if !c.on() {
		return 0
	}
	return c.st.project
}

// MemberDue makes the member's clan visit due again: the project's withdrawal ended, and its deposit
// carries the stock (the project's projectTick). A member that is not active has no visit. Off: nothing.
func (c *Clan) MemberDue() {
	if c.on() && c.MemberActive() {
		c.st.due = true
	}
}
