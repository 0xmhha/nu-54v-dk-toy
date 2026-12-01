package settlement

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// Two branches whose merchants share one SettlementV2 share its watch cursor. A change scheduled for the second
// branch's merchant inside the blocks the first branch has already read as final is still found and cancelled.
func TestLoopbackSharedContractChangesAreWatchedForEachBranch(t *testing.T) {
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
	cancelKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	account := crypto.PubkeyToAddress(cancelKey.PublicKey)
	if err := client.Client().CallContext(ctx, nil, "anvil_setBalance", account, "0x56BC75E2D63100000"); err != nil {
		t.Fatal(err)
	}
	// The worker visits branches in order; the first one moves the shared cursor before the second reads.
	first, second := fixtureUUID(t, db), fixtureUUID(t, db)
	if second < first {
		first, second = second, first
	}
	for _, branch := range []string{first, second} {
		fixtureExec(t, db, "INSERT INTO ledger.branch VALUES($1,$2,'Asia/Seoul','04:00')", branch, fixtureUUID(t, db))
	}
	_, workerDSN := testLogin(t, db, dsn, "nu54_p05_payout_worker")
	store, err := Open(ctx, workerDSN, "nu54_p05_payout_worker")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Both merchants are signed for with the server's merchant key, so the worker can cancel for either.
	merchantA, merchantB := [32]byte{31: 50}, [32]byte{31: 52}
	payoutB := fixtureSigner(114).Address()
	tx, err := contract.RegisterMerchant(governor, merchantB, fixtureSigner(101).Address(), payoutB, fixtureSigner(113).Address())
	if err != nil {
		t.Fatal(err)
	}
	if receipt, err := bind.WaitMined(ctx, client, tx); err != nil || receipt.Status != 1 {
		t.Fatalf("second merchant not registered: %v", err)
	}
	profile := func(merchant [32]byte, payout common.Address) commerce.Profile {
		return commerce.Profile{Chain: 8283, Contract: target.Contract, Asset: target.Asset, Beneficiary: payout,
			Signer: fixtureSigner(101).Address(), MerchantID: merchant, KeyVersion: 1, BeneficiaryVersion: 1, CommitmentKey: [32]byte{31: 9}}
	}
	worker := PayoutWorker{Store: store, Client: client, Signer: receiptGasSigner{cancelKey}, CancelAccount: account,
		MerchantSigner: fixtureSigner(101), MaxGasPrice: big.NewInt(100_000_000_000), Profiles: map[string]commerce.Profile{
			first: profile(merchantA, fixtureSigner(104).Address()), second: profile(merchantB, payoutB)}}

	thief, thiefPayout := fixtureSigner(171).Address(), fixtureSigner(172).Address()
	tx, err = contract.ScheduleMerchantRotation(governor, merchantB, thief, thiefPayout)
	if err != nil {
		t.Fatal(err)
	}
	if receipt, err := bind.WaitMined(ctx, client, tx); err != nil || receipt.Status != 1 {
		t.Fatalf("schedule reverted: %v", err)
	}
	arguments, err := rotationArguments(merchantB, thief, thiefPayout)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := contract.PendingChange(nil, rotationKind, arguments)
	if err != nil || pending.ChangeId == ([32]byte{}) {
		t.Fatalf("the fixture schedule is not waiting: %v", err)
	}
	mine(t, ctx, client, 10) // the schedule is final before the worker first looks
	for i := 0; i < 3; i++ {
		if _, err := worker.Step(ctx); err != nil {
			t.Fatal(err)
		}
		mine(t, ctx, client, 3)
	}
	var state, branch string
	if err := db.QueryRow(ctx, "SELECT state,branch_id::text FROM ledger.payout_unknown_change WHERE contract=$1 AND change_id=$2",
		target.Contract.Bytes(), pending.ChangeId[:]).Scan(&state, &branch); err != nil {
		t.Fatalf("the second branch's change was never recorded: %v", err)
	}
	if after, err := contract.PendingChange(nil, rotationKind, arguments); err != nil || after.ChangeId != ([32]byte{}) ||
		state != "cancelled" || branch != second {
		t.Fatalf("the second branch's change: %s for %s, still waiting %x (%v)", state, branch, after.ChangeId, err)
	}
}
