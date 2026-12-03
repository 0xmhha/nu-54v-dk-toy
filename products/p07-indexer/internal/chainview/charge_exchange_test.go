package chainview

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/ethereum/go-ethereum/common"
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
		ben1    = "0x3000000000000000000000000000000000000003"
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
			Board: board1, Beneficiary: ben1, WonAmount: "21000000", UsdcAmount: "150000000", Rate: "140000",
			QuoteExpiry: 1800009000,
		},
		{
			Kind: ingest.KindUsdcRedeemed, ChainID: 11155111, Contract: wrAddr, TxHash: txRed1, LogIndex: 0,
			BlockHeight: 110, BlockHash: sepBlk, RedeemID: redID1, OriginDepositID: depID1,
			Beneficiary: ben1, WonAmount: "21000000", UsdcAmount: "150000000", SourceBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindChargeSpent, ChainID: 11155111, Contract: cdAddr, TxHash: txSpnt1, LogIndex: 1,
			BlockHeight: 110, BlockHash: sepBlk, DepositID: depID1, Beneficiary: ben1, UsdcAmount: "150000000",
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
		red1.Beneficiary != ben1 ||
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

	// Filter by payer returns ONLY matching deposits and NEVER filters beneficiary_addr with payer.
	_, byPayer1 := query("/v2/explorer/exchange?payer=" + payer1)
	if len(byPayer1.Deposits) != 1 || byPayer1.Deposits[0].DepositID != depID1 || len(byPayer1.Redeems) != 0 {
		t.Fatalf("payer1 filter: %+v", byPayer1)
	}
	_, byPayer2 := query("/v2/explorer/exchange?payer=" + payer2)
	if len(byPayer2.Deposits) != 1 || byPayer2.Deposits[0].DepositID != depID2 || byPayer2.Deposits[0].State != "refunded" || len(byPayer2.Redeems) != 0 {
		t.Fatalf("payer2 filter: %+v", byPayer2)
	}

	// Filter by beneficiary returns ONLY matching redeems and empty deposits [].
	_, byBen := query("/v2/explorer/exchange?beneficiary=" + strings.ToUpper(ben1))
	if len(byBen.Deposits) != 0 || len(byBen.Redeems) != 1 || byBen.Redeems[0].RedeemID != redID1 {
		t.Fatalf("beneficiary filter: %+v", byBen)
	}
	// Passing payer1 into ?beneficiary= must NOT match red1 (whose beneficiary is ben1).
	_, byWrongBen := query("/v2/explorer/exchange?beneficiary=" + payer1)
	if len(byWrongBen.Deposits) != 0 || len(byWrongBen.Redeems) != 0 {
		t.Fatalf("wrong beneficiary filter: %+v", byWrongBen)
	}
	// Combined ?payer=payer2&beneficiary=ben1 returns payer2's deposit and ben1's redeem independently.
	_, byBoth := query("/v2/explorer/exchange?payer=" + payer2 + "&beneficiary=" + ben1)
	if len(byBoth.Deposits) != 1 || byBoth.Deposits[0].DepositID != depID2 || len(byBoth.Redeems) != 1 || byBoth.Redeems[0].RedeemID != redID1 {
		t.Fatalf("combined payer+beneficiary filter: %+v", byBoth)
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
		"/v2/explorer/exchange?beneficiary=0x5678",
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

func TestExchangeProjectorDualChainDivergingBlockHeights(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))

	const (
		depID  = "0x1212121212121212121212121212121212121212121212121212121212121212"
		redID  = "0x3434343434343434343434343434343434343434343434343434343434343434"
		board  = "0x2000000000000000000000000000000000000042"
		payer  = "0x1000000000000000000000000000000000000042"
		ben    = "0x3000000000000000000000000000000000000042"
		cdAddr = "0x5987011531b99084b1ff099be55fc53833bf704b"
		wpAddr = "0xfee0cc1e688f06707810915fc7f946375f5bb0f9"
		vrAddr = "0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"
		wrAddr = "0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"
		wonBlk = "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		sepBlk = "0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	)

	// Sepolia (11155111) is at low block height 10; StableNet (8283) is at diverging high block height 50000.
	for _, ev := range []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindWonPaid, ChainID: ChainIDStableNet, Contract: wpAddr,
			TxHash: "0x0300000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 50000, BlockHash: wonBlk, DepositID: depID, Board: board, Payer: payer,
			WonAmount: "14000000", AssetAmount: "14000000", Rate: "140000",
		},
		{
			// Arrives after WonPaid to also verify out-of-order deposit correlation!
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x0300000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 10, BlockHash: sepBlk, DepositID: depID, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindRedeemInitiated, ChainID: ChainIDStableNet, Contract: vrAddr,
			TxHash: "0x0300000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 50000, BlockHash: wonBlk, RedeemID: redID, OriginDepositID: depID,
			Board: board, Beneficiary: ben, WonAmount: "7000000", UsdcAmount: "50000000", Rate: "140000",
			QuoteExpiry: 1800009000,
		},
		{
			Kind: ingest.KindUsdcRedeemed, ChainID: ChainIDSepolia, Contract: wrAddr,
			TxHash: "0x0300000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 10, BlockHash: sepBlk, RedeemID: redID, OriginDepositID: depID,
			Beneficiary: ben, WonAmount: "7000000", UsdcAmount: "50000000", SourceBlockHash: wonBlk,
		},
	} {
		if ok, err := proj.Apply(ev); err != nil || !ok {
			t.Fatalf("Apply %s failed: ok=%v err=%v", ev.Kind, ok, err)
		}
	}

	// 1. Neither chain has finalized the target height yet -> both hidden.
	proj.SetWatermark(ChainIDSepolia, 9)
	proj.SetWatermark(ChainIDStableNet, 49999)
	res, err := proj.QueryExchange(context.Background(), ExchangeFilter{})
	if err != nil || len(res.Deposits) != 0 || len(res.Redeems) != 0 {
		t.Fatalf("expected 0 deposits and 0 redeems before finality, got %+v (%v)", res, err)
	}

	// 2. Sepolia finalizes height 10 (StableNet still at 49999): deposit surfaces immediately (with wonPaid=false), redeem stays hidden.
	proj.SetWatermark(ChainIDSepolia, 10)
	res, err = proj.QueryExchange(context.Background(), ExchangeFilter{})
	if err != nil || len(res.Deposits) != 1 || res.Deposits[0].WonPaid || len(res.Redeems) != 0 {
		t.Fatalf("expected finalized Sepolia deposit (wonPaid=false) and 0 redeems, got %+v (%v)", res, err)
	}

	// 3. StableNet finalizes height 50000 (while Sepolia stays at 10!): BOTH deposit (now wonPaid=true) and redeem surface!
	proj.SetWatermark(ChainIDStableNet, 50000)
	res, err = proj.QueryExchange(context.Background(), ExchangeFilter{})
	if err != nil || len(res.Deposits) != 1 || !res.Deposits[0].WonPaid || res.Deposits[0].WonPaidTxHash == nil ||
		len(res.Redeems) != 1 || res.Redeems[0].State != "redeemed_11155111" {
		t.Fatalf("expected both diverging-height chains to surface cleanly, got %+v (%v)", res, err)
	}
	if res.Deposits[0].BlockHeight11155111 == nil || *res.Deposits[0].BlockHeight11155111 != 10 ||
		res.Deposits[0].BlockHeight8283 == nil || *res.Deposits[0].BlockHeight8283 != 50000 {
		t.Fatalf("unexpected deposit per-chain heights: %+v", res.Deposits[0])
	}
	if res.Redeems[0].BlockHeight8283 == nil || *res.Redeems[0].BlockHeight8283 != 50000 ||
		res.Redeems[0].BlockHeight11155111 == nil || *res.Redeems[0].BlockHeight11155111 != 10 {
		t.Fatalf("unexpected redeem per-chain heights: %+v", res.Redeems[0])
	}
}

