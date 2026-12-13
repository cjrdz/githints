mkdir -p events storage
cat >events/event.go <<'GO'
package events

// Event is something that happened in the shop.
type Event struct {
	Name string
}

// New returns a new event.
func New(name string) Event { return Event{Name: name} }
GO
cat >storage/report.go <<'GO'
package storage

import "time"

// Day returns the reporting day of t.
func Day(t time.Time) string { return t.UTC().Format("2006-01-02") }
GO
rec events/event.go "Event type and constructor" "Events feed the daily reports"
rec storage/report.go "Reports bucket events by UTC day" "Every timestamp the shop stores must be UTC: local times double-counted a day of reports at the DST change in March"
commit "events and daily reports"
