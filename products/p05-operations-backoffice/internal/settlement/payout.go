package settlement

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"sort"
	"time"

	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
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

// PayoutWorker carries an approved payout change through SettlementV2's day of waiting. The governor seat is a
// multisig wallet, so the worker signs no governor transaction: it prepares the exact schedule and cutover calls
// for the operators, who send them from the multisig, and it confirms each by reading the chain.
//
// It also watches the contract. A change scheduled for its merchant that no approved request prepared is cancelled
// with the merchant's current signer before it can take effect. A refund reserve withdrawal is only recorded and
// alerted (payout_reserve.go); a person decides whether the governor cancels it.
type PayoutWorker struct {
	Store  *Store
	Client *ethclient.Client
	// Signer signs the transactions of CancelAccount, the account that sends automatic cancels and pays their gas.
	Signer        Signer
	CancelAccount common.Address
	// MerchantSigner is the key the merchants' quotes are signed with. It signs `ChangeCancel` for them.
	MerchantSigner Signer
	// Governor, when set, is the governor the contract must have; nothing is prepared for another.
	Governor    common.Address
	Profiles    map[string]commerce.Profile
	MaxGasPrice *big.Int
}

// maxCancelAttempts bounds the automatic cancels of one change; after them the change stays an alert.
const maxCancelAttempts = 5

const payoutChain = 8283

type payoutWork struct {
	key, phase                string
	next, previous, hash, raw []byte
	oldVersion                uint64
	frozen                    [][]byte
}

// rotationKind is SettlementV2's ROTATE_MERCHANT: keccak256("rotateMerchant").
var rotationKind = [32]byte(crypto.Keccak256([]byte("rotateMerchant")))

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
		if err := w.followReserves(ctx, profile.Contract); err != nil {
			return false, err
		}
		if moved, err := w.cancelUnknown(ctx, branch, profile); err != nil || moved {
			return moved, err
		}
		var plan payoutWork
		err := w.Store.db.QueryRow(ctx, `SELECT request_key::text,new_address,old_address,old_version,schedule_call
			FROM ledger.claim_payout_schedule($1,$2)`, branch, digest[:]).
			Scan(&plan.key, &plan.next, &plan.previous, &plan.oldVersion, &plan.raw)
		if err == nil {
			if moved, err := w.schedule(ctx, branch, profile, plan); err != nil || moved {
				return moved, err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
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

// schedule prepares the multisig's scheduleMerchantRotation for an approved request, then records the time the
// contract will accept the cutover once the chain holds that schedule at a finalized block.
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
	arguments, err := rotationArguments(profile.MerchantID, profile.Signer, next)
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
		description := fmt.Sprintf("SettlementV2 %s: scheduleMerchantRotation(merchant %s, signer %s, beneficiary %s). "+
			"Send from the governor multisig; the cutover can follow one day after it is mined.",
			profile.Contract.Hex(), common.Hash(profile.MerchantID).Hex(), profile.Signer.Hex(), next.Hex())
		var prepared bool
		err := w.Store.db.QueryRow(ctx, "SELECT ledger.prepare_payout_schedule($1,$2,$3,$4,$5,$6)",
			branch, plan.key, profile.Contract.Bytes(), arguments, data, description).Scan(&prepared)
		return prepared, err
	}
	if !bytes.Equal(plan.raw, data) {
		return false, errors.New("prepared schedule differs from the covered intent")
	}
	final, err := w.Client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final == nil {
		return false, err
	}
	pending, err := contract.PendingChange(&bind.CallOpts{Context: ctx, BlockNumber: final.Number}, rotationKind, arguments)
	if err != nil || pending.ReadyAt == 0 {
		return false, err // not sent yet, or not final yet
	}
	var confirmed bool
	err = w.Store.db.QueryRow(ctx, "SELECT ledger.confirm_payout_schedule($1,$2,$3,$4,$5)", branch, plan.key,
		pending.ChangeId[:], headerhash.Hash(final).Bytes(), time.Unix(int64(pending.ReadyAt), 0)).Scan(&confirmed)
	return confirmed, err
}