func TestExchangeCORSHeadersAndOptionsPreflight(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))

	// 1. Default (P07_CORS_ORIGIN unset): fail-closed, no Access-Control-Allow-Origin, OPTIONS rejected with 403.
	t.Setenv("P07_CORS_ORIGIN", "")
	h := ExchangeHandler(proj)
	optNoCfg := httptest.NewRecorder()
	optReq := httptest.NewRequest(http.MethodOptions, "/v2/explorer/exchange", nil)
	optReq.Header.Set("Origin", "http://127.0.0.1:5173")
	h.ServeHTTP(optNoCfg, optReq)
	if optNoCfg.Code != http.StatusForbidden || optNoCfg.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected 403 without ACAO when P07_CORS_ORIGIN unset, got %d header=%q", optNoCfg.Code, optNoCfg.Header().Get("Access-Control-Allow-Origin"))
	}

	// 2. Configured multi-origin P07_CORS_ORIGIN allows matching origins on OPTIONS preflight and GET.
	t.Setenv("P07_CORS_ORIGIN", "http://127.0.0.1:5173, http://localhost:5173")
	h = ExchangeHandler(proj)
	optOK := httptest.NewRecorder()
	optReqOK := httptest.NewRequest(http.MethodOptions, "/v2/explorer/exchange", nil)
	optReqOK.Header.Set("Origin", "http://127.0.0.1:5173")
	h.ServeHTTP(optOK, optReqOK)
	if optOK.Code != http.StatusNoContent ||
		optOK.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" ||
		optOK.Header().Get("Access-Control-Allow-Methods") != "GET, OPTIONS" ||
		optOK.Header().Get("Vary") != "Origin" {
		t.Fatalf("OPTIONS preflight mismatch: code=%d headers=%+v", optOK.Code, optOK.Header())
	}

	getOK := httptest.NewRecorder()
	getReqOK := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	getReqOK.Header.Set("Origin", "http://localhost:5173")
	h.ServeHTTP(getOK, getReqOK)
	if getOK.Code != http.StatusOK ||
		getOK.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" ||
		getOK.Header().Get("Vary") != "Origin" {
		t.Fatalf("GET with allowed CORS origin failed: code=%d headers=%+v", getOK.Code, getOK.Header())
	}

	// 3. Disallowed Origin MUST NOT receive Access-Control-Allow-Origin (and OPTIONS returns 403).
	optEvil := httptest.NewRecorder()
	optReqEvil := httptest.NewRequest(http.MethodOptions, "/v2/explorer/exchange", nil)
	optReqEvil.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(optEvil, optReqEvil)
	if optEvil.Code != http.StatusForbidden || optEvil.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("disallowed OPTIONS origin should fail with 403 and no ACAO, got %d headers=%+v", optEvil.Code, optEvil.Header())
	}

	getEvil := httptest.NewRecorder()
	getReqEvil := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	getReqEvil.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(getEvil, getReqEvil)
	if getEvil.Code != http.StatusOK || getEvil.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("disallowed GET origin must not receive ACAO, got %d headers=%+v", getEvil.Code, getEvil.Header())
	}

	// 4. Verify PublicStore.PublicHandler() mux routes OPTIONS /v2/explorer/exchange (does not 405).
	pub := &PublicStore{CORSOrigin: "http://127.0.0.1:5173"}
	muxOpt := httptest.NewRecorder()
	muxReq := httptest.NewRequest(http.MethodOptions, "/v2/explorer/exchange", nil)
	muxReq.Header.Set("Origin", "http://127.0.0.1:5173")
	pub.PublicHandler().ServeHTTP(muxOpt, muxReq)
	if muxOpt.Code != http.StatusNoContent || muxOpt.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Fatalf("PublicHandler OPTIONS /v2/explorer/exchange failed: code=%d headers=%+v", muxOpt.Code, muxOpt.Header())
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

