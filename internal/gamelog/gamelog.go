// Package gamelog holds the shape of one Game.log entry, shared by the
// reader (internal/scfiles) and its consumers (internal/cargo) without
// either depending on the other's imports.
package gamelog

import "time"

// Line is one entry of Game.log: its time, level, tag and text. The game
// writes a message with a line break in it as several lines, each with its
// own timestamp and nothing else (seen on 4.x and 5.0):
//
//	<2026-12-19T11:07:15.449Z> [Notice] <SHUDEvent_OnNotification> Added notification "Objective Complete: Deliver …
//	<2026-12-19T11:07:15.449Z> : " [85] to queue. New queue size: 1, MissionId: […], ObjectiveId: […] [Team_…][Missions][Comms]
//
// Those continuation lines are joined back with "\n".
type Line struct {
	At    time.Time // zero when the entry had no timestamp
	Level string    // Notice, Warning, Error…
	Tag   string    // the <Tag>, without the angle brackets
	Text  string    // everything after the tag
	// Backlog: read on the first look at a log the game had already written
	// (SpoolUp started mid-session), not as it was written.
	Backlog bool
}
