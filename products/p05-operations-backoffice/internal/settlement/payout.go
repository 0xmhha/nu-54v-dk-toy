package settlement

import (
	"bytes"
	"context"
	"errors"
	"log"
	"math/big"
	"sort"
	"time"

	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/jackc/pgx/v5"
)

type PayoutWorker struct {
	Store       *Store
	Client      *ethclient.Client
	Signer      Signer
	Governor    common.Address
	Profiles    map[string]commerce.Profile
	MaxGasPrice *big.Int
}

type payoutWork struct {
	key, phase                string
	next, previous, hash, raw []byte
	oldVersion                uint64
	frozen                    [][]byte
}

func (w *PayoutWorker) Step(ctx context.Context) (bool, error) {
	branches := make([]string, 0, len(w.Profiles))
	for branch := range w.Profiles {
		branches = append(branches, branch)
	}
	sort.Strings(branches)
	for _, branch := range branches {
		profile := w.Profiles[branch]
		var address []byte
		var version *uint64
		if err := w.Store.db.QueryRow(ctx, "SELECT address,version FROM ledger.active_payout($1)", branch).Scan(&address, &version); err != nil {
			return false, err
		}
		if version != nil && *version >= profile.BeneficiaryVersion {
			profile.Beneficiary, profile.BeneficiaryVersion = common.BytesToAddress(address), *version
		}
		digest := profile.Digest()
		if err := w.watch(ctx, branch, profile); err != nil {
			return false, err
		}
		var plan payoutWork
		err := w.Store.db.QueryRow(ctx, `SELECT request_key::text,new_address,old_address,old_version,tx_hash,signed_tx
			FROM ledger.claim_payout_schedule($1,$2)`, branch, digest[:]).
			Scan(&plan.key, &plan.next, &plan.previous, &plan.oldVersion, &plan.hash, &plan.raw)
		if err == nil {
			return w.schedule(ctx, branch, profile, plan)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		var job payoutWork
		err = w.Store.db.QueryRow(ctx, `SELECT request_key::text,new_address,old_address,old_version,phase,
			frozen_hashes,tx_hash,signed_tx FROM ledger.claim_payout($1,$2)`, branch, digest[:]).
			Scan(&job.key, &job.next, &job.previous, &job.oldVersion, &job.phase, &job.frozen, &job.hash, &job.raw)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, err
		}
		return w.process(ctx, branch, profile, job)
	}
	return false, nil
}

func (w *PayoutWorker) process(ctx context.Context, branch string, profile commerce.Profile, job payoutWork) (bool, error) {
	if job.oldVersion != profile.BeneficiaryVersion || common.BytesToAddress(job.previous) != profile.Beneficiary {
		return false, errors.New("payout predecessor differs from the issuance profile")
	}
	next := common.BytesToAddress(job.next)
	contract, err := v2.NewSettlementv2(profile.Contract, w.Client)
	if err != nil {
		return false, err
	}
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		return false, err
	}
	open := make([][32]byte, len(job.frozen))
	for i, digest := range job.frozen {
		if len(digest) != 32 {
			return false, errors.New("invalid frozen quote digest")
		}
		open[i] = [32]byte(digest)
	}
	data, err := codec.Pack("rotateMerchant", profile.MerchantID, profile.Signer, next, open)
	if err != nil {
		return false, err
	}
	if job.phase == "frozen" {
		if err := w.verifyPredecessor(ctx, contract, profile); err != nil {
			return false, err
		}
		hash, wire, err := w.signGovernor(ctx, profile.Contract, data, "rotateMerchant")
		if err != nil {
			return false, err
		}
		var accepted bool
		err = w.Store.db.QueryRow(ctx, "SELECT ledger.remember_payout_transaction($1,$2,$3,$4)",
			branch, job.key, hash, wire).Scan(&accepted)
		return accepted, err
	}

	signed, receipt, canonical, final, err := w.follow(ctx, job.raw, job.hash, profile.Contract, data, "rotation")
	if err != nil || receipt == nil {
		return false, err
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		return false, errors.New("rotation receipt missing from finalized canonical chain or failed")
	}
	call := &bind.CallOpts{Context: ctx, BlockNumber: final.Number}
	merchant, err := contract.Merchants(call, profile.MerchantID)
	if err != nil || !merchant.Active || merchant.KeyVersion != profile.KeyVersion ||
		merchant.BeneficiaryVersion != profile.BeneficiaryVersion+1 {
		return false, errors.New("finalized payout registry version differs")
	}
	beneficiary, err := contract.Beneficiaries(call, profile.MerchantID, merchant.BeneficiaryVersion)
	if err != nil || beneficiary.Revoked || beneficiary.Account != next || beneficiary.ValidFrom != canonical.Time {
		return false, errors.New("finalized beneficiary differs from the independently authorized address")
	}
	profile.Beneficiary, profile.BeneficiaryVersion = next, merchant.BeneficiaryVersion
	digest := profile.Digest()
	var confirmed bool
	err = w.Store.db.QueryRow(ctx, "SELECT ledger.confirm_payout($1,$2,$3,$4,$5,$6)", branch, job.key,
		signed.Hash().Bytes(), receipt.BlockHash.Bytes(), digest[:], time.Unix(int64(beneficiary.ValidFrom), 0)).Scan(&confirmed)
	return confirmed, err
}