func TestContractsAndTopicsStrictlyScopedPerChain(t *testing.T) {
	all := ingest.ChargeContracts{
		ChargeDeposit:  common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b"),
		WonPool:        common.HexToAddress("0xfee0cc1e688f06707810915fc7f946375f5bb0f9"),
		WonReturnVault: common.HexToAddress("0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"),
		WonRedeem:      common.HexToAddress("0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"),
	}

	sepScoped, sepAddrs, sepTopics := ContractsAndTopicsForChain(ChainIDSepolia, all)
	if sepScoped.ChargeDeposit != all.ChargeDeposit || sepScoped.WonRedeem != all.WonRedeem ||
		sepScoped.WonPool != (common.Address{}) || sepScoped.WonReturnVault != (common.Address{}) {
		t.Fatalf("Sepolia contracts leaked StableNet addresses: %+v", sepScoped)
	}
	if len(sepAddrs) != 2 || len(sepTopics) != 8 {
		t.Fatalf("expected 2 Sepolia addresses and 8 Sepolia topics, got %d / %d", len(sepAddrs), len(sepTopics))
	}
	for _, topic := range sepTopics {
		if topic == ingest.TopicWonPaid || topic == ingest.TopicRedeemInitiated ||
			topic == ingest.TopicRedeemCompleted || topic == ingest.TopicRedeemRefunded {
			t.Fatalf("Sepolia topics MUST NOT include StableNet topic %s", topic.Hex())
		}
	}

	stbScoped, stbAddrs, stbTopics := ContractsAndTopicsForChain(ChainIDStableNet, all)
	if stbScoped.WonPool != all.WonPool || stbScoped.WonReturnVault != all.WonReturnVault ||
		stbScoped.ChargeDeposit != (common.Address{}) || stbScoped.WonRedeem != (common.Address{}) {
		t.Fatalf("StableNet contracts leaked Sepolia addresses: %+v", stbScoped)
	}
	if len(stbAddrs) != 2 || len(stbTopics) != 4 {
		t.Fatalf("expected 2 StableNet addresses and 4 StableNet topics, got %d / %d", len(stbAddrs), len(stbTopics))
	}
	for _, topic := range stbTopics {
		if topic == ingest.TopicChargeDeposited || topic == ingest.TopicChargeCompleted ||
			topic == ingest.TopicChargeContested || topic == ingest.TopicChargeContestAnswered ||
			topic == ingest.TopicChargeCompletionRejected || topic == ingest.TopicChargeRefunded ||
			topic == ingest.TopicChargeSpent || topic == ingest.TopicUsdcRedeemed {
			t.Fatalf("StableNet topics MUST NOT include Sepolia topic %s", topic.Hex())
		}
	}
}

func TestExchangeSubjectLockKeysSortedAndValidated(t *testing.T) {
	depZ := "0xFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF"
	depA := "0x000000000000000000000000000000000000000000000000000000000000000a"
	redM := "0x5555555555555555555555555555555555555555555555555555555555555555"

	keys, err := exchangeSubjectLockKeys([]ingest.ChargeExchangeEvent{
		{Kind: ingest.KindChargeDeposited, DepositID: depZ},
		{Kind: ingest.KindRedeemInitiated, RedeemID: redM, OriginDepositID: depA},
		{Kind: ingest.KindWonPaid, DepositID: strings.ToLower(depZ)}, // duplicate with different case
		{Kind: ingest.KindChargeCompleted, DepositID: depA},
	})
	if err != nil {
		t.Fatalf("exchangeSubjectLockKeys: %v", err)
	}
	want := []string{
		"p07-exchange:" + depA,
		"p07-exchange:" + redM,
		"p07-exchange:" + strings.ToLower(depZ),
	}
	if len(keys) != len(want) {
		t.Fatalf("got %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys[%d] = %q, want %q", i, keys[i], want[i])
		}
	}

	if _, err := exchangeSubjectLockKeys([]ingest.ChargeExchangeEvent{{Kind: ingest.KindChargeDeposited}}); err == nil {
		t.Fatal("expected error for missing subject id")
	}
}