// process prepares the multisig's rotateMerchant with the frozen snapshot, finds the transaction that applied the
// scheduled change, and opens issuance again once a finalized block shows the new beneficiary.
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
	var cutover, change, scheduled []byte
	if err := w.Store.db.QueryRow(ctx, "SELECT cutover_call,schedule_change_id,schedule_block FROM ledger.payout_chain_work($1,$2)",
		branch, job.key).Scan(&cutover, &change, &scheduled); err != nil {
		return false, err
	}
	hash := common.BytesToHash(job.hash)
	if job.phase == "frozen" {
		if cutover == nil {
			if err := w.verifyPredecessor(ctx, contract, profile); err != nil {
				return false, err
			}
			description := fmt.Sprintf("SettlementV2 %s: rotateMerchant(merchant %s, signer %s, beneficiary %s, %d open quote digests). "+
				"Send from the governor multisig; new quotes stay paused until it is final.",
				profile.Contract.Hex(), common.Hash(profile.MerchantID).Hex(), profile.Signer.Hex(), next.Hex(), len(open))
			var prepared bool
			err := w.Store.db.QueryRow(ctx, "SELECT ledger.prepare_payout_cutover($1,$2,$3,$4)", branch, job.key, data, description).Scan(&prepared)
			return prepared, err
		}
		if !bytes.Equal(cutover, data) || len(change) != 32 {
			return false, errors.New("prepared cutover differs from the covered intent")
		}
		found, err := w.appliedBy(ctx, contract, [32]byte(change), common.BytesToHash(scheduled))
		if err != nil || found == (common.Hash{}) {
			return false, err // the multisig has not sent it, or it is not final yet
		}
		var recorded bool
		if err := w.Store.db.QueryRow(ctx, "SELECT ledger.record_payout_cutover($1,$2,$3)", branch, job.key, found.Bytes()).Scan(&recorded); err != nil || !recorded {
			return false, err
		}
		hash = found
	}
	receipt, err := w.Client.TransactionReceipt(ctx, hash)
	if err != nil {
		return false, err
	}
	final, err := w.Client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final == nil || final.Number.Cmp(receipt.BlockNumber) < 0 {
		return false, err
	}
	canonical, err := w.Client.HeaderByNumber(ctx, receipt.BlockNumber)
	if err != nil || canonical == nil || headerhash.Hash(canonical) != receipt.BlockHash || receipt.Status != types.ReceiptStatusSuccessful {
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
	// The multisig may have sent another snapshot than the prepared one; every frozen quote must have been admitted.
	for _, digest := range open {
		kept, err := contract.Grandfathered(call, profile.MerchantID, digest)
		if err != nil || !kept {
			return false, errors.New("the applied cutover left out a frozen open quote")
		}
	}
	profile.Beneficiary, profile.BeneficiaryVersion = next, merchant.BeneficiaryVersion
	digest := profile.Digest()
	var confirmed bool
	err = w.Store.db.QueryRow(ctx, "SELECT ledger.confirm_payout($1,$2,$3,$4,$5,$6)", branch, job.key,
		hash.Bytes(), receipt.BlockHash.Bytes(), digest[:], time.Unix(int64(beneficiary.ValidFrom), 0)).Scan(&confirmed)
	return confirmed, err
}