// rotationKind is SettlementV2's ROTATE_MERCHANT: keccak256("rotateMerchant").
var rotationKind = [32]byte(crypto.Keccak256([]byte("rotateMerchant")))

// schedule starts the contract's day of waiting for an approved rotation, then records when the contract will
// accept it. The freeze in claim_payout waits for that time as well as for the request's own.
func (w *PayoutWorker) schedule(ctx context.Context, branch string, profile commerce.Profile, plan payoutWork) (bool, error) {
	if plan.oldVersion != profile.BeneficiaryVersion || common.BytesToAddress(plan.previous) != profile.Beneficiary {
		return false, errors.New("payout predecessor differs from the issuance profile")
	}
	next := common.BytesToAddress(plan.next)
	contract, err := v2.NewSettlementv2(profile.Contract, w.Client)
	if err != nil {
		return false, err
	}
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		return false, err
	}
	data, err := codec.Pack("scheduleMerchantRotation", profile.MerchantID, profile.Signer, next)
	if err != nil {
		return false, err
	}
	if plan.raw == nil {
		if err := w.verifyPredecessor(ctx, contract, profile); err != nil {
			return false, err
		}
		hash, wire, err := w.signGovernor(ctx, profile.Contract, data, "scheduleMerchantRotation")
		if err != nil {
			return false, err
		}
		var accepted bool
		err = w.Store.db.QueryRow(ctx, "SELECT ledger.remember_payout_schedule($1,$2,$3,$4)",
			branch, plan.key, hash, wire).Scan(&accepted)
		return accepted, err
	}
	_, receipt, _, final, err := w.follow(ctx, plan.raw, plan.hash, profile.Contract, data, "schedule")
	if err != nil || receipt == nil {
		return false, err
	}
	arguments, err := rotationArguments(profile.MerchantID, profile.Signer, next)
	if err != nil {
		return false, err
	}
	pending, err := contract.PendingChange(&bind.CallOpts{Context: ctx, BlockNumber: final.Number}, rotationKind, arguments)
	if err != nil {
		return false, err
	}
	if receipt.Status != types.ReceiptStatusSuccessful || pending.ReadyAt == 0 {
		// Refused, cancelled or lapsed: sign a new schedule on the next step.
		log.Printf("payout schedule of branch %s did not hold on chain; scheduling again", branch)
		var forgotten bool
		err := w.Store.db.QueryRow(ctx, "SELECT ledger.forget_payout_schedule($1,$2,$3)", branch, plan.key, plan.hash).Scan(&forgotten)
		return forgotten, err
	}
	var confirmed bool
	err = w.Store.db.QueryRow(ctx, "SELECT ledger.confirm_payout_schedule($1,$2,$3,$4,$5,$6)", branch, plan.key,
		plan.hash, receipt.BlockHash.Bytes(), pending.ChangeId[:], time.Unix(int64(pending.ReadyAt), 0)).Scan(&confirmed)
	return confirmed, err
}

