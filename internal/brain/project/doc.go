// Package project is the recipe project and the recipe scroll sale of the new brain (docs/new-brain.md
// sections 1 and 5; docs/new-brain/project.md; #1163, #1164 and #1332): the port of botclient's
// project.go, project_priority.go and scrollsale.go.
//
// A bot that is no crafter and carries a recipe scroll whose product interests it keeps the scroll and
// the ingredients of the recipe's chain, deposits them in its private warehouse on each town visit, and
// completes the project by withdrawing the stock to a workshop, by handing the scroll over (the trade's
// hand-over) or, in a clan with a clan crafter on the board, by depositing it to the clan warehouse. The
// bot that sells its graded scrolls (ProjectPolicy.SellScrolls) posts them to the workshops of a board
// town by a sale hand-over and takes a supply trip to another town for one.
//
// It has no rule row: the call before the first rule (Tick), the handlers of a town arrival (Arrived)
// and of the warehouse's way back (Unlinked), and the hooks the features around it read: the market's
// ProjectOpen, ProjectWorkshopOrder, ProjectKeepSet, ProjectLacks, ProjectShare, Unsaved, ProjectMore,
// EndProject and ProjectUnits; the shop's Unsaved; the trade's ProjectsOn, ProjectRecipe, ProjectScroll,
// ProjectComplete, ProjectOrderable, HandoverOrder and PostScrollSale; the clan's ProjectRows,
// ProjectOpen and ProjectTo; the trip's SaleTown; the warehouse's QueueProject; the orders'
// AbandonProject; the status's and inspect's Project; the spots' ProjectHunt; the valuables'
// ProjectKeeps; and the needs list's provider "project" (the lacks of the project tier, and its keeps).
//
// The open project and the recipes abandoned in this process are the Bot's (botclient.ProjectBook,
// which outlives a session and which the Bot publishes between sessions); the package works on it
// through botclient's surface and owns what dies with a session: the verdicts, the plan, the due
// request and the clan deposit's tally. Nothing here sends a frame or starts a goroutine: every frame
// of a project is the warehouse errand's (one open per MinOpenGap, one request per open, links through
// the bypass gate) or the trade's hand-over (one trade request per claim), and the brain's goroutine
// owns the value and runs every hook. Every exported method is safe on a nil receiver and answers as a
// feature that is off.
package project
