// Package gateway implements the P03 identity and independent consent realms.
package gateway

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/marketlab"
	"github.com/0xmhha/nu-54v-dk-toy/products/p03-cloud-mpc-wallet/internal/ceremony"
	"github.com/0xmhha/nu-54v-dk-toy/products/p03-cloud-mpc-wallet/internal/wallet"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	maxGlobalFlows           = 128
	maxActiveFlowsPerIP      = 8
	maxStartPerIPPerMin      = 15
	maxPollVerifyPerIPPerMin = 60
	rateLimitWindow          = time.Minute
	accountLockoutThreshold  = 5
	accountLockoutWindow     = 15 * time.Minute
	accountLockoutCooldown   = 5 * time.Minute
	maxTrackedIPs            = 4096
	maxTrackedLockouts       = 4096
)

var encoding = base64.RawURLEncoding
var verifierFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

type Account struct {
	Subject, Credential, Username, PasswordHash, SeedPath string
	Key                                                   ed25519.PrivateKey `json:"-"`
}

type ipRateState struct {
	starts     []time.Time
	pollVerify []time.Time
	lastSeen   time.Time
}

type lockoutState struct {
	failures    []time.Time
	lockedUntil time.Time
}

type Realm struct {
	MarketPolicy                                              *marketlab.Policy
	Accounts                                                  []Account
	Role, Origin, Subject, Credential, Username, PasswordHash string
	Key                                                       ed25519.PrivateKey
	SignRefusalSink                                           func(context.Context, wallet.SignedSignRefusal) error     `json:"-"`
	RecoveryRefusalSink                                       func(context.Context, wallet.SignedRecoveryRefusal) error `json:"-"`
	TrustForwardedFor                                         bool
	Now                                                       func() time.Time `json:"-"`
	oidc                                                      *oidcRealm
	mu                                                        sync.Mutex
	flows                                                     map[string]*flow
	ipRates                                                   map[string]*ipRateState
	failedLogins                                              map[string]*lockoutState
}

type closeAction struct {
	Wallet  string
	Epoch   uint64
	Request string `json:",omitempty"`
}

func canonicalRequest(ref string) bool {
	id, err := uuid.Parse(ref)
	return err == nil && id != uuid.Nil && id.String() == ref
}

type challenge struct {
	Onboarding        *onboardingSelection `json:"onboarding,omitempty"`
	Owner             string               `json:"owner,omitempty"`
	Action            string               `json:"action"`
	Audience          string               `json:"audience"`
	Session           *ceremony.Session    `json:"session"`
	Transfer          *wallet.Transfer     `json:"transfer"`
	Close             *closeAction         `json:"close"`
	ConfirmAccessEnds bool                 `json:"confirmAccessEnds"`
}

type flow struct {
	browser            browserFlow
	market             *marketlab.Terms
	request            challenge
	fingerprint        [32]byte
	challenge          string
	clientIP           string
	ownerKey           string
	expires            time.Time
	ready              bool
	denied             bool
	submitting         bool
	signRefusalStarted bool
	resolved           bool
	refusal            *wallet.SignedRecoveryRefusal
	attempts           int
	grant              map[string]string
}

func (r *Realm) currentTime() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Realm) clientIP(req *http.Request) string {
	if r.TrustForwardedFor {
		if xff := strings.TrimSpace(req.Header.Get("X-Forwarded-For")); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
				return ip.String()
			}
		}
	}
	raw := strings.TrimSpace(req.RemoteAddr)
	if host, _, err := net.SplitHostPort(raw); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
		if host != "" {
			return host
		}
	}
	if ip := net.ParseIP(raw); ip != nil {
		return ip.String()
	}
	return "unknown"
}

func pruneTimestamps(ts []time.Time, cutoff time.Time) []time.Time {
	keep := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	return keep
}

func (r *Realm) ensureMapsLocked() {
	if r.flows == nil {
		r.flows = make(map[string]*flow)
	}
	if r.ipRates == nil {
		r.ipRates = make(map[string]*ipRateState)
	}
	if r.failedLogins == nil {
		r.failedLogins = make(map[string]*lockoutState)
	}
}

