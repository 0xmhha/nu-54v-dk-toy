package settlement

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"time"

	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5"
)

// Refund reserve withdrawals (SettlementV2.requestReserveWithdrawal) are watched, not cancelled. A merchant's payout
// address asks for unused reserve, and anyone can send it seven days later. The requester or the governor may cancel
// it. The governor seat is a multisig and the owner did not ask for an automatic cancel, so the worker records each
// request, alerts at each step and prepares the governor's cancelReserveWithdrawal call; a person decides and sends it.

// reserveAlertMargin is how long before a request becomes payable the worker warns that a cancel is late.
const reserveAlertMargin = 24 * time.Hour

var reserveEvents = func() map[common.Hash]string {
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		panic(err)
	}
	out := map[common.Hash]string{}
	for _, name := range []string{"ReserveWithdrawalRequested", "ReserveWithdrawalCancelled", "RefundReserveWithdrawn"} {
		out[codec.Events[name].ID] = name
	}
	return out
}()

// watchReserves records the reserve withdrawal events of every merchant on the contract between from and to, in
// chain order, so a cancel or withdrawal closes the request it follows.
func (w *PayoutWorker) watchReserves(ctx context.Context, contractAddress common.Address, from, to uint64) error {
	topics := make([]common.Hash, 0, len(reserveEvents))
	for id := range reserveEvents {
		topics = append(topics, id)
	}
	logs, err := w.Client.FilterLogs(ctx, ethereum.FilterQuery{FromBlock: new(big.Int).SetUint64(from),
		ToBlock: new(big.Int).SetUint64(to), Addresses: []common.Address{contractAddress}, Topics: [][]common.Hash{topics}})
	if err != nil {
		return err
	}
	contract, err := v2.NewSettlementv2(contractAddress, w.Client)
	if err != nil {
		return err
	}
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		return err
	}
	for _, entry := range logs {
		if entry.Removed || len(entry.Topics) == 0 {
			continue
		}
		switch reserveEvents[entry.Topics[0]] {
		case "ReserveWithdrawalRequested":
			event, err := contract.ParseReserveWithdrawalRequested(entry)
			if err != nil {
				return err
			}
			cancel, err := codec.Pack("cancelReserveWithdrawal", event.MerchantId)
			if err != nil {
				return err
			}
			branch := w.branchOf(contractAddress, event.MerchantId)
			ready, lapses := time.Unix(int64(event.ReadyAt), 0).UTC(), time.Unix(int64(event.LapsesAt), 0).UTC()
			var replaced *int32 // nil: recorded on an earlier read
			if err := w.Store.db.QueryRow(ctx, "SELECT ledger.note_reserve_withdrawal($1,$2,$3,$4,$5,$6,$7,$8,$9::text::numeric,$10,$11,$12)",
				contractAddress.Bytes(), entry.TxHash.Bytes(), int32(entry.Index), int64(entry.BlockNumber), entry.BlockHash.Bytes(),
				event.MerchantId[:], branch, event.Recipient.Bytes(), event.Amount.String(), ready, lapses, cancel).Scan(&replaced); err != nil {
				return err
			}
			if replaced != nil {
				log.Printf("ALERT: refund reserve withdrawal of %s units requested on %s for merchant %x (branch %s) to %s in %s; "+
					"anyone can send it from %s until %s; it replaces %d waiting request(s). Nothing cancels it automatically: if it is "+
					"not expected, a person cancels it from the governor multisig with the prepared cancelReserveWithdrawal call",
					event.Amount, contractAddress.Hex(), event.MerchantId, branchName(branch), event.Recipient.Hex(), entry.TxHash.Hex(),
					ready.Format(time.RFC3339), lapses.Format(time.RFC3339), *replaced)
			}
		case "ReserveWithdrawalCancelled":
			event, err := contract.ParseReserveWithdrawalCancelled(entry)
			if err != nil {
				return err
			}
			if err := w.closeReserve(ctx, contractAddress, event.MerchantId, "cancelled", event.By.Bytes(), entry,
				"cancelled by "+event.By.Hex()); err != nil {
				return err
			}
		case "RefundReserveWithdrawn":
			event, err := contract.ParseRefundReserveWithdrawn(entry)
			if err != nil {
				return err
			}
			if err := w.closeReserve(ctx, contractAddress, event.MerchantId, "withdrawn", nil, entry,
				fmt.Sprintf("%s units sent to %s", event.Amount, event.Recipient.Hex())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *PayoutWorker) closeReserve(ctx context.Context, contract common.Address, merchant [32]byte, state string, by []byte,
	entry types.Log, what string) error {
	rows, err := w.Store.db.Query(ctx, "SELECT tx_hash,amount::text FROM ledger.close_reserve_withdrawal($1,$2,$3,$4,$5,$6,$7)",
		contract.Bytes(), merchant[:], state, by, entry.TxHash.Bytes(), int64(entry.BlockNumber), int32(entry.Index))
	if err != nil {
		return err
	}
	type closed struct {
		hash   []byte
		amount string
	}
	requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c closed, err error) {
		err = row.Scan(&c.hash, &c.amount)
		return
	})
	if err != nil {
		return err
	}
	for _, request := range requests {
		log.Printf("ALERT: refund reserve withdrawal %x of %s units for merchant %x on %s is %s: %s in %s",
			request.hash, request.amount, merchant, contract.Hex(), state, what, entry.TxHash.Hex())
	}
	return nil
}