// appliedBy is the transaction whose ChangeApplied names the change, at a finalized canonical block; zero if none.
func (w *PayoutWorker) appliedBy(ctx context.Context, contract *v2.Settlementv2, change [32]byte, from common.Hash) (common.Hash, error) {
	final, err := w.Client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final == nil {
		return common.Hash{}, err
	}
	var start uint64
	if from != (common.Hash{}) {
		if scheduled, err := w.Client.HeaderByHash(ctx, from); err == nil && scheduled != nil {
			start = scheduled.Number.Uint64()
		}
	}
	end := final.Number.Uint64()
	logs, err := contract.FilterChangeApplied(&bind.FilterOpts{Context: ctx, Start: start, End: &end}, [][32]byte{change})
	if err != nil {
		return common.Hash{}, err
	}
	defer logs.Close()
	for logs.Next() {
		canonical, err := w.Client.HeaderByNumber(ctx, new(big.Int).SetUint64(logs.Event.Raw.BlockNumber))
		if err == nil && canonical != nil && headerhash.Hash(canonical) == logs.Event.Raw.BlockHash && !logs.Event.Raw.Removed {
			return logs.Event.Raw.TxHash, nil
		}
	}
	return common.Hash{}, logs.Error()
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

// watch records every change scheduled on the branch's contract, for a configured branch's merchant or for the
// governor seat, that no approved request prepared. cancelUnknown then stops the merchants' ones. The cursor belongs to
// the contract, so the first branch that reads a range records it for every branch whose merchant uses that contract;
// a branch read later would not see those blocks again.
func (w *PayoutWorker) watch(ctx context.Context, branch string, profile commerce.Profile) error {
	final, err := w.Client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final == nil {
		return err
	}
	// Read up to the latest block, so a cancel goes out a few blocks after the schedule instead of after finality,
	// and keep reading from the finalized one: a change that a reorganisation drops is recorded and then found gone.
	latest, err := w.Client.HeaderByNumber(ctx, nil)
	if err != nil || latest == nil {
		return err
	}
	var from uint64
	if err := w.Store.db.QueryRow(ctx, "SELECT ledger.payout_watch_from($1)", profile.Contract.Bytes()).Scan(&from); err != nil {
		return err
	}
	to := latest.Number.Uint64()
	if from > to {
		return nil
	}
	contract, err := v2.NewSettlementv2(profile.Contract, w.Client)
	if err != nil {
		return err
	}
	logs, err := contract.FilterChangeScheduled(&bind.FilterOpts{Context: ctx, Start: from, End: &to}, nil, nil, nil)
	if err != nil {
		return err
	}
	defer logs.Close()
	for logs.Next() {
		event := logs.Event
		owner := branch // the governor seat's changes stay with the branch that reads them, as before
		if event.Subject != ([32]byte{}) {
			mapped := w.branchOf(profile.Contract, event.Subject)
			if mapped == nil {
				continue // a merchant no configured branch uses
			}
			owner = *mapped
		}
		var fresh bool
		if err := w.Store.db.QueryRow(ctx, "SELECT ledger.note_unknown_payout_change($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", owner,
			profile.Contract.Bytes(), event.ChangeId[:], event.Kind[:], event.Subject[:], event.Arguments, event.Raw.TxHash.Bytes(),
			time.Unix(int64(event.ReadyAt), 0), time.Unix(int64(event.LapsesAt), 0), rotationKind[:]).Scan(&fresh); err != nil {
			return err
		}
		if fresh {
			log.Printf("ALERT: change %x scheduled on %s for branch %s without an approved request; it takes effect at %s unless cancelled",
				event.ChangeId, profile.Contract.Hex(), owner, time.Unix(int64(event.ReadyAt), 0).UTC().Format(time.RFC3339))
		}
	}
	if err := logs.Error(); err != nil {
		return err
	}
	// Refund reserve withdrawals of any merchant on the contract, over the same blocks.
	if err := w.watchReserves(ctx, profile.Contract, from, to); err != nil {
		return err
	}
	_, err = w.Store.db.Exec(ctx, "SELECT ledger.advance_payout_watch($1,$2)", profile.Contract.Bytes(), final.Number.Int64()+1)
	return err
}

// cancelView is what the chain and the record say about one unknown change.
type cancelView struct {
	Waiting  bool // the contract still waits on this change id
	Applied  bool // a ChangeApplied names it
	Lapsed   bool // the latest block is past its window
	Sent     bool // a signed cancel is recorded
	Mined    bool // that cancel has a receipt
	Success  bool // and it succeeded
	Attempts int
	CanSign  bool // the worker has a cancel account and the merchant's signer
}

type cancelStep string

const (
	stepCancelled cancelStep = "cancelled" // our cancel landed
	stepApplied   cancelStep = "applied"   // too late: it took effect
	stepLapsed    cancelStep = "lapsed"    // its window passed
	stepGone      cancelStep = "gone"      // someone else stopped or replaced it
	stepWait      cancelStep = "wait"      // our cancel is in flight
	stepRetry     cancelStep = "retry"     // our cancel failed; sign a new one
	stepSign      cancelStep = "sign"      // sign and send a cancel
	stepFail      cancelStep = "failed"    // out of attempts
	stepAlert     cancelStep = "alert"     // cannot sign: stays an alert for a person
)

// nextCancelStep decides one step of an automatic cancel. A change the server prepared never reaches it: the watcher
// does not record those.
func nextCancelStep(v cancelView) cancelStep {
	switch {
	case v.Sent && v.Mined && v.Success:
		return stepCancelled
	case !v.Waiting && v.Applied:
		return stepApplied
	case !v.Waiting && v.Lapsed:
		return stepLapsed
	case !v.Waiting:
		return stepGone
	case v.Sent && !v.Mined:
		return stepWait
	case v.Attempts >= maxCancelAttempts:
		return stepFail
	case v.Sent:
		return stepRetry
	case !v.CanSign:
		return stepAlert
	default:
		return stepSign
	}
}

type unknownChange struct {
	id                   [32]byte
	kind, subject        [32]byte
	arguments, hash, raw []byte
	ready, lapses        time.Time
	state                string
	attempts             int
}

// cancelUnknown takes one step for every recorded unknown change of the branch's merchant that is still open.
func (w *PayoutWorker) cancelUnknown(ctx context.Context, branch string, profile commerce.Profile) (bool, error) {
	rows, err := w.Store.db.Query(ctx, `SELECT change_id,kind,subject,arguments,ready_at,lapses_at,state,attempts,cancel_tx_hash,cancel_signed_tx
		FROM ledger.open_unknown_payout_changes($1,$2)`, branch, profile.Contract.Bytes())
	if err != nil {
		return false, err
	}
	var open []unknownChange
	for rows.Next() {
		var item unknownChange
		var id, kind, subject []byte
		if err := rows.Scan(&id, &kind, &subject, &item.arguments, &item.ready, &item.lapses, &item.state, &item.attempts, &item.hash, &item.raw); err != nil {
			rows.Close()
			return false, err
		}
		item.id, item.kind, item.subject = [32]byte(id), [32]byte(kind), [32]byte(subject)
		open = append(open, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	moved := false
	for _, item := range open {
		changed, err := w.cancelOne(ctx, branch, profile, item)
		if err != nil {
			return moved, err
		}
		moved = moved || changed
	}
	return moved, nil
}

func (w *PayoutWorker) cancelOne(ctx context.Context, branch string, profile commerce.Profile, item unknownChange) (bool, error) {
	contract, err := v2.NewSettlementv2(profile.Contract, w.Client)
	if err != nil {
		return false, err
	}
	head, err := w.Client.HeaderByNumber(ctx, nil)
	if err != nil || head == nil {
		return false, err
	}
	opts := &bind.CallOpts{Context: ctx, BlockNumber: head.Number}
	pending, err := contract.PendingChange(opts, item.kind, item.arguments)
	if err != nil {
		return false, err
	}
	view := cancelView{
		// The contract keeps naming a lapsed change until it is replaced; a lapsed change cannot be applied.
		Waiting:  pending.ChangeId == item.id && head.Time <= uint64(item.lapses.Unix()),
		Lapsed:   head.Time > uint64(item.lapses.Unix()),
		Sent:     item.raw != nil,
		Attempts: item.attempts,
		CanSign:  w.Signer != nil && w.MerchantSigner != nil && w.CancelAccount != (common.Address{}) && item.subject == profile.MerchantID,
	}
	if !view.Waiting {
		applied, err := w.appliedBy(ctx, contract, item.id, common.Hash{})
		if err != nil {
			return false, err
		}
		view.Applied = applied != (common.Hash{})
	}
	if view.Sent {
		receipt, err := w.Client.TransactionReceipt(ctx, common.BytesToHash(item.hash))
		if err == nil {
			view.Mined, view.Success = true, receipt.Status == types.ReceiptStatusSuccessful
		} else if !errors.Is(err, ethereum.NotFound) {
			return false, err
		}
	}
	record := func(state string, attempts int, hash, raw []byte, note string) (bool, error) {
		var updated bool
		err := w.Store.db.QueryRow(ctx, "SELECT ledger.update_unknown_payout_change($1,$2,$3,$4,$5,$6,$7)",
			profile.Contract.Bytes(), item.id[:], state, attempts, hash, raw, note).Scan(&updated)
		if updated {
			log.Printf("ALERT: unknown change %x on %s for branch %s: %s (attempt %d) %s", item.id, profile.Contract.Hex(), branch, state, attempts, note)
		}
		return updated, err
	}
	switch step := nextCancelStep(view); step {
	case stepCancelled:
		return record("cancelled", item.attempts, item.hash, item.raw, "cancelled with the merchant's signer")
	case stepApplied:
		return record("applied", item.attempts, item.hash, item.raw, "it took effect before a cancel landed")
	case stepLapsed:
		return record("lapsed", item.attempts, item.hash, item.raw, "its window passed")
	case stepGone:
		return record("gone", item.attempts, item.hash, item.raw, "no longer waiting: cancelled or replaced by someone else")
	case stepFail:
		return record("failed", item.attempts, item.hash, item.raw, "no more automatic cancels; a person must cancel it")
	case stepAlert:
		return false, nil
	case stepWait:
		var signed types.Transaction
		if err := signed.UnmarshalBinary(item.raw); err != nil {
			return false, err
		}
		if _, _, err := w.Client.TransactionByHash(ctx, signed.Hash()); errors.Is(err, ethereum.NotFound) {
			return false, w.Client.SendTransaction(ctx, &signed) // the same bytes only
		}
		return false, nil
	}
	// stepSign or stepRetry: a new signature, a new transaction, one more attempt.
	attempts := item.attempts + 1
	signer, err := contract.MerchantKeys(opts, profile.MerchantID, mustVersion(contract, opts, profile.MerchantID))
	if err != nil {
		return false, err
	}
	digest, err := contract.ChangeCancelDigest(opts, item.id)
	if err != nil {
		return false, err
	}
	signature, err := w.MerchantSigner.SignDigest(ctx, digest)
	if err != nil || !matchesSigner(digest, signature, signer.Account) {
		return record("failed", attempts, nil, nil, "the server does not hold the merchant's current signer")
	}
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		return false, err
	}
	data, err := codec.Pack("cancelChangeBySignature", item.id, signature)
	if err != nil {
		return false, err
	}
	hash, wire, err := w.signCancel(ctx, profile.Contract, data)
	if err != nil {
		if attempts >= maxCancelAttempts {
			return record("failed", attempts, nil, nil, err.Error())
		}
		return record("alert", attempts, nil, nil, err.Error())
	}
	note := "cancel signed and sent " + cancelTiming(time.Unix(int64(head.Time), 0), item.ready)
	if moved, err := record("cancelling", attempts, hash, wire, note); err != nil || !moved {
		return moved, err
	}
	var signed types.Transaction
	if err := signed.UnmarshalBinary(wire); err != nil {
		return true, err
	}
	return true, w.Client.SendTransaction(ctx, &signed)
}

// cancelMargin is how long before the change's ready time a cancel must be in a block. At the ready second the
// governor's apply may be ordered first, so a cancel sent later than this is reported as late.
const cancelMargin = time.Hour

// cancelTiming says whether a cancel sent at `now` keeps the margin before `ready`.
func cancelTiming(now, ready time.Time) string {
	left := ready.Sub(now)
	switch {
	case left <= 0:
		return "LATE: the change is already applicable; an apply may land first"
	case left < cancelMargin:
		return fmt.Sprintf("LATE: only %s before it becomes applicable", left.Round(time.Second))
	default:
		return fmt.Sprintf("%s before it becomes applicable", left.Round(time.Second))
	}
}

// mustVersion is the merchant's current key version; zero when it cannot be read, which no signer matches.
func mustVersion(contract *v2.Settlementv2, opts *bind.CallOpts, merchant [32]byte) uint64 {
	record, err := contract.Merchants(opts, merchant)
	if err != nil {
		return 0
	}
	return record.KeyVersion
}

// signCancel signs one call from the cancel account and returns its hash and wire bytes.
func (w *PayoutWorker) signCancel(ctx context.Context, to common.Address, data []byte) ([]byte, []byte, error) {
	signer := types.LatestSignerForChainID(big.NewInt(payoutChain))
	from := w.CancelAccount
	price, err := w.Client.SuggestGasPrice(ctx)
	if err != nil || price == nil || price.Sign() <= 0 || price.Cmp(w.MaxGasPrice) > 0 {
		return nil, nil, errors.New("cancel gas price outside configured limit")
	}
	nonce, err := w.Client.PendingNonceAt(ctx, from)
	if err != nil {
		return nil, nil, err
	}
	gas, err := w.Client.EstimateGas(ctx, ethereum.CallMsg{From: from, To: &to, Data: data})
	if err != nil || gas > 1_000_000 {
		return nil, nil, errors.New("cancel simulation failed or exceeds gas limit")
	}
	unsigned := types.NewTx(&types.LegacyTx{Nonce: nonce, GasPrice: price, Gas: gas + gas/10, To: &to, Value: big.NewInt(0), Data: data})
	hash := signer.Hash(unsigned)
	raw, err := w.Signer.SignDigest(ctx, hash)
	if err != nil || !matchesSigner(hash, raw, from) {
		return nil, nil, errors.New("cancel signer differs from the enrolled cancel account")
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

func (w *PayoutWorker) verifyPredecessor(ctx context.Context, contract *v2.Settlementv2, profile commerce.Profile) error {
	opts := &bind.CallOpts{Context: ctx}
	if w.Governor != (common.Address{}) {
		governor, err := contract.Governor(opts)
		if err != nil || governor != w.Governor {
			return errors.New("payout registry governor differs")
		}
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
