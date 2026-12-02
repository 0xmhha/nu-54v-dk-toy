package chainview

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestExchangeProjectorIdempotencyAndExplorerHTTP(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))

	const (
		depID1  = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		depID2  = "0x1111111111111111111111111111111111111111111111111111111111111111"
		redID1  = "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		board1  = "0x2000000000000000000000000000000000000002"
		board2  = "0x2000000000000000000000000000000000000099"
		payer1  = "0x1000000000000000000000000000000000000001"
		payer2  = "0x1000000000000000000000000000000000000099"
		cdAddr  = "0x5987011531b99084b1ff099be55fc53833bf704b"
		wpAddr  = "0xfee0cc1e688f06707810915fc7f946375f5bb0f9"
		vrAddr  = "0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"
		wrAddr  = "0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"
		wonBlk  = "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		sepBlk  = "0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
		txDep1  = "0x0100000000000000000000000000000000000000000000000000000000000001"
		txPaid1 = "0x0100000000000000000000000000000000000000000000000000000000000002"
		txComp1 = "0x0100000000000000000000000000000000000000000000000000000000000003"
		txInit1 = "0x0100000000000000000000000000000000000000000000000000000000000004"
		txRed1  = "0x0100000000000000000000000000000000000000000000000000000000000005"
		txSpnt1 = "0x0100000000000000000000000000000000000000000000000000000000000005"
		txDep2  = "0x0100000000000000000000000000000000000000000000000000000000000006"
		txRef2  = "0x0100000000000000000000000000000000000000000000000000000000000007"
	)

	events := []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindChargeDeposited, ChainID: 11155111, Contract: cdAddr, TxHash: txDep1, LogIndex: 0,
			BlockHeight: 100, BlockHash: sepBlk, DepositID: depID1, Payer: payer1, Board: board1,
			UsdcAmount: "200000000", WonAmount: "28000000", Rate: "140000",
		},
		{
			Kind: ingest.KindWonPaid, ChainID: 8283, Contract: wpAddr, TxHash: txPaid1, LogIndex: 0,
			BlockHeight: 500, BlockHash: wonBlk, DepositID: depID1, Board: board1, Payer: payer1,
			WonAmount: "28000000", AssetAmount: "28000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeCompleted, ChainID: 11155111, Contract: cdAddr, TxHash: txComp1, LogIndex: 0,
			BlockHeight: 105, BlockHash: sepBlk, DepositID: depID1, WonBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindRedeemInitiated, ChainID: 8283, Contract: vrAddr, TxHash: txInit1, LogIndex: 1,
			BlockHeight: 520, BlockHash: wonBlk, RedeemID: redID1, OriginDepositID: depID1,
			Board: board1, Beneficiary: payer1, WonAmount: "21000000", UsdcAmount: "150000000", Rate: "140000",
			QuoteExpiry: 1800009000,
		},
		{
			Kind: ingest.KindUsdcRedeemed, ChainID: 11155111, Contract: wrAddr, TxHash: txRed1, LogIndex: 0,
			BlockHeight: 110, BlockHash: sepBlk, RedeemID: redID1, OriginDepositID: depID1,
			Beneficiary: payer1, WonAmount: "21000000", UsdcAmount: "150000000", SourceBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindChargeSpent, ChainID: 11155111, Contract: cdAddr, TxHash: txSpnt1, LogIndex: 1,
			BlockHeight: 110, BlockHash: sepBlk, DepositID: depID1, Beneficiary: payer1, UsdcAmount: "150000000",
		},
		// Second deposit gets refunded.
		{
			Kind: ingest.KindChargeDeposited, ChainID: 11155111, Contract: cdAddr, TxHash: txDep2, LogIndex: 0,
			BlockHeight: 115, BlockHash: sepBlk, DepositID: depID2, Payer: payer2, Board: board2,
			UsdcAmount: "50000000", WonAmount: "7000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeRefunded, ChainID: 11155111, Contract: cdAddr, TxHash: txRef2, LogIndex: 0,
			BlockHeight: 120, BlockHash: sepBlk, DepositID: depID2, Payer: payer2, UsdcAmount: "50000000",
		},
	}

	for _, ev := range events {
		applied, err := proj.Apply(ev)
		if err != nil || !applied {
			t.Fatalf("Apply %s: applied=%v err=%v", ev.Kind, applied, err)
		}
	}
	// Duplicate Spent event MUST be ignored (idempotent by (chainId, contract, txHash, logIndex)).
	dupApplied, err := proj.Apply(events[5])
	if err != nil || dupApplied {
		t.Fatalf("duplicate Spent event was re-applied: applied=%v err=%v", dupApplied, err)
	}

	handler := ExchangeHandler(proj)
	query := func(target string) (*httptest.ResponseRecorder, ExchangeResponse) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var out ExchangeResponse
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("unmarshal %s: %v (body=%s)", target, err, rec.Body.String())
			}
		}
		return rec, out
	}

	// Unfiltered query returns both deposits and the redeem with exact JSON shape and security headers.
	rec, all := query("/v2/explorer/exchange")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected headers: %+v", rec.Header())
	}
	if len(all.Deposits) != 2 || len(all.Redeems) != 1 {
		t.Fatalf("want 2 deposits and 1 redeem, got %+v", all)
	}
	// Find depID1 and verify Spent was applied ONCE (200_000_000 - 150_000_000 = 50_000_000).
	var dep1 ExchangeDepositFact
	for _, d := range all.Deposits {
		if d.DepositID == depID1 {
			dep1 = d
		}
	}
	if dep1.RemainingUsdc != "50000000" || !dep1.WonPaid || dep1.State != "completed" ||
		dep1.WonPaidTxHash == nil || *dep1.WonPaidTxHash != txPaid1 {
		t.Fatalf("unexpected dep1 state: %+v", dep1)
	}
	red1 := all.Redeems[0]
	if red1.RedeemID != redID1 || red1.State != "redeemed_11155111" || red1.UsdcAmount != "150000000" ||
		red1.TxHash8283 == nil || *red1.TxHash8283 != txInit1 ||
		red1.TxHash11155111 == nil || *red1.TxHash11155111 != txRed1 ||
		red1.OriginDepositID == nil || *red1.OriginDepositID != depID1 {
		t.Fatalf("unexpected red1 state: %+v", red1)
	}

	// Filter by board (uppercase accepted and normalized).
	_, byBoard := query("/v2/explorer/exchange?board=" + strings.ToUpper(board1))
	if len(byBoard.Deposits) != 1 || byBoard.Deposits[0].DepositID != depID1 || len(byBoard.Redeems) != 1 {
		t.Fatalf("board filter: %+v", byBoard)
	}

	// Filter by payer.
	_, byPayer := query("/v2/explorer/exchange?payer=" + payer2)
	if len(byPayer.Deposits) != 1 || byPayer.Deposits[0].DepositID != depID2 || byPayer.Deposits[0].State != "refunded" || len(byPayer.Redeems) != 0 {
		t.Fatalf("payer filter: %+v", byPayer)
	}

	// Filter by depositId returns both matching deposit and linked redeem.
	_, byDeposit := query("/v2/explorer/exchange?depositId=" + depID1)
	if len(byDeposit.Deposits) != 1 || len(byDeposit.Redeems) != 1 {
		t.Fatalf("depositId filter: %+v", byDeposit)
	}

	// Filter by redeemId returns empty deposits [] (non-null) and matching redeem.
	recRed, byRedeem := query("/v2/explorer/exchange?redeemId=" + redID1)
	if len(byRedeem.Deposits) != 0 || len(byRedeem.Redeems) != 1 || !strings.Contains(recRed.Body.String(), `"deposits":[]`) {
		t.Fatalf("redeemId filter: %+v body=%s", byRedeem, recRed.Body.String())
	}

	// Filter by state.
	_, byState := query("/v2/explorer/exchange?state=refunded")
	if len(byState.Deposits) != 1 || byState.Deposits[0].DepositID != depID2 || len(byState.Redeems) != 0 {
		t.Fatalf("state filter: %+v", byState)
	}

	// Invalid query parameters rejected with 400 Bad Request.
	for _, bad := range []string{
		"/v2/explorer/exchange?board=notanaddress",
		"/v2/explorer/exchange?payer=0x1234",
		"/v2/explorer/exchange?depositId=0xabcd",
		"/v2/explorer/exchange?redeemId=xyz",
		"/v2/explorer/exchange?state=unknown_state",
	} {
		recBad, _ := query(bad)
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", bad, recBad.Code)
		}
	}
}