// rotationArguments is the ABI encoding SettlementV2 keys a scheduled rotation with.
func rotationArguments(merchant [32]byte, signer, beneficiary common.Address) ([]byte, error) {
	words, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		return nil, err
	}
	address, err := abi.NewType("address", "", nil)
	if err != nil {
		return nil, err
	}
	return abi.Arguments{{Type: words}, {Type: address}, {Type: address}}.Pack(merchant, signer, beneficiary)
}

// watch reports every change scheduled on the branch's contract, for its merchant or for the governor seat, that
// no approved request of this service sent. Such a change takes effect a day later unless it is cancelled.
func (w *PayoutWorker) watch(ctx context.Context, branch string, profile commerce.Profile) error {
	final, err := w.Client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final == nil {
		return err
	}
	var from uint64
	if err := w.Store.db.QueryRow(ctx, "SELECT ledger.payout_watch_from($1)", profile.Contract.Bytes()).Scan(&from); err != nil {
		return err
	}
	to := final.Number.Uint64()
	if from > to {
		return nil
	}
	contract, err := v2.NewSettlementv2(profile.Contract, w.Client)
	if err != nil {
		return err
	}
	logs, err := contract.FilterChangeScheduled(&bind.FilterOpts{Context: ctx, Start: from, End: &to}, nil, nil,
		[][32]byte{profile.MerchantID, {}})
	if err != nil {
		return err
	}
	defer logs.Close()
	for logs.Next() {
		event := logs.Event
		var fresh bool
		if err := w.Store.db.QueryRow(ctx, "SELECT ledger.note_unknown_payout_change($1,$2,$3,$4,$5,$6,$7)", branch,
			profile.Contract.Bytes(), event.ChangeId[:], event.Kind[:], event.Subject[:], event.Raw.TxHash.Bytes(),
			time.Unix(int64(event.ReadyAt), 0)).Scan(&fresh); err != nil {
			return err
		}
		if fresh {
			log.Printf("ALERT: change %x scheduled on %s for branch %s without an approved request; it takes effect at %s unless cancelled",
				event.ChangeId, profile.Contract.Hex(), branch, time.Unix(int64(event.ReadyAt), 0).UTC().Format(time.RFC3339))
		}
	}
	if err := logs.Error(); err != nil {
		return err
	}
	_, err = w.Store.db.Exec(ctx, "SELECT ledger.advance_payout_watch($1,$2)", profile.Contract.Bytes(), int64(to+1))
	return err
}

// signGovernor signs one call from the enrolled governor account and returns its hash and wire bytes.
func (w *PayoutWorker) signGovernor(ctx context.Context, to common.Address, data []byte, what string) ([]byte, []byte, error) {
	signer := types.LatestSignerForChainID(big.NewInt(8283))
	from := w.Governor
	price, err := w.Client.SuggestGasPrice(ctx)
	if err != nil || price == nil || price.Sign() <= 0 || price.Cmp(w.MaxGasPrice) > 0 {
		return nil, nil, errors.New("payout gas price outside configured limit")
	}
	nonce, err := w.Client.PendingNonceAt(ctx, from)
	if err != nil {
		return nil, nil, err
	}
	gas, err := w.Client.EstimateGas(ctx, ethereum.CallMsg{From: from, To: &to, Data: data})
	if err != nil || gas > 10_000_000 {
		return nil, nil, errors.New(what + " simulation failed or exceeds gas limit")
	}
	unsigned := types.NewTx(&types.LegacyTx{Nonce: nonce, GasPrice: price, Gas: gas + gas/10, To: &to, Value: big.NewInt(0), Data: data})
	hash := signer.Hash(unsigned)
	raw, err := w.Signer.SignDigest(ctx, hash)
	if err != nil || !matchesSigner(hash, raw, from) {
		return nil, nil, errors.New("payout signer differs from enrolled governor")
	}
	raw[64] -= 27
	signed, err := unsigned.WithSignature(signer, raw)
	if err != nil {
		return nil, nil, err
	}
	wire, err := signed.MarshalBinary()
	if err != nil {
		return nil, nil, err
	}
	return signed.Hash().Bytes(), wire, nil
}

