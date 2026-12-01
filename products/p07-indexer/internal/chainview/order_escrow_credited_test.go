package chainview

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// credited is the fact a closeOrCredit call leaves after an order's outcome when the token refused the transfer.
func creditedEvent(profile Profile, order, tx byte, index int32, account common.Address, amount string) Event {
	return Event{Kind: "credited", Merchant: orderMerchant.Hex(), Order: (common.Hash{31: order}).Hex(),
		TxHash: (common.Hash{30: 1, 31: tx}).Hex(), Index: index, Asset: lower(profile.Asset), Amount: amount, Recipient: lower(account)}
}

// Credited facts are stored after the outcome they follow, readable only by the scoped server login for the order and
// for its transaction, left out of the finance day, compared by a replay and held with the stream.
func TestPostgresOrderEscrowCreditedFacts(t *testing.T) {
	url, db, repository, profile := escrowFixture(t, 55)
	ctx := context.Background()
	day := time.Unix(1800000000, 0).UTC().Truncate(24 * time.Hour)
	at := func(height int64, hash, parent byte, when time.Time, events ...Event) Block {
		return Block{Header: Header{Height: height, Hash: common.Hash{31: hash}, Parent: common.Hash{31: parent}, Time: when}, Events: events}
	}
	const paid, refunded, plain byte = 1, 2, 3
	// One closeOrCredit claim pays order 1 to a refusing store; one cancel refunds order 2 to a refusing payer.
	// Order 3 is released normally in the same block.
	source := &fakeChain{final: 2, blocks: map[int64]Block{
		1: at(1, 1, 0, day.Add(-time.Hour)),
		2: at(2, 2, 1, day.Add(time.Hour), moneyEvent(profile, "locked", paid, 1, 0, "100"),
			moneyEvent(profile, "locked", refunded, 2, 1, "200"), moneyEvent(profile, "locked", plain, 3, 2, "400")),
		3: at(3, 3, 2, day.Add(2*time.Hour), moneyEvent(profile, "released", paid, 5, 0, "100"),
			creditedEvent(profile, paid, 5, 1, orderBeneficiary, "100"),
			moneyEvent(profile, "cancelled", refunded, 6, 0, "200"), creditedEvent(profile, refunded, 6, 1, orderPayer, "200"),
			moneyEvent(profile, "released", plain, 7, 0, "400")),
		4: at(4, 4, 3, day.Add(25*time.Hour)),
	}}
	reader := &Reader{Profile: profile, Source: source, DB: repository}
	poll := func() {
		t.Helper()
		if err := reader.Poll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	poll()
	activate(t, db, profile.StreamID, profile.GenerationID)
	merchant := orderMerchant.Hex()
	server, role := orderReader(t, url, db, profile.StreamID, merchant)
	facts := func(order byte) []orderFact {
		t.Helper()
		return orderFacts(t, server, profile.StreamID, merchant, (common.Hash{31: order}).Hex())
	}
	kinds := func(got []orderFact) []string {
		var out []string
		for _, f := range got {
			out = append(out, f.kind)
		}
		return out
	}
	if got := facts(paid); !slices.Equal(kinds(got), []string{"locked"}) {
		t.Fatalf("unconfirmed credit exposed: %v", kinds(got))
	}
	var observed int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM chainview.observed_event WHERE generation_id=$1 AND kind='credited'",
		profile.GenerationID).Scan(&observed); err != nil || observed != 2 {
		t.Fatalf("credited facts observed before finality: %d %v", observed, err)
	}
	source.final = 4
	poll()

	// The order reads its outcome, then the credit naming the account and the amount.
	got := facts(paid)
	if !slices.Equal(kinds(got), []string{"locked", "released", "credited"}) {
		t.Fatalf("paid order: %v", kinds(got))
	}
	if f := got[2]; f.beneficiary != lower(orderBeneficiary) || f.amount != "100" || f.payer != "" || f.reason != -1 ||
		f.tx != got[1].tx || f.index != 1 || f.height != 3 || f.contract != lower(profile.Contract) || f.abi != escrowABIHash {
		t.Fatalf("credited payout: %+v", f)
	}
	got = facts(refunded)
	if !slices.Equal(kinds(got), []string{"locked", "cancelled", "credited"}) || got[2].beneficiary != lower(orderPayer) ||
		got[2].amount != "200" || got[2].payer != "" {
		t.Fatalf("credited refund: %+v", got)
	}
	if got := facts(plain); !slices.Equal(kinds(got), []string{"locked", "released"}) {
		t.Fatalf("a paid order gained a credit: %v", kinds(got))
	}
	// The transaction read the server uses for a claim keeps the credit next to the outcome it follows.
	var outcomes []string
	if err := server.QueryRow(ctx, `SELECT array_agg(kind||':'||order_ref ORDER BY log_index) FROM chainview.escrow_transaction($1,$2,$3)`,
		profile.StreamID, merchant, (common.Hash{30: 1, 31: 5}).Hex()).Scan(&outcomes); err != nil ||
		!slices.Equal(outcomes, []string{"released:" + (common.Hash{31: paid}).Hex(), "credited:" + (common.Hash{31: paid}).Hex()}) {
		t.Fatalf("claim transaction: %v %v", outcomes, err)
	}

	// A credit is not money paid out: the finance day counts the outcomes only, and its digest leaves the credits out.
	finance := dayEvidence(t, server, profile, merchant, day)
	if finance == nil || finance.Locked != "700" || finance.LockedCount != 3 || finance.Released != "500" || finance.ReleasedCount != 2 ||
		finance.Cancelled != "200" || finance.CancelledCount != 1 || finance.Count != 6 {
		t.Fatalf("finance day: %+v", finance)
	}
	block2, block3 := source.blocks[2].Hash.Hex(), source.blocks[3].Hash.Hex()
	tx := func(n byte) string { return (common.Hash{30: 1, 31: n}).Hex() }
	var rebuilt string
	if err := db.QueryRow(ctx, `SELECT encode(sha256(convert_to(jsonb_agg(jsonb_build_array(kind,tx,idx,block,amount)
		ORDER BY tx COLLATE "C",idx,block COLLATE "C")::text,'UTF8')),'hex') FROM (VALUES
		('locked',$1::text,0,$7::text,'100'),('locked',$2,1,$7,'200'),('locked',$3,2,$7,'400'),
		('released',$4,0,$8::text,'100'),('cancelled',$5,0,$8,'200'),('released',$6,0,$8,'400')) v(kind,tx,idx,block,amount)`,
		tx(1), tx(2), tx(3), tx(5), tx(6), tx(7), block2, block3).Scan(&rebuilt); err != nil || rebuilt != finance.Digest {
		t.Fatalf("day digest is not the outcomes alone: %s %s %v", rebuilt, finance.Digest, err)
	}

	// An incomplete or mixed credit cannot be stored.
	for _, set := range []string{"recipient_ref=NULL", "amount=0", "amount=NULL", "asset_ref=NULL", "payer_ref=recipient_ref", "reason=1",
		"claimable_at=1", "confirmer_ref=recipient_ref"} {
		if _, err := db.Exec(ctx, "UPDATE chainview.observed_event SET "+set+" WHERE generation_id=$1 AND kind='credited'",
			profile.GenerationID); err == nil {
			t.Fatalf("invalid credit accepted: %s", set)
		}
	}

	// A replay rebuilds the credits and compares them.
	const job = "b0cabaf8-23e5-43d8-b73e-362fa0fb1559"
	if _, err := db.Exec(ctx, "SELECT chainview.start_replay($1,$2,1,now()+interval '1 minute')", profile.StreamID, job); err != nil {
		t.Fatal(err)
	}
	if err := reader.PollReplay(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := db.QueryRow(ctx, "SELECT state FROM chainview.replay_job WHERE id=$1", job).Scan(&state); err != nil || state != "matched" {
		t.Fatalf("replay: %s %v", state, err)
	}
	if _, err := db.Exec(ctx, "UPDATE chainview.observed_event SET amount=amount+1 WHERE generation_id=$1 AND kind='credited'", job); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "SELECT chainview.record_comparison($1,$2,1)", profile.StreamID, job); err == nil {
		t.Fatal("a different credited amount compared as equal")
	}

	// Only the scoped login reads them, and not after its scope ends or while the stream is held.
	if f := orderFacts(t, server, profile.StreamID, (common.Hash{31: 8}).Hex(), (common.Hash{31: paid}).Hex()); len(f) != 0 {
		t.Fatalf("ungranted merchant readable: %+v", f)
	}
	if _, err := db.Exec(ctx, "UPDATE chainview.receipt_scope SET valid_until=now() WHERE login_role=$1", role); err != nil {
		t.Fatal(err)
	}
	if f := facts(paid); len(f) != 0 {
		t.Fatalf("expired scope readable: %+v", f)
	}
	if _, err := db.Exec(ctx, "UPDATE chainview.receipt_scope SET valid_until=now()+interval '1 hour' WHERE login_role=$1", role); err != nil {
		t.Fatal(err)
	}
	source.blocks[4] = at(4, 44, 3, day.Add(25*time.Hour))
	if err := reader.Poll(ctx); err == nil {
		t.Fatal("contradicted final block accepted")
	}
	if f := facts(paid); len(f) != 0 {
		t.Fatalf("held stream still published credits: %+v", f)
	}
}
