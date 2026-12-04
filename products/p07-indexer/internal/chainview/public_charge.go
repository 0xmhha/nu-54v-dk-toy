package chainview

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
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
	if v := strings.TrimSpace(q.Get("beneficiary")); v != "" {
		v = strings.ToLower(v)
		if !hexKey(v, 40) {
			return ExchangeFilter{}, errors.New("invalid beneficiary address")
		}
		f.Beneficiary = v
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

func validCORSOriginSpec(raw string) (string, bool) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" || strings.ContainsAny(s, "\r\n \t") {
		return "", false
	}
	if s == "*" {
		return "*", true
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return u.Scheme + "://" + u.Host, true
}

// PublicCORSConfig holds immutable pre-parsed CORS allowlist settings for public endpoints.
type PublicCORSConfig struct {
	allowedOrigins []string
	allowWildcard  bool
}

// NewPublicCORSConfig parses an explicit comma-separated origin list (or P07_CORS_ORIGIN when empty)
// once at server/handler construction. Wildcard '*' is rejected unless P07_CORS_ALLOW_WILDCARD_DEV=1.
func NewPublicCORSConfig(explicit string) PublicCORSConfig {
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("P07_CORS_ORIGIN"))
	}
	if raw == "" {
		return PublicCORSConfig{}
	}
	allowWildcardDev := strings.TrimSpace(os.Getenv("P07_CORS_ALLOW_WILDCARD_DEV")) == "1"
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	var cfg PublicCORSConfig
	for _, p := range parts {
		normalized, ok := validCORSOriginSpec(p)
		if !ok {
			continue
		}
		if normalized == "*" {
			if allowWildcardDev {
				if !cfg.allowWildcard {
					slog.Warn("P07 wildcard CORS '*' enabled via P07_CORS_ALLOW_WILDCARD_DEV=1")
				}
				cfg.allowWildcard = true
			} else {
				slog.Warn("P07 rejecting wildcard '*' in P07_CORS_ORIGIN without P07_CORS_ALLOW_WILDCARD_DEV=1")
			}
			continue
		}
		if !seen[normalized] {
			seen[normalized] = true
			cfg.allowedOrigins = append(cfg.allowedOrigins, normalized)
		}
	}
	return cfg
}

func applyExchangeCORS(w http.ResponseWriter, r *http.Request, cfg PublicCORSConfig) bool {
	w.Header().Set("Vary", "Origin")
	if !cfg.allowWildcard && len(cfg.allowedOrigins) == 0 {
		return false
	}
	reqOrigin := strings.TrimSpace(r.Header.Get("Origin"))
	if reqOrigin == "" {
		return false
	}
	normalizedReq, ok := validCORSOriginSpec(reqOrigin)
	if !ok || normalizedReq == "*" {
		return false
	}
	matched := ""
	for _, candidate := range cfg.allowedOrigins {
		if candidate == normalizedReq {
			matched = normalizedReq
			break
		}
	}
	if matched == "" && cfg.allowWildcard {
		matched = "*"
	}
	if matched == "" {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", matched)
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
	return true
}

func exchangeHandlerWithConfig(store ExchangeQueryStore, cfg PublicCORSConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		corsAllowed := applyExchangeCORS(w, r, cfg)

		if r.Method == http.MethodOptions {
			webHeaders(w)
			if !corsAllowed {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET, OPTIONS")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		filter, err := ParseExchangeFilter(r)
		if err != nil {
			webHeaders(w)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		resp, err := store.QueryExchange(ctx, filter)
		if err != nil {
			webHeaders(w)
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

// ExchangeHandler serves GET and OPTIONS /v2/explorer/exchange returning { deposits, redeems }
// with configurable P07_CORS_ORIGIN CORS headers and per-IP rate limiting.
func ExchangeHandler(store ExchangeQueryStore) http.HandlerFunc {
	return ExchangeHandlerWithCORS(store, "")
}

// ExchangeHandlerWithCORS serves GET and OPTIONS /v2/explorer/exchange with an explicit
// comma-separated CORS allowlist (falling back to P07_CORS_ORIGIN if empty), parsed once
// at handler construction and protected by a per-IP token-bucket rate limiter.
func ExchangeHandlerWithCORS(store ExchangeQueryStore, corsOrigin string) http.HandlerFunc {
	cfg := NewPublicCORSConfig(corsOrigin)
	limiter := newPublicRateLimiterFromEnv()
	return limiter.wrapFunc(exchangeHandlerWithConfig(store, cfg))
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
	exchangeHandlerWithConfig(operatorExchangeReader{db: s.db}, NewPublicCORSConfig(s.CORSOrigin)).ServeHTTP(w, r.WithContext(ctx))
}

type operatorExchangeReader struct{ db *pgxpool.Pool }

func (o operatorExchangeReader) QueryExchange(ctx context.Context, filter ExchangeFilter) (ExchangeResponse, error) {
	return queryExchangePool(ctx, o.db, filter)
}

func queryExchangePool(ctx context.Context, db *pgxpool.Pool, f ExchangeFilter) (ExchangeResponse, error) {
	if db == nil {
		return ExchangeResponse{}, errors.New("exchange store database unavailable")
	}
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
	if f.RedeemID == "" && (f.Beneficiary == "" || f.Payer != "") {
		rows, err := tx.Query(ctx, `SELECT chain_ref, chain_id, contract_ref, deposit_id, payer_addr, board_addr,
			trim_scale(usdc_amount)::text, trim_scale(remaining_usdc)::text, trim_scale(won_amount)::text,
			trim_scale(rate)::text, state, contest_until, won_paid, won_paid_tx_hash, won_block_hash,
			tx_hash, log_index, block_height, block_height_8283, block_height_11155111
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
				&d.TxHash, &d.LogIndex, &d.BlockHeight, &d.BlockHeight8283, &d.BlockHeight11155111,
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
	if f.Payer == "" || f.Beneficiary != "" || f.RedeemID != "" {
		rows, err := tx.Query(ctx, `SELECT chain_ref, chain_id, contract_ref, redeem_id, origin_deposit_id,
			board_addr, beneficiary_addr, trim_scale(won_amount)::text, trim_scale(asset_amount)::text,
			trim_scale(usdc_amount)::text, trim_scale(rate)::text, quote_expiry, state,
			tx_hash_8283, tx_hash_11155111, source_block_hash, log_index, block_height,
			block_height_8283, block_height_11155111
			FROM chainview.active_exchange_redeem_summary
			WHERE ($1 = '' OR board_addr = $1)
			  AND ($2 = '' OR beneficiary_addr = $2)
			  AND ($3 = '' OR origin_deposit_id = $3)
			  AND ($4 = '' OR redeem_id = $4)
			  AND ($5 = '' OR state = $5)
			ORDER BY block_height DESC, redeem_id ASC
			LIMIT 200`,
			f.Board, f.Beneficiary, f.DepositID, f.RedeemID, f.State)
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
				&item.BlockHeight8283, &item.BlockHeight11155111,
			); err != nil {
				return ExchangeResponse{}, err
			}
			redeems = append(redeems, item)
		}
		if rows.Err() != nil {
			return ExchangeResponse{}, rows.Err()
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ExchangeResponse{}, err
	}
	return ExchangeResponse{Deposits: deposits, Redeems: redeems}, nil
}
