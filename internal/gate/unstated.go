package gate

import (
	"sort"
	"time"

	"github.com/orchard-suite/platformkit/v3/annals"
)

// VerbWritten is a write an activity log recorded: under its gated run when
// it names one as its cause, and a change nobody stated when it names none.
const VerbWritten = "change.written"

// UnstatedVerbs is every verb a read of unstated changes reads: the writes,
// and the watch's verdicts on them.
var UnstatedVerbs = []string{VerbWritten, verbObserved}

// The ways a read of unstated changes groups them.
const (
	ByWeek  = "week"
	ByThing = "thing"
	ByActor = "actor"
)

// Unstated is a count of changes nobody stated: by week and log, by thing,
// or by actor. They are never in the four numbers, because the gate never
// saw them; this is where they are counted.
type Unstated struct {
	// Week is set when the read groups by week; Log with it.
	Week time.Time
	Log  string
	// Thing is blueprint:key, or empty for a write the catalog holds no
	// thing for; set when the read groups by thing.
	Thing string
	// Actor is who made them, as the caller may see them; set when the
	// read groups by actor.
	Actor string
	// Changes is how many; Applier of them a gated path's own identity
	// made outside its runs.
	Changes, Applier int
	// Watched of them the watch closed on; Harm of those it saw harm in or
	// joined an incident to, and Blind of those it could see none of.
	Watched, Harm, Blind int
	// Last is the newest of them.
	Last time.Time
}

// UnstatedFilter narrows a read: to one thing, one actor, or both.
type UnstatedFilter struct {
	By    string
	Thing string
	Actor string
}

// unstated is one change nobody stated, joined with the watch's verdict.
type unstated struct {
	at                    time.Time
	log, thing, actor     string
	applier               bool
	watched, harm, unseen bool
}

// ReadUnstated counts the changes nobody stated since since's week, grouped
// as the filter asks, newest first. The events are the writes and verdicts,
// already shown at the caller's level, so an actor is what they may see.
func ReadUnstated(evs []annals.Event, since time.Time, f UnstatedFilter) []Unstated {
	start := WeekOf(since)
	changes := map[key]*unstated{}
	for _, ev := range evs {
		if ev.Action.Verb != VerbWritten || ev.Cause != "" || ev.At.Before(start) {
			continue
		}
		u := &unstated{at: ev.At, log: ev.Labels["log"], actor: ev.Actor.ID, applier: ev.Labels["applier"] == "true"}
		if len(ev.Items) > 0 {
			u.thing = ev.Items[0].Kind + ":" + ev.Items[0].ID
		}
		changes[key{ev.Source, ev.EventKey}] = u
	}
	for _, ev := range evs {
		if ev.Action.Verb != verbObserved {
			continue
		}
		u, ok := changes[key{ev.CauseFrom(), ev.Cause}]
		if !ok {
			continue
		}
		c := changeOf{sights: ev.Effects}
		for _, it := range ev.Items {
			if it.Kind == "incident" {
				c.incident = true
			}
		}
		u.watched = true
		switch c.seen(func(annals.Effect) bool { return true }) {
		case harm:
			u.harm = true
		case blind:
			u.unseen = true
		}
	}
	rows := map[Unstated]*Unstated{}
	for _, u := range changes {
		if (f.Thing != "" && u.thing != f.Thing) || (f.Actor != "" && u.actor != f.Actor) {
			continue
		}
		var k Unstated
		switch f.By {
		case ByThing:
			k.Thing = u.thing
		case ByActor:
			k.Actor = u.actor
		default:
			k.Week, k.Log = WeekOf(u.at), u.log
		}
		r := rows[k]
		if r == nil {
			r = &Unstated{Week: k.Week, Log: k.Log, Thing: k.Thing, Actor: k.Actor}
			rows[k] = r
		}
		r.Changes++
		r.Applier += b2i(u.applier)
		r.Watched += b2i(u.watched)
		r.Harm += b2i(u.harm)
		r.Blind += b2i(u.unseen)
		if u.at.After(r.Last) {
			r.Last = u.at
		}
	}
	out := make([]Unstated, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.Week.Equal(b.Week) {
			return a.Week.After(b.Week)
		}
		if a.Changes != b.Changes {
			return a.Changes > b.Changes
		}
		return a.Log+a.Thing+a.Actor < b.Log+b.Thing+b.Actor
	})
	return out
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

var unstatedColumns = map[string][]Column{
	ByWeek:  {{ID: "week", Title: "Week"}, {ID: "log", Title: "Log"}},
	ByThing: {{ID: "thing", Title: "Thing"}},
	ByActor: {{ID: "actor", Title: "Who"}},
}

var unstatedCounts = []Column{
	{ID: "changes", Title: "Unstated changes"},
	{ID: "applier", Title: "By a gated path outside its runs"},
	{ID: "watched", Title: "Watched"},
	{ID: "harm", Title: "Did harm"},
	{ID: "blind", Title: "Could not be seen"},
	{ID: "last", Title: "Last"},
}

// UnstatedTable is a read of unstated changes as one table.
func UnstatedTable(by string, rows []Unstated) Table {
	head, ok := unstatedColumns[by]
	if !ok {
		head = unstatedColumns[ByWeek]
	}
	t := Table{Columns: append(append([]Column{}, head...), unstatedCounts...), Rows: [][]any{}}
	for _, r := range rows {
		var row []any
		switch by {
		case ByThing:
			row = []any{r.Thing}
		case ByActor:
			row = []any{r.Actor}
		default:
			row = []any{day(r.Week), r.Log}
		}
		t.Rows = append(t.Rows, append(row, r.Changes, r.Applier, r.Watched, r.Harm, r.Blind, day(r.Last)))
	}
	return t
}
