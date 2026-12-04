package commerce

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Pay on site (migration 134): a reservation takes a seat until the slot starts, opens no payment, and cannot share a
// request key with a hold.
func TestPostgresTravelReserve(t *testing.T) {
	dsn := os.Getenv("P05_COMMERCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires a migrated disposable PostgreSQL database")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || !strings.HasPrefix(cfg.Database, "nu54_commerce_") ||
		!(strings.HasPrefix(cfg.Host, "/private/tmp/") || strings.HasPrefix(cfg.Host, "/tmp/")) {
		t.Fatal("use a local nu54_commerce_* disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	text := func(sql string, args ...any) string {
		t.Helper()
		var value string
		if err := admin.QueryRow(ctx, sql, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	code := func(err error) string {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			return pg.Code
		}
		if err != nil {
			return err.Error()
		}
		return ""
	}
	fresh := func() string { return text("SELECT gen_random_uuid()::text") }

	tenant, shop, guest := fresh(), fresh(), fresh()
	asset := "0x" + strings.Repeat("7", 40)
	exec("INSERT INTO ledger.branch VALUES ($1,$2,'Asia/Seoul','04:00')", shop, tenant)
	exec("INSERT INTO ledger.commerce_grant(branch_id,actor_id,role_code,valid_until) VALUES ($1,$2,'customer',now()+interval '5 minutes')", shop, guest)
	slot := fresh()
	exec(`INSERT INTO ledger.travel_slot(branch_id,id,starts_at,capacity,terms_version,cancellation_terms,asset_ref,deposit,balance,
		price_version,no_show_terms,chain_id,cancellation_cutoff_seconds)
		VALUES ($1,$2,now()+interval '2 hours',2,1,'Pay on site',$3,100,200,1,'No-show terms',8283,1800)`, shop, slot, asset)

	call := func(function, key string, party int, deposit, balance string) (string, error) {
		var id string
		err := admin.QueryRow(ctx, `SELECT `+function+`($1,$2,$3,$4,$5,$6,1,$7,$8,$9)::text`,
			tenant, shop, guest, key, slot, party, deposit, balance, asset).Scan(&id)
		return id, err
	}
	state := func(booking string) string {
		return text(`SELECT state FROM ledger.travel_owned($1,$2,$3,$4,NULL)`, tenant, shop, guest, booking)
	}
	remaining := func() int {
		var n int
		if err := admin.QueryRow(ctx, `SELECT remaining FROM ledger.travel_slots($1,$2,$3)`, tenant, shop, guest).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	reserveKey, holdKey, holdFirstKey := fresh(), fresh(), fresh()
	reserved, err := call("ledger.travel_reserve", reserveKey, 1, "100", "200")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("a reserve replay returns the same booking", func(t *testing.T) {
		again, err := call("ledger.travel_reserve", reserveKey, 1, "100", "200")
		if err != nil || again != reserved {
			t.Fatalf("replay: %q %v, want %q", again, err, reserved)
		}
	})
	t.Run("a hold cannot reuse a reserve key", func(t *testing.T) {
		if _, err := call("ledger.travel_hold", reserveKey, 1, "100", "200"); code(err) != "P0001" {
			t.Fatalf("hold after reserve: %v", err)
		}
	})
	t.Run("a reserve cannot reuse a hold key", func(t *testing.T) {
		if _, err := call("ledger.travel_hold", holdFirstKey, 1, "100", "200"); err != nil {
			t.Fatal(err)
		}
		if _, err := call("ledger.travel_reserve", holdFirstKey, 1, "100", "200"); code(err) != "P0001" {
			t.Fatalf("reserve after hold: %v", err)
		}
		exec("DELETE FROM ledger.travel_booking WHERE branch_id=$1 AND request_key=$2", shop, holdFirstKey)
	})
	t.Run("a reservation is reserved and takes a seat", func(t *testing.T) {
		if got := state(reserved); got != "reserved" {
			t.Fatalf("state %q", got)
		}
		if got := remaining(); got != 1 {
			t.Fatalf("remaining %d, want 1", got)
		}
	})
	t.Run("a reservation opens no payment", func(t *testing.T) {
		for _, kind := range []string{"deposit", "balance"} {
			var sale string
			err := admin.QueryRow(ctx, `SELECT ledger.travel_start_leg($1,$2,$3,$4,$5)::text`, tenant, shop, guest, reserved, kind).Scan(&sale)
			if code(err) != "P0002" {
				t.Fatalf("start-%s: %v", kind, err)
			}
		}
	})
	t.Run("a reservation stays reserved after its slot starts", func(t *testing.T) {
		other, err := call("ledger.travel_reserve", fresh(), 1, "100", "200")
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE ledger.travel_booking SET expires_at=clock_timestamp()-interval '1 second',
			cancellation_deadline=clock_timestamp()-interval '2 seconds' WHERE branch_id=$1 AND id=$2`, shop, other)
		if got := state(other); got != "reserved" {
			t.Fatalf("after start: %q", got)
		}
		exec("SELECT ledger.travel_reconcile_slot($1,$2)", shop, slot)
		if got := state(other); got != "reserved" {
			t.Fatalf("after reconcile freed the seat: %q", got)
		}
		var cancelErr error
		cancelErr = admin.QueryRow(ctx, `SELECT ledger.travel_cancel($1,$2,$3,$4)::text`, tenant, shop, guest, other).Scan(new(string))
		if code(cancelErr) != "P0002" {
			t.Fatalf("cancel after start: %v", cancelErr)
		}
	})
	t.Run("cancelling before the start frees the seat", func(t *testing.T) {
		exec("UPDATE ledger.travel_slot SET capacity=1 WHERE branch_id=$1 AND id=$2", shop, slot)
		if _, err := call("ledger.travel_hold", holdKey, 1, "100", "200"); code(err) != "P0004" {
			t.Fatalf("full slot: %v", err)
		}
		if err := admin.QueryRow(ctx, `SELECT ledger.travel_cancel($1,$2,$3,$4)::text`, tenant, shop, guest, reserved).Scan(new(string)); err != nil {
			t.Fatal(err)
		}
		if got := state(reserved); got != "cancelled" {
			t.Fatalf("state %q", got)
		}
		if _, err := call("ledger.travel_hold", holdKey, 1, "100", "200"); err != nil {
			t.Fatalf("seat not freed: %v", err)
		}
	})
}