func TestExchangeProjectorContestResolutionLifecycle(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))
	const (
		depAns = "0x11111111111111111111111111111111111111111111111111111111111111aa"
		depRej = "0x22222222222222222222222222222222222222222222222222222222222222bb"
		board  = "0x2000000000000000000000000000000000000055"
		payer  = "0x1000000000000000000000000000000000000055"
		cdAddr = "0x5987011531b99084b1ff099be55fc53833bf704b"
		wonBlk = "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		sepBlk = "0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	)

	// Path 1: Deposited -> Completed -> Contested -> ContestAnswered => state=completed, contestUntil=0
	for _, ev := range []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5100000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 100, BlockHash: sepBlk, DepositID: depAns, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeCompleted, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5100000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 101, BlockHash: sepBlk, DepositID: depAns, WonBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindChargeContested, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5100000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 102, BlockHash: sepBlk, DepositID: depAns, AnswerBy: 1801209600,
		},
		{
			Kind: ingest.KindChargeContestAnswered, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5100000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 103, BlockHash: sepBlk, DepositID: depAns, BySigners: true,
		},
	} {
		if applied, err := proj.Apply(ev); err != nil || !applied {
			t.Fatalf("Apply %s: applied=%v err=%v", ev.Kind, applied, err)
		}
	}

	resAns, err := proj.QueryExchange(context.Background(), ExchangeFilter{DepositID: depAns})
	if err != nil || len(resAns.Deposits) != 1 {
		t.Fatalf("query depAns: %+v (%v)", resAns, err)
	}
	if resAns.Deposits[0].State != "completed" || resAns.Deposits[0].ContestUntil != 0 ||
		resAns.Deposits[0].WonBlockHash == nil || *resAns.Deposits[0].WonBlockHash != wonBlk ||
		resAns.Deposits[0].BlockHeight11155111 == nil || *resAns.Deposits[0].BlockHeight11155111 != 103 {
		t.Fatalf("unexpected depAns after ContestAnswered: %+v", resAns.Deposits[0])
	}

	// Path 2: Deposited -> Completed -> Contested -> CompletionRejected => state=open, contestUntil=0, wonBlockHash=nil
	for _, ev := range []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5200000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 200, BlockHash: sepBlk, DepositID: depRej, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeCompleted, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5200000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 201, BlockHash: sepBlk, DepositID: depRej, WonBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindChargeContested, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5200000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 202, BlockHash: sepBlk, DepositID: depRej, AnswerBy: 1801209600,
		},
		{
			Kind: ingest.KindChargeCompletionRejected, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x5200000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 203, BlockHash: sepBlk, DepositID: depRej, BySigners: true,
		},
	} {
		if applied, err := proj.Apply(ev); err != nil || !applied {
			t.Fatalf("Apply %s: applied=%v err=%v", ev.Kind, applied, err)
		}
	}

	resRej, err := proj.QueryExchange(context.Background(), ExchangeFilter{DepositID: depRej})
	if err != nil || len(resRej.Deposits) != 1 {
		t.Fatalf("query depRej: %+v (%v)", resRej, err)
	}
	if resRej.Deposits[0].State != "open" || resRej.Deposits[0].ContestUntil != 0 ||
		resRej.Deposits[0].WonBlockHash != nil ||
		resRej.Deposits[0].BlockHeight11155111 == nil || *resRej.Deposits[0].BlockHeight11155111 != 203 {
		t.Fatalf("unexpected depRej after CompletionRejected: %+v", resRej.Deposits[0])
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

func TestMigration023ConformsToRunnerAndSecurityRules(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/023_charge_exchange_dual_chain.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	forbidden := regexp.MustCompile(`(?im)(?:^|;)[ \t]*(?:(?:BEGIN|COMMIT|ROLLBACK)\s*(?:;|TRANSACTION\b)|\\)`)
	if forbidden.MatchString(sql) {
		t.Fatal("023_charge_exchange_dual_chain.sql contains forbidden transaction or psql directive")
	}
	for _, required := range []string{
		"CREATE TABLE chainview.chain_watermark",
		"chainview.upsert_chain_watermark",
		"chainview.bootstrap_exchange_stream",
		"SECURITY DEFINER SET search_path = pg_catalog, pg_temp",
		"block_height_8283",
		"block_height_11155111",
		"CREATE OR REPLACE VIEW chainview.active_exchange_summary WITH (security_barrier = true)",
		"CREATE OR REPLACE VIEW chainview.active_exchange_redeem_summary WITH (security_barrier = true)",
		"REVOKE ALL ON",
		"TO nu54_p07_ingest",
		"TO nu54_p07_reconcile, nu54_p07_explorer",
		"TO nu54_p07_public",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("023_charge_exchange_dual_chain.sql missing required clause %q", required)
		}
	}
}

