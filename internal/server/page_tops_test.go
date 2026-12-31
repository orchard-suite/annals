package server

import (
	"os"
	"testing"

	"github.com/orchard-suite/platformkit/v3/pagetops"
)

// What each page is for starts at its top, and stays there (ORC-4030).
// PAGE_TOPS=write saves page-tops.json, and PAGE_TOPS_SHOTS=<folder> keeps a
// picture of each page.
func TestPageTops(t *testing.T) {
	r := newRig(t)
	ids := r.ingest("ion", "beacon", "graft", "curl", "copilot-tool", "copilot-prompt", "sharepoint-share", "change-stated", "change-decided", "change-ended")
	r.token("ion")
	pagetops.Check(t, pagetops.Config{
		Base:    r.session.URL,
		File:    "page-tops.json",
		Headers: admin,
		Vars:    map[string]string{"event": ids[0]},
		Routes:  pagetops.MustNames(t, "session.go", `mux\.Handle\("(GET /[^"]*)", s\.(?:readers|admins)\.Func\(s\.page`),
		Write:   os.Getenv("PAGE_TOPS") == "write",
		Shots:   os.Getenv("PAGE_TOPS_SHOTS"),
		Chrome:  os.Getenv("CHROME_PATH"),
	})
}
