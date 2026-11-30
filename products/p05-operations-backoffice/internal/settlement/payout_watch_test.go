package settlement

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each step of an automatic cancel, decided from what the chain and the record say.
func TestTheCancelStepFollowsTheChain(t *testing.T) {
	for _, c := range []struct {
		view cancelView
		want cancelStep
	}{
		{cancelView{Waiting: true, CanSign: true}, stepSign},
		{cancelView{Waiting: true}, stepAlert},
		{cancelView{Waiting: true, Sent: true}, stepWait},
		{cancelView{Waiting: true, Sent: true, Mined: true, Attempts: 1}, stepRetry},
		{cancelView{Waiting: true, Sent: true, Mined: true, Attempts: maxCancelAttempts}, stepFail},
		{cancelView{Waiting: true, CanSign: true, Attempts: maxCancelAttempts}, stepFail},
		{cancelView{Sent: true, Mined: true, Success: true}, stepCancelled},
		{cancelView{Applied: true, Sent: true}, stepApplied},
		{cancelView{Lapsed: true}, stepLapsed},
		{cancelView{}, stepGone},
	} {
		if got := nextCancelStep(c.view); got != c.want {
			t.Errorf("%+v: %s, want %s", c.view, got, c.want)
		}
	}
}

// A cancel must be in a block before the ready second; one sent within the margin is reported as late.
func TestACancelInsideTheMarginIsLate(t *testing.T) {
	ready := time.Unix(1_800_086_400, 0)
	for _, c := range []struct {
		now  time.Time
		late bool
	}{
		{ready.Add(-23 * time.Hour), false},
		{ready.Add(-cancelMargin), false},
		{ready.Add(-cancelMargin + time.Second), true},
		{ready, true},
		{ready.Add(time.Minute), true},
	} {
		if got := strings.HasPrefix(cancelTiming(c.now, ready), "LATE"); got != c.late {
			t.Errorf("%s before ready: late %v, want %v", ready.Sub(c.now), got, c.late)
		}
	}
}

type watchFixture struct {
	t        *testing.T
	db       *pgxpool.Pool
	ctx      context.Context
	client   *ethclient.Client
	contract *v2.Settlementv2
	governor *bind.TransactOpts
	worker   PayoutWorker
	branch   string
	profile  commerce.Profile
}

func (f *watchFixture) send(tx interface{ Hash() common.Hash }, err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
	mine(f.t, f.ctx, f.client, 3)
}

func (f *watchFixture) step() {
	f.t.Helper()
	for i := 0; i < 3; i++ {
		if _, err := f.worker.Step(f.ctx); err != nil {
			f.t.Fatal(err)
		}
		mine(f.t, f.ctx, f.client, 3)
	}
}

func (f *watchFixture) waiting(signer, payout common.Address) [32]byte {
	f.t.Helper()
	arguments, err := rotationArguments(f.profile.MerchantID, signer, payout)
	if err != nil {
		f.t.Fatal(err)
	}
	pending, err := f.contract.PendingChange(nil, rotationKind, arguments)
	if err != nil {
		f.t.Fatal(err)
	}
	return pending.ChangeId
}

func (f *watchFixture) state(id [32]byte) string {
	f.t.Helper()
	var state string
	if err := f.db.QueryRow(f.ctx, "SELECT state FROM ledger.payout_unknown_change WHERE contract=$1 AND change_id=$2",
		f.profile.Contract.Bytes(), id[:]).Scan(&state); err != nil {
		return "none"
	}
	return state
}

