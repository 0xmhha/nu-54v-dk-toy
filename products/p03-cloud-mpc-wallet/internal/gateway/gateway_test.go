package gateway

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p03-cloud-mpc-wallet/internal/ceremony"
	"github.com/0xmhha/nu-54v-dk-toy/products/p03-cloud-mpc-wallet/internal/wallet"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/sha3"
)

func TestIdentityAndIndependentApprovalDeviceFlows(t *testing.T) {
	public, identity, _ := ed25519.GenerateKey(rand.Reader)
	approvalPublic, approval, _ := ed25519.GenerateKey(rand.Reader)
	secret := token()
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	realm := &Realm{Role: "identity", Origin: "https://identity.test", Subject: uuid.NewString(), Credential: uuid.NewString(),
		Username: "test-owner", PasswordHash: string(hash), Key: identity}
	login := realm.Handler()
	call := func(h http.Handler, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		return r
	}
	verifier := token()
	digest := sha256.Sum256([]byte(verifier))
	start := func(h http.Handler, request any) string {
		t.Helper()
		r := call(h, "/p03/device/start", map[string]any{"request": request, "codeChallenge": encoding.EncodeToString(digest[:]), "codeChallengeMethod": "S256"})
		var result struct {
			Code string `json:"deviceCode"`
		}
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &result) != nil || result.Code == "" {
			t.Fatalf("challenge start %d", r.Code)
		}
		return result.Code
	}
	poll := func(h http.Handler, code, verifier string, status int) map[string]string {
		t.Helper()
		r := call(h, "/p03/device/poll", map[string]string{"deviceCode": code, "codeVerifier": verifier})
		var output map[string]string
		if r.Code != status || status == 200 && json.Unmarshal(r.Body.Bytes(), &output) != nil {
			t.Fatalf("poll returned %d", r.Code)
		}
		return output
	}
	confirm := func(h http.Handler, code, origin, credential string, status int, decisions ...string) {
		t.Helper()
		decision := "allow"
		if len(decisions) != 0 {
			decision = decisions[0]
		}
		form := url.Values{"user": {"test-owner"}, "password": {credential}, "code": {code}, "decision": {decision}}
		req := httptest.NewRequest("POST", "/p03/device/verify", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		if r.Code != status {
			t.Fatalf("confirm returned %d", r.Code)
		}
	}
	code := start(login, map[string]string{"action": "login", "audience": wallet.Audience})
	page := httptest.NewRecorder()
	login.ServeHTTP(page, httptest.NewRequest("GET", "/p03/device/verify?code="+code, nil))
	if page.Code != http.StatusOK || page.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("verification form must preserve same-origin browser POST without cross-origin referrers")
	}
	html := page.Body.String()
	_, style, hasStyle := strings.Cut(html, "<style>")
	css, _, closesStyle := strings.Cut(style, "</style>")
	sum := sha256.Sum256([]byte(css))
	styleSource := "style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if !hasStyle || !closesStyle || !strings.Contains(page.Header().Get("Content-Security-Policy"), styleSource) ||
		!strings.Contains(html, `<meta name="viewport" content="width=device-width, initial-scale=1">`) {
		t.Fatal("mobile verification stylesheet must match the authorized content hash")
	}
	confirm(login, code, "null", secret, 403)
	poll(login, code, token(), 403)
	if poll(login, code, verifier, 200)["state"] != "pending" {
		t.Fatal("unconfirmed login returned token")
	}
	confirm(login, code, "https://approval.test", secret, 403)
	confirm(login, code, realm.Origin, token(), 403)
	confirm(login, code, realm.Origin, secret, 200)
	creds := poll(login, code, verifier, 200)
	time.Sleep(1100 * time.Millisecond)
	again := poll(login, code, verifier, 200)
	if again["token"] != creds["token"] || again["enrollmentToken"] != creds["enrollmentToken"] {
		t.Fatal("retry minted a new identity grant")
	}
	realm.mu.Lock()
	realm.flows[code].expires = time.Now().Add(-time.Second)
	realm.mu.Unlock()
	poll(login, code, verifier, 403)

	v := wallet.IdentityVerifier{Issuer: realm.Origin, Key: public}
	if _, err := v.Verify(creds["token"], "wallet", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(creds["enrollmentToken"], "wallet:enroll", time.Now()); err != nil {
		t.Fatal(err)
	}
	consentSecret := token()
	consentHash, _ := bcrypt.GenerateFromPassword([]byte(consentSecret), bcrypt.MinCost)
	consent := &Realm{Role: "approval", Origin: "https://approve.test", Username: "test-owner", PasswordHash: string(consentHash), Key: approval}
	h := consent.Handler()
	session := ceremony.Session{ID: uuid.NewString(), Wallet: uuid.NewString(), Kind: ceremony.DKG, Epoch: 1,
		Expires: time.Now().Add(time.Minute).Unix(),
		Peers:   []ceremony.Peer{{ID: "a1", Role: ceremony.A, Epoch: 1}, {ID: "b1", Role: ceremony.B, Epoch: 1}, {ID: "c1", Role: ceremony.C, Epoch: 1}}}
	fingerprint, err := session.Fingerprint(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	code = start(h, map[string]any{"action": "dkg", "session": session, "fingerprint": fingerprint})
	confirm(h, code, consent.Origin, secret, 403)
	confirm(h, code, consent.Origin, consentSecret, 200)
	proof, err := json.Marshal(poll(h, code, verifier, 200))
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Proof []byte }
	if json.Unmarshal(proof, &out) != nil || !ed25519.Verify(approvalPublic, ceremony.ApprovalMessage(ceremony.DKG, fingerprint), out.Proof) {
		t.Fatal("independent approval did not bind session")
	}
	owner := uuid.NewString()
	otherOwner := uuid.NewString()
	multi := (&Realm{Role: "approval", Origin: "https://shared-approval.test", Accounts: []Account{
		{Subject: owner, Username: "test-owner", PasswordHash: string(consentHash), Key: approval},
		{Subject: otherOwner, Username: "another-owner", PasswordHash: string(hash), Key: identity},
	}}).Handler()
	target := map[string]any{"action": "dkg", "session": session, "fingerprint": fingerprint, "owner": otherOwner}
	crossCode := start(multi, target)
	confirm(multi, crossCode, "https://shared-approval.test", consentSecret, 403)
	if poll(multi, crossCode, verifier, 200)["state"] != "pending" {
		t.Fatal("wrong browser owner obtained a proof")
	}
	target["owner"] = owner
	ownCode := start(multi, target)
	confirm(multi, ownCode, "https://shared-approval.test", consentSecret, 200)
	if poll(multi, ownCode, verifier, 200)["proof"] == "" {
		t.Fatal("bound browser owner lost approval")
	}

	session.Kind, session.Epoch = ceremony.Refresh, 2
	session.KeySession = uuid.NewString()
	session.Peers = []ceremony.Peer{
		{ID: "b1", Role: ceremony.B, Epoch: 1}, {ID: "c1", Role: ceremony.C, Epoch: 1},
		{ID: "a2", Role: ceremony.A, Epoch: 2}, {ID: "b2", Role: ceremony.B, Epoch: 2}, {ID: "c2", Role: ceremony.C, Epoch: 2},
	}
	fingerprint, err = session.Fingerprint(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var proofs []wallet.SignedRecoveryRefusal
	recovery := &Realm{Role: "recovery", Origin: "https://recovery.test", Accounts: []Account{
		{Subject: owner, Username: "test-owner", PasswordHash: string(consentHash), Key: approval},
	}, RecoveryRefusalSink: func(_ context.Context, proof wallet.SignedRecoveryRefusal) error {
		proofs = append(proofs, proof)
		if len(proofs) == 1 {
			return errors.New("synthetic ambiguous response")
		}
		return nil
	}}
	h = recovery.Handler()
	code = start(h, map[string]any{"action": "refresh", "session": session, "fingerprint": fingerprint, "owner": owner})
	confirm(h, code, recovery.Origin, consentSecret, 503, "deny")
	confirm(h, code, recovery.Origin, consentSecret, 403)
	confirm(h, code, recovery.Origin, consentSecret, 200, "deny")
	if len(proofs) != 2 || proofs[0].Decision != proofs[1].Decision || !bytes.Equal(proofs[0].Signature, proofs[1].Signature) ||
		proofs[0].Decision.Subject != owner || proofs[0].Decision.Fingerprint != fingerprint ||
		!ed25519.Verify(approvalPublic, proofs[0].Decision.Message(), proofs[0].Signature) {
		t.Fatal("a refused operation did not retry with the exact signed decision")
	}

	transfer := wallet.Transfer{Profile: wallet.TestProfile, Chain: wallet.TestChain, To: "0x1234567890123456789012345678901234567890",
		ValueWei: "1000", Nonce: "0", MaxFeeWei: "1000000000", PriorityFeeWei: "1000000"}
	unsigned, _ := hex.DecodeString("02eb83aa36a780830f4240843b9aca008252089412345678901234567890123456789012345678908203e880c0")
	session.Kind, session.Epoch, session.ID, session.KeySession = ceremony.Sign, 1, uuid.NewString(), uuid.NewString()
	session.Peers = []ceremony.Peer{{ID: "a1", Role: ceremony.A, Epoch: 1}, {ID: "b1", Role: ceremony.B, Epoch: 1}}
	hasher := sha3.NewLegacyKeccak256()
	hasher.Write(unsigned)
	hasher.Sum(session.Digest[:0])
	rawTransfer, _ := json.Marshal(transfer)
	session.Intent = sha256.Sum256(append([]byte("nu54/p03/transfer/v1\x00"), rawTransfer...))
	fingerprint, err = session.Fingerprint(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var denied []wallet.SignedSignRefusal
	signing := &Realm{Role: "approval", Origin: "https://approve.test", Accounts: []Account{
		{Subject: owner, Username: "test-owner", PasswordHash: string(consentHash), Key: approval},
	}, SignRefusalSink: func(_ context.Context, proof wallet.SignedSignRefusal) error {
		denied = append(denied, proof)
		switch len(denied) {
		case 1:
			return errors.New("synthetic missing response")
		case 3:
			return wallet.ErrConflict
		default:
			return nil
		}
	}}
	h = signing.Handler()
	action := map[string]any{"action": "sign", "session": session, "fingerprint": fingerprint, "owner": owner, "transfer": transfer}
	code = start(h, action)
	display := httptest.NewRecorder()
	h.ServeHTTP(display, httptest.NewRequest("GET", "/p03/device/verify?code="+code, nil))
	for _, detail := range []string{"Participants · A · B", "Expires ", session.Wallet, transfer.To} {
		if !strings.Contains(display.Body.String(), detail) {
			t.Fatalf("independent review omitted %q", detail)
		}
	}
	confirm(h, code, signing.Origin, secret, 403, "deny")
	if len(denied) != 0 {
		t.Fatal("unverified login emitted a sign refusal")
	}
	confirm(h, code, signing.Origin, consentSecret, 503, "deny")
	if poll(h, code, verifier, 200)["state"] != "pending" {
		t.Fatal("uncertain refusal marked as successful")
	}
	confirm(h, code, signing.Origin, consentSecret, 403, "allow")
	confirm(h, code, signing.Origin, consentSecret, 200, "deny")
	confirm(h, code, signing.Origin, consentSecret, 200, "deny")
	if len(denied) != 2 || denied[0].Decision != denied[1].Decision || !bytes.Equal(denied[0].Signature, denied[1].Signature) ||
		denied[0].Decision.Subject != owner || denied[0].Decision.Fingerprint != fingerprint ||
		!ed25519.Verify(approvalPublic, denied[0].Decision.Message(), denied[0].Signature) ||
		ed25519.Verify(approvalPublic, ceremony.ApprovalMessage(ceremony.Sign, fingerprint), denied[0].Signature) {
		t.Fatal("sign refusal proof was unbound, non-idempotent, or usable as an approval")
	}
	if outcome := poll(h, code, verifier, 200); outcome["state"] != "denied" || outcome["proof"] != "" {
		t.Fatal("committed sign refusal did not terminate the browser flow")
	}
	code = start(h, action)
	confirm(h, code, signing.Origin, consentSecret, 409, "deny")
	if outcome := poll(h, code, verifier, 200); outcome["state"] != "resolved" || outcome["proof"] != "" {
		t.Fatal("sign refusal conflict was misreported as a committed refusal")
	}
}

func TestStartPerIPActiveFlowCapAndRateLimit(t *testing.T) {
	_, identity, _ := ed25519.GenerateKey(rand.Reader)
	secret := token()
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	var clockMu sync.Mutex
	now := time.Unix(1_750_000_000, 0)
	realm := &Realm{
		Role:         "identity",
		Origin:       "https://identity.test",
		Subject:      uuid.NewString(),
		Credential:   uuid.NewString(),
		Username:     "test-owner",
		PasswordHash: string(hash),
		Key:          identity,
		Now: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return now
		},
	}
	h := realm.Handler()

	verifier := token()
	digest := sha256.Sum256([]byte(verifier))
	payload, _ := json.Marshal(map[string]any{
		"request":             map[string]string{"action": "login", "audience": wallet.Audience},
		"codeChallenge":       encoding.EncodeToString(digest[:]),
		"codeChallengeMethod": "S256",
	})

	startFrom := func(remoteAddr, spoofXFF string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/p03/device/start", bytes.NewReader(payload))
		req.RemoteAddr = remoteAddr
		if spoofXFF != "" {
			req.Header.Set("X-Forwarded-For", spoofXFF)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// 1. Abusive IP can open at most maxActiveFlowsPerIP (8) active flows; 9th is capped with 429.
	for i := 0; i < maxActiveFlowsPerIP; i++ {
		if code := startFrom("198.51.100.10:1234", ""); code != http.StatusOK {
			t.Fatalf("abusive IP flow %d returned %d, want 200", i+1, code)
		}
	}
	if code := startFrom("198.51.100.10:5678", ""); code != http.StatusTooManyRequests {
		t.Fatalf("9th flow from abusive IP returned %d, want 429", code)
	}
	// Spoofing X-Forwarded-For MUST NOT bypass per-IP quota when TrustForwardedFor is false.
	if code := startFrom("198.51.100.10:9999", "203.0.113.77"); code != http.StatusTooManyRequests {
		t.Fatalf("spoofed XFF from abusive IP returned %d, want 429", code)
	}

	// 2. Second legitimate IP still succeeds cleanly (global 128-slot pool is not exhausted).
	if code := startFrom("203.0.113.50:4321", ""); code != http.StatusOK {
		t.Fatalf("legitimate IP returned %d, want 200", code)
	}

	// 3. Sliding-window rate limit (15/min) triggers even with rejected requests (400s) and resets after 1m.
	badStart := func(remoteAddr string) int {
		req := httptest.NewRequest(http.MethodPost, "/p03/device/start", strings.NewReader(`{}`))
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < maxStartPerIPPerMin; i++ {
		if code := badStart("198.51.100.30:1111"); code != http.StatusBadRequest {
			t.Fatalf("bad start %d returned %d, want 400", i+1, code)
		}
	}
	if code := badStart("198.51.100.30:1111"); code != http.StatusTooManyRequests {
		t.Fatalf("16th start within 1m returned %d, want 429", code)
	}
	clockMu.Lock()
	now = now.Add(rateLimitWindow + time.Second)
	clockMu.Unlock()
	if code := badStart("198.51.100.30:1111"); code != http.StatusBadRequest {
		t.Fatalf("start after 1m rate window reset returned %d, want 400", code)
	}
}

func TestCrossFlowAccountLockout(t *testing.T) {
	_, keyA, _ := ed25519.GenerateKey(rand.Reader)
	_, keyB, _ := ed25519.GenerateKey(rand.Reader)
	secretA := token()
	secretB := token()
	hashA, _ := bcrypt.GenerateFromPassword([]byte(secretA), bcrypt.MinCost)
	hashB, _ := bcrypt.GenerateFromPassword([]byte(secretB), bcrypt.MinCost)

	ownerA := uuid.NewString()
	ownerB := uuid.NewString()

	var clockMu sync.Mutex
	now := time.Unix(1_750_000_000, 0)
	realm := &Realm{
		Role:   "approval",
		Origin: "https://approve.test",
		Accounts: []Account{
			{Subject: ownerA, Username: "alice", PasswordHash: string(hashA), Key: keyA},
			{Subject: ownerB, Username: "bob", PasswordHash: string(hashB), Key: keyB},
		},
		Now: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return now
		},
	}
	h := realm.Handler()

	verifier := token()
	digest := sha256.Sum256([]byte(verifier))
	startFlow := func(owner, ip string) string {
		t.Helper()
		session := ceremony.Session{
			ID:      uuid.NewString(),
			Wallet:  uuid.NewString(),
			Kind:    ceremony.DKG,
			Epoch:   1,
			Expires: now.Add(4 * time.Minute).Unix(),
			Peers:   []ceremony.Peer{{ID: "a1", Role: ceremony.A, Epoch: 1}, {ID: "b1", Role: ceremony.B, Epoch: 1}, {ID: "c1", Role: ceremony.C, Epoch: 1}},
		}
		fp, err := session.Fingerprint(now)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]any{
			"request":             map[string]any{"action": "dkg", "session": session, "fingerprint": fp, "owner": owner},
			"codeChallenge":       encoding.EncodeToString(digest[:]),
			"codeChallengeMethod": "S256",
		})
		req := httptest.NewRequest(http.MethodPost, "/p03/device/start", bytes.NewReader(raw))
		req.RemoteAddr = ip
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("startFlow(%s) returned %d: %s", owner, rec.Code, rec.Body.String())
		}
		var out struct {
			Code string `json:"deviceCode"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Code
	}
	confirmFlow := func(code, user, password, ip string) int {
		t.Helper()
		form := url.Values{"user": {user}, "password": {password}, "code": {code}, "decision": {"allow"}}
		req := httptest.NewRequest(http.MethodPost, "/p03/device/verify", strings.NewReader(form.Encode()))
		req.RemoteAddr = ip
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", realm.Origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// 5 wrong passwords across 5 fresh deviceCode flows (even from rotating IPs) lock ownerA.
	for i := 0; i < accountLockoutThreshold; i++ {
		ip := "198.51.100." + string(rune('1'+i)) + ":1000"
		code := startFlow(ownerA, ip)
		if status := confirmFlow(code, "alice", "wrong-password", ip); status != http.StatusForbidden {
			t.Fatalf("failed attempt %d returned %d, want 403", i+1, status)
		}
	}

	// 6th fresh flow for ownerA with the CORRECT password MUST be locked out with 429!
	lockedCode := startFlow(ownerA, "203.0.113.9:1000")
	if status := confirmFlow(lockedCode, "alice", secretA, "203.0.113.9:1000"); status != http.StatusTooManyRequests {
		t.Fatalf("6th flow for locked ownerA returned %d, want 429", status)
	}

	// Unrelated account ownerB is NOT locked out and succeeds with 200.
	bobCode := startFlow(ownerB, "203.0.113.10:1000")
	if status := confirmFlow(bobCode, "bob", secretB, "203.0.113.10:1000"); status != http.StatusOK {
		t.Fatalf("unrelated ownerB returned %d, want 200", status)
	}

	// After lockout cooldown expires, ownerA can authenticate again cleanly.
	clockMu.Lock()
	now = now.Add(accountLockoutCooldown + time.Second)
	clockMu.Unlock()
	recoveredCode := startFlow(ownerA, "203.0.113.11:1000")
	if status := confirmFlow(recoveredCode, "alice", secretA, "203.0.113.11:1000"); status != http.StatusOK {
		t.Fatalf("ownerA after cooldown returned %d, want 200", status)
	}
}

func TestGatewayConcurrentRateAndLockoutRace(t *testing.T) {
	_, identity, _ := ed25519.GenerateKey(rand.Reader)
	secret := token()
	hash, _ := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.MinCost)
	realm := &Realm{
		Role:         "identity",
		Origin:       "https://identity.test",
		Subject:      uuid.NewString(),
		Credential:   uuid.NewString(),
		Username:     "test-owner",
		PasswordHash: string(hash),
		Key:          identity,
	}
	h := realm.Handler()

	verifier := token()
	digest := sha256.Sum256([]byte(verifier))
	payload, _ := json.Marshal(map[string]any{
		"request":             map[string]string{"action": "login", "audience": wallet.Audience},
		"codeChallenge":       encoding.EncodeToString(digest[:]),
		"codeChallengeMethod": "S256",
	})

	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ip := "198.51.100.1:1000"
			if idx%2 == 1 {
				ip = "203.0.113.2:2000"
			}
			req := httptest.NewRequest(http.MethodPost, "/p03/device/start", bytes.NewReader(payload))
			req.RemoteAddr = ip
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK && rec.Code != http.StatusTooManyRequests {
				t.Errorf("unexpected concurrent start status %d", rec.Code)
			}
			var out struct {
				Code string `json:"deviceCode"`
			}
			if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &out) == nil && out.Code != "" {
				form := url.Values{"user": {"test-owner"}, "password": {"bad"}, "code": {out.Code}, "decision": {"allow"}}
				cReq := httptest.NewRequest(http.MethodPost, "/p03/device/verify", strings.NewReader(form.Encode()))
				cReq.RemoteAddr = ip
				cReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				cReq.Header.Set("Origin", realm.Origin)
				cRec := httptest.NewRecorder()
				h.ServeHTTP(cRec, cReq)
			}
		}(g)
	}
	wg.Wait()
}
