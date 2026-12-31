package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/orchard-suite/platformkit/v3/annals"
	"github.com/orchard-suite/platformkit/v3/guard/guardtest"
)

func TestEveryPortIsShut(t *testing.T) {
	r := newRig(t)
	guardtest.Shut(t, r.srv.Session())
	guardtest.Shut(t, r.srv.API())
}

// asAdmin posts a form to the board as somebody with role.
func (r *rig) asRole(role, path string, form url.Values) *http.Response {
	r.t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Host = "annals.example.com"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://annals.example.com")
	req.Header.Set("X-Forwarded-Email", "admin@example.com")
	req.Header.Set("X-Forwarded-Groups", role)
	w := httptest.NewRecorder()
	r.srv.Session().ServeHTTP(w, req)
	return w.Result()
}

func TestOnlyAWatchSaysWhatAWatchSaw(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	secret, tok, err := r.store.Mint(ctx, "billing", "billing", "", "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	seen := example(t, "change-observed")
	seen.Source = "billing"
	post := func(body any) (int, annals.Receipt) {
		resp, out := r.do("POST", "/v1/events", secret, body)
		var rc annals.Receipt
		if strings.HasPrefix(strings.TrimSpace(string(out)), `{"results"`) {
			var batch struct{ Results []annals.Receipt }
			_ = json.Unmarshal(out, &batch)
			return resp.StatusCode, batch.Results[0]
		}
		_ = json.Unmarshal(out, &rc)
		return resp.StatusCode, rc
	}
	if code, rc := post(seen); code != http.StatusUnprocessableEntity || rc.Reason != "not_a_watch" {
		t.Errorf("a product's token gave proof: %d %+v", code, rc)
	}
	if _, rc := post([]annals.Event{seen}); rc.Reason != "not_a_watch" {
		t.Errorf("a product's token gave proof in a batch: %+v", rc)
	}

	grant := url.Values{"watches": {"true"}}
	if got := r.asRole("Reader", "/tokens/"+tok.ID+"/watches", grant).StatusCode; got != http.StatusForbidden {
		t.Errorf("somebody not an admin made a watch: %d", got)
	}
	if got := r.asRole("Admin", "/tokens/nobody/watches", grant).StatusCode; got != http.StatusNotFound {
		t.Errorf("a token nobody made: %d", got)
	}
	if got := r.asRole("Admin", "/tokens/"+tok.ID+"/watches", grant); got.StatusCode != http.StatusSeeOther {
		b, _ := io.ReadAll(got.Body)
		t.Fatalf("an admin makes a watch: %d %s", got.StatusCode, b)
	}
	if code, rc := post(seen); code != http.StatusCreated {
		t.Errorf("a watch: %d %+v", code, rc)
	}
	r.asRole("Admin", "/tokens/"+tok.ID+"/watches", url.Values{"watches": {"false"}})
	seen.EventKey = "another"
	if code, _ := post(seen); code != http.StatusUnprocessableEntity {
		t.Errorf("a token that watched once: %d", code)
	}
}
