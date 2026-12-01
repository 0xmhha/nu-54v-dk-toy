package settlement

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// A waiting request is warned about a day before it can be sent and again when it can; it is never cancelled here.
func TestTheReserveStepFollowsTheChain(t *testing.T) {
	ready := time.Unix(1_800_604_800, 0)
	lapses := ready.Add(3 * 24 * time.Hour)
	for _, c := range []struct {
		view reserveView
		want reserveStep
	}{
		{reserveView{Canonical: true, Waiting: true, Now: ready.Add(-6 * 24 * time.Hour), State: "waiting"}, reserveStay},
		{reserveView{Canonical: true, Waiting: true, Now: ready.Add(-reserveAlertMargin), State: "waiting"}, reserveStay},
		{reserveView{Canonical: true, Waiting: true, Now: ready.Add(-reserveAlertMargin + time.Second), State: "waiting"}, reserveDue},
		{reserveView{Canonical: true, Waiting: true, Now: ready.Add(-time.Hour), State: "due"}, reserveStay},
		{reserveView{Canonical: true, Waiting: true, Now: ready, State: "due"}, reserveReady},
		{reserveView{Canonical: true, Waiting: true, Now: ready, State: "waiting"}, reserveReady},
		{reserveView{Canonical: true, Waiting: true, Now: lapses, State: "ready"}, reserveStay},
		{reserveView{Canonical: true, Waiting: true, Now: lapses.Add(time.Second), State: "ready"}, reserveLapse},
		{reserveView{Canonical: true, Now: ready.Add(-time.Hour), State: "due"}, reserveGone},
		{reserveView{Waiting: true, Now: ready.Add(-6 * 24 * time.Hour), State: "waiting"}, reserveGone},
	} {
		c.view.Ready, c.view.Lapses = ready, lapses
		if got := nextReserveStep(c.view); got != c.want {
			t.Errorf("%+v: %q, want %q", c.view, got, c.want)
		}
	}
	for _, c := range []struct {
		now  time.Time
		late bool
	}{
		{ready.Add(-2 * 24 * time.Hour), false},
		{ready.Add(-reserveAlertMargin), false},
		{ready.Add(-time.Hour), true},
		{ready.Add(time.Hour), true},
	} {
		if got := strings.HasPrefix(reserveTiming(c.now, ready, lapses), "LATE"); got != c.late {
			t.Errorf("%s before ready: late %v, want %v", ready.Sub(c.now), got, c.late)
		}
	}
}

// capturedLog keeps what the package logs while a test runs, and still prints it.
type capturedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *capturedLog) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buf.Write(p)
	return os.Stderr.Write(p)
}

// since returns what was logged after mark, and the new mark.
func (c *capturedLog) since(mark int) (string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()[mark:], c.buf.Len()
}

func captureLog(t *testing.T) *capturedLog {
	t.Helper()
	captured := &capturedLog{}
	previous := log.Writer()
	log.SetOutput(io.Writer(captured))
	t.Cleanup(func() { log.SetOutput(previous) })
	return captured
}

