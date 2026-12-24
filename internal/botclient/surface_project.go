package botclient

import "time"

// What the new brain's project package takes from kept code that stays unexported here
// (docs/new-brain/project.md, #1164 and #1332). The bot's open project is the Bot's: it
// outlives a session and Bot.publish reads it between sessions, so the package works on this
// carrier through the names below. Names, wrappers and accessors for what the package reads and
// writes, no logic of their own.

// ProjectBook is the bot's open project and the recipes abandoned in this process (projectBook).
type ProjectBook = projectBook

// NewProjectBook is a book holding the kept project p, none for nil or a project with no recipe
// (restoreProject): for a brain given none.
func NewProjectBook(p *Project) *ProjectBook { return restoreProject(p) }

// Open is the open project, its Recipe 0 for none; nil for a nil book.
func (pb *projectBook) Open() Project {
	if pb == nil {
		return Project{}
	}
	return pb.open
}

// SetOpen opens p, or ends the open project for a zero one.
func (pb *projectBook) SetOpen(p Project) { pb.open = p }

// AddPlayed adds d to the open project's play time.
func (pb *projectBook) AddPlayed(d time.Duration) { pb.open.Played += d }

// Dropped reports whether recipe id was abandoned in this process: its scroll starts no project.
func (pb *projectBook) Dropped(id int32) bool { return pb != nil && pb.dropped[id] }

// Drop abandons recipe id for this process.
func (pb *projectBook) Drop(id int32) { pb.dropped[id] = true }

// Status is the open project as Status publishes it, nil for none (status).
func (pb *projectBook) Status() *Project { return pb.status() }