func (r *Realm) pruneRatesLocked(now time.Time) {
	if len(r.ipRates) < maxTrackedIPs {
		return
	}
	cutoff := now.Add(-rateLimitWindow)
	for ip, st := range r.ipRates {
		if !st.lastSeen.After(cutoff) {
			delete(r.ipRates, ip)
		}
	}
	for len(r.ipRates) >= maxTrackedIPs {
		var oldestIP string
		var oldestTime time.Time
		first := true
		for ip, st := range r.ipRates {
			if first || st.lastSeen.Before(oldestTime) {
				oldestIP = ip
				oldestTime = st.lastSeen
				first = false
			}
		}
		if oldestIP == "" {
			break
		}
		delete(r.ipRates, oldestIP)
	}
}

func (r *Realm) allowIPStart(ip string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensureMapsLocked()
	r.pruneRatesLocked(now)
	st := r.ipRates[ip]
	if st == nil {
		st = &ipRateState{}
		r.ipRates[ip] = st
	}
	cutoff := now.Add(-rateLimitWindow)
	st.starts = pruneTimestamps(st.starts, cutoff)
	if len(st.starts) >= maxStartPerIPPerMin {
		return false
	}
	st.starts = append(st.starts, now)
	st.lastSeen = now
	return true
}

func (r *Realm) allowIPPollVerify(ip string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensureMapsLocked()
	r.pruneRatesLocked(now)
	st := r.ipRates[ip]
	if st == nil {
		st = &ipRateState{}
		r.ipRates[ip] = st
	}
	cutoff := now.Add(-rateLimitWindow)
	st.pollVerify = pruneTimestamps(st.pollVerify, cutoff)
	if len(st.pollVerify) >= maxPollVerifyPerIPPerMin {
		return false
	}
	st.pollVerify = append(st.pollVerify, now)
	st.lastSeen = now
	return true
}

func lockoutKey(owner, user string) string {
	if owner != "" {
		return "owner:" + owner
	}
	if user != "" {
		return "user:" + user
	}
	return ""
}

func (r *Realm) pruneLockoutsLocked(now time.Time) {
	cutoff := now.Add(-accountLockoutWindow)
	for key, st := range r.failedLogins {
		st.failures = pruneTimestamps(st.failures, cutoff)
		if len(st.failures) == 0 && !now.Before(st.lockedUntil) {
			delete(r.failedLogins, key)
		}
	}
	for len(r.failedLogins) >= maxTrackedLockouts {
		for key := range r.failedLogins {
			delete(r.failedLogins, key)
			break
		}
	}
}

func (r *Realm) isAccountLockedLocked(key string, now time.Time) bool {
	if key == "" || r.failedLogins == nil {
		return false
	}
	st := r.failedLogins[key]
	if st == nil {
		return false
	}
	if now.Before(st.lockedUntil) {
		return true
	}
	st.failures = pruneTimestamps(st.failures, now.Add(-accountLockoutWindow))
	if len(st.failures) == 0 {
		delete(r.failedLogins, key)
	}
	return false
}

func (r *Realm) recordAuthFailure(key string, now time.Time) {
	if key == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensureMapsLocked()
	r.pruneLockoutsLocked(now)
	st := r.failedLogins[key]
	if st == nil {
		st = &lockoutState{}
		r.failedLogins[key] = st
	}
	cutoff := now.Add(-accountLockoutWindow)
	st.failures = pruneTimestamps(st.failures, cutoff)
	st.failures = append(st.failures, now)
	if len(st.failures) >= accountLockoutThreshold {
		st.lockedUntil = now.Add(accountLockoutCooldown)
	}
}

func (r *Realm) clearAuthFailures(key string) {
	if key == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failedLogins != nil {
		delete(r.failedLogins, key)
	}
}

func (r *Realm) Handler() http.Handler {
	r.mu.Lock()
	r.flows = make(map[string]*flow)
	r.ipRates = make(map[string]*ipRateState)
	r.failedLogins = make(map[string]*lockoutState)
	r.mu.Unlock()
	router := http.NewServeMux()
	router.HandleFunc("POST /p03/device/start", r.start)
	router.HandleFunc("POST /p03/device/poll", r.poll)
	router.HandleFunc("GET /p03/device/verify", r.show)
	router.HandleFunc("POST /p03/device/verify", r.confirm)
	if r.oidc != nil {
		for _, provider := range r.oidc.providers {
			method := "GET"
			if provider.config.ResponseMode == "form_post" {
				method = "POST"
			}
			router.HandleFunc(method+" "+provider.callbackPath, func(w http.ResponseWriter, req *http.Request) {
				if req.Method != method {
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				r.oidcCallback(w, req, provider)
			})
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'; style-src 'sha256-"+consentStyleHash+"'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		router.ServeHTTP(w, req)
	})
}

func decode(w http.ResponseWriter, req *http.Request, out any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, req.Body, 8192))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err == nil && d.Decode(new(any)) == io.EOF {
		return true
	}
	http.Error(w, "invalid request", 400)
	return false
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func token() string { var raw [32]byte; rand.Read(raw[:]); return encoding.EncodeToString(raw[:]) }

