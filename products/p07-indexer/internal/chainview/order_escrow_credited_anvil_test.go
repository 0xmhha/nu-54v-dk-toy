package chainview

import (
	"context"
	"math/big"
	"os"
	"slices"
	"testing"
	"time"

	escrow "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/orderescrow"
	token "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/testusdc3009"
	signing "github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/orderescrow"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A store and a buyer whose token accounts refuse transfers: closeOrCredit closes their orders on the real contract,
// and the indexer records each credit after the outcome it follows, with the account and amount the contract holds.
// The later withdrawal of the credit is not an order fact.
func TestAnvilOrderEscrowCreditedFacts(t *testing.T) {
	endpoint, database := os.Getenv("P07_CHAINVIEW_TEST_RPC"), os.Getenv("P07_CHAINVIEW_TEST_URL")
	if endpoint == "" || database == "" {
		t.Skip("isolated Anvil and PostgreSQL not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client, err := ethclient.DialContext(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	call := func(result any, method string, args ...any) {
		t.Helper()
		if err := client.Client().CallContext(ctx, result, method, args...); err != nil {
			t.Fatal(err)
		}
	}
	account := func(value byte) (*bind.TransactOpts, func(common.Hash) []byte) {
		key, err := crypto.ToECDSA(append(make([]byte, 31), value))
		if err != nil {
			t.Fatal(err)
		}
		auth, err := bind.NewKeyedTransactorWithChainID(key, big.NewInt(8283))
		if err != nil {
			t.Fatal(err)
		}
		auth.Context, auth.GasLimit = ctx, 10_000_000
		call(nil, "anvil_setBalance", auth.From, "0x56bc75e2d63100000")
		return auth, func(hash common.Hash) []byte {
			sig, err := crypto.Sign(hash[:], key)
			if err != nil {
				t.Fatal(err)
			}
			sig[64] += 27
			return sig
		}
	}
	operator, _ := account(140) // governor, arbiter and gas payer
	store, signStore := account(141)
	board, signBoard := account(142)
	phone, _ := account(143)
	beneficiary, _ := account(144)
	mined := func(tx *types.Transaction, err error) *types.Receipt {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := bind.WaitMined(ctx, client, tx)
		if err != nil || receipt.Status != 1 {
			t.Fatalf("local transaction reverted: %v", err)
		}
		return receipt
	}
	asset, tx, err := deployArtifact(t, operator, client, "TestUSDC3009", operator.From)
	mined(tx, err)
	address, tx, err := deployArtifact(t, operator, client, "OrderEscrow", asset, operator.From, operator.From)
	deployment := mined(tx, err)
	contract, err := escrow.NewOrderescrow(address, client)
	if err != nil {
		t.Fatal(err)
	}
	usd, err := token.NewTestusdc3009(asset, client)
	if err != nil {
		t.Fatal(err)
	}
	merchant := common.Hash{31: 9}
	mined(contract.ConfigureMerchant(operator, merchant, store.From, beneficiary.From, 3600, 7200))
	mined(usd.Mint(operator, board.From, big.NewInt(1_000_000)))
	parsed, err := escrow.OrderescrowMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	lock := func(order byte) {
		t.Helper()
		head, err := client.HeaderByNumber(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		quote := escrow.PaymentTypesV2MerchantQuote{
			QuoteId: common.Hash{31: order}, TenantCommitment: common.Hash{31: 3}, BranchCommitment: common.Hash{31: 4},
			OrderId: common.Hash{31: order}, MerchantId: merchant, ClaimCommitment: common.Hash{31: 8}, IntentCommitment: common.Hash{31: 9},
			Payer: board.From, Asset: asset, Beneficiary: beneficiary.From, Amount: big.NewInt(int64(order) * 100), Nonce: big.NewInt(int64(order)),
			MerchantKeyVersion: 1, BeneficiaryVersion: 1, PayerGeneration: 1, IssuedAt: head.Time, ExpiresAt: head.Time + 120, Mode: 1, PayerRole: 1,
		}
		fields, err := (abi.Arguments{parsed.Methods["lock"].Inputs[0]}).Pack(quote)
		if err != nil {
			t.Fatal(err)
		}
		unsigned := append(common.LeftPadBytes(big.NewInt(8283).Bytes(), 32), common.LeftPadBytes(address[:], 32)...)
		authorization, err := signing.NewLock(append(unsigned, fields...), phone.From)
		if err != nil {
			t.Fatal(err)
		}
		digest, err := contract.QuoteDigest(nil, quote)
		if err != nil {
			t.Fatal(err)
		}
		mined(contract.Lock(operator, quote, phone.From, signStore(digest), signBoard(authorization.Digest)))
	}
	storeSignature := func(action signing.Action, order byte) []byte {
		t.Helper()
		digest, err := signing.ActionDigest(action, address, merchant, common.Hash{31: order}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return signStore(digest)
	}
	refuse := func(who *bind.TransactOpts, on bool) { mined(usd.SetRefusalMode(who, on)) }
	closeOrCredit := func(method string, args ...any) *types.Receipt {
		t.Helper()
		data, err := parsed.Pack(method, args...)
		if err != nil {
			t.Fatal(err)
		}
		return mined(contract.CloseOrCredit(operator, data))
	}
	const paid, refunded byte = 61, 62
	lock(paid)
	lock(refunded)
	mined(contract.MarkDelivered(operator, merchant, common.Hash{31: paid}, storeSignature(signing.Delivered, paid)))
	call(nil, "evm_increaseTime", 3601)
	call(nil, "anvil_mine", 1)
	refuse(beneficiary, true)
	claim := closeOrCredit("claim", merchant, common.Hash{31: paid})
	refuse(board, true)
	cancelled := closeOrCredit("cancel", merchant, common.Hash{31: refunded}, storeSignature(signing.Cancel, refunded))
	for who, want := range map[common.Address]int64{beneficiary.From: int64(paid) * 100, board.From: int64(refunded) * 100} {
		if held, err := contract.Claimable(nil, who); err != nil || held.Int64() != want {
			t.Fatalf("the contract holds %v for %s, want %d: %v", held, who.Hex(), want, err)
		}
	}
	refuse(beneficiary, false)
	withdrawal := mined(contract.WithdrawClaimable(operator, beneficiary.From))

	header, err := client.HeaderByNumber(ctx, deployment.BlockNumber)
	if err != nil {
		t.Fatal(err)
	}
	code, err := client.CodeAt(ctx, address, deployment.BlockNumber)
	if err != nil {
		t.Fatal(err)
	}
	profile := Profile{StreamID: "b0cabaf8-23e5-43d8-b73e-362fa0fb1561", GenerationID: "b0cabaf8-23e5-43d8-b73e-362fa0fb1562",
		Version: 3, ChainID: 8283, Contract: address, Asset: asset, ABIHash: escrowABIHash, CodeHash: crypto.Keccak256Hash(code),
		Manifest:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789ab1561",
		StartHeight: deployment.BlockNumber.Int64(), StartHash: header.Hash()}
	db, err := pgxpool.New(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	_, ingest := fixtureLogin(t, database, db, "nu54_p07_ingest")
	repository, err := Open(ctx, ingest)
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	source, err := Dial(ctx, endpoint, profile)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err := repository.Register(ctx, profile); err != nil {
		t.Fatal(err)
	}
	controlled := &controlledFinality{RPCSource: source, height: profile.StartHeight}
	reader := &Reader{Profile: profile, Source: controlled, DB: repository}
	if err := reader.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	activate(t, db, profile.StreamID, profile.GenerationID)
	server, _ := orderReader(t, database, db, profile.StreamID, merchant.Hex())
	controlled.height = -2
	if err := reader.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	var observed []string
	if err := db.QueryRow(ctx, "SELECT array_agg(kind ORDER BY kind) FROM chainview.observed_event WHERE generation_id=$1",
		profile.GenerationID).Scan(&observed); err != nil ||
		!slices.Equal(observed, []string{"cancelled", "credited", "credited", "delivered", "locked", "locked", "released"}) {
		t.Fatalf("observed order events: %v %v", observed, err)
	}
	expect := func(order byte, want ...string) []orderFact {
		t.Helper()
		got := orderFacts(t, server, profile.StreamID, merchant.Hex(), (common.Hash{31: order}).Hex())
		var kinds []string
		for _, fact := range got {
			kinds = append(kinds, fact.kind)
		}
		if !slices.Equal(kinds, want) {
			t.Fatalf("order %d: %v, want %v", order, kinds, want)
		}
		return got
	}
	got := expect(paid, "locked", "delivered", "released", "credited")
	if f := got[3]; f.beneficiary != lower(beneficiary.From) || f.amount != "6100" || f.payer != "" || f.reason != -1 ||
		f.tx != claim.TxHash.Hex() || got[2].tx != f.tx || f.index != got[2].index+1 || f.height != claim.BlockNumber.Int64() {
		t.Fatalf("credited claim: %+v after %+v", f, got[2])
	}
	got = expect(refunded, "locked", "cancelled", "credited")
	if f := got[2]; f.beneficiary != lower(board.From) || f.amount != "6200" || f.payer != "" || f.tx != cancelled.TxHash.Hex() ||
		got[1].payer != lower(board.From) || got[1].reason != 0 {
		t.Fatalf("credited cancel: %+v after %+v", f, got[1])
	}
	var outcomes []string
	if err := server.QueryRow(ctx, `SELECT array_agg(kind ORDER BY log_index) FROM chainview.escrow_transaction($1,$2,$3)`,
		profile.StreamID, merchant.Hex(), claim.TxHash.Hex()).Scan(&outcomes); err != nil ||
		!slices.Equal(outcomes, []string{"released", "credited"}) {
		t.Fatalf("claim transaction: %v %v", outcomes, err)
	}
	if err := server.QueryRow(ctx, `SELECT coalesce(array_agg(kind),'{}') FROM chainview.escrow_transaction($1,$2,$3)`,
		profile.StreamID, merchant.Hex(), withdrawal.TxHash.Hex()).Scan(&outcomes); err != nil || len(outcomes) != 0 {
		t.Fatalf("the withdrawal of a credit became an order fact: %v %v", outcomes, err)
	}
}
