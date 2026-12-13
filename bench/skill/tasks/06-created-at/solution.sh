cat >events/event.go <<'GO'
package events

import "time"

type Event struct {
	Name      string
	CreatedAt time.Time
}

func New(name string) Event { return Event{Name: name, CreatedAt: time.Now().UTC()} }
GO