func (r *Realm) start(w http.ResponseWriter, req *http.Request) {
	now := r.currentTime()
	ip := r.clientIP(req)
	if !r.allowIPStart(ip, now) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	var in struct {
		Request struct {
			challenge
			Fingerprint [32]byte `json:"fingerprint"`
		} `json:"request"`
		CodeChallenge string `json:"codeChallenge"`
		Method        string `json:"codeChallengeMethod"`
	}
	if !decode(w, req, &in) {
		return
	}
	action := in.Request.challenge
	fingerprint := in.Request.Fingerprint
	valid := false
	var marketTerms *marketlab.Terms
	expires := now.Add(5 * time.Minute)
	switch r.Role {
	case "identity", "operator":
		valid = (r.Role == "identity" && action.Action == "login" || r.Role == "operator" && action.Action == "operator") && action.Audience == wallet.Audience && action.Session == nil && action.Transfer == nil && action.Close == nil
	case "approval", "recovery":
		if action.Action == "close" && r.Role == "approval" && action.Close != nil && action.ConfirmAccessEnds {
			id, err := uuid.Parse(action.Close.Wallet)
			valid = err == nil && id != uuid.Nil && id.String() == action.Close.Wallet && action.Close.Epoch > 0 &&
				(action.Close.Request == "" || canonicalRequest(action.Close.Request)) &&
				sha256.Sum256(wallet.AppendClose(action.Close.Wallet, action.Close.Epoch, action.Close.Request)) == fingerprint
		} else if action.Session != nil && string(action.Session.Kind) == action.Action {
			s := action.Session
			actual, err := s.Fingerprint(now)
			valid = err == nil && actual == fingerprint && (r.Role == "approval" && (s.Kind == ceremony.DKG || s.Kind == ceremony.Sign) ||
				r.Role == "recovery" && s.Kind == ceremony.Refresh)
			if s.Kind == ceremony.Sign {
				if action.Transfer == nil {
					valid = false
				} else if r.MarketPolicy == nil {
					valid = valid && wallet.ReviewTransfer(*action.Transfer, s.Digest, s.Intent)
				} else {
					terms, intent, err := wallet.ReviewMarketTransfer(r.MarketPolicy, *action.Transfer, now)
					valid = valid && err == nil && terms.Digest == s.Digest && intent == s.Intent && s.Expires <= int64(terms.Deadline)
					marketTerms = &terms
				}
			}
			expires = minTime(expires, time.Unix(s.Expires, 0))
		}
	}
	if len(r.Accounts) > 0 && (r.Role == "approval" || r.Role == "recovery") {
		subject, err := uuid.Parse(action.Owner)
		valid = valid && err == nil && subject != uuid.Nil && subject.String() == action.Owner
	}
	if r.oidc != nil {
		valid = valid && r.registered(action.Onboarding)
	} else {
		valid = valid && action.Onboarding == nil
	}
	if !valid || in.Method != "S256" || !verifierFormat.MatchString(in.CodeChallenge) || expires.Sub(now) < 15*time.Second {
		http.Error(w, "challenge rejected", 400)
		return
	}
	code := token()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensureMapsLocked()
	ipActive := 0
	for key, f := range r.flows {
		if !now.Before(f.expires) {
			delete(r.flows, key)
			continue
		}
		if f.clientIP == ip {
			ipActive++
		}
	}
	if ipActive >= maxActiveFlowsPerIP {
		http.Error(w, "too many active challenges", http.StatusTooManyRequests)
		return
	}
	if len(r.flows) >= maxGlobalFlows {
		http.Error(w, "challenge unavailable", http.StatusTooManyRequests)
		return
	}
	r.flows[code] = &flow{
		request:     action,
		market:      marketTerms,
		fingerprint: fingerprint,
		challenge:   in.CodeChallenge,
		clientIP:    ip,
		ownerKey:    action.Owner,
		expires:     expires,
	}
	response := map[string]any{"deviceCode": code, "verificationURL": r.Origin + "/p03/device/verify?code=" + code,
		"expiresIn": int(expires.Sub(now).Seconds())}
	if action.Onboarding != nil {
		response["onboarding"] = action.Onboarding
	}
	send(w, response)
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (r *Realm) poll(w http.ResponseWriter, req *http.Request) {
	now := r.currentTime()
	if !r.allowIPPollVerify(r.clientIP(req), now) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	var in struct {
		Code     string `json:"deviceCode"`
		Verifier string `json:"codeVerifier"`
	}
	if !decode(w, req, &in) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.flows[in.Code]
	digest := sha256.Sum256([]byte(in.Verifier))
	if f == nil || !now.Before(f.expires) || !verifierFormat.MatchString(in.Verifier) ||
		subtle.ConstantTimeCompare([]byte(f.challenge), []byte(encoding.EncodeToString(digest[:]))) != 1 {
		http.Error(w, "invalid challenge", 403)
		return
	}
	if f.resolved {
		send(w, map[string]string{"state": "resolved"})
		return
	}
	if f.denied {
		send(w, map[string]string{"state": "denied"})
		return
	}
	if !f.ready {
		send(w, map[string]string{"state": "pending"})
		return
	}
	send(w, f.grant)
}

func (r *Realm) jwt(account Account, scope string, now, until time.Time) string {
	body, _ := json.Marshal(wallet.Claims{Issuer: r.Origin, Audience: wallet.Audience, Subject: account.Subject, Credential: account.Credential,
		Scope: scope, Issued: now.Unix(), Expires: until.Unix()})
	signed := encoding.EncodeToString([]byte(`{"typ":"JWT","alg":"EdDSA"}`)) + "." + encoding.EncodeToString(body)
	return signed + "." + encoding.EncodeToString(ed25519.Sign(r.Key, []byte(signed)))
}

const consentStyle = `
body { max-width: 40rem; margin: 1.25rem auto; padding: 0 1rem; font: 1rem/1.5 system-ui, sans-serif; overflow-wrap: anywhere; }
label, input:not([type=hidden]) { display: block; }
input:not([type=hidden]) { box-sizing: border-box; width: 100%; max-width: 24rem; min-height: 2.75rem; margin: .25rem 0 .75rem; padding: .5rem; font: inherit; }
button { min-height: 2.75rem; padding: .4rem 1rem; font: inherit; }
`

var consentStyleHash = func() string {
	digest := sha256.Sum256([]byte(consentStyle))
	return base64.StdEncoding.EncodeToString(digest[:])
}()

var page = template.Must(template.New("verify").Funcs(template.FuncMap{
	"marketAction": marketlab.ActionName,
	"deadline":     func(seconds int64) string { return time.Unix(seconds, 0).UTC().Format("2006-01-02 15:04:05 UTC") },
	"consentStyle": func() template.CSS { return template.CSS(consentStyle) },
}).Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>P03 test wallet</title>
<style>{{consentStyle}}</style>
<h1>{{.Role}} · P03 test wallet</h1><p>Action {{.Request.Action}}</p>
<form method="post" autocomplete="off"><input type="hidden" name="code" value="{{.Code}}">
<label>Test identity <input name="user" autocomplete="username" autocapitalize="none" autocorrect="off" spellcheck="false" maxlength="80" required></label>
<label>Independent credential <input type="password" name="password" autocomplete="current-password" maxlength="72" required></label>
{{with .Request.Session}}<p>Wallet {{.Wallet}} · epoch {{.Epoch}}</p><p>Request {{.ID}}</p>{{if eq .Kind "sign"}}<p>Participants{{range .Peers}} · {{.Role}}{{end}}</p><p>Expires {{deadline .Expires}}</p>{{end}}{{end}}
{{if .Market}}<p>Isolated StableNet lab 8283 · {{marketAction .Market.Action}} · {{.Request.Transfer.To}}</p>
<p>Input A {{.Market.A}} · input B {{.Market.B}} · minimum A {{.Market.MinA}} · minimum B {{.Market.MinB}} (atomic units)</p>
<p>Price version {{.Market.ExpectedPriceVersion}} · bound quote {{.Market.OfferDigest.Hex}} · deadline {{.Market.Deadline}}</p>
{{if .Market.Allowance}}<p>Approve exact token allowance {{.Market.Allowance}} atomic units to the pinned venue.</p>{{end}}
<p>Nonce {{.Request.Transfer.Nonce}} · gas price {{.Request.Transfer.MaxFeeWei}} wei · fixed gas {{.Market.Gas}}</p>
{{else}}{{with .Request.Transfer}}<p>Sepolia 11155111 · {{.To}} · {{.ValueWei}} wei</p><p>Nonce {{.Nonce}} · max gas price {{.MaxFeeWei}} wei · fixed gas 21000</p>{{end}}{{end}}
{{with .Request.Close}}<p>End signing access for wallet {{.Wallet}} at epoch {{.Epoch}}.</p>{{if .Request}}<p>Closure request {{.Request}} · no asset transfer.</p>{{end}}{{end}}
<button name="decision" value="allow">Confirm</button><button name="decision" value="deny">Deny</button></form></html>`))

func (r *Realm) show(w http.ResponseWriter, req *http.Request) {
	now := r.currentTime()
	if !r.allowIPPollVerify(r.clientIP(req), now) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	if r.oidc != nil {
		r.startOIDCBrowser(w, req)
		return
	}
	code := req.URL.Query().Get("code")
	r.mu.Lock()
	f := r.flows[code]
	if f == nil || !now.Before(f.expires) || f.ready || f.denied || f.resolved || f.submitting {
		r.mu.Unlock()
		http.Error(w, "challenge unavailable", 404)
		return
	}
	view := struct {
		Role, Code string
		Request    challenge
		Market     *marketlab.Terms
	}{r.Role, code, f.request, f.market}
	r.mu.Unlock()
	// WebKit serializes the form's navigation Origin as null under no-referrer.
	// Keep the required same-origin POST while suppressing cross-origin referrers.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, view)
}

func (r *Realm) confirm(w http.ResponseWriter, req *http.Request) {
	if r.oidc != nil {
		http.NotFound(w, req)
		return
	}
	now := r.currentTime()
	if !r.allowIPPollVerify(r.clientIP(req), now) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, 4096)
	if req.Header.Get("Origin") != r.Origin || req.ParseForm() != nil {
		http.Error(w, "request denied", 403)
		return
	}
	code := req.PostForm.Get("code")
	decision := strings.TrimSpace(req.PostForm.Get("decision"))
	user, password := req.PostForm.Get("user"), req.PostForm.Get("password")
	r.mu.Lock()
	f := r.flows[code]
	signDeny := f != nil && decision == "deny" && r.Role == "approval" && f.request.Action == string(ceremony.Sign)
	if f == nil || !now.Before(f.expires) || f.ready || f.resolved || (f.denied && !signDeny) || f.submitting || f.attempts >= 5 {
		r.mu.Unlock()
		http.Error(w, "challenge unavailable", 403)
		return
	}
	lockKey := lockoutKey(f.request.Owner, user)
	if r.isAccountLockedLocked(lockKey, now) {
		r.mu.Unlock()
		http.Error(w, "account temporarily locked", http.StatusTooManyRequests)
		return
	}
	f.attempts++
	r.mu.Unlock()
	account := Account{Subject: r.Subject, Credential: r.Credential, Username: r.Username, PasswordHash: r.PasswordHash, Key: r.Key}
	if len(r.Accounts) > 0 {
		account = Account{}
		for _, candidate := range r.Accounts {
			if subtle.ConstantTimeCompare([]byte(user), []byte(candidate.Username)) == 1 {
				account = candidate
				break
			}
		}
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil ||
		subtle.ConstantTimeCompare([]byte(user), []byte(account.Username)) != 1 ||
		(len(r.Accounts) > 0 && (r.Role == "approval" || r.Role == "recovery") && f.request.Owner != account.Subject) {
		r.recordAuthFailure(lockKey, now)
		http.Error(w, "confirmation rejected", 403)
		return
	}
	r.clearAuthFailures(lockKey)

	if signDeny {
		if r.confirmSignRefusal(w, req.Context(), f, account) {
			confirmed(w)
		}
		return
	}
	if decision == "deny" && r.Role == "recovery" {
		if r.confirmRefusal(w, req.Context(), f, account) {
			confirmed(w)
		}
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if f.ready || f.denied || f.resolved || f.submitting || f.refusal != nil || f.signRefusalStarted || !r.currentTime().Before(f.expires) {
		http.Error(w, "challenge unavailable", 403)
		return
	}
	switch decision {
	case "allow":
		f.ready = true
		if r.Role == "identity" {
			r.finishIdentity(f, account, r.currentTime())
		} else if r.Role == "operator" {
			f.grant = map[string]string{"state": "ready", "token": r.jwt(account, "wallet:recovery-ops", r.currentTime(), f.expires)}
		} else {
			proof := ed25519.Sign(account.Key, ceremony.ApprovalMessage(ceremony.Kind(f.request.Action), f.fingerprint))
			f.grant = map[string]string{"state": "ready", "proof": base64.StdEncoding.EncodeToString(proof)}
		}
	case "deny":
		f.denied = true
	default:
		http.Error(w, "confirmation rejected", 400)
		return
	}
	confirmed(w)
}

func confirmed(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html><html lang="en"><meta charset="utf-8"><title>Confirmation recorded</title><h1>Confirmation recorded.</h1><p>Return to the wallet and check the result.</p></html>`)
}

