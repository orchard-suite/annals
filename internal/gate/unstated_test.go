package gate

import (
	"testing"
	"time"

	"github.com/orchard-suite/platformkit/v3/annals"
)

func write(key string, at time.Time, actor, thing string, labels map[string]string) annals.Event {
	ev := annals.Event{At: at, Source: "orrery", EventKey: key, Actor: annals.Actor{Kind: "person", ID: actor},
		Action: annals.Action{Verb: VerbWritten, Target: annals.Target{System: "orrery", Kind: "change", ID: key}, Outcome: "ok"},
		Labels: map[string]string{"log": "azure-activity", "unstated": "true"}}
	for k, v := range labels {
		ev.Labels[k] = v
	}
	if thing != "" {
		ev.Items = []annals.Item{{System: "catalog", Kind: "workload", ID: thing}}
	}
	return ev
}

func verdict(of string, at time.Time, verdicts ...string) annals.Event {
	ev := annals.Event{At: at, Source: "dispatch", EventKey: of + ":observed", Cause: of, CauseSource: "orrery",
		Action: annals.Action{Verb: verbObserved, Target: annals.Target{System: "orrery", Kind: "change", ID: of}, Outcome: "ok"}}
	for _, v := range verdicts {
		ev.Effects = append(ev.Effects, annals.Effect{Kind: "stops", Subject: annals.Subject{Blueprint: "workload", Key: "acme-api"}, Path: "unknown", Verdict: v})
	}
	return ev
}

func unstatedEvents() []annals.Event {
	matched := write("w-run", tue, "infra-runner", "acme-api", nil)
	matched.Cause = "run-1.stated"
	delete(matched.Labels, "unstated")
	return []annals.Event{
		write("w1", tue, "user@example.com", "acme-api", nil),
		write("w2", tue.Add(time.Hour), "user@example.com", "acme-web", nil),
		write("w3", tue.Add(2*time.Hour), "infra-runner", "acme-api", map[string]string{"applier": "true"}),
		write("w4", lastWeek.Add(time.Hour), "user@example.com", "", map[string]string{"log": "cloudflare-audit"}),
		matched, // a write a gated run made is the run's, never unstated
		verdict("w1", tue.Add(3*time.Hour), "clean", "harm"),
		verdict("w2", tue.Add(3*time.Hour), "blind"),
	}
}

// Unstated changes are counted by week and log, by thing, and by actor,
// each with what the watch saw of them.
func TestReadUnstated(t *testing.T) {
	evs := unstatedEvents()
	weeks := ReadUnstated(evs, Since(now, 2), UnstatedFilter{By: ByWeek})
	want := []Unstated{
		{Week: thisWeek, Log: "azure-activity", Changes: 3, Applier: 1, Watched: 2, Harm: 1, Blind: 1, Last: tue.Add(2 * time.Hour)},
		{Week: lastWeek, Log: "cloudflare-audit", Changes: 1, Last: lastWeek.Add(time.Hour)},
	}
	if len(weeks) != 2 || weeks[0] != want[0] || weeks[1] != want[1] {
		t.Errorf("by week\n got %+v\nwant %+v", weeks, want)
	}
	things := ReadUnstated(evs, Since(now, 2), UnstatedFilter{By: ByThing})
	if len(things) != 3 || things[0].Thing != "workload:acme-api" || things[0].Changes != 2 {
		t.Errorf("by thing: %+v", things)
	}
	actors := ReadUnstated(evs, Since(now, 2), UnstatedFilter{By: ByActor, Thing: "workload:acme-api"})
	if len(actors) != 2 || actors[0].Changes != 1 || actors[1].Changes != 1 {
		t.Errorf("by actor on one thing: %+v", actors)
	}
	one := ReadUnstated(evs, Since(now, 1), UnstatedFilter{By: ByWeek, Actor: "user@example.com"})
	if len(one) != 1 || one[0].Changes != 2 {
		t.Errorf("one actor this week: %+v", one)
	}
}

// A change nobody stated is never in the four numbers: its verdict names no
// stated change, so the gate scores nothing for it.
func TestUnstatedLeftOutOfTheScore(t *testing.T) {
	fams, drafts := Score(unstatedEvents(), Since(now, 2), now, Settings{})
	for _, f := range fams {
		if f.Changes != 0 || f.Ran != 0 || f.Unknowns != 0 {
			t.Errorf("an unstated change was scored: %+v", f)
		}
	}
	if len(drafts) != 0 {
		t.Errorf("drafts: %+v", drafts)
	}
}

func TestUnstatedTable(t *testing.T) {
	tb := UnstatedTable(ByThing, ReadUnstated(unstatedEvents(), Since(now, 2), UnstatedFilter{By: ByThing}))
	if tb.Columns[0].ID != "thing" || len(tb.Rows) != 3 || len(tb.Rows[0]) != len(tb.Columns) {
		t.Errorf("table: %+v", tb)
	}
}