// The watcher cancels what nobody approved, also after the merchant's key was revoked, leaves what the server
// prepared alone, and records a change that was applied, lapsed or stopped by someone else before it acted.
func TestLoopbackUnknownScheduledChangesAreCancelled(t *testing.T) {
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
	target, _, _, contract, _ := deployFixtureWithOperator(t, ctx, client, db, key, false)
	governor, err := bind.NewKeyedTransactorWithChainID(key, big.NewInt(8283))
	if err != nil {
		t.Fatal(err)
	}
	governor.Context, governor.GasLimit = ctx, 3_000_000
	// The cancel account pays its own gas and is no seat of the contract.
	cancelKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	account := crypto.PubkeyToAddress(cancelKey.PublicKey)
	if err := client.Client().CallContext(ctx, nil, "anvil_setBalance", account, "0x56BC75E2D63100000"); err != nil {
		t.Fatal(err)
	}
	branch, tenant := fixtureUUID(t, db), fixtureUUID(t, db)
	fixtureExec(t, db, "INSERT INTO ledger.branch VALUES($1,$2,'Asia/Seoul','04:00')", branch, tenant)
	_, workerDSN := testLogin(t, db, dsn, "nu54_p05_payout_worker")
	store, err := Open(ctx, workerDSN, "nu54_p05_payout_worker")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	profile := commerce.Profile{Chain: 8283, Contract: target.Contract, Asset: target.Asset, Beneficiary: fixtureSigner(104).Address(),
		Signer: fixtureSigner(101).Address(), MerchantID: [32]byte{31: 50}, KeyVersion: 1, BeneficiaryVersion: 1, CommitmentKey: [32]byte{31: 9}}
	f := &watchFixture{t: t, db: db, ctx: ctx, client: client, contract: contract, governor: governor, branch: branch, profile: profile,
		worker: PayoutWorker{Store: store, Client: client, Signer: receiptGasSigner{cancelKey}, CancelAccount: account,
			MerchantSigner: fixtureSigner(101), Profiles: map[string]commerce.Profile{branch: profile}, MaxGasPrice: big.NewInt(100_000_000_000)}}
	thief, thiefPayout := fixtureSigner(171).Address(), fixtureSigner(172).Address()

	// Unknown: scheduled straight from the governor key.
	f.send(contract.ScheduleMerchantRotation(governor, profile.MerchantID, thief, thiefPayout))
	first := f.waiting(thief, thiefPayout)
	if first == ([32]byte{}) {
		t.Fatal("the fixture schedule is not waiting")
	}
	f.step()
	if f.waiting(thief, thiefPayout) != ([32]byte{}) || f.state(first) != "cancelled" {
		t.Fatalf("unknown change not cancelled: %s", f.state(first))
	}

	// Known: the server prepared exactly this call for an approved request; it stays.
	actor := fixtureUUID(t, db)
	fixtureExec(t, db, "INSERT INTO ledger.login_subject VALUES($1,$2)", "watch_fixture_"+actor, actor)
	next := fixtureSigner(173).Address()
	arguments, err := rotationArguments(profile.MerchantID, profile.Signer, next)
	if err != nil {
		t.Fatal(err)
	}
	fixtureExec(t, db, `INSERT INTO ledger.payout_change(branch_id,request_key,proposed_by,reason,old_address,new_address,old_version,
		profile_digest,proof_digest,ready_at,call_target,schedule_arguments,schedule_call,schedule_description)
		VALUES($1,$2,$3,'custody_rotation',$4,$5,1,$6,$6,now()+interval '1 day',$7,$8,'\x01020304','fixture')`,
		branch, fixtureUUID(t, db), actor, profile.Beneficiary.Bytes(), next.Bytes(), make([]byte, 32), target.Contract.Bytes(), arguments)
	f.send(contract.ScheduleMerchantRotation(governor, profile.MerchantID, profile.Signer, next))
	known := f.waiting(profile.Signer, next)
	f.step()
	if f.waiting(profile.Signer, next) != known || known == ([32]byte{}) || f.state(known) != "none" {
		t.Fatalf("a prepared change was touched: %s", f.state(known))
	}
	fixtureExec(t, db, "DELETE FROM ledger.payout_change WHERE branch_id=$1", branch)

	// Revoked: revoking the merchant's key does not take its say away.
	f.send(contract.RevokeMerchantKey(governor, profile.MerchantID, 1))
	f.send(contract.ScheduleMerchantRotation(governor, profile.MerchantID, thief, fixtureSigner(174).Address()))
	revoked := f.waiting(thief, fixtureSigner(174).Address())
	f.step()
	if f.waiting(thief, fixtureSigner(174).Address()) != ([32]byte{}) || f.state(revoked) != "cancelled" {
		t.Fatalf("cancel after revocation failed: %s", f.state(revoked))
	}

	// Races: the watcher has no signer, so the change outlives it; then it is applied, lapses or goes.
	f.worker.MerchantSigner = nil
	raced := func(payout common.Address) [32]byte {
		f.send(contract.ScheduleMerchantRotation(governor, profile.MerchantID, thief, payout))
		id := f.waiting(thief, payout)
		f.step()
		if f.state(id) != "alert" {
			t.Fatalf("an uncancellable change is not an alert: %s", f.state(id))
		}
		return id
	}
	gone := raced(fixtureSigner(175).Address())
	f.send(contract.CancelChange(governor, gone))
	f.step()
	if f.state(gone) != "gone" {
		t.Fatalf("a change the governor cancelled: %s", f.state(gone))
	}
	applied := raced(fixtureSigner(176).Address())
	lapsing := raced(fixtureSigner(177).Address())
	forceTime(t, ctx, client, int64(latestTime(t, ctx, client))+24*3600+1)
	f.send(contract.RotateMerchant(governor, profile.MerchantID, thief, fixtureSigner(176).Address(), nil))
	f.step()
	if f.state(applied) != "applied" {
		t.Fatalf("a change applied before the cancel: %s", f.state(applied))
	}
	forceTime(t, ctx, client, int64(latestTime(t, ctx, client))+4*24*3600)
	f.step()
	if f.state(lapsing) != "lapsed" {
		t.Fatalf("a change whose window passed: %s", f.state(lapsing))
	}
}

func latestTime(t *testing.T, ctx context.Context, client *ethclient.Client) uint64 {
	t.Helper()
	head, err := client.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	return head.Time
}