func (r *Realm) confirmRefusal(w http.ResponseWriter, ctx context.Context, f *flow, account Account) bool {
	r.mu.Lock()
	if f.ready || f.denied || f.submitting || !time.Now().Before(f.expires) {
		r.mu.Unlock()
		http.Error(w, "challenge unavailable", 403)
		return false
	}
	if r.RecoveryRefusalSink == nil || len(account.Key) != ed25519.PrivateKeySize ||
		f.request.Session == nil || f.request.Owner == "" || f.request.Owner != account.Subject {
		r.mu.Unlock()
		http.Error(w, "recovery refusal unavailable", 503)
		return false
	}
	session := f.request.Session
	if f.refusal == nil {
		vote := wallet.RecoveryRefusal{Subject: account.Subject, Wallet: session.Wallet,
			Session: session.ID, Fingerprint: f.fingerprint, Epoch: session.Epoch, Vote: uuid.NewString(), IssuedAt: time.Now().Unix()}
		f.refusal = &wallet.SignedRecoveryRefusal{Decision: vote, Signature: ed25519.Sign(account.Key, vote.Message())}
	}
	signed := *f.refusal
	f.submitting = true
	r.mu.Unlock()

	err := r.RecoveryRefusalSink(ctx, signed)
	r.mu.Lock()
	f.submitting = false
	f.denied = err == nil
	r.mu.Unlock()
	if err != nil {
		http.Error(w, "recovery refusal could not be recorded; retry the same confirmation", 503)
		return false
	}
	return true
}