func TestExchangeProjectorOutOfOrderCrossChainMerge(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))
	const (
		redID  = "0xeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
		depID  = "0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
		board  = "0x2000000000000000000000000000000000000011"
		payer  = "0x1000000000000000000000000000000000000011"
		vrAddr = "0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"
		wrAddr = "0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"
		wonBlk = "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		sepBlk = "0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
		txSep  = "0x0200000000000000000000000000000000000000000000000000000000000001"
		txStb  = "0x0200000000000000000000000000000000000000000000000000000000000002"
		txComp = "0x0200000000000000000000000000000000000000000000000000000000000003"
	)

	// Sepolia Redeemed arrives before StableNet RedeemInitiated.
	if ok, err := proj.Apply(ingest.ChargeExchangeEvent{
		Kind: ingest.KindUsdcRedeemed, ChainID: 11155111, Contract: wrAddr, TxHash: txSep, LogIndex: 0,
		BlockHeight: 200, BlockHash: sepBlk, RedeemID: redID, OriginDepositID: depID,
		Beneficiary: payer, WonAmount: "14000000", UsdcAmount: "100000000", SourceBlockHash: wonBlk,
	}); err != nil || !ok {
		t.Fatalf("apply out-of-order Redeemed: ok=%v err=%v", ok, err)
	}
	// StableNet RedeemInitiated arrives afterwards; must enrich board/rate/txHash8283 without downgrading state.
	if ok, err := proj.Apply(ingest.ChargeExchangeEvent{
		Kind: ingest.KindRedeemInitiated, ChainID: 8283, Contract: vrAddr, TxHash: txStb, LogIndex: 0,
		BlockHeight: 600, BlockHash: wonBlk, RedeemID: redID, OriginDepositID: depID,
		Board: board, Beneficiary: payer, WonAmount: "14000000", UsdcAmount: "100000000", Rate: "140000",
		QuoteExpiry: 1800009999,
	}); err != nil || !ok {
		t.Fatalf("apply late RedeemInitiated: ok=%v err=%v", ok, err)
	}
	resp, err := proj.QueryExchange(context.Background(), ExchangeFilter{RedeemID: redID})
	if err != nil || len(resp.Redeems) != 1 {
		t.Fatalf("query merged redeem: %+v err=%v", resp, err)
	}
	r := resp.Redeems[0]
	if r.State != "redeemed_11155111" || r.Board != board || r.Rate != "140000" ||
		r.TxHash8283 == nil || *r.TxHash8283 != txStb || r.TxHash11155111 == nil || *r.TxHash11155111 != txSep {
		t.Fatalf("unexpected merged redeem: %+v", r)
	}
	// StableNet RedeemCompleted advances to final completed_8283.
	if ok, err := proj.Apply(ingest.ChargeExchangeEvent{
		Kind: ingest.KindRedeemCompleted, ChainID: 8283, Contract: vrAddr, TxHash: txComp, LogIndex: 0,
		BlockHeight: 610, BlockHash: wonBlk, RedeemID: redID, WonAmount: "14000000", AssetAmount: "14000000",
		SepoliaBlockHash: sepBlk,
	}); err != nil || !ok {
		t.Fatalf("apply RedeemCompleted: ok=%v err=%v", ok, err)
	}
	resp, _ = proj.QueryExchange(context.Background(), ExchangeFilter{RedeemID: redID})
	if resp.Redeems[0].State != "completed_8283" {
		t.Fatalf("expected completed_8283, got %s", resp.Redeems[0].State)
	}
}

