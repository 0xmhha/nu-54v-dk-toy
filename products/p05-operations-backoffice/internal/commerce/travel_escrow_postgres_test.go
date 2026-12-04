package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	escrowContract   = "0x" + "4444444444444444444444444444444444444444"
	escrowTestAsset  = "0x" + "7777777777777777777777777777777777777777"
	escrowDepositWon = "100"
)

// Pay now (migration 135): the deposit of a booking is locked in OrderEscrow. The tests run the ledger rules directly:
// which sales the escrow admits, what the sweep queues, how a cancel frees the seat, and the store's cancel.
func TestPostgresTravelEscrowDeposit(t *testing.T) {
	dsn := os.Getenv("P05_COMMERCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires a migrated disposable PostgreSQL database")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || !strings.HasPrefix(cfg.Database, "nu54_commerce_") ||
		!(strings.HasPrefix(cfg.Host, "/private/tmp/") || strings.HasPrefix(cfg.Host, "/tmp/")) {
		t.Fatal("use a local nu54_commerce_* disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(sql, err)
		}
	}
	text := func(sql string, args ...any) string {
		t.Helper()
		var value string
		if err := admin.QueryRow(ctx, sql, args...).Scan(&value); err != nil {
			t.Fatal(sql, err)
		}
		return value
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := admin.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(sql, err)
		}
		return n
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

	// scene is one branch with one customer and one slot.
	type scene struct {
		tenant, shop, guest, slot string
	}
	build := func(bps int, startsIn string, escrowLead int) scene {
		t.Helper()
		s := scene{tenant: fresh(), shop: fresh(), guest: fresh(), slot: fresh()}
		exec("INSERT INTO ledger.branch VALUES ($1,$2,'Asia/Seoul','04:00')", s.shop, s.tenant)
		exec("INSERT INTO ledger.commerce_grant(branch_id,actor_id,role_code,valid_until) VALUES ($1,$2,'customer',now()+interval '30 minutes')", s.shop, s.guest)
		exec(`INSERT INTO ledger.travel_slot(branch_id,id,starts_at,capacity,terms_version,cancellation_terms,asset_ref,deposit,balance,
			price_version,no_show_terms,chain_id,cancellation_cutoff_seconds,deposit_refund_bps)
			VALUES ($1,$2,now()+$3::interval,10,1,'Whole deposit back before the cutoff',$4,100,200,1,'No-show terms',8283,1800,$5)`,
			s.shop, s.slot, startsIn, escrowTestAsset, bps)
		if escrowLead > 0 {
			exec("INSERT INTO ledger.travel_escrow_branch VALUES ($1,$2)", s.shop, escrowLead)
		}
		return s
	}
	hold := func(s scene) string {
		t.Helper()
		return text(`SELECT ledger.travel_hold($1,$2,$3,$4,$5,1,1,$6,'200',$7)::text`, s.tenant, s.shop, s.guest, fresh(), s.slot, escrowDepositWon, escrowTestAsset)
	}
	deposit := func(s scene, booking string) string {
		t.Helper()
		return text(`SELECT ledger.travel_start_leg($1,$2,$3,$4,'deposit')::text`, s.tenant, s.shop, s.guest, booking)
	}
	allowed := func(s scene, sale string) bool {
		t.Helper()
		var ok bool
		if err := admin.QueryRow(ctx, `SELECT ledger.order_escrow_allowed($1,$2,$3,$4,decode(repeat('00',32),'hex'))`,
			s.tenant, s.shop, s.guest, sale).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	// lock makes the deposit sale an order held by the escrow, as the lock confirmation leaves it.
	lock := func(s scene, sale string) {
		t.Helper()
		exec("SET session_replication_role=replica")
		exec("UPDATE ledger.sale SET state='paid' WHERE id=$1", sale)
		exec(`INSERT INTO ledger.quote_work(sale_id,actor_id,claim_digest,quote_id,order_id,nonce,expected_revision,profile_version,merchant_signer,
			payer,payer_generation,payer_role,issued_at,expires_at,fence,lease_until,payload_cipher,signed_digest)
			VALUES($1,$2,decode(md5(random()::text)||md5(random()::text),'hex'),decode(md5(random()::text)||md5(random()::text),'hex'),
			decode(md5(random()::text)||md5(random()::text),'hex'),decode(md5(random()::text)||md5(random()::text),'hex'),0,1,
			substring(decode(md5(random()::text)||md5(random()::text),'hex') FROM 1 FOR 20),
			substring(decode(md5(random()::text)||md5(random()::text),'hex') FROM 1 FOR 20),1,1,now()-interval '1 hour',now()-interval '30 minutes',1,now(),'x',
			decode(md5(random()::text)||md5(random()::text),'hex'))`, sale, s.guest)
		exec(`INSERT INTO ledger.payment(sale_id,stream_id,merchant_key,evidence_id,tx_hash,log_index,inclusion_hash,included_at,asset_ref,payer,
			payer_generation,payment_mode,principal) VALUES($1,gen_random_uuid(),'0x'||repeat('ab',32),gen_random_uuid(),
			'0x'||encode(sha256(random()::text::bytea),'hex'),0,'0x'||repeat('ef',32),now()-interval '50 minutes',$2,'0x'||repeat('12',20),1,1,100)`, sale, escrowTestAsset)
		exec(`INSERT INTO ledger.order_escrow(sale_id,contract_ref,confirmer_ref,deliver_by,confirm_window) VALUES($1,$2,$2,$3,3600)`,
			sale, escrowContract, time.Now().Add(8*24*time.Hour).Unix())
		exec("SET session_replication_role=origin")
	}
	actions := func(sale, kind, state string) int {
		return count("SELECT count(*) FROM ledger.escrow_action WHERE sale_id=$1 AND kind=$2 AND state=$3", sale, kind, state)
	}
	sweep := func(s scene) { exec("SELECT * FROM ledger.claim_escrow_follow(ARRAY[$1::uuid])", s.shop) }
	startNow := func(booking string) {
		t.Helper()
		exec(`UPDATE ledger.travel_booking SET starts_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, booking)
	}
	// cancelled records the contract's cancel event for the order, as the worker does after the transaction is final.
	cancelled := func(sale string) {
		t.Helper()
		exec(`SELECT ledger.record_escrow_event($1,$2,gen_random_uuid(),'cancelled',NULL,0,100,'0x'||encode(sha256(random()::text::bytea),'hex'),0,
			'0x'||repeat('cd',32),now())`, sale, escrowContract)
	}

	t.Run("the escrow admits the deposit of a listed branch within its lead", func(t *testing.T) {
		s := build(10000, "2 hours", 7200*2)
		sale := deposit(s, hold(s))
		if !allowed(s, sale) {
			t.Fatal("deposit refused")
		}
	})
	t.Run("the escrow keeps refusing what it did not admit", func(t *testing.T) {
		half := build(5000, "2 hours", 14400)
		long := build(10000, "2 hours", 3600)
		unlisted := build(10000, "2 hours", 0)
		cases := map[string]struct {
			s    scene
			sale func(s scene) string
		}{
			"half deposit refund": {half, func(s scene) string { return deposit(s, hold(s)) }},
			"lead too long":       {long, func(s scene) string { return deposit(s, hold(s)) }},
			"branch not listed":   {unlisted, func(s scene) string { return deposit(s, hold(s)) }},
		}
		for name, c := range cases {
			if allowed(c.s, c.sale(c.s)) {
				t.Errorf("%s: admitted", name)
			}
		}
		listed := build(10000, "2 hours", 14400)
		// A reservation has a leg only by hand: its constraints keep a started payment away.
		reserved := text(`SELECT ledger.travel_reserve($1,$2,$3,$4,$5,1,1,$6,'200',$7)::text`, listed.tenant, listed.shop, listed.guest, fresh(), listed.slot, escrowDepositWon, escrowTestAsset)
		strayLeg := func(s scene, booking, kind string) string {
			sale := fresh()
			exec("INSERT INTO ledger.sale(id,branch_id,origin,origin_ref,asset_ref,amount) VALUES($1,$2,'travel',gen_random_uuid(),$3,100)", sale, s.shop, escrowTestAsset)
			exec("INSERT INTO ledger.travel_booking_leg VALUES($1,$2,$3,$4)", s.shop, booking, kind, sale)
			return sale
		}
		if allowed(listed, strayLeg(listed, reserved, "deposit")) {
			t.Error("reservation admitted")
		}
		paying := hold(listed)
		if allowed(listed, strayLeg(listed, paying, "balance")) {
			t.Error("balance leg admitted")
		}
		cancelledBooking := hold(listed)
		sale := deposit(listed, cancelledBooking)
		exec("UPDATE ledger.travel_booking SET cancel_requested_at=now() WHERE id=$1", cancelledBooking)
		if allowed(listed, sale) {
			t.Error("cancelled booking admitted")
		}
		releasedBooking := hold(listed)
		sale = deposit(listed, releasedBooking)
		exec("UPDATE ledger.travel_booking SET released_at=now() WHERE id=$1", releasedBooking)
		if allowed(listed, sale) {
			t.Error("released booking admitted")
		}
		// Other origins: a pos sale is refused as before, a sale that is no leg of a booking too.
		stray := fresh()
		exec("INSERT INTO ledger.sale(id,branch_id,origin,origin_ref,asset_ref,amount) VALUES($1,$2,'travel',gen_random_uuid(),$3,100)", stray, listed.shop, escrowTestAsset)
		if allowed(listed, stray) {
			t.Error("travel sale without a booking admitted")
		}
		pos, menu := fresh(), fresh()
		exec("INSERT INTO ledger.sale(id,branch_id,origin,origin_ref,asset_ref,amount) VALUES($1,$2,'pos',gen_random_uuid(),$3,100)", pos, listed.shop, escrowTestAsset)
		exec("INSERT INTO ledger.sale(id,branch_id,origin,origin_ref,asset_ref,amount) VALUES($1,$2,'menu',gen_random_uuid(),$3,100)", menu, listed.shop, escrowTestAsset)
		if allowed(listed, pos) || !allowed(listed, menu) {
			t.Error("pos or menu rule changed")
		}
	})

	t.Run("the sweep delivers at the slot start, and only a live booking", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		live, ended := hold(s), hold(s)
		liveSale, endedSale := deposit(s, live), deposit(s, ended)
		lock(s, liveSale)
		lock(s, endedSale)
		sweep(s)
		if actions(liveSale, "deliver", "queued") != 0 {
			t.Fatal("delivered before the slot starts")
		}
		startNow(live)
		startNow(ended)
		exec("UPDATE ledger.travel_booking SET cancel_requested_at=now(),cancellation_deadline=now()-interval '1 hour' WHERE id=$1", ended)
		sweep(s)
		sweep(s)
		if n := actions(liveSale, "deliver", "queued"); n != 1 {
			t.Fatalf("deliver actions %d, want 1 after two sweeps", n)
		}
		if actions(endedSale, "deliver", "queued") != 0 {
			t.Fatal("a cancelled booking is delivered")
		}
		if n := actions(endedSale, "cancel", "queued"); n != 0 {
			t.Fatalf("a cancel after the cutoff was queued: %d", n)
		}
	})
	t.Run("the sweep cancels a cancel requested before the cutoff, once", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		exec("UPDATE ledger.travel_booking SET cancel_requested_at=now() WHERE id=$1", booking)
		// The deposit locks after the cancel: no call of travel_cancel saw it.
		lock(s, sale)
		sweep(s)
		sweep(s)
		if n := actions(sale, "cancel", "queued"); n != 1 {
			t.Fatalf("cancel actions %d, want 1", n)
		}
	})
	t.Run("a cancel queues the escrow cancel at once and the seat is freed by the event", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		lock(s, sale)
		exec("SELECT ledger.travel_cancel($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking)
		exec("SELECT ledger.travel_cancel($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking)
		if n := actions(sale, "cancel", "queued"); n != 1 {
			t.Fatalf("cancel actions %d, want 1", n)
		}
		remaining := func() int {
			return count(`SELECT remaining FROM ledger.travel_slots($1,$2,$3)`, s.tenant, s.shop, s.guest)
		}
		exec("SELECT ledger.travel_reconcile_slot($1,$2)", s.shop, s.slot)
		if remaining() != 9 || text("SELECT state FROM ledger.travel_owned($1,$2,$3,$4,NULL)", s.tenant, s.shop, s.guest, booking) != "cancelling" {
			t.Fatal("the seat was freed before the contract returned the deposit")
		}
		if got := text("SELECT refund_state FROM ledger.travel_legs_with_refunds($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking); got != "waiting-refund" {
			t.Fatalf("refund state %q", got)
		}
		cancelled(sale)
		if got := text("SELECT refund_state||'/'||refunded FROM ledger.travel_legs_with_refunds($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking); got != "settled/100" {
			t.Fatalf("refund after the event %q", got)
		}
		exec("SELECT ledger.travel_reconcile_slot($1,$2)", s.shop, s.slot)
		if remaining() != 10 || text("SELECT state FROM ledger.travel_owned($1,$2,$3,$4,NULL)", s.tenant, s.shop, s.guest, booking) != "cancelled" {
			t.Fatal("the seat was not freed after the event")
		}
		if actions(sale, "cancel", "final") != 1 {
			t.Fatal("the cancel action was not closed by its event")
		}
	})
	t.Run("a cancel after the cutoff is refused", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		lock(s, sale)
		exec("UPDATE ledger.travel_booking SET cancellation_deadline=now()-interval '1 second' WHERE id=$1", booking)
		var id string
		err := admin.QueryRow(ctx, "SELECT ledger.travel_cancel($1,$2,$3,$4)::text", s.tenant, s.shop, s.guest, booking).Scan(&id)
		if code(err) != "P0002" || actions(sale, "cancel", "queued") != 0 {
			t.Fatalf("cancel after cutoff: %v", err)
		}
	})
	t.Run("the balance leg is refused after the deposit went into escrow", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		lock(s, sale)
		var id string
		err := admin.QueryRow(ctx, "SELECT ledger.travel_start_leg($1,$2,$3,$4,'balance')::text", s.tenant, s.shop, s.guest, booking).Scan(&id)
		if code(err) != "P0001" || !strings.Contains(err.Error(), "escrow") {
			t.Fatalf("balance leg: %v", err)
		}
	})
	t.Run("a store cancel blocks the deliver and queues the cancel", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		lock(s, sale)
		startNow(booking)
		sweep(s)
		if actions(sale, "deliver", "queued") != 1 {
			t.Fatal("no deliver was queued")
		}
		operator, key := fresh(), fresh()
		call := func(actor string) (string, error) {
			var out []byte
			err := admin.QueryRow(ctx, "SELECT ledger.finance_travel_store_cancel($1,$2,$3,$4,$5)", s.tenant, s.shop, actor, key, booking).Scan(&out)
			return string(out), err
		}
		if _, err := call(operator); code(err) != "42501" {
			t.Fatalf("without a grant: %v", err)
		}
		exec("INSERT INTO ledger.finance_grant VALUES ($1,$2,'escrow_claim',now()+interval '10 minutes')", s.shop, operator)
		first, err := call(operator)
		if err != nil {
			t.Fatal(err)
		}
		var view map[string]string
		if json.Unmarshal([]byte(first), &view) != nil || view["state"] != "cancelling" {
			t.Fatalf("view %s", first)
		}
		if again, err := call(operator); err != nil || again != first {
			t.Fatalf("repeat: %s %v", again, err)
		}
		if actions(sale, "deliver", "queued") != 0 || actions(sale, "deliver", "superseded") != 1 || actions(sale, "cancel", "queued") != 1 {
			t.Fatal("deliver was not withdrawn or cancel not queued")
		}
		sweep(s)
		if actions(sale, "deliver", "queued") != 0 || actions(sale, "cancel", "queued") != 1 {
			t.Fatal("the sweep queued a deliver for a store-cancelled booking")
		}
		cancelled(sale)
		if _, err := call(operator); err != nil {
			t.Fatalf("a repeat after the event: %v", err)
		}
		other := build(10000, "2 hours", 14400)
		otherBooking := hold(other)
		otherSale := deposit(other, otherBooking)
		lock(other, otherSale)
		exec("UPDATE ledger.order_escrow SET settled=true WHERE sale_id=$1", otherSale)
		exec("INSERT INTO ledger.finance_grant VALUES ($1,$2,'escrow_claim',now()+interval '10 minutes')", other.shop, operator)
		var out []byte
		err = admin.QueryRow(ctx, "SELECT ledger.finance_travel_store_cancel($1,$2,$3,$4,$5)", other.tenant, other.shop, operator, fresh(), otherBooking).Scan(&out)
		if code(err) != "P1070" {
			t.Fatalf("a settled order: %v", err)
		}
	})
	t.Run("a store cancel is refused while a payout is under way", func(t *testing.T) {
		operator := fresh()
		for name, prepare := range map[string]func(sale string, s scene){
			"receipt queued": func(sale string, s scene) {
				exec("SET session_replication_role=replica")
				exec(`INSERT INTO ledger.escrow_action(branch_id,kind,sale_id,claimable_at,approval_cipher) VALUES($1,'receipt',$2,$3,decode(repeat('00',93),'hex'))`, s.shop, sale, time.Now().Unix()+10)
				exec("SET session_replication_role=origin")
			},
			"claim queued": func(sale string, s scene) {
				action := text(`INSERT INTO ledger.escrow_action(branch_id,kind) VALUES($1,'claim') RETURNING id::text`, s.shop)
				exec("INSERT INTO ledger.escrow_claim_order(action_id,sale_id,position) VALUES($1,$2,1)", action, sale)
			},
			"released": func(sale string, s scene) {
				exec("SET session_replication_role=replica")
				exec(`INSERT INTO ledger.order_escrow_event(evidence_id,sale_id,kind,reason,tx_hash,log_index,inclusion_hash,included_at)
					VALUES(gen_random_uuid(),$1,'released',1,'0x'||repeat('a1',32),0,'0x'||repeat('b2',32),now())`, sale)
				exec("SET session_replication_role=origin")
			},
		} {
			s := build(10000, "2 hours", 14400)
			booking := hold(s)
			sale := deposit(s, booking)
			lock(s, sale)
			exec("INSERT INTO ledger.finance_grant VALUES ($1,$2,'escrow_claim',now()+interval '10 minutes')", s.shop, operator)
			prepare(sale, s)
			var out []byte
			err := admin.QueryRow(ctx, "SELECT ledger.finance_travel_store_cancel($1,$2,$3,$4,$5)", s.tenant, s.shop, operator, fresh(), booking).Scan(&out)
			if code(err) != "P1070" || actions(sale, "cancel", "queued") != 0 {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
	t.Run("a cancel that lost to a payout does not read as refunded", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		lock(s, sale)
		exec("SELECT ledger.travel_cancel($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking)
		exec("SET session_replication_role=replica")
		exec(`INSERT INTO ledger.order_escrow_event(evidence_id,sale_id,kind,reason,tx_hash,log_index,inclusion_hash,included_at)
			VALUES(gen_random_uuid(),$1,'released',1,'0x'||repeat('a1',32),0,'0x'||repeat('b2',32),now())`, sale)
		exec("SET session_replication_role=origin")
		exec("SELECT ledger.travel_reconcile_slot($1,$2)", s.shop, s.slot)
		if got := text("SELECT refund_state||'/'||refunded FROM ledger.travel_legs_with_refunds($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking); got != "not-due/0" {
			t.Fatalf("a paid-out deposit reads %q", got)
		}
		if got := text("SELECT state FROM ledger.travel_owned($1,$2,$3,$4,NULL)", s.tenant, s.shop, s.guest, booking); got != "cancelled" {
			t.Fatalf("state %q", got)
		}
		if n := count(`SELECT remaining FROM ledger.travel_slots($1,$2,$3)`, s.tenant, s.shop, s.guest); n != 10 {
			t.Fatalf("the seat of a booking cancelled after a payout stays taken: remaining %d", n)
		}
	})
	t.Run("a cancel that keeps failing is retried with a growing wait and stops after 20", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		booking := hold(s)
		sale := deposit(s, booking)
		lock(s, sale)
		exec("SELECT ledger.travel_cancel($1,$2,$3,$4)", s.tenant, s.shop, s.guest, booking)
		finish := func(ago string) {
			exec("UPDATE ledger.escrow_action SET state='failed',closed_at=clock_timestamp()-$2::interval WHERE sale_id=$1 AND kind='cancel' AND state='queued'", sale, ago)
		}
		finish("1 minute")
		sweep(s)
		if actions(sale, "cancel", "queued") != 0 {
			t.Fatal("retried before the first wait of 5 minutes")
		}
		exec("UPDATE ledger.escrow_action SET closed_at=clock_timestamp()-interval '6 minutes' WHERE sale_id=$1 AND kind='cancel'", sale)
		sweep(s)
		if actions(sale, "cancel", "queued") != 1 {
			t.Fatal("no retry after the first wait")
		}
		finish("6 minutes") // two failures: the wait is 10 minutes
		sweep(s)
		if actions(sale, "cancel", "queued") != 0 {
			t.Fatal("retried before 10 minutes after the second failure")
		}
		exec("UPDATE ledger.escrow_action SET closed_at=clock_timestamp()-interval '11 minutes' WHERE sale_id=$1 AND kind='cancel'", sale)
		sweep(s)
		if actions(sale, "cancel", "queued") != 1 {
			t.Fatal("no retry after the second wait")
		}
		finish("7 hours")
		for i := 0; i < 20; i++ {
			exec(`INSERT INTO ledger.escrow_action(branch_id,kind,sale_id,state,closed_at) VALUES($1,'cancel',$2,'failed',clock_timestamp()-interval '7 hours')`, s.shop, sale)
		}
		sweep(s)
		if n := count("SELECT count(*) FROM ledger.escrow_action WHERE sale_id=$1 AND kind='cancel'", sale); n != 23 || actions(sale, "cancel", "queued") != 0 {
			t.Fatalf("after 20 failures the sweep queued again: %d rows", n)
		}
		var page string
		if err := admin.QueryRow(ctx, "SELECT ledger.escrow_order_page($1,$2,'',NULL,$3)::text", s.shop, fresh(), sale).Scan(&page); err != nil || !strings.Contains(page, `"cancelStuck": true`) {
			t.Fatalf("the finance list does not show the stuck cancel: %s %v", page, err)
		}
	})
	t.Run("the sweep leaves a menu order without a pickup alone and treats one with a pickup as before", func(t *testing.T) {
		s := build(10000, "2 hours", 0)
		menuSale := func() string {
			sale := fresh()
			exec("INSERT INTO ledger.sale(id,branch_id,origin,origin_ref,asset_ref,amount) VALUES($1,$2,'menu',gen_random_uuid(),$3,100)", sale, s.shop, escrowTestAsset)
			lock(s, sale)
			exec("UPDATE ledger.order_escrow SET deliver_by=$2 WHERE sale_id=$1", sale, time.Now().Add(-time.Hour).Unix())
			return sale
		}
		bare, picked := menuSale(), menuSale()
		exec("INSERT INTO ledger.pickup(sale_id,branch_id,business_day,number) VALUES($1,$2,current_date,7)", picked, s.shop)
		sweep(s)
		sweep(s)
		if n := count("SELECT count(*) FROM ledger.escrow_action WHERE sale_id=$1", bare); n != 0 {
			t.Fatalf("a menu order without a pickup got %d actions", n)
		}
		if n := actions(picked, "refund-undelivered", "queued"); n != 1 {
			t.Fatalf("a menu order with a pickup got %d undelivered refunds, want 1", n)
		}
	})
	t.Run("a ledger refund of an escrow sale still raises", func(t *testing.T) {
		s := build(10000, "2 hours", 14400)
		sale := deposit(s, hold(s))
		lock(s, sale)
		_, err := admin.Exec(ctx, `INSERT INTO ledger.refund(sale_id,request_key,chain_refund_id,amount,requester,requested_at,state,reason_code)
			VALUES($1,gen_random_uuid(),decode(repeat('01',32),'hex'),10,gen_random_uuid(),now(),'requested','partial_service')`, sale)
		if code(err) != "P1001" {
			t.Fatalf("refund of an escrow sale: %v", err)
		}
	})

	t.Run("pay now is listed by the ledger and by the profile", func(t *testing.T) {
		role := "nu54_paynow_" + strings.TrimPrefix(cfg.Database, "nu54_commerce_")
		exec("CREATE ROLE " + pgx.Identifier{role}.Sanitize() + " LOGIN IN ROLE nu54_p05_commerce")
		defer admin.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{role}.Sanitize())
		store, err := Open(ctx, cfg.ConnString()+" user="+role)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()

		s := build(10000, "2 hours", 14400)
		far := fresh()
		exec(`INSERT INTO ledger.travel_slot(branch_id,id,starts_at,capacity,terms_version,cancellation_terms,asset_ref,deposit,balance,
			price_version,no_show_terms,chain_id,cancellation_cutoff_seconds,deposit_refund_bps)
			VALUES ($1,$2,now()+interval '10 days',10,1,'x',$3,100,200,1,'x',8283,1800,10000)`, s.shop, far, escrowTestAsset)
		half := fresh()
		exec(`INSERT INTO ledger.travel_slot(branch_id,id,starts_at,capacity,terms_version,cancellation_terms,asset_ref,deposit,balance,
			price_version,no_show_terms,chain_id,cancellation_cutoff_seconds,deposit_refund_bps)
			VALUES ($1,$2,now()+interval '1 hour',10,1,'x',$3,100,200,1,'x',8283,1800,5000)`, s.shop, half, escrowTestAsset)
		unlisted := build(10000, "2 hours", 0)

		won := Token{Name: "NU54 Test KRW", Symbol: "WKRC", Label: "KRWC", Decimals: 18}
		escrowWon := HTTP{Store: store, Profiles: map[string]Profile{s.shop: {Escrow: true, Token: won}, unlisted.shop: {Escrow: true, Token: won}}}
		slots := func(h HTTP, branch string, ids ...string) map[string]bool {
			t.Helper()
			list := make([]TravelSlot, len(ids))
			for i, id := range ids {
				list[i].ID = id
			}
			if err := h.markPayNow(ctx, branch, list); err != nil {
				t.Fatal(err)
			}
			out := map[string]bool{}
			for _, slot := range list {
				out[slot.ID] = slot.PayNow
			}
			return out
		}
		got := slots(escrowWon, s.shop, s.slot, far, half)
		if !got[s.slot] || got[far] || got[half] {
			t.Fatalf("payable slots %v, want only the near slot with a whole refund", got)
		}
		if got := slots(escrowWon, unlisted.shop, unlisted.slot); got[unlisted.slot] {
			t.Fatal("a branch without a travel escrow row is payable")
		}
		notEscrow := HTTP{Store: store, Profiles: map[string]Profile{s.shop: {Token: won}}}
		dollars := HTTP{Store: store, Profiles: map[string]Profile{s.shop: {Escrow: true}}}
		if slots(notEscrow, s.shop, s.slot)[s.slot] || slots(dollars, s.shop, s.slot)[s.slot] || slots(HTTP{Store: store}, s.shop, s.slot)[s.slot] {
			t.Fatal("a profile that is not an escrow won profile is payable")
		}
		body, _ := json.Marshal(TravelSlot{})
		if !strings.Contains(string(body), `"payNow":false`) {
			t.Fatalf("payNow missing from %s", body)
		}
	})
}