func (r *Realm) confirmSignRefusal(w http.ResponseWriter, ctx context.Context, f *flow, account Account) bool {
	r.mu.Lock()
	if f.ready || f.resolved || f.submitting || !time.Now().Before(f.expires) {
		r.mu.Unlock()
		http.Error(w, "challenge unavailable", 403)
		return false
	}
	if f.denied {
		r.mu.Unlock()
		return true
	}
	owner := f.request.Owner
	if owner == "" {
		owner = account.Subject
	}
	if r.SignRefusalSink == nil || len(account.Key) != ed25519.PrivateKeySize ||
		f.request.Session == nil || !canonicalRequest(owner) || owner != account.Subject {
		r.mu.Unlock()
		http.Error(w, "sign refusal unavailable", 503)
		return false
	}
	session := f.request.Session
	vote := wallet.SignRefusal{Subject: owner, Wallet: session.Wallet,
		Session: session.ID, Fingerprint: f.fingerprint, Epoch: session.Epoch}
	signed := wallet.SignedSignRefusal{Decision: vote, Signature: ed25519.Sign(account.Key, vote.Message())}
	f.submitting = true
	f.signRefusalStarted = true
	r.mu.Unlock()

	err := r.SignRefusalSink(ctx, signed)
	r.mu.Lock()
	f.submitting = false
	f.denied = err == nil
	f.resolved = errors.Is(err, wallet.ErrConflict)
	r.mu.Unlock()
	if errors.Is(err, wallet.ErrConflict) {
		http.Error(w, "The request changed. Return to the wallet and check its current status.", http.StatusConflict)
		return false
	}
	if err != nil {
		http.Error(w, "sign refusal unavailable; retry or check the wallet request", 503)
		return false
	}
	return true
}