// branchOf names the configured branch that uses the merchant id on the contract; nil when none does.
func (w *PayoutWorker) branchOf(contract common.Address, merchant [32]byte) *string {
	for branch, profile := range w.Profiles {
		if profile.Contract == contract && profile.MerchantID == merchant {
			return &branch
		}
	}
	return nil
}

func branchName(branch *string) string {
	if branch == nil {
		return "none configured"
	}
	return *branch
}

// reserveView is what the chain and the record say about one open request.
type reserveView struct {
	Canonical bool // the request's block is still on the chain
	Waiting   bool // the contract still holds this request for the merchant
	Now       time.Time
	Ready     time.Time
	Lapses    time.Time
	State     string
}

type reserveStep string

const (
	reserveStay  reserveStep = ""       // nothing new
	reserveDue   reserveStep = "due"    // less than reserveAlertMargin before anyone can send it
	reserveReady reserveStep = "ready"  // anyone can send it now
	reserveLapse reserveStep = "lapsed" // its window passed unsent
	reserveGone  reserveStep = "gone"   // dropped by a reorganisation, or closed without an event seen
)

// nextReserveStep decides the next recorded state of an open request. It never leads to a cancel.
func nextReserveStep(v reserveView) reserveStep {
	switch {
	case !v.Canonical || !v.Waiting:
		return reserveGone
	case v.Now.After(v.Lapses):
		return reserveLapse
	case !v.Now.Before(v.Ready):
		if v.State != "ready" {
			return reserveReady
		}
	case v.Ready.Sub(v.Now) < reserveAlertMargin:
		if v.State == "waiting" {
			return reserveDue
		}
	}
	return reserveStay
}

// reserveTiming says how a cancel sent at now stands against the request's ready time.
func reserveTiming(now, ready, lapses time.Time) string {
	left := ready.Sub(now)
	switch {
	case left <= 0:
		return fmt.Sprintf("LATE: anyone can send it now, until %s; only a cancel mined first stops it", lapses.UTC().Format(time.RFC3339))
	case left < reserveAlertMargin:
		return fmt.Sprintf("LATE: only %s before anyone can send it; cancel now if it is not expected", left.Round(time.Second))
	default:
		return fmt.Sprintf("%s before anyone can send it", left.Round(time.Second))
	}
}

// followReserves moves every open request of the contract to what the latest block shows.
func (w *PayoutWorker) followReserves(ctx context.Context, contractAddress common.Address) error {
	head, err := w.Client.HeaderByNumber(ctx, nil)
	if err != nil || head == nil {
		return err
	}
	rows, err := w.Store.db.Query(ctx, `SELECT tx_hash,log_index,block_number,block_hash,merchant_id,recipient,amount::text,
		ready_at,lapses_at,state FROM ledger.open_reserve_withdrawals($1)`, contractAddress.Bytes())
	if err != nil {
		return err
	}
	type open struct {
		hash, block, merchant, recipient []byte
		index                            int32
		number                           int64
		amount, state                    string
		ready, lapses                    time.Time
	}
	requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (o open, err error) {
		err = row.Scan(&o.hash, &o.index, &o.number, &o.block, &o.merchant, &o.recipient, &o.amount, &o.ready, &o.lapses, &o.state)
		return
	})
	if err != nil || len(requests) == 0 {
		return err
	}
	contract, err := v2.NewSettlementv2(contractAddress, w.Client)
	if err != nil {
		return err
	}
	opts := &bind.CallOpts{Context: ctx, BlockNumber: head.Number}
	now := time.Unix(int64(head.Time), 0)
	for _, request := range requests {
		view := reserveView{Now: now, Ready: request.ready, Lapses: request.lapses, State: request.state}
		header, err := w.Client.HeaderByNumber(ctx, big.NewInt(request.number))
		if err != nil && !errors.Is(err, ethereum.NotFound) {
			return err
		}
		view.Canonical = header != nil && bytes.Equal(headerhash.Hash(header).Bytes(), request.block)
		if view.Canonical {
			held, err := contract.ReserveWithdrawals(opts, [32]byte(request.merchant))
			if err != nil {
				return err
			}
			view.Waiting = held.ReadyAt == uint64(request.ready.Unix()) && bytes.Equal(held.Recipient.Bytes(), request.recipient) &&
				held.Amount.String() == request.amount
		}
		step := nextReserveStep(view)
		if step == reserveStay {
			continue
		}
		note := map[reserveStep]string{
			reserveGone:  "the contract no longer holds it and no cancel or withdrawal was seen (a reorganisation?)",
			reserveLapse: "its window passed unsent",
		}[step]
		if note == "" {
			note = reserveTiming(now, request.ready, request.lapses)
		}
		var updated bool
		if err := w.Store.db.QueryRow(ctx, "SELECT ledger.update_reserve_withdrawal($1,$2,$3,$4,$5)", contractAddress.Bytes(),
			request.hash, request.index, string(step), note).Scan(&updated); err != nil {
			return err
		}
		if updated {
			log.Printf("ALERT: refund reserve withdrawal %x of %s units for merchant %x on %s to %s: %s (%s)", request.hash, request.amount,
				request.merchant, contractAddress.Hex(), common.BytesToAddress(request.recipient).Hex(), step, note)
		}
	}
	return nil
}
