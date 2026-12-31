package store

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// fresh opens a store on a database of its own, and gives its address so a
// test may open it again.
func fresh(t *testing.T) (*Store, string) {
	t.Helper()
	dsn := strings.TrimRight(os.Getenv("ANNALS_TEST_CLICKHOUSE"), "/") + "/t_" + strings.ToLower(t.Name()[4:]) + time.Now().Format("150405")
	s, err := Open(context.Background(), dsn, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+s.db)
		s.Close()
	})
	return s, dsn
}

func TestARevokedTokenStaysRevoked(t *testing.T) {
	s, dsn := fresh(t)
	ctx := context.Background()
	for range 40 {
		secret, tok, err := s.Mint(ctx, "billing", "billing", "", "admin@example.com")
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() { defer wg.Done(); s.Verify(ctx, secret) }()
		}
		if _, err := s.Revoke(ctx, tok.ID); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
	}
	again, err := Open(ctx, dsn, "")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if n := again.liveTokens(); n != 0 {
		t.Errorf("%d revoked tokens live again after a restart", n)
	}
}

func TestTheWatchKeepsItsWordWhenTokensBeginToCarryIt(t *testing.T) {
	s, dsn := fresh(t)
	ctx := context.Background()
	watch, _, _ := s.Mint(ctx, "watch", "watch", "", "admin@example.com")
	other, _, _ := s.Mint(ctx, "billing", "billing", "", "admin@example.com")
	for _, stmt := range []string{
		`INSERT INTO proof VALUES ('stops', 'workload', 'in-place', 'watch', 1, 1, 0, 0, now64())`,
		`ALTER TABLE settings DELETE WHERE name = 'watches_seeded' SETTINGS mutations_sync = 1`,
	} {
		if err := s.conn.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	upgraded, err := Open(ctx, dsn, "")
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	if tok, ok := upgraded.Verify(ctx, watch); !ok || !tok.Watches {
		t.Errorf("the watch lost its word: %+v", tok)
	}
	if tok, ok := upgraded.Verify(ctx, other); !ok || tok.Watches {
		t.Errorf("a product became a watch: %+v", tok)
	}
}