func TestMigration024ConformsToRunnerAndSecurityRules(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/024_charge_exchange_contest_resolution.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	forbidden := regexp.MustCompile(`(?im)(?:^|;)[ \t]*(?:(?:BEGIN|COMMIT|ROLLBACK)\s*(?:;|TRANSACTION\b)|\\)`)
	if forbidden.MatchString(sql) {
		t.Fatal("024_charge_exchange_contest_resolution.sql contains forbidden transaction or psql directive")
	}
	for _, required := range []string{
		"ALTER TABLE chainview.observed_event",
		"DROP CONSTRAINT observed_event_kind_check",
		"ALTER TABLE chainview.exchange_event_log",
		"DROP CONSTRAINT exchange_event_log_event_kind_check",
		"'charge_contest_answered'",
		"'charge_completion_rejected'",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("024_charge_exchange_contest_resolution.sql missing required clause %q", required)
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

	// Public role MUST NOT be able to query raw exchange_deposit_fact or chain_watermark directly (least privilege).
	if _, err := pub.db.Exec(ctx, "SELECT * FROM chainview.exchange_deposit_fact"); err == nil {
		t.Fatal("nu54_p07_public can read raw exchange_deposit_fact directly")
	}
	if _, err := pub.db.Exec(ctx, "SELECT * FROM chainview.chain_watermark"); err == nil {
		t.Fatal("nu54_p07_public can read chain_watermark directly")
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

func TestPostgresChargeExchangeDualChainWatermarksAndBootstrap(t *testing.T) {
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

	_, ingestURL := fixtureLogin(t, url, db, "nu54_p07_ingest")
	repo, err := Open(ctx, ingestURL)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	streamID := "e3a7c828-3111-4551-8111-000000000011"
	genID := "e3a7c828-3111-4551-8111-000000000012"
	anchorHash := "0x00000000000000000000000000000000000000000000000000000000000000aa"
	sepHash := "0x0000000000000000000000000000000000000000000000000000000000000010"
	stbHash := "0x0000000000000000000000000000000000000000000000000000000000050000"
	depID := "0x7777777777777777777777777777777777777777777777777777777777777777"
	redID := "0x8888888888888888888888888888888888888888888888888888888888888888"
	board := "0x2000000000000000000000000000000000000077"
	payer := "0x1000000000000000000000000000000000000077"
	beneficiary := "0x3000000000000000000000000000000000000077"
	cdAddr := "0x5987011531b99084b1ff099be55fc53833bf704b"
	wpAddr := "0xfee0cc1e688f06707810915fc7f946375f5bb0f9"
	vrAddr := "0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"
	wrAddr := "0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"

	// 1. Auto-bootstrap exchange stream/generation/read_target with nu54_p07_ingest role (no manual SQL seeding).
	activeGen, err := repo.BootstrapExchangeStream(ctx, streamID, genID, "11155111", cdAddr, 0, anchorHash)
	if err != nil || activeGen != genID {
		t.Fatalf("BootstrapExchangeStream failed: activeGen=%s err=%v", activeGen, err)
	}
	// Idempotent second bootstrap returns the same active generation.
	activeGen2, err := repo.BootstrapExchangeStream(ctx, streamID, genID, "11155111", cdAddr, 0, anchorHash)
	if err != nil || activeGen2 != genID {
		t.Fatalf("idempotent BootstrapExchangeStream failed: activeGen2=%s err=%v", activeGen2, err)
	}

	// 2. Ingest diverging heights: Sepolia at 10, StableNet at 50000.
	events := []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x0900000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 10, BlockHash: sepHash, DepositID: depID, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindWonPaid, ChainID: ChainIDStableNet, Contract: wpAddr,
			TxHash: "0x0900000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 50000, BlockHash: stbHash, DepositID: depID, Board: board, Payer: payer,
			WonAmount: "14000000", AssetAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindRedeemInitiated, ChainID: ChainIDStableNet, Contract: vrAddr,
			TxHash: "0x0900000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 50000, BlockHash: stbHash, RedeemID: redID, OriginDepositID: depID,
			Board: board, Beneficiary: beneficiary, WonAmount: "7000000", UsdcAmount: "50000000", Rate: "140000", QuoteExpiry: 1800009000,
		},
		{
			Kind: ingest.KindUsdcRedeemed, ChainID: ChainIDSepolia, Contract: wrAddr,
			TxHash: "0x0900000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 10, BlockHash: sepHash, RedeemID: redID, OriginDepositID: depID,
			Beneficiary: beneficiary, WonAmount: "7000000", UsdcAmount: "50000000", SourceBlockHash: stbHash,
		},
	}
	if err := repo.IngestExchangeEvents(ctx, activeGen, big.NewInt(1), events); err != nil {
		t.Fatal(err)
	}

	t.Setenv("P07_CORS_ORIGIN", "http://127.0.0.1:5173")
	_, publicURL := fixtureLogin(t, url, db, "nu54_p07_public")
	pub, err := OpenPublic(ctx, publicURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()

	// 3. Before watermarks reach 10 / 50000, bootstrap finalized_height=0 keeps records hidden.
	beforeResp, err := pub.QueryExchange(ctx, ExchangeFilter{Board: board})
	if err != nil || len(beforeResp.Deposits) != 0 || len(beforeResp.Redeems) != 0 {
		t.Fatalf("expected hidden records prior to chain_watermark advance, got %+v (%v)", beforeResp, err)
	}

	// Verify 025 hardened SECURITY DEFINER search_path strictly to pg_catalog (no temp schema).
	var badSearchPathCount int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'chainview'
		  AND p.proname IN ('upsert_chain_watermark', 'bootstrap_exchange_stream')
		  AND p.proconfig IS DISTINCT FROM ARRAY['search_path=pg_catalog']`).Scan(&badSearchPathCount); err != nil {
		t.Fatal(err)
	}
	if badSearchPathCount != 0 {
		t.Fatalf("expected upsert_chain_watermark and bootstrap_exchange_stream search_path=pg_catalog, got %d mismatches", badSearchPathCount)
	}

	// 4. Advance Sepolia watermark to 10 (with StableNet watermark missing first, then at 49999):
	//    deposit visible with wonPaid=false (fail-closed without StableNet watermark), redeem hidden.
	if err := repo.UpsertChainWatermark(ctx, ChainIDSepolia, "sepolia-11155111", 10, sepHash); err != nil {
		t.Fatal(err)
	}
	noStbResp, err := pub.QueryExchange(ctx, ExchangeFilter{Board: board})
	if err != nil || len(noStbResp.Deposits) != 1 || noStbResp.Deposits[0].WonPaid || noStbResp.Deposits[0].WonPaidTxHash != nil || len(noStbResp.Redeems) != 0 {
		t.Fatalf("expected fail-closed wonPaid=false and 0 redeems without StableNet watermark, got %+v (%v)", noStbResp, err)
	}
	if err := repo.UpsertChainWatermark(ctx, ChainIDStableNet, "stablenet-8283", 49999, anchorHash); err != nil {
		t.Fatal(err)
	}
	midResp, err := pub.QueryExchange(ctx, ExchangeFilter{Board: board})
	if err != nil || len(midResp.Deposits) != 1 || midResp.Deposits[0].WonPaid || len(midResp.Redeems) != 0 {
		t.Fatalf("expected Sepolia deposit (wonPaid=false) and 0 redeems, got %+v (%v)", midResp, err)
	}

	// 5. Advance StableNet watermark to 50000 (while Sepolia stays at 10!): BOTH chains surface cleanly!
	if err := repo.UpsertChainWatermark(ctx, ChainIDStableNet, "stablenet-8283", 50000, stbHash); err != nil {
		t.Fatal(err)
	}
	bothResp, err := pub.QueryExchange(ctx, ExchangeFilter{Board: board})
	if err != nil || len(bothResp.Deposits) != 1 || !bothResp.Deposits[0].WonPaid ||
		len(bothResp.Redeems) != 1 || bothResp.Redeems[0].State != "redeemed_11155111" {
		t.Fatalf("expected both diverging-height finalized facts, got %+v (%v)", bothResp, err)
	}

	// 6. Verify separate ?payer= and ?beneficiary= filtering + P07_CORS_ORIGIN over HTTP.
	reqBen := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange?beneficiary="+beneficiary, nil)
	reqBen.Header.Set("Origin", "http://127.0.0.1:5173")
	recBen := httptest.NewRecorder()
	pub.PublicHandler().ServeHTTP(recBen, reqBen)
	if recBen.Code != http.StatusOK || recBen.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Fatalf("CORS GET ?beneficiary failed: code=%d headers=%+v body=%s", recBen.Code, recBen.Header(), recBen.Body.String())
	}
	var benOut ExchangeResponse
	if err := json.Unmarshal(recBen.Body.Bytes(), &benOut); err != nil || len(benOut.Deposits) != 0 || len(benOut.Redeems) != 1 || benOut.Redeems[0].RedeemID != redID {
		t.Fatalf("unexpected ?beneficiary response: %+v (%v)", benOut, err)
	}

	payerOut, err := pub.QueryExchange(ctx, ExchangeFilter{Payer: payer})
	if err != nil || len(payerOut.Deposits) != 1 || payerOut.Deposits[0].DepositID != depID || len(payerOut.Redeems) != 0 {
		t.Fatalf("unexpected ?payer response: %+v (%v)", payerOut, err)
	}
}

func TestPostgresChargeExchangeConcurrentDualChainMerge(t *testing.T) {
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

	_, ingestURL := fixtureLogin(t, url, db, "nu54_p07_ingest")
	repoSepolia, err := Open(ctx, ingestURL)
	if err != nil {
		t.Fatal(err)
	}
	defer repoSepolia.Close()

	repoStableNet, err := Open(ctx, ingestURL)
	if err != nil {
		t.Fatal(err)
	}
	defer repoStableNet.Close()

	_, publicURL := fixtureLogin(t, url, db, "nu54_p07_public")
	pub, err := OpenPublic(ctx, publicURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()

	streamID := "e3a7c828-3111-4551-8111-000000000091"
	genID := "e3a7c828-3111-4551-8111-000000000092"
	anchorHash := "0x0000000000000000000000000000000000000000000000000000000000000099"
	sepHash := "0x0000000000000000000000000000000000000000000000000000000000001000"
	stbHash := "0x0000000000000000000000000000000000000000000000000000000000050000"
	board := "0x2000000000000000000000000000000000000091"
	payer := "0x1000000000000000000000000000000000000091"
	beneficiary := "0x3000000000000000000000000000000000000091"
	cdAddr := "0x5987011531b99084b1ff099be55fc53833bf9091"
	wpAddr := "0xfee0cc1e688f06707810915fc7f946375f5b9091"
	vrAddr := "0x3403d6c0651013ccfb384b221cbc8dbcabd59091"
	wrAddr := "0x82e8392ce1416cb4a06b0834e42f30ba17fc9091"

	activeGen, err := repoSepolia.BootstrapExchangeStream(ctx, streamID, genID, "11155111", cdAddr, 0, anchorHash)
	if err != nil {
		t.Fatalf("BootstrapExchangeStream failed: %v", err)
	}

	const rounds = 20
	for i := 1; i <= rounds; i++ {
		depID := fmt.Sprintf("0xaa%062x", i)
		redID := fmt.Sprintf("0xbb%062x", i)
		txDep := fmt.Sprintf("0x11%062x", i)
		txPaid := fmt.Sprintf("0x22%062x", i)
		txInit := fmt.Sprintf("0x33%062x", i)
		txRedeem := fmt.Sprintf("0x44%062x", i)
		sepHeight := int64(1000 + i)
		stbHeight := int64(60000 + i)

		sepBatch := []ingest.ChargeExchangeEvent{
			{
				Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
				TxHash: txDep, LogIndex: 0, BlockHeight: sepHeight, BlockHash: sepHash,
				DepositID: depID, Payer: payer, Board: board,
				UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
			},
			{
				Kind: ingest.KindUsdcRedeemed, ChainID: ChainIDSepolia, Contract: wrAddr,
				TxHash: txRedeem, LogIndex: 0, BlockHeight: sepHeight, BlockHash: sepHash,
				RedeemID: redID, OriginDepositID: depID, Beneficiary: beneficiary,
				WonAmount: "7000000", UsdcAmount: "50000000", SourceBlockHash: stbHash,
			},
		}
		stbBatch := []ingest.ChargeExchangeEvent{
			{
				Kind: ingest.KindWonPaid, ChainID: ChainIDStableNet, Contract: wpAddr,
				TxHash: txPaid, LogIndex: 0, BlockHeight: stbHeight, BlockHash: stbHash,
				DepositID: depID, Board: board, Payer: payer,
				WonAmount: "14000000", AssetAmount: "14000000", Rate: "140000",
			},
			{
				Kind: ingest.KindRedeemInitiated, ChainID: ChainIDStableNet, Contract: vrAddr,
				TxHash: txInit, LogIndex: 0, BlockHeight: stbHeight, BlockHash: stbHash,
				RedeemID: redID, OriginDepositID: depID, Board: board, Beneficiary: beneficiary,
				WonAmount: "7000000", UsdcAmount: "50000000", Rate: "140000", QuoteExpiry: 1800009000,
			},
		}

		// Reverse batch order on alternating rounds to verify sorted advisory lock ordering prevents deadlocks.
		if i%2 == 0 {
			sepBatch[0], sepBatch[1] = sepBatch[1], sepBatch[0]
		}

		var ready sync.WaitGroup
		ready.Add(2)
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var errSep, errStb error

		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			errSep = repoSepolia.IngestExchangeEvents(ctx, activeGen, big.NewInt(1), sepBatch)
		}()
		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			errStb = repoStableNet.IngestExchangeEvents(ctx, activeGen, big.NewInt(1), stbBatch)
		}()

		ready.Wait()
		close(start)
		wg.Wait()

		if errSep != nil || errStb != nil {
			t.Fatalf("round %d concurrent ingest failed: sep=%v stb=%v", i, errSep, errStb)
		}

		if err := repoSepolia.UpsertChainWatermark(ctx, ChainIDSepolia, "sepolia-11155111", sepHeight, sepHash); err != nil {
			t.Fatalf("round %d watermark 11155111: %v", i, err)
		}
		if err := repoStableNet.UpsertChainWatermark(ctx, ChainIDStableNet, "stablenet-8283", stbHeight, stbHash); err != nil {
			t.Fatalf("round %d watermark 8283: %v", i, err)
		}

		resp, err := pub.QueryExchange(ctx, ExchangeFilter{DepositID: depID})
		if err != nil {
			t.Fatalf("round %d QueryExchange: %v", i, err)
		}
		if len(resp.Deposits) != 1 {
			t.Fatalf("round %d: expected 1 deposit, got %d", i, len(resp.Deposits))
		}
		dep := resp.Deposits[0]
		if !dep.WonPaid || dep.WonPaidTxHash == nil || *dep.WonPaidTxHash != txPaid ||
			dep.BlockHeight8283 == nil || *dep.BlockHeight8283 != stbHeight ||
			dep.BlockHeight11155111 == nil || *dep.BlockHeight11155111 != sepHeight {
			t.Fatalf("round %d lost dual-chain deposit merge: %+v (want wonPaid=true tx=%s h8283=%d h11155111=%d)",
				i, dep, txPaid, stbHeight, sepHeight)
		}

		if len(resp.Redeems) != 1 {
			t.Fatalf("round %d: expected 1 redeem, got %d", i, len(resp.Redeems))
		}
		red := resp.Redeems[0]
		if red.State != "redeemed_11155111" || red.Board != board ||
			red.TxHash8283 == nil || *red.TxHash8283 != txInit ||
			red.TxHash11155111 == nil || *red.TxHash11155111 != txRedeem ||
			red.BlockHeight8283 == nil || *red.BlockHeight8283 != stbHeight ||
			red.BlockHeight11155111 == nil || *red.BlockHeight11155111 != sepHeight {
			t.Fatalf("round %d lost dual-chain redeem merge: %+v", i, red)
		}
	}
}

func TestPostgresChargeExchangeContestResolution(t *testing.T) {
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

	_, ingestURL := fixtureLogin(t, url, db, "nu54_p07_ingest")
	repo, err := Open(ctx, ingestURL)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	_, publicURL := fixtureLogin(t, url, db, "nu54_p07_public")
	pub, err := OpenPublic(ctx, publicURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pub.Close()

	streamID := "e3a7c828-3111-4551-8111-000000000095"
	genID := "e3a7c828-3111-4551-8111-000000000096"
	anchorHash := "0x0000000000000000000000000000000000000000000000000000000000000095"
	sepHash := "0x0000000000000000000000000000000000000000000000000000000000002000"
	wonBlk := "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	depAns := "0x6161616161616161616161616161616161616161616161616161616161616161"
	depRej := "0x6262626262626262626262626262626262626262626262626262626262626262"
	board := "0x2000000000000000000000000000000000000095"
	payer := "0x1000000000000000000000000000000000000095"
	cdAddr := "0x5987011531b99084b1ff099be55fc53833bf9095"

	activeGen, err := repo.BootstrapExchangeStream(ctx, streamID, genID, "11155111", cdAddr, 0, anchorHash)
	if err != nil {
		t.Fatalf("BootstrapExchangeStream failed: %v", err)
	}

	events := []ingest.ChargeExchangeEvent{
		// Deposit 1: Deposited -> Completed -> Contested -> ContestAnswered (completed)
		{
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6100000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 2001, BlockHash: sepHash, DepositID: depAns, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeCompleted, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6100000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 2002, BlockHash: sepHash, DepositID: depAns, WonBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindChargeContested, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6100000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 2003, BlockHash: sepHash, DepositID: depAns, AnswerBy: 1801209600,
		},
		{
			Kind: ingest.KindChargeContestAnswered, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6100000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 2004, BlockHash: sepHash, DepositID: depAns, BySigners: true,
		},
		// Deposit 2: Deposited -> Completed -> Contested -> CompletionRejected (open)
		{
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6200000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 2005, BlockHash: sepHash, DepositID: depRej, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindChargeCompleted, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6200000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 2006, BlockHash: sepHash, DepositID: depRej, WonBlockHash: wonBlk,
		},
		{
			Kind: ingest.KindChargeContested, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6200000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 2007, BlockHash: sepHash, DepositID: depRej, AnswerBy: 1801209600,
		},
		{
			Kind: ingest.KindChargeCompletionRejected, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x6200000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 2008, BlockHash: sepHash, DepositID: depRej, BySigners: true,
		},
	}

	// Ingest twice to verify idempotency.
	if err := repo.IngestExchangeEvents(ctx, activeGen, big.NewInt(1), events); err != nil {
		t.Fatalf("IngestExchangeEvents: %v", err)
	}
	if err := repo.IngestExchangeEvents(ctx, activeGen, big.NewInt(1), events); err != nil {
		t.Fatalf("idempotent IngestExchangeEvents: %v", err)
	}
	if err := repo.UpsertChainWatermark(ctx, ChainIDSepolia, "sepolia-11155111", 2010, sepHash); err != nil {
		t.Fatalf("UpsertChainWatermark: %v", err)
	}

	ansResp, err := pub.QueryExchange(ctx, ExchangeFilter{DepositID: depAns})
	if err != nil || len(ansResp.Deposits) != 1 {
		t.Fatalf("QueryExchange depAns: %+v (%v)", ansResp, err)
	}
	if ansResp.Deposits[0].State != "completed" || ansResp.Deposits[0].ContestUntil != 0 ||
		ansResp.Deposits[0].WonBlockHash == nil || *ansResp.Deposits[0].WonBlockHash != wonBlk ||
		ansResp.Deposits[0].BlockHeight11155111 == nil || *ansResp.Deposits[0].BlockHeight11155111 != 2004 {
		t.Fatalf("unexpected depAns state in PostgreSQL: %+v", ansResp.Deposits[0])
	}

	rejResp, err := pub.QueryExchange(ctx, ExchangeFilter{DepositID: depRej})
	if err != nil || len(rejResp.Deposits) != 1 {
		t.Fatalf("QueryExchange depRej: %+v (%v)", rejResp, err)
	}
	if rejResp.Deposits[0].State != "open" || rejResp.Deposits[0].ContestUntil != 0 ||
		rejResp.Deposits[0].WonBlockHash != nil ||
		rejResp.Deposits[0].BlockHeight11155111 == nil || *rejResp.Deposits[0].BlockHeight11155111 != 2008 {
		t.Fatalf("unexpected depRej state in PostgreSQL: %+v", rejResp.Deposits[0])
	}
}

func TestValidateWatermarkTransition(t *testing.T) {
	const (
		hashA = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		hashB = "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	if err := ValidateWatermarkTransition(nil, 100, hashA); err != nil {
		t.Fatalf("nil prev should pass: %v", err)
	}
	prev := &ChainWatermark{
		ChainID:         ChainIDStableNet,
		RPCTag:          "stablenet-8283",
		FinalizedHeight: 100,
		FinalizedHash:   hashA,
	}
	if err := ValidateWatermarkTransition(prev, 100, strings.ToUpper(hashA)); err != nil {
		t.Fatalf("same height & hash (case-insensitive) should pass: %v", err)
	}
	if err := ValidateWatermarkTransition(prev, 101, hashB); err != nil {
		t.Fatalf("advancing height should pass: %v", err)
	}
	if err := ValidateWatermarkTransition(prev, 99, hashA); err == nil {
		t.Fatal("expected ErrFinalityRegression on lower height")
	} else if !strings.Contains(err.Error(), ErrFinalityRegression.Error()) {
		t.Fatalf("unexpected regression error: %v", err)
	}
	if err := ValidateWatermarkTransition(prev, 100, hashB); err == nil {
		t.Fatal("expected ErrFinalityConflict on same-height hash mismatch")
	} else if !strings.Contains(err.Error(), ErrFinalityConflict.Error()) {
		t.Fatalf("unexpected conflict error: %v", err)
	}
}
