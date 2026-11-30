package server

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/orchard-suite/annals/internal/gate"
	"github.com/orchard-suite/annals/internal/selfaudit"
	"github.com/orchard-suite/annals/internal/store"
)

// defaultWeeks is how many weeks a gate read covers when it names none.
const defaultWeeks = 12

// apiGateFamilies answers the gate's four numbers for each week and effect
// family, each with its coverage, as a table.
func (s *Server) apiGateFamilies(w http.ResponseWriter, r *http.Request, tok store.Token) {
	fams, _, ok := s.gateScore(w, r, tok)
	if ok {
		writeJSON(w, http.StatusOK, gate.FamilyTable(fams))
	}
}

// apiGateDrafts answers each draft pack's replay for each week as a table.
func (s *Server) apiGateDrafts(w http.ResponseWriter, r *http.Request, tok store.Token) {
	_, drafts, ok := s.gateScore(w, r, tok)
	if ok {
		writeJSON(w, http.StatusOK, gate.DraftTable(drafts))
	}
}

// gateScore scores the weeks the request asks for, from the change events
// alone. It answers counts, never a record, so it shows no person.
func (s *Server) gateScore(w http.ResponseWriter, r *http.Request, tok store.Token) ([]gate.Family, []gate.Draft, bool) {
	weeks := defaultWeeks
	if v := r.URL.Query().Get("weeks"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > gate.MaxWeeks {
			writeError(w, http.StatusBadRequest, "weeks must be a whole number from 1 to 52", "bad_filter")
			return nil, nil, false
		}
		weeks = n
	}
	now := s.now().UTC()
	since := gate.Since(now, weeks)
	evs, err := s.store.Changes(r.Context(), gate.Verbs, since)
	if err != nil {
		s.logRequest(r.Context(), slog.LevelError, "gate score failed", r, "error", err)
		writeError(w, http.StatusInternalServerError, "the change events could not be read", "store_error")
		return nil, nil, false
	}
	fams, drafts := gate.Score(evs, since, now, s.cfg.Gate)
	s.logRequest(r.Context(), slog.LevelInfo, "gate scored", r, "source", tok.Source, "weeks", weeks, "events", len(evs), "families", len(fams), "drafts", len(drafts))
	return fams, drafts, true
}

// apiGateUnstated answers the changes nobody stated, by week and log, by
// thing, or by actor (by), for the weeks asked, narrowed to one thing or
// one actor. They are counted here, apart from the four numbers. An actor
// is shown at the token's level, and a filter by actor matches what that
// level shows.
func (s *Server) apiGateUnstated(w http.ResponseWriter, r *http.Request, tok store.Token) {
	q := r.URL.Query()
	weeks := defaultWeeks
	if v := q.Get("weeks"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > gate.MaxWeeks {
			writeError(w, http.StatusBadRequest, "weeks must be a whole number from 1 to 52", "bad_filter")
			return
		}
		weeks = n
	}
	f := gate.UnstatedFilter{By: q.Get("by"), Thing: q.Get("thing"), Actor: q.Get("actor")}
	switch f.By {
	case "":
		f.By = gate.ByWeek
	case gate.ByWeek, gate.ByThing, gate.ByActor:
	default:
		writeError(w, http.StatusBadRequest, "by must be week, thing, or actor", "bad_filter")
		return
	}
	since := gate.Since(s.now().UTC(), weeks)
	evs, err := s.store.Changes(r.Context(), gate.UnstatedVerbs, since)
	if err != nil {
		s.logRequest(r.Context(), slog.LevelError, "unstated changes not read", r, "error", err)
		writeError(w, http.StatusInternalServerError, "the change events could not be read", "store_error")
		return
	}
	rows := gate.ReadUnstated(s.viewAt(tok.Level()).events(evs), since, f)
	if f.By == gate.ByActor {
		s.tokenShownPeople(r, tok, selfaudit.DoorAPI)
	}
	s.logRequest(r.Context(), slog.LevelInfo, "unstated changes read", r, "source", tok.Source, "weeks", weeks, "by", f.By, "events", len(evs), "rows", len(rows))
	writeJSON(w, http.StatusOK, gate.UnstatedTable(f.By, rows))
}