// The watcher records each refund reserve withdrawal on the contract and alerts when it is seen, a day before it can
// be sent, when it can be sent and when it ends. It sends nothing: the prepared governor cancel is for a person.
func TestLoopbackReserveWithdrawalsAreWatched(t *testing.T) {
	settlementEndpoint(t)
	endpoint := settlementChainSince(t, 65*time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	db, dsn := scratchDB(t)
	client, err := ethclient.DialContext(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	target, _, token, contract, _ := deployFixtureWithOperator(t, ctx, client, db, key, false)
	governor, err := bind.NewKeyedTransactorWithChainID(key, big.NewInt(8283))
	if err != nil {
		t.Fatal(err)
	}
	governor.Context, governor.GasLimit = ctx, 3_000_000
	payoutKey, err := crypto.ToECDSA(append(make([]byte, 31), 104)) // the merchant's payout address in the fixture
	if err != nil {
		t.Fatal(err)
	}
	payout, err := bind.NewKeyedTransactorWithChainID(payoutKey, big.NewInt(8283))
	if err != nil {
		t.Fatal(err)
	}
	payout.Context, payout.GasLimit = ctx, 3_000_000
	// The worker could cancel merchant changes, so a quiet cancel account shows it chose not to touch the reserve.
	cancelKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	account := crypto.PubkeyToAddress(cancelKey.PublicKey)
	for _, funded := range []common.Address{account, payout.From} {
		if err := client.Client().CallContext(ctx, nil, "anvil_setBalance", funded, "0x56BC75E2D63100000"); err != nil {
			t.Fatal(err)
		}
	}
	branch, tenant, actor := fixtureUUID(t, db), fixtureUUID(t, db), fixtureUUID(t, db)
	fixtureExec(t, db, "INSERT INTO ledger.branch VALUES($1,$2,'Asia/Seoul','04:00')", branch, tenant)
	fixtureExec(t, db, "INSERT INTO ledger.finance_grant VALUES($1,$2,'payout_approve',now()+interval '1 hour')", branch, actor)
	_, workerDSN := testLogin(t, db, dsn, "nu54_p05_payout_worker")
	store, err := Open(ctx, workerDSN, "nu54_p05_payout_worker")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, commerceDSN := testLogin(t, db, dsn, "nu54_p05_commerce")
	operators, err := Open(ctx, commerceDSN, "nu54_p05_commerce")
	if err != nil {
		t.Fatal(err)
	}
	defer operators.Close()
	merchant := [32]byte{31: 50}
	profile := commerce.Profile{Chain: 8283, Contract: target.Contract, Asset: target.Asset, Beneficiary: payout.From,
		Signer: fixtureSigner(101).Address(), MerchantID: merchant, KeyVersion: 1, BeneficiaryVersion: 1, CommitmentKey: [32]byte{31: 9}}
	f := &watchFixture{t: t, db: db, ctx: ctx, client: client, contract: contract, governor: governor, branch: branch, profile: profile,
		worker: PayoutWorker{Store: store, Client: client, Signer: receiptGasSigner{cancelKey}, CancelAccount: account,
			MerchantSigner: fixtureSigner(101), Profiles: map[string]commerce.Profile{branch: profile}, MaxGasPrice: big.NewInt(100_000_000_000)}}
	logs := captureLog(t)
	mark := 0
	logged := func(want ...string) {
		t.Helper()
		var text string
		text, mark = logs.since(mark)
		for _, part := range want {
			if !strings.Contains(text, part) {
				t.Fatalf("log lacks %q:\n%s", part, text)
			}
		}
	}
	type record struct {
		State, Branch, Amount, Note string
		By                          []byte
	}
	recorded := func(hash common.Hash) record {
		t.Helper()
		var r record
		if err := db.QueryRow(ctx, `SELECT state,coalesce(branch_id::text,''),amount::text,coalesce(note,''),closed_by
			FROM ledger.payout_reserve_withdrawal WHERE contract=$1 AND tx_hash=$2`, target.Contract.Bytes(), hash.Bytes()).
			Scan(&r.State, &r.Branch, &r.Amount, &r.Note, &r.By); err != nil {
			t.Fatalf("request %s not recorded: %v", hash.Hex(), err)
		}
		return r
	}
	request := func(id [32]byte, amount int64) (common.Hash, uint64) {
		t.Helper()
		tx, err := contract.RequestReserveWithdrawal(payout, id, big.NewInt(amount))
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := bind.WaitMined(ctx, client, tx)
		if err != nil || receipt.Status != 1 {
			t.Fatalf("request reverted: %v", err)
		}
		held, err := contract.ReserveWithdrawals(nil, id)
		if err != nil {
			t.Fatal(err)
		}
		return tx.Hash(), held.ReadyAt
	}
	quiet := func() {
		t.Helper()
		nonce, err := client.NonceAt(ctx, account, nil)
		if err != nil || nonce != 0 {
			t.Fatalf("the worker sent %d transactions: %v", nonce, err)
		}
	}

	// Seen: recorded for the branch, alerted, left waiting on the chain, shown with the governor's cancel.
	first, readyAt := request(merchant, 3)
	f.step()
	if got := recorded(first); got.State != "waiting" || got.Branch != branch || got.Amount != "3" {
		t.Fatalf("new request: %+v", got)
	}
	logged("ALERT: refund reserve withdrawal of 3 units requested", "Nothing cancels it automatically")
	if held, err := contract.ReserveWithdrawals(nil, merchant); err != nil || held.ReadyAt != readyAt {
		t.Fatalf("the request was touched: %+v %v", held, err)
	}
	quiet()
	var raw []byte
	if err := operators.db.QueryRow(ctx, "SELECT ledger.payout_state($1,$2,$3,NULL)", tenant, branch, actor).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var shown struct {
		ReserveWithdrawals []struct {
			State, Amount, Recipient, TxHash string
			ReadyAt                          time.Time
			Cancel                           *struct{ To, Data string }
		}
	}
	if err := json.Unmarshal(raw, &shown); err != nil || len(shown.ReserveWithdrawals) != 1 {
		t.Fatalf("payout state: %s %v", raw, err)
	}
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	cancelCall, err := codec.Pack("cancelReserveWithdrawal", merchant)
	if err != nil {
		t.Fatal(err)
	}
	if got := shown.ReserveWithdrawals[0]; got.State != "waiting" || got.Amount != "3" || got.Recipient != lower(payout.From) ||
		got.TxHash != first.Hex() || got.ReadyAt.Unix() != int64(readyAt) || got.Cancel == nil ||
		got.Cancel.To != lower(target.Contract) || got.Cancel.Data != hexutil.Encode(cancelCall) {
		t.Fatalf("shown request: %+v", got)
	}
	if _, err := operators.db.Exec(ctx, "SELECT ledger.payout_state($1,$2,$3,NULL)", tenant, branch, fixtureUUID(t, db)); err == nil {
		t.Fatal("an actor without payout authority read the requests")
	}

	// A day before it can be sent, and when it can: LATE alerts, still no cancel.
	forceTime(t, ctx, client, int64(readyAt)-12*3600)
	f.step()
	if got := recorded(first); got.State != "due" || !strings.HasPrefix(got.Note, "LATE") {
		t.Fatalf("request a day ahead: %+v", got)
	}
	logged("due (LATE: only")
	forceTime(t, ctx, client, int64(readyAt)+60)
	f.step()
	if got := recorded(first); got.State != "ready" {
		t.Fatalf("payable request: %+v", got)
	}
	logged("ready (LATE: anyone can send it now")
	quiet()
	f.send(contract.WithdrawRefundReserve(governor, merchant))
	f.step()
	if got := recorded(first); got.State != "withdrawn" || got.By != nil {
		t.Fatalf("withdrawn request: %+v", got)
	}
	logged("is withdrawn: 3 units sent to")

	// A person sends the prepared cancel from the governor seat; the record names who cancelled.
	second, _ := request(merchant, 2)
	f.step()
	nonce, err := client.PendingNonceAt(ctx, governor.From)
	if err != nil {
		t.Fatal(err)
	}
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := governor.Signer(governor.From, types.NewTx(&types.LegacyTx{Nonce: nonce, To: &target.Contract, Gas: 200_000,
		GasPrice: new(big.Int).Mul(gasPrice, big.NewInt(2)), Data: cancelCall}))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.SendTransaction(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if receipt, err := bind.WaitMined(ctx, client, tx); err != nil || receipt.Status != 1 {
		t.Fatalf("the prepared cancel reverted: %v", err)
	}
	f.step()
	if got := recorded(second); got.State != "cancelled" || !bytes.Equal(got.By, governor.From.Bytes()) {
		t.Fatalf("cancelled request: %+v", got)
	}
	logged("is cancelled: cancelled by " + governor.From.Hex())

	// A newer request replaces the waiting one; the newer one lapses unsent.
	replaced, _ := request(merchant, 1)
	newer, newerReady := request(merchant, 2)
	f.step()
	if got := recorded(replaced); got.State != "replaced" {
		t.Fatalf("replaced request: %+v", got)
	}
	logged("it replaces 1 waiting request(s)")
	forceTime(t, ctx, client, int64(newerReady)+3*24*3600+60)
	f.step()
	if got := recorded(newer); got.State != "lapsed" {
		t.Fatalf("lapsed request: %+v", got)
	}
	logged("lapsed (its window passed unsent)")

	// A merchant id no branch uses (an abandoned one) is recorded and alerted too, but shown to no branch.
	abandoned := [32]byte{31: 51}
	f.send(contract.RegisterMerchant(governor, abandoned, fixtureSigner(111).Address(), payout.From, fixtureSigner(112).Address()))
	f.send(token.Mint(governor, governor.From, big.NewInt(5)))
	f.send(token.Approve(governor, target.Contract, big.NewInt(5)))
	f.send(contract.FundRefundReserve(governor, abandoned, big.NewInt(5)))
	orphan, _ := request(abandoned, 5)
	f.step()
	if got := recorded(orphan); got.State != "waiting" || got.Branch != "" {
		t.Fatalf("request of an unused merchant id: %+v", got)
	}
	logged("(branch none configured)")
	if err := operators.db.QueryRow(ctx, "SELECT ledger.payout_state($1,$2,$3,NULL)", tenant, branch, actor).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(strings.TrimPrefix(orphan.Hex(), "0x"))) {
		t.Fatalf("another merchant's request shown to the branch: %s", raw)
	}

	// A request a reorganisation drops is found gone.
	var snapshot string
	if err := client.Client().CallContext(ctx, &snapshot, "evm_snapshot"); err != nil {
		t.Fatal(err)
	}
	dropped, _ := request(merchant, 4)
	f.step()
	if got := recorded(dropped); got.State != "waiting" {
		t.Fatalf("request before the reorganisation: %+v", got)
	}
	var reverted bool
	if err := client.Client().CallContext(ctx, &reverted, "evm_revert", snapshot); err != nil || !reverted {
		t.Fatalf("could not drop the request: %v", err)
	}
	mine(t, ctx, client, 20)
	f.step()
	if got := recorded(dropped); got.State != "gone" {
		t.Fatalf("dropped request: %+v", got)
	}
	logged("gone (the contract no longer holds it")
	quiet()
}
