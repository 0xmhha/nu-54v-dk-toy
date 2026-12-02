package commerce

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCalculateInstantTaxBreakdownBitExactParityWithTS(t *testing.T) {
	tkrw := Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2}
	krwc := Token{Name: "WKRC", Symbol: "WKRC", Label: "KRWC", Decimals: 18, BoardDecimals: 6}
	usdc := DollarToken

	shop := "123-45-67890"
	policy := &InstantTaxRefundPolicy{Enabled: true, MinWon: "15000", MaxWon: "1000000", FeeBps: 0}
	confirmed := true
	tourist := &TouristTaxDeclaration{
		Eligible:           true,
		CountryCode:        "US",
		PassportDigest:     "0x" + strings.Repeat("a", 64),
		ResidencyConfirmed: &confirmed,
	}

	// 1. Standard 22,000 KRW eligible souvenir -> 20,000 net, 2,000 VAT deduction.
	b, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "souvenir", OptionKey: "standard", UnitPrice: big.NewInt(2200000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
	}, tkrw, shop, policy, tourist)
	if err != nil {
		t.Fatal(err)
	}
	if !b.InstantRefundApplied || b.GrossTotal.Cmp(big.NewInt(2200000)) != 0 ||
		b.SupplyAmount.Cmp(big.NewInt(2000000)) != 0 || b.VatAmount.Cmp(big.NewInt(200000)) != 0 ||
		b.FeeAmount.Sign() != 0 || b.TaxRefundDeduction.Cmp(big.NewInt(200000)) != 0 ||
		b.NetPayable.Cmp(big.NewInt(2000000)) != 0 {
		t.Fatalf("unexpected breakdown: %+v", b)
	}

	// 2. Mixed basket: 22,000 eligible + 5,000 dine-in vat10 + 10,000 exempt book.
	mixed, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "souvenir", UnitPrice: big.NewInt(2200000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
		{SKU: "coffee", UnitPrice: big.NewInt(500000), Quantity: 1, Tax: "vat10"},
		{SKU: "book", UnitPrice: big.NewInt(1000000), Quantity: 1, Tax: "exempt"},
	}, tkrw, shop, policy, tourist)
	if err != nil {
		t.Fatal(err)
	}
	if !mixed.InstantRefundApplied || mixed.GrossTotal.Cmp(big.NewInt(3700000)) != 0 ||
		mixed.EligibleGross.Cmp(big.NewInt(2200000)) != 0 ||
		mixed.SupplyAmount.Cmp(big.NewInt(3454500)) != 0 ||
		mixed.VatAmount.Cmp(big.NewInt(245500)) != 0 ||
		mixed.TaxRefundDeduction.Cmp(big.NewInt(200000)) != 0 ||
		mixed.NetPayable.Cmp(big.NewInt(3500000)) != 0 {
		t.Fatalf("unexpected mixed breakdown: %+v", mixed)
	}

	// 3. Fee 500 bps (5% of 2,000 KRW VAT = 100 KRW fee -> 1,900 deduction -> 20,100 net).
	withFee, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "souvenir", UnitPrice: big.NewInt(2200000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
	}, tkrw, shop, &InstantTaxRefundPolicy{Enabled: true, MinWon: "15000", MaxWon: "1000000", FeeBps: 500}, tourist)
	if err != nil {
		t.Fatal(err)
	}
	if !withFee.InstantRefundApplied || withFee.FeeAmount.Cmp(big.NewInt(10000)) != 0 ||
		withFee.TaxRefundDeduction.Cmp(big.NewInt(190000)) != 0 || withFee.NetPayable.Cmp(big.NewInt(2010000)) != 0 {
		t.Fatalf("unexpected fee breakdown: %+v", withFee)
	}

	// 4. 18-decimal KRWC scales identically in whole won.
	ten18 := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	coinPrice := new(big.Int).Mul(big.NewInt(22000), ten18)
	coinB, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "souvenir", UnitPrice: coinPrice, Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
	}, krwc, shop, policy, tourist)
	if err != nil {
		t.Fatal(err)
	}
	wantNet := new(big.Int).Mul(big.NewInt(20000), ten18)
	wantDeduct := new(big.Int).Mul(big.NewInt(2000), ten18)
	if !coinB.InstantRefundApplied || coinB.NetPayable.Cmp(wantNet) != 0 || coinB.TaxRefundDeduction.Cmp(wantDeduct) != 0 {
		t.Fatalf("unexpected 18-decimal KRWC breakdown: %+v", coinB)
	}

	// 5. Below minimum (10,000 KRW < 15,000 KRW) -> no deduction.
	belowMin, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "small", UnitPrice: big.NewInt(1000000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
	}, tkrw, shop, policy, tourist)
	if err != nil || belowMin.InstantRefundApplied || belowMin.NetPayable.Cmp(big.NewInt(1000000)) != 0 {
		t.Fatalf("expected no deduction below min: %+v, %v", belowMin, err)
	}

	// 6. Above maximum (1,200,000 KRW > 1,000,000 KRW) -> no deduction.
	aboveMax, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "lux", UnitPrice: big.NewInt(120000000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
	}, tkrw, shop, policy, tourist)
	if err != nil || aboveMax.InstantRefundApplied || aboveMax.NetPayable.Cmp(big.NewInt(120000000)) != 0 {
		t.Fatalf("expected no deduction above max: %+v, %v", aboveMax, err)
	}

	// 7. Disabled policy, missing shop, non-tourist, or USD token -> no deduction.
	for name, tc := range map[string]struct {
		tok    Token
		shop   string
		policy *InstantTaxRefundPolicy
		t      *TouristTaxDeclaration
	}{
		"disabled":    {tkrw, shop, &InstantTaxRefundPolicy{Enabled: false}, tourist},
		"no-shop":     {tkrw, "", policy, tourist},
		"non-tourist": {tkrw, shop, policy, &TouristTaxDeclaration{Eligible: false}},
		"usd":         {usdc, shop, policy, tourist},
	} {
		got, err := CalculateInstantTaxBreakdown([]TaxLineInput{
			{SKU: "souvenir", UnitPrice: big.NewInt(2200000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
		}, tc.tok, tc.shop, tc.policy, tc.t)
		if err != nil || got.InstantRefundApplied || got.NetPayable.Cmp(big.NewInt(2200000)) != 0 {
			t.Fatalf("%s: expected no deduction, got %+v (%v)", name, got, err)
		}
	}
}

func TestHandleTaxPreviewEndpoint(t *testing.T) {
	branch := "11111111-1111-4111-8111-111111111111"
	h := HTTP{
		Profiles: map[string]Profile{
			branch: {
				Chain: 8283,
				Token: Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2},
			},
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/customer/stores/{branch}/tax-preview", h.HandleTaxPreview)

	body := map[string]any{
		"taxFreeShop": "123-45-67890",
		"policy":      map[string]any{"enabled": true, "minWon": "15000", "maxWon": "1000000", "feeBps": 0},
		"touristTaxRefund": map[string]any{
			"eligible":       true,
			"countryCode":    "JP",
			"passportDigest": "0x" + strings.Repeat("b", 64),
		},
		"lines": []map[string]any{
			{"sku": "beans", "unitPrice": "2200000", "quantity": 1, "tax": "vat10", "takeAway": true, "taxRefund": true},
		},
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v2/customer/stores/"+branch+"/tax-preview", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Status       string           `json:"status"`
		TaxBreakdown TaxBreakdownJSON `json:"taxBreakdown"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.TaxBreakdown.InstantRefundApplied || resp.TaxBreakdown.NetPayable != "2000000" || resp.TaxBreakdown.TaxRefundDeduction != "200000" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestPostgresMigration131InstantTaxAndSupport(t *testing.T) {
	dsn := os.Getenv("P05_COMMERCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil || !strings.HasPrefix(config.Database, "nu54_commerce_") {
		t.Fatal("use disposable commerce database")
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	admin, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	execSQL := func(q string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	role := "nu54_m131_" + strings.TrimPrefix(config.Database, "nu54_commerce_")
	execSQL("CREATE ROLE " + pgx.Identifier{role}.Sanitize() + " LOGIN IN ROLE nu54_p05_commerce")
	defer admin.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{role}.Sanitize())

	store, err := Open(ctx, config.ConnString()+" user="+role)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Verify least-privilege role cannot directly access migration 131 tables.
	for _, tbl := range []string{
		"ledger.branch_tax_free_policy",
		"ledger.order_tax_summary",
		"ledger.charge_swap_order",
		"ledger.redeem_swap_order",
		"ledger.rate_circuit_breaker",
		"ledger.support_ticket",
		"ledger.support_message",
		"ledger.rental_return_settlement",
	} {
		if _, err := store.db.Exec(ctx, "SELECT 1 FROM "+tbl+" LIMIT 1"); err == nil {
			t.Fatalf("nu54_p05_commerce had direct SELECT on %s", tbl)
		}
	}

	fresh := func() string { return uuidForCatalogFixture(t, ctx, admin) }
	branch, operator, customer := fresh(), fresh(), fresh()
	asset := "0x" + strings.Repeat("7", 40)
	execSQL("INSERT INTO ledger.branch VALUES ($1,$2,'Asia/Seoul','04:00')", branch, tenant)
	execSQL("INSERT INTO ledger.login_subject VALUES ($2,$1)", operator, "m131_"+operator)
	execSQL("INSERT INTO ledger.staff_grant VALUES ($1,$2,'operator',now()-interval '1 minute',null)", branch, operator)
	execSQL("INSERT INTO ledger.command_rule VALUES ($1,'m131 test','fixture','dispose',interval '2 minutes')", branch)
	execSQL("INSERT INTO ledger.commerce_grant(branch_id,actor_id,role_code,valid_until) VALUES($1,$2,'customer',now()+interval '5 minutes')", branch, customer)

	tkrw := Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2}
	profiles := map[string]Profile{branch: {Chain: 8283, Asset: common.HexToAddress(asset), Token: tkrw}}
	if err := store.DeclareWholeAmounts(ctx, profiles); err != nil {
		t.Fatal(err)
	}

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(5 * time.Minute),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	digest := sha256.Sum256(der)

	mux := http.NewServeMux()
	server := httptest.NewUnstartedServer(mux)
	defer server.Close()
	origin := "https://" + server.Listener.Addr().String()
	HTTP{
		Store: store, OperatorOrigin: origin, Profiles: profiles,
		Credentials: map[string]service.Principal{
			hex.EncodeToString(digest[:]): {Tenant: tenant, Subject: operator, Role: "operator", ExpiresAt: time.Now().Add(5 * time.Minute).Unix()},
		},
	}.Register(mux)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	server.StartTLS()
	client := server.Client()
	client.Transport.(*http.Transport).TLSClientConfig.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}

	postOps := func(path string, body any, want int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+path, bytes.NewReader(raw))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		if resp.StatusCode != want {
			t.Fatalf("POST %s got %d want %d: %+v", path, resp.StatusCode, want, out)
		}
		return out
	}

	// 1. Enabling instant-tax-refund BEFORE taxFreeShop designation MUST fail (400).
	postOps("/v2/operations/state/"+branch+"/instant-tax-refund", map[string]any{"enabled": true}, 400)

	// 2. Designate tax-free shop, then enable instant tax-free deduction.
	postOps("/v2/operations/state/"+branch+"/tax-free", map[string]any{
		"designation": "123-45-67890", "designatedOn": "2026-11-20", "refundOperator": "NU54 TaxFree", "confirmed": true,
	}, 200)
	enabledState := postOps("/v2/operations/state/"+branch+"/instant-tax-refund", map[string]any{
		"enabled": true, "minWon": "15000", "maxWon": "1000000", "feeBps": 0,
	}, 200)
	if enabledState["instantTaxRefund"].(map[string]any)["enabled"] != true {
		t.Fatalf("instantTaxRefund not enabled: %+v", enabledState)
	}

	// Verify customer_order_state exposes instantTaxRefund cleanly.
	custState, err := store.OrderState(ctx, authorize(t, actor{customer, "customer"}, "catalog.read", branch, branch, "", map[string]string{"page": "0"}))
	if err != nil || custState.InstantTaxRefund == nil || !custState.InstantTaxRefund.Enabled || custState.InstantTaxRefund.MinWon != "15000" {
		t.Fatalf("unexpected CustomerOrderState: %+v (%v)", custState, err)
	}

	// 3. Publish a 22,000 KRW eligible tax-free take-away item and stock it.
	beans := operatorRow{
		SKU: "beans", Option: "standard", Label: "Single Origin Beans", Asset: asset, DisplayPrice: "22000", Tax: "0",
		Metadata: &menuMetadata{Tax: "vat10", TakeAway: true, TaxRefund: true},
	}
	postOps("/v2/operations/catalog/"+branch+"/publish", map[string]any{
		"requestKey": fresh(), "version": 0, "expiresAt": time.Now().Add(time.Hour).UTC(), "rows": []operatorRow{beans},
	}, 200)
	postOps("/v2/operations/catalog/"+branch+"/stock", map[string]any{
		"requestKey": fresh(), "version": 1, "sku": "beans", "delta": 10,
	}, 200)

	// 4. Reserve WITH touristTaxRefund -> ledger.sale.amount MUST equal 2000000 (20,000 KRW netPayable)!
	ref1 := fresh()
	bound1 := authorize(t, actor{customer, "customer"}, "order.create", branch, ref1, fresh(), map[string]string{
		"asset": asset, "quantity": "1", "intentDigest": strings.Repeat("a", 64),
	})
	sale1, bd1, err := store.ReserveWithTax(ctx, bound1,
		Cart{Origin: "menu", OriginRef: ref1, MenuVersion: 1, Items: []Item{{SKU: "beans", Option: "standard", Qty: 1}}},
		&TouristTaxDeclaration{Eligible: true, CountryCode: "US", PassportDigest: "0x" + strings.Repeat("c", 64)},
	)
	if err != nil {
		t.Fatalf("ReserveWithTax failed: %v", err)
	}
	if bd1 == nil || !bd1.InstantRefundApplied || bd1.GrossTotal != "2200000" || bd1.TaxRefundDeduction != "200000" || bd1.NetPayable != "2000000" {
		t.Fatalf("unexpected ReserveWithTax breakdown: %+v", bd1)
	}
	var saleAmt string
	if err := admin.QueryRow(ctx, "SELECT amount::text FROM ledger.sale WHERE id = $1", sale1).Scan(&saleAmt); err != nil || saleAmt != "2000000" {
		t.Fatalf("ledger.sale.amount = %q (err=%v), want 2000000", saleAmt, err)
	}

	// 5. Reserve WITHOUT touristTaxRefund (legacy path) -> ledger.sale.amount MUST remain 2200000 (gross)!
	ref2 := fresh()
	bound2 := authorize(t, actor{customer, "customer"}, "order.create", branch, ref2, fresh(), map[string]string{
		"asset": asset, "quantity": "1", "intentDigest": strings.Repeat("b", 64),
	})
	sale2, err := store.Reserve(ctx, bound2, Cart{Origin: "menu", OriginRef: ref2, MenuVersion: 1, Items: []Item{{SKU: "beans", Option: "standard", Qty: 1}}})
	if err != nil {
		t.Fatalf("legacy Reserve failed: %v", err)
	}
	if err := admin.QueryRow(ctx, "SELECT amount::text FROM ledger.sale WHERE id = $1", sale2).Scan(&saleAmt); err != nil || saleAmt != "2200000" {
		t.Fatalf("legacy ledger.sale.amount = %q (err=%v), want 2200000", saleAmt, err)
	}

	// 6. Verify migration 132 RBAC tightening: nu54_p05_commerce MUST NOT execute privileged
	// support/exchange/rental-return functions; dedicated nu54_p05_support login MUST succeed.
	if _, err := store.db.Exec(ctx, "SELECT ledger.list_support_tickets(NULL, NULL, 10)"); err == nil {
		t.Fatal("nu54_p05_commerce was unexpectedly allowed to execute ledger.list_support_tickets")
	}
	if _, err := store.db.Exec(ctx, "SELECT ledger.list_charge_swap_orders(10)"); err == nil {
		t.Fatal("nu54_p05_commerce was unexpectedly allowed to execute ledger.list_charge_swap_orders")
	}
	if _, err := store.db.Exec(ctx, "SELECT ledger.list_rental_return_settlements(NULL, 10)"); err == nil {
		t.Fatal("nu54_p05_commerce was unexpectedly allowed to execute ledger.list_rental_return_settlements")
	}

	supRole := "nu54_sup_" + strings.TrimPrefix(config.Database, "nu54_commerce_")
	execSQL("CREATE ROLE " + pgx.Identifier{supRole}.Sanitize() + " LOGIN IN ROLE nu54_p05_support")
	defer admin.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{supRole}.Sanitize())

	pgPool, err := pgxpool.New(ctx, config.ConnString()+" user="+supRole)
	if err != nil {
		t.Fatal(err)
	}
	defer pgPool.Close()
	pgSup := &PostgresSupportStore{DB: pgPool}
	escRef := fresh()
	ticket, created1, err := pgSup.Escalate(ctx, EscalateSupportRequest{
		EscalationRef: escRef, SourceProduct: "p09", BranchID: branch, SaleID: sale1,
		SubjectAlias: "traveler-pg-01", Category: "tax_refund", Severity: "medium", Message: "Verify instant tax deduction",
	})
	if err != nil || !created1 || ticket.ID == "" || ticket.Status != "open" || len(ticket.Messages) != 1 {
		t.Fatalf("PostgresSupportStore.Escalate initial failed: created=%v %+v (%v)", created1, ticket, err)
	}
	dupTicket, created2, err := pgSup.Escalate(ctx, EscalateSupportRequest{
		EscalationRef: escRef, SourceProduct: "p09", BranchID: branch, SaleID: sale1,
		SubjectAlias: "traveler-pg-01", Category: "tax_refund", Severity: "medium", Message: "Verify instant tax deduction",
	})
	if err != nil || created2 || dupTicket.ID != ticket.ID {
		t.Fatalf("PostgresSupportStore.Escalate duplicate expected created=false same ID, got created=%v %+v (%v)", created2, dupTicket, err)
	}
	replied, err := pgSup.Act(ctx, ticket.ID, operator, SupportTicketActionRequest{Action: "resolve", Playbook: "tax_verified", Body: "Confirmed net payable 20,000 KRW"})
	if err != nil || replied.Status != "resolved" || len(replied.Messages) != 2 {
		t.Fatalf("PostgresSupportStore.Act failed: %+v (%v)", replied, err)
	}
}

type stubPayerFunds struct {
	asset   common.Address
	balance *big.Int
}

func (s stubPayerFunds) PayerBalance(_ context.Context, _ string, _ common.Address) (common.Address, *big.Int, error) {
	return s.asset, s.balance, nil
}

func TestTaxAwareCheckFundsUsesNetPayable(t *testing.T) {
	tkrw := Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2}
	asset := common.HexToAddress("0x6cc9a40694b62D37708C498F4f767F13807765eA")
	payer := common.HexToAddress("0x1111111111111111111111111111111111111111")
	policy := &InstantTaxRefundPolicy{Enabled: true, MinWon: "15000", MaxWon: "1000000", FeeBps: 0}
	tourist := &TouristTaxDeclaration{
		Eligible:       true,
		CountryCode:    "US",
		PassportDigest: "0x" + strings.Repeat("a", 64),
	}
	bd, err := CalculateInstantTaxBreakdown([]TaxLineInput{
		{SKU: "souvenir", UnitPrice: big.NewInt(2200000), Quantity: 1, Tax: "vat10", TakeAway: true, TaxRefund: true},
	}, tkrw, "123-45-67890", policy, tourist)
	if err != nil {
		t.Fatal(err)
	}
	// Tourist has exactly 20,000 KRW (2,000,000 in 0.01 won) = netPayable, less than 22,000 KRW gross.
	funds := stubPayerFunds{asset: asset, balance: big.NewInt(2000000)}
	if err := checkFunds(context.Background(), funds, "branch-1", payer, strings.ToLower(asset.Hex()), bd.NetPayable); err != nil {
		t.Fatalf("expected checkFunds to pass for exact netPayable balance, got %v", err)
	}
	// Comparing against gross would refuse with balance_short, confirming why tax-aware hold check matters.
	if err := checkFunds(context.Background(), funds, "branch-1", payer, strings.ToLower(asset.Hex()), bd.GrossTotal); err == nil {
		t.Fatal("expected checkFunds against gross total to fail when balance only covers netPayable")
	}
}
