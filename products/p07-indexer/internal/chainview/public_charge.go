package chainview

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ExchangeQueryStore reads finalized exchange deposit and redeem projections.
type ExchangeQueryStore interface {
	QueryExchange(ctx context.Context, filter ExchangeFilter) (ExchangeResponse, error)
}

// ParseExchangeFilter validates optional query parameters for GET /v2/explorer/exchange.
func ParseExchangeFilter(r *http.Request) (ExchangeFilter, error) {
	q := r.URL.Query()
	var f ExchangeFilter
	if v := strings.TrimSpace(q.Get("board")); v != "" {
		v = strings.ToLower(v)
		if !hexKey(v, 40) {
			return ExchangeFilter{}, errors.New("invalid board address")
		}
		f.Board = v
	}
	if v := strings.TrimSpace(q.Get("payer")); v != "" {
		v = strings.ToLower(v)
		if !hexKey(v, 40) {
			return ExchangeFilter{}, errors.New("invalid payer address")
		}
		f.Payer = v
	}
	if v := strings.TrimSpace(q.Get("depositId")); v != "" {
		v = strings.ToLower(v)
		if !hexKey(v, 64) {
			return ExchangeFilter{}, errors.New("invalid depositId")
		}
		f.DepositID = v
	}
	if v := strings.TrimSpace(q.Get("redeemId")); v != "" {
		v = strings.ToLower(v)
		if !hexKey(v, 64) {
			return ExchangeFilter{}, errors.New("invalid redeemId")
		}
		f.RedeemID = v
	}
	if v := strings.TrimSpace(q.Get("state")); v != "" {
		if !validExchangeStates[v] {
			return ExchangeFilter{}, errors.New("invalid exchange state")
		}
		f.State = v
	}
	return f, nil
}

// ExchangeHandler serves GET /v2/explorer/exchange returning { deposits, redeems }.
func ExchangeHandler(store ExchangeQueryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, err := ParseExchangeFilter(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		resp, err := store.QueryExchange(ctx, filter)
		if err != nil {
			http.Error(w, "exchange projection unavailable", http.StatusServiceUnavailable)
			return
		}
		if resp.Deposits == nil {
			resp.Deposits = make([]ExchangeDepositFact, 0)
		}
		if resp.Redeems == nil {
			resp.Redeems = make([]ExchangeRedeemFact, 0)
		}
		webHeaders(w)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}
}

func (s *PublicStore) exchange(w http.ResponseWriter, r *http.Request) {
	ExchangeHandler(s).ServeHTTP(w, r)
}

func (s *PublicStore) QueryExchange(ctx context.Context, filter ExchangeFilter) (ExchangeResponse, error) {
	return queryExchangePool(ctx, s.db, filter)
}

func (s *OperatorStore) exchange(w http.ResponseWriter, r *http.Request, lookup func(string) (OperatorGrant, bool)) {
	_, expiry, ok := operatorAt(r, lookup, time.Now())
	if !ok {
		http.NotFound(w, r)
		return
	}
	ctx, stop := context.WithDeadline(r.Context(), expiry)
	defer stop()
	ExchangeHandler(operatorExchangeReader{db: s.db}).ServeHTTP(w, r.WithContext(ctx))
}

type operatorExchangeReader struct{ db *pgxpool.Pool }

func (o operatorExchangeReader) QueryExchange(ctx context.Context, filter ExchangeFilter) (ExchangeResponse, error) {
	return queryExchangePool(ctx, o.db, filter)
}

func queryExchangePool(ctx context.Context, db *pgxpool.Pool, f ExchangeFilter) (ExchangeResponse, error) {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return ExchangeResponse{}, err
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		_ = tx.Rollback(cleanup)
	}()

	deposits := make([]ExchangeDepositFact, 0)
	if f.RedeemID == "" {
		rows, err := tx.Query(ctx, `SELECT chain_ref, chain_id, contract_ref, deposit_id, payer_addr, board_addr,
			trim_scale(usdc_amount)::text, trim_scale(remaining_usdc)::text, trim_scale(won_amount)::text,
			trim_scale(rate)::text, state, contest_until, won_paid, won_paid_tx_hash, won_block_hash,
			tx_hash, log_index, block_height
			FROM chainview.active_exchange_summary
			WHERE ($1 = '' OR board_addr = $1)
			  AND ($2 = '' OR payer_addr = $2)
			  AND ($3 = '' OR deposit_id = $3)
			  AND ($4 = '' OR state = $4)
			ORDER BY block_height DESC, deposit_id ASC
			LIMIT 200`,
			f.Board, f.Payer, f.DepositID, f.State)
		if err != nil {
			return ExchangeResponse{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var d ExchangeDepositFact
			if err := rows.Scan(
				&d.ChainRef, &d.ChainID, &d.Contract, &d.DepositID, &d.Payer, &d.Board,
				&d.UsdcAmount, &d.RemainingUsdc, &d.WonAmount, &d.Rate, &d.State,
				&d.ContestUntil, &d.WonPaid, &d.WonPaidTxHash, &d.WonBlockHash,
				&d.TxHash, &d.LogIndex, &d.BlockHeight,
			); err != nil {
				return ExchangeResponse{}, err
			}
			deposits = append(deposits, d)
		}
		if rows.Err() != nil {
			return ExchangeResponse{}, rows.Err()
		}
	}

	redeems := make([]ExchangeRedeemFact, 0)
	rows, err := tx.Query(ctx, `SELECT chain_ref, chain_id, contract_ref, redeem_id, origin_deposit_id,
		board_addr, beneficiary_addr, trim_scale(won_amount)::text, trim_scale(asset_amount)::text,
		trim_scale(usdc_amount)::text, trim_scale(rate)::text, quote_expiry, state,
		tx_hash_8283, tx_hash_11155111, source_block_hash, log_index, block_height
		FROM chainview.active_exchange_redeem_summary
		WHERE ($1 = '' OR board_addr = $1)
		  AND ($2 = '' OR beneficiary_addr = $2)
		  AND ($3 = '' OR origin_deposit_id = $3)
		  AND ($4 = '' OR redeem_id = $4)
		  AND ($5 = '' OR state = $5)
		ORDER BY block_height DESC, redeem_id ASC
		LIMIT 200`,
		f.Board, f.Payer, f.DepositID, f.RedeemID, f.State)
	if err != nil {
		return ExchangeResponse{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item ExchangeRedeemFact
		if err := rows.Scan(
			&item.ChainRef, &item.ChainID, &item.Contract, &item.RedeemID, &item.OriginDepositID,
			&item.Board, &item.Beneficiary, &item.WonAmount, &item.AssetAmount, &item.UsdcAmount,
			&item.Rate, &item.QuoteExpiry, &item.State, &item.TxHash8283, &item.TxHash11155111,
			&item.SourceBlockHash, &item.LogIndex, &item.BlockHeight,
		); err != nil {
			return ExchangeResponse{}, err
		}
		redeems = append(redeems, item)
	}
	if rows.Err() != nil {
		return ExchangeResponse{}, rows.Err()
	}

	if err := tx.Commit(ctx); err != nil {
		return ExchangeResponse{}, err
	}
	return ExchangeResponse{Deposits: deposits, Redeems: redeems}, nil
}