// follow checks archived bytes against the intended call, resends exactly those bytes while the chain does not
// know them, and returns the receipt once a finalized canonical block holds it. A nil receipt means not yet.
func (w *PayoutWorker) follow(ctx context.Context, raw, hash []byte, to common.Address, data []byte, what string) (
	*types.Transaction, *types.Receipt, *types.Header, *types.Header, error) {
	signer := types.LatestSignerForChainID(big.NewInt(8283))
	var signed types.Transaction
	if err := signed.UnmarshalBinary(raw); err != nil || signed.Hash() != common.BytesToHash(hash) ||
		signed.To() == nil || *signed.To() != to || signed.Value().Sign() != 0 || !bytes.Equal(signed.Data(), data) {
		return nil, nil, nil, nil, errors.New("archived " + what + " differs from the covered intent")
	}
	from, err := types.Sender(signer, &signed)
	if err != nil || from != w.Governor || !signed.Protected() {
		return nil, nil, nil, nil, errors.New("archived " + what + " signer differs")
	}
	receipt, err := w.Client.TransactionReceipt(ctx, signed.Hash())
	if errors.Is(err, ethereum.NotFound) {
		_, _, lookupErr := w.Client.TransactionByHash(ctx, signed.Hash())
		if errors.Is(lookupErr, ethereum.NotFound) {
			// Exact persisted bytes only. Any reply failure keeps the same hash.
			return nil, nil, nil, nil, w.Client.SendTransaction(ctx, &signed)
		}
		return nil, nil, nil, nil, lookupErr
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	final, err := w.Client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final == nil || final.Number.Cmp(receipt.BlockNumber) < 0 {
		return nil, nil, nil, nil, err
	}
	canonical, err := w.Client.HeaderByNumber(ctx, receipt.BlockNumber)
	if err != nil || canonical == nil || canonical.Hash() != receipt.BlockHash {
		return nil, nil, nil, nil, errors.New(what + " receipt missing from finalized canonical chain")
	}
	return &signed, receipt, canonical, final, nil
}

func (w *PayoutWorker) verifyPredecessor(ctx context.Context, contract *v2.Settlementv2, profile commerce.Profile) error {
	opts := &bind.CallOpts{Context: ctx}
	governor, err := contract.Governor(opts)
	if err != nil || governor != w.Governor {
		return errors.New("payout registry governor differs")
	}
	merchant, err := contract.Merchants(opts, profile.MerchantID)
	if err != nil || !merchant.Active || merchant.KeyVersion != profile.KeyVersion ||
		merchant.BeneficiaryVersion != profile.BeneficiaryVersion {
		return errors.New("payout registry predecessor versions differ")
	}
	beneficiary, err := contract.Beneficiaries(opts, profile.MerchantID, merchant.BeneficiaryVersion)
	if err != nil || beneficiary.Revoked || beneficiary.Account != profile.Beneficiary {
		return errors.New("payout registry predecessor address differs")
	}
	key, err := contract.MerchantKeys(opts, profile.MerchantID, merchant.KeyVersion)
	if err != nil || key.Revoked || key.Account != profile.Signer {
		return errors.New("payout registry quotation signer differs")
	}
	return nil
}