func TestMigration022ConformsToRunnerAndSecurityRules(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/022_charge_exchange_index.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	// Same regex rule enforced by products/p10-platform/database/migrate.py:
	// no standalone BEGIN/COMMIT/ROLLBACK or psql backslash directives.
	forbidden := regexp.MustCompile(`(?im)(?:^|;)[ \t]*(?:(?:BEGIN|COMMIT|ROLLBACK)\s*(?:;|TRANSACTION\b)|\\)`)
	if forbidden.MatchString(sql) {
		t.Fatal("022_charge_exchange_index.sql contains forbidden transaction or psql directive")
	}
	for _, required := range []string{
		"chainview.exchange_event_log",
		"chainview.exchange_deposit_fact",
		"chainview.exchange_redeem_fact",
		"chainview.active_exchange_summary",
		"chainview.active_exchange_redeem_summary",
		"security_barrier = true",
		"PRIMARY KEY (chain_id, contract_ref, tx_hash, log_index)",
		"UNIQUE (chain_id, contract_ref, tx_hash, log_index)",
		"TO nu54_p07_reconcile, nu54_p07_explorer",
		"TO nu54_p07_public",
		"'credited'",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("022_charge_exchange_index.sql missing required clause %q", required)
		}
	}
}

func TestPostgresChargeExchangeIngestAndPublicAPI(t *testing.T) {
	url := os.Getenv("P07_CHAINVIEW_TEST_URL")
	if url == "" {
		t.Skip("P07_CHAINVIEW_TEST_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	streamID := "c1cabaf8-23e5-43d8-b73e-362fa0fb2201"
	genID := "c1cabaf8-23e5-43d8-b73e-362fa0fb2202"
	hash1 := "0x0000000000000000000000000000000000000000000000000000000000000001"
	hash2 := "0x0000000000000000000000000000000000000000000000000000000000000002"
	hash3 := "0x0000000000000000000000000000000000000000000000000000000000000003"
	depID := "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	redID := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	payer := "0x1000000000000000000000000000000000000001"
	board := "0x2000000000000000000000000000000000000002"
	cdAddr := "0x5987011531b99084b1ff099be55fc53833bf704b"
	vrAddr := "0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"
	wrAddr := "0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"

	_, err = db.Exec(ctx, `INSERT INTO chainview.stream VALUES($1,'11155111',$2,'abi22','manifest22') ON CONFLICT DO NOTHING`, streamID, cdAddr)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO chainview.generation(id,stream_id,base_height,fence,state) VALUES($1,$2,1,0,'building') ON CONFLICT DO NOTHING`, genID, streamID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO chainview.block VALUES
		($1,$2,1,$2,now(),true),
		($1,$3,2,$2,now(),true),
		($1,$4,3,$3,now(),true) ON CONFLICT DO NOTHING`, genID, hash1, hash2, hash3)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `UPDATE chainview.generation SET tip_height=3,tip_hash=$2,finalized_height=2,finalized_hash=$3,state='ready' WHERE id=$1`, genID, hash3, hash2)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO chainview.read_target VALUES($1,$2,1) ON CONFLICT(stream_id) DO UPDATE SET generation_id=$2`, streamID, genID)
	if err != nil {
		t.Fatal(err)
	}

	_, ingestURL := fixtureLogin(t, url, db, "nu54_p07_ingest")
	repo, err := Open(ctx, ingestURL)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	events := []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindChargeDeposited, ChainID: 11155111, Contract: cdAddr,
			TxHash: "0x0100000000000000000000000000000000000000000000000000000000000010", LogIndex: 0,
			BlockHeight: 2, BlockHash: hash2, DepositID: depID, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeCompleted, ChainID: 11155111, Contract: cdAddr,
			TxHash: "0x0100000000000000000000000000000000000000000000000000000000000011", LogIndex: 0,
			BlockHeight: 2, BlockHash: hash2, DepositID: depID, WonBlockHash: hash2,
		},
		{
			Kind: ingest.KindRedeemInitiated, ChainID: 8283, Contract: vrAddr,
			TxHash: "0x0100000000000000000000000000000000000000000000000000000000000012", LogIndex: 0,
			BlockHeight: 2, BlockHash: hash2, RedeemID: redID, OriginDepositID: depID,
			Board: board, Beneficiary: payer, WonAmount: "7000000", UsdcAmount: "50000000", Rate: "140000", QuoteExpiry: 1800009000,
		},
		{
			Kind: ingest.KindUsdcRedeemed, ChainID: 11155111, Contract: wrAddr,
			TxHash: "0x0100000000000000000000000000000000000000000000000000000000000013", LogIndex: 0,
			BlockHeight: 2, BlockHash: hash2, RedeemID: redID, OriginDepositID: depID,
			Beneficiary: payer, WonAmount: "7000000", UsdcAmount: "50000000", SourceBlockHash: hash2,
		},
		{
			Kind: ingest.KindChargeSpent, ChainID: 11155111, Contract: cdAddr,
			TxHash: "0x0100000000000000000000000000000000000000000000000000000000000013", LogIndex: 1,
			BlockHeight: 2, BlockHash: hash2, DepositID: depID, Beneficiary: payer, UsdcAmount: "50000000",
		},
	}
	// Ingest twice to verify idempotency in PostgreSQL (remaining_usdc must stay 50000000, not 0).
	if err := repo.IngestExchangeEvents(ctx, genID, big.NewInt(1), events); err != nil {
		t.Fatal(err)
	}
	if err := repo.IngestExchangeEvents(ctx, genID, big.NewInt(1), events); err != nil {
		t.Fatal(err)
	}

	_, publicURL := fixtureLogin(t, url, db, "nu54_p07_public")
	pub, err := OpenPublic(ctx, publicURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()

	// Public role MUST NOT be able to query raw exchange_deposit_fact directly (least privilege).
	if _, err := pub.db.Exec(ctx, "SELECT * FROM chainview.exchange_deposit_fact"); err == nil {
		t.Fatal("nu54_p07_public can read raw exchange_deposit_fact directly")
	}

	rec := httptest.NewRecorder()
	pub.PublicHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange?board="+board, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("public /v2/explorer/exchange: %d %s", rec.Code, rec.Body.String())
	}
	var resp ExchangeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Deposits) != 1 || resp.Deposits[0].RemainingUsdc != "50000000" || len(resp.Redeems) != 1 || resp.Redeems[0].State != "redeemed_11155111" {
		t.Fatalf("unexpected postgres exchange response: %+v", resp)
	}
}
