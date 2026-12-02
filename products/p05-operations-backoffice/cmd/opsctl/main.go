// Command opsctl is the P05 operations CLI ([N20]). Each command group maps to
// a future opsd API resource. Commands are implemented per WBS2-P05-01..04.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/deploymentconfig"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/networklist"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/ble"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/core"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/core/ops"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/pkg/deployment"
)

// commands lists the groups and the WBS task that implements them; "done" marks the
// commands that run now.
var commands = map[string]string{
	"merchant":           "register (done) | revoke (done) | payout-change (done) | payout-cancel (done)   (WBS2-P05-01, P05-04)",
	"attestation":        "issue (done)                                              (WBS2-P05-01)",
	"anchor":             "sign (done)   (TimeAnchor for the development setup)     (WBS2-P05-02)",
	"order":              "sign (done)   (test merchant)                             (WBS2-P05-01)",
	"rental":             "deposit (done) | provision (done) | re-anchor (done) | return (done)   (WBS2-P05-02, P05-03)",
	"token":              "mint (done)   (test token, token-owner key)                (development setup)",
	"withdraw":           "request | cancel | execute                                (WBS2-P05-03)",
	"refusal":            "host (done)   (UNSUPPORTED_TYPE and MERCHANT_FORGED demos)   (WBS2-P05-04)",
	"network-list":       "sign (done)   (addresses the phone app reads each chain from)",
	"deployment-config":  "sign (done)   (order payment contract config the phone app reads)",
	"deployment-profile": "sign (done)   (Ed25519 approval signatures for P07/P05 deployment profiles)",
	"key":                "handover   (test merchant key to kiosk secretRef)         (WBS2-P05-01)",
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: opsctl <group> <command> [flags]   (opsctl <group> <command> -h for flags)")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(os.Stderr, "  %-12s %s\n", n, commands[n])
	}
}

func main() {
	if len(os.Args) < 3 || commands[os.Args[1]] == "" {
		usage()
		os.Exit(2)
	}
	run := map[string]func([]string) error{
		"merchant register":       merchantRegister,
		"merchant revoke":         merchantRevoke,
		"merchant payout-change":  merchantPayoutChange,
		"merchant payout-cancel":  merchantPayoutCancel,
		"attestation issue":       attestationIssue,
		"anchor sign":             anchorSign,
		"order sign":              orderSign,
		"rental deposit":          rentalDeposit,
		"rental provision":        rentalProvision,
		"rental re-anchor":        rentalReanchor,
		"rental return":           rentalReturn,
		"refusal host":            refusalHost,
		"token mint":              tokenMint,
		"network-list sign":       networkListSign,
		"deployment-config sign":  deploymentConfigSign,
		"deployment-profile sign": deploymentProfileSign,
	}[os.Args[1]+" "+os.Args[2]]
	if run == nil {
		fmt.Fprintf(os.Stderr, "opsctl %s %s: not implemented yet (%s)\n", os.Args[1], os.Args[2], strings.TrimSpace(commands[os.Args[1]]))
		os.Exit(1)
	}
	if err := run(os.Args[3:]); err != nil {
		fmt.Fprintf(os.Stderr, "opsctl %s %s: %v\n", os.Args[1], os.Args[2], err)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------- shared flags

type env struct {
	repo, rpc, deployment, keystores, read string
	dep                                    core.Deployment
}

func commonFlags(fs *flag.FlagSet) *env {
	e := &env{}
	home, _ := os.UserHomeDir()
	fs.StringVar(&e.repo, "repo", findRepo(), "repository root (register and deployment files)")
	fs.StringVar(&e.rpc, "rpc", "https://api.test.stablenet.network/", "RPC endpoint")
	fs.StringVar(&e.deployment, "deployment", "", "deployment record (default <repo>/products/p06-stablenet-contracts/deployments/8283.json)")
	fs.StringVar(&e.keystores, "keystores", filepath.Join(home, ".nu54", "keystores"), "directory of nu54-<role> keystores")
	fs.StringVar(&e.read, "read", "finalized", "block for reads and the anchor time: finalized, or latest (local sandbox only)")
	return e
}

func (e *env) load() error {
	if e.deployment == "" {
		e.deployment = filepath.Join(e.repo, "products/p06-stablenet-contracts/deployments/8283.json")
	}
	if e.read != "finalized" && e.read != "latest" {
		return errors.New("--read must be finalized or latest")
	}
	if err := checkRoles(filepath.Join(filepath.Dir(e.keystores), "testnet-accounts.env")); err != nil {
		return err
	}
	var err error
	e.dep, err = core.LoadDeployment(e.deployment)
	return err
}

// checkRoles stops when two role keys share an address (P05 design 1). The public role
// addresses come from the account list script/testnet-accounts.sh writes.
func checkRoles(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil // no role accounts on this machine yet; each command still needs its keystore
	}
	if err != nil {
		return err
	}
	roles := map[string]common.Address{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.HasPrefix(k, "NU54_ADDR_") && common.IsHexAddress(v) {
			roles[k] = common.HexToAddress(v)
		}
	}
	return core.DistinctRoles(roles)
}

func (e *env) dial(ctx context.Context) (*core.Chain, error) {
	c, err := core.Dial(ctx, e.rpc, e.dep)
	if err == nil && e.read == "latest" {
		c.ReadLatest()
	}
	return c, err
}

// roleKey opens nu54-<role> with its password from the Keychain (secretRef keychain:nu54-<role>).
func (e *env) roleKey(role string) (*ecdsa.PrivateKey, error) {
	return core.LoadKey(filepath.Join(e.keystores, "nu54-"+role), "keychain:nu54-"+role)
}

func findRepo() string {
	dir, _ := os.Getwd()
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.work")); err == nil {
			return d
		}
	}
	return dir
}

func address(s, name string) (common.Address, error) {
	if !common.IsHexAddress(s) {
		return common.Address{}, fmt.Errorf("--%s: not an address", name)
	}
	return common.HexToAddress(s), nil
}

// emit prints the JSON result and appends it to evidence/p05/<date>-<command>.log (git-ignored).
func emit(e *env, command string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	dir := filepath.Join(e.repo, "evidence", "p05")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, time.Now().UTC().Format("2006-01-02")+"-"+command+".log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339), b)
	return err
}

// ---------------------------------------------------------------- commands

func merchantRegister(args []string) error {
	fs := flag.NewFlagSet("merchant register", flag.ExitOnError)
	e := commonFlags(fs)
	merchant := fs.String("merchant", "", "merchant signing address (the kiosk's merchant key)")
	payout := fs.String("payout", "", "payout address")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	m, err := address(*merchant, "merchant")
	if err != nil {
		return err
	}
	p, err := address(*payout, "payout")
	if err != nil {
		return err
	}
	admin, err := e.roleKey("registry-admin")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	tx, err := chain.RegisterMerchant(ctx, admin, m, p)
	if err != nil {
		return err
	}
	result := map[string]any{"merchant": m, "payout": p, "registry": e.dep.Registry, "tx": nil}
	if tx != (common.Hash{}) {
		result["tx"] = tx
	}
	return emit(e, "merchant-register", result)
}

// merchantCommand runs one registry-admin call for a merchant and reports its state after.
func merchantCommand(name string, args []string, extra func(fs *flag.FlagSet) *string,
	call func(ctx context.Context, chain *core.Chain, admin *ecdsa.PrivateKey, merchant common.Address, value string) (common.Hash, error)) error {
	fs := flag.NewFlagSet("merchant "+name, flag.ExitOnError)
	e := commonFlags(fs)
	merchant := fs.String("merchant", "", "merchant signing address")
	var value *string
	if extra != nil {
		value = extra(fs)
	}
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	m, err := address(*merchant, "merchant")
	if err != nil {
		return err
	}
	admin, err := e.roleKey("registry-admin")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	v := ""
	if value != nil {
		v = *value
	}
	tx, err := call(ctx, chain, admin, m, v)
	if err != nil {
		return err
	}
	active, payout, err := chain.MerchantStatus(m)
	if err != nil {
		return err
	}
	pending, effectiveAt, err := chain.PendingPayoutOf(m)
	if err != nil {
		return err
	}
	result := map[string]any{"merchant": m, "active": active, "payout": payout, "tx": nil}
	if tx != (common.Hash{}) {
		result["tx"] = tx
	}
	if effectiveAt != 0 {
		result["pendingPayout"], result["effectiveAt"] = pending, effectiveAt
	}
	return emit(e, "merchant-"+name, result)
}

// merchantRevoke stops a merchant at once; its orders settle no more (MERCHANT_REVOKED). The
// design has no way back, so the refusal demonstration uses a merchant of its own.
func merchantRevoke(args []string) error {
	return merchantCommand("revoke", args, nil, func(ctx context.Context, c *core.Chain, admin *ecdsa.PrivateKey, m common.Address, _ string) (common.Hash, error) {
		return c.RevokeMerchant(ctx, admin, m)
	})
}

// merchantPayoutChange queues a payout change; it takes effect after payoutChangeDelay (86400 s
// on the testnet) unless the merchant or the admin cancels it first.
func merchantPayoutChange(args []string) error {
	payout := func(fs *flag.FlagSet) *string { return fs.String("payout", "", "new payout address") }
	return merchantCommand("payout-change", args, payout, func(ctx context.Context, c *core.Chain, admin *ecdsa.PrivateKey, m common.Address, v string) (common.Hash, error) {
		p, err := address(v, "payout")
		if err != nil {
			return common.Hash{}, err
		}
		return c.RequestPayoutChange(ctx, admin, m, p)
	})
}

// merchantPayoutCancel drops a queued payout change with the registry admin key. The merchant
// can do the same with its own key (cancelPayoutChange), which is its veto.
func merchantPayoutCancel(args []string) error {
	return merchantCommand("payout-cancel", args, nil, func(ctx context.Context, c *core.Chain, admin *ecdsa.PrivateKey, m common.Address, _ string) (common.Hash, error) {
		return c.CancelPayoutChange(ctx, admin, m)
	})
}

func attestationIssue(args []string) error {
	fs := flag.NewFlagSet("attestation issue", flag.ExitOnError)
	e := commonFlags(fs)
	merchant := fs.String("merchant", "", "merchant signing address")
	payout := fs.String("payout", "", "payout address (must equal the registry payout)")
	name := fs.String("name", "", "merchant name shown on the phone app")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	m, err := address(*merchant, "merchant")
	if err != nil {
		return err
	}
	p, err := address(*payout, "payout")
	if err != nil {
		return err
	}
	if *name == "" {
		return errors.New("--name is required")
	}
	validity, err := core.RegisterParameter(e.repo, "attestationValidity")
	if err != nil {
		return err
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	now, err := chain.FinalizedTime(ctx)
	if err != nil {
		return err
	}
	a, err := ops.IssueAttestation(chain, e.dep.Domain(), operator, m, p, *name, now, validity)
	if err != nil {
		return err
	}
	return emit(e, "attestation-issue", a)
}

func anchorSign(args []string) error {
	fs := flag.NewFlagSet("anchor sign", flag.ExitOnError)
	e := commonFlags(fs)
	device := fs.String("device", "", "device address (from the keygen ack)")
	last := fs.Uint64("last-anchor", 0, "lastAnchor the device reported; the new timestamp must be later")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	d, err := address(*device, "device")
	if err != nil {
		return err
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	ts, err := chain.FinalizedTime(ctx) // finalized block time, not the host clock (P05-FR-06)
	if err != nil {
		return err
	}
	a, err := ops.SignTimeAnchor(e.dep.Domain(), operator, d, ts, *last)
	if err != nil {
		return err
	}
	return emit(e, "anchor-sign", a)
}

// networkListSign signs the network addresses that the phone app may use. It needs no chain: the app
// checks every server against the chain anchors built into it. The result is the file that
// P05_NETWORK_LIST_FILE names.
func networkListSign(args []string) error {
	fs := flag.NewFlagSet("network-list sign", flag.ExitOnError)
	e := commonFlags(fs)
	in := fs.String("in", "", "list to sign: {v, issuedAt, expiresAt, sequence, networks}")
	last := fs.Int64("last-sequence", 0, "sequence of the list published before; the new one must be higher")
	_ = fs.Parse(args)
	raw, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	list, err := networklist.Parse(raw)
	if err != nil {
		return err
	}
	if list.Sequence <= *last {
		return errors.New("the sequence must be higher than the last one")
	}
	payload, err := list.Payload()
	if err != nil {
		return err
	}
	if err := checkRoles(filepath.Join(filepath.Dir(e.keystores), "testnet-accounts.env")); err != nil {
		return err
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	digest := networklist.Digest(payload)
	signature, err := core.SignDigest(digest[:], operator)
	if err != nil {
		return err
	}
	envelope := networklist.Envelope{Payload: payload, Signature: hexutil.Encode(signature)}
	signed, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	if _, _, err := networklist.Read(signed, core.Address(operator), time.Now()); err != nil {
		return err
	}
	return emit(e, "network-list-sign", envelope)
}

type appOrderPaymentPin struct {
	Chain     int64                   `json:"chain"`
	ChainID   int64                   `json:"chainId"`
	Contract  string                  `json:"contract"`
	Asset     string                  `json:"asset"`
	Token     *deploymentconfig.Token `json:"token,omitempty"`
	RPC       string                  `json:"rpc,omitempty"`
	ABISha256 string                  `json:"abiSha256,omitempty"`
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".opsctl-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	committed = true
	return nil
}

func parseECDSAHexKey(text string) (*ecdsa.PrivateKey, error) {
	cleaned := strings.TrimPrefix(strings.TrimSpace(text), "0x")
	if len(cleaned) != 64 {
		return nil, errors.New("ECDSA key must be 32-byte hex")
	}
	return crypto.HexToECDSA(cleaned)
}

func loadECDSASigningKey(keySpec string, e *env) (*ecdsa.PrivateKey, error) {
	if keySpec == "" {
		if err := checkRoles(filepath.Join(filepath.Dir(e.keystores), "testnet-accounts.env")); err != nil {
			return nil, err
		}
		return e.roleKey("operator")
	}
	if raw, err := os.ReadFile(keySpec); err == nil {
		if key, hexErr := parseECDSAHexKey(string(raw)); hexErr == nil {
			return key, nil
		}
		if len(raw) == 32 {
			return crypto.ToECDSA(raw)
		}
		return nil, fmt.Errorf("invalid ECDSA private key file %s", keySpec)
	}
	return parseECDSAHexKey(keySpec)
}

func loadEd25519PrivateKey(path string) (ed25519.PrivateKey, error) {
	if path == "" {
		return nil, errors.New("--key is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("empty Ed25519 key file")
	}
	if block, rest := pem.Decode(raw); block != nil {
		if block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
			return nil, errors.New("invalid Ed25519 PEM private key")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse Ed25519 PKCS#8 key: %w", err)
		}
		key, ok := parsed.(ed25519.PrivateKey)
		if !ok || len(key) != ed25519.PrivateKeySize || bytes.Equal(key.Seed(), make([]byte, ed25519.SeedSize)) {
			return nil, errors.New("PEM key is not a valid Ed25519 private key")
		}
		return key, nil
	}
	trimmed := strings.TrimPrefix(strings.TrimSpace(string(raw)), "0x")
	if len(trimmed) == 2*ed25519.SeedSize || len(trimmed) == 2*ed25519.PrivateKeySize {
		if decoded, err := hex.DecodeString(trimmed); err == nil {
			return ed25519KeyFromBytes(decoded)
		}
	}
	return ed25519KeyFromBytes(raw)
}

func ed25519KeyFromBytes(data []byte) (ed25519.PrivateKey, error) {
	zeroSeed := make([]byte, ed25519.SeedSize)
	switch len(data) {
	case ed25519.SeedSize:
		if bytes.Equal(data, zeroSeed) {
			return nil, errors.New("zero Ed25519 seed is not allowed")
		}
		return ed25519.NewKeyFromSeed(data), nil
	case ed25519.PrivateKeySize:
		if bytes.Equal(data[:ed25519.SeedSize], zeroSeed) {
			return nil, errors.New("zero Ed25519 seed is not allowed")
		}
		derived := ed25519.NewKeyFromSeed(data[:ed25519.SeedSize])
		if !bytes.Equal(derived, data) {
			return nil, errors.New("Ed25519 private key seed and public half do not match")
		}
		return ed25519.PrivateKey(bytes.Clone(data)), nil
	default:
		return nil, errors.New("Ed25519 key must be PEM PKCS#8, 32-byte seed, or 64-byte private key")
	}
}

func defaultDeploymentABIHash(contractLabel string) string {
	if strings.HasPrefix(contractLabel, "SettlementV2") {
		return deploymentconfig.SettlementABIHash
	}
	return deploymentconfig.OrderEscrowABIHash
}

// deploymentConfigSign signs an order payment deployment configuration for the phone app.
// The output is the file that P05_DEPLOYMENT_CONFIG_FILE points to.
func deploymentConfigSign(args []string) error {
	fs := flag.NewFlagSet("deployment-config sign", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	e := commonFlags(fs)
	in := fs.String("in", "", "input JSON: app-order-payment.json (with --contract) or single deployment config JSON")
	contractName := fs.String("contract", "", "contract entry name inside app-order-payment.json (e.g. \"OrderEscrow tUSDC\")")
	last := fs.Int64("last-sequence", 0, "sequence published before; the new sequence must be strictly higher")
	sequence := fs.Int64("sequence", 0, "explicit sequence number (default: last-sequence + 1 when not set in input)")
	keySpec := fs.String("key", "", "operator ECDSA private key hex or path to key file (default: nu54-operator keystore)")
	issuedAt := fs.Int64("issued-at", 0, "issuedAt unix timestamp in seconds (default: now)")
	expiresAt := fs.Int64("expires-at", 0, "expiresAt unix timestamp in seconds (default: issuedAt + 90 days)")
	abiSha256 := fs.String("abi-sha256", "", "contract ABI SHA-256 hex (default: inferred from contract type)")
	outPath := fs.String("out", "", "optional output file path (written atomically; stdout + evidence log when omitted)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("--in is required")
	}
	if *last < 0 {
		return errors.New("--last-sequence must be >= 0")
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	if len(raw) > deploymentconfig.Limit {
		return errors.New("input file exceeds deployment config size limit")
	}

	var cfg deploymentconfig.Config
	if *contractName != "" {
		var pins map[string]appOrderPaymentPin
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&pins); err != nil || decoder.Decode(new(any)) != io.EOF {
			return errors.New("invalid app-order-payment input JSON")
		}
		pin, ok := pins[*contractName]
		if !ok {
			return fmt.Errorf("contract %q not found in %s", *contractName, *in)
		}
		if pin.Chain != 0 && pin.ChainID != 0 && pin.Chain != pin.ChainID {
			return errors.New("conflicting chain and chainId fields in input pin")
		}
		chainID := pin.ChainID
		if chainID == 0 {
			chainID = pin.Chain
		}
		issued := *issuedAt
		if issued == 0 {
			issued = time.Now().Unix()
		}
		expires := *expiresAt
		if expires == 0 {
			expires = issued + 90*24*3600
		}
		seq := *sequence
		if seq == 0 {
			seq = *last + 1
		}
		abiHash := *abiSha256
		if abiHash == "" {
			abiHash = pin.ABISha256
		}
		if abiHash == "" {
			abiHash = defaultDeploymentABIHash(*contractName)
		}
		cfg = deploymentconfig.Config{
			Version:   1,
			IssuedAt:  issued,
			ExpiresAt: expires,
			Sequence:  seq,
			ChainID:   chainID,
			Contract:  pin.Contract,
			Asset:     pin.Asset,
			Token:     pin.Token,
			RPC:       pin.RPC,
			ABISha256: abiHash,
		}
	} else {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cfg); err != nil || decoder.Decode(new(any)) != io.EOF {
			return errors.New("invalid deployment config input JSON")
		}
		if *issuedAt != 0 {
			cfg.IssuedAt = *issuedAt
		}
		if *expiresAt != 0 {
			cfg.ExpiresAt = *expiresAt
		}
		if *sequence != 0 {
			cfg.Sequence = *sequence
		}
		if *abiSha256 != "" {
			cfg.ABISha256 = *abiSha256
		}
	}

	if cfg.Sequence <= *last {
		return errors.New("the sequence must be higher than --last-sequence")
	}
	if !slices.Contains(deploymentconfig.DefaultAllowedABIHashes(), cfg.ABISha256) {
		return fmt.Errorf("unknown abiSha256 %q", cfg.ABISha256)
	}
	operator, err := loadECDSASigningKey(*keySpec, e)
	if err != nil {
		return err
	}
	envelope, err := deploymentconfig.Sign(cfg, operator)
	if err != nil {
		return err
	}
	signed, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	verifyAt := time.Now()
	if *issuedAt != 0 {
		verifyAt = time.Unix(cfg.IssuedAt, 0)
	}
	if _, _, err := deploymentconfig.Read(signed, core.Address(operator), verifyAt, *last); err != nil {
		return err
	}
	if *outPath != "" {
		formatted, err := json.MarshalIndent(envelope, "", "  ")
		if err != nil {
			return err
		}
		return writeFileAtomic(*outPath, append(formatted, '\n'))
	}
	return emit(e, "deployment-config-sign", envelope)
}

// deploymentProfileSign signs P07/P05 chainview deployment profiles with an Ed25519 approval key.
// Output is a JSON map of generationId -> Ed25519 signature hex, matching P07_CHAINVIEW_SIGNATURES
// and P05_SETTLEMENT_DEPLOYMENT_SIGNATURES.
func deploymentProfileSign(args []string) error {
	fs := flag.NewFlagSet("deployment-profile sign", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	e := commonFlags(fs)
	in := fs.String("in", "", "path to deployment-profiles.json")
	keyPath := fs.String("key", "", "path to Ed25519 approval private key file (PEM PKCS#8, hex seed/key, or raw 32/64 bytes)")
	outPath := fs.String("out", "", "optional output file path (written atomically; stdout + evidence log when omitted)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("--in is required")
	}
	file, err := os.Open(*in)
	if err != nil {
		return err
	}
	defer file.Close()
	const maxProfilesBytes = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(file, maxProfilesBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxProfilesBytes {
		return errors.New("deployment profiles file exceeds 1 MiB limit")
	}

	var profiles []deployment.Profile
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&profiles); err != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid deployment-profiles JSON")
	}
	if len(profiles) == 0 || len(profiles) > 128 {
		return errors.New("expected 1 to 128 deployment profiles")
	}

	privKey, err := loadEd25519PrivateKey(*keyPath)
	if err != nil {
		return err
	}
	pubKey, ok := privKey.Public().(ed25519.PublicKey)
	if !ok {
		return errors.New("failed to derive Ed25519 public key")
	}

	signatures := make(map[string]string, len(profiles))
	for _, profile := range profiles {
		if profile.StreamID == "" || profile.GenerationID == "" || profile.Version == 0 || profile.ChainID == 0 ||
			profile.Contract == (common.Address{}) || profile.Asset == (common.Address{}) ||
			profile.ABIHash == "" || profile.Manifest == "" || profile.CodeHash == (common.Hash{}) ||
			profile.StartHeight <= 0 || profile.StartHash == (common.Hash{}) {
			return fmt.Errorf("incomplete deployment profile for generation %q", profile.GenerationID)
		}
		if _, dup := signatures[profile.GenerationID]; dup {
			return fmt.Errorf("duplicate generationId %q", profile.GenerationID)
		}
		body, err := json.Marshal(profile)
		if err != nil {
			return err
		}
		msg := append([]byte("NU54-chainview-profile-v1\x00"), body...)
		sig := ed25519.Sign(privKey, msg)
		if !deployment.Verify(profile, pubKey, sig) {
			return fmt.Errorf("self-verification failed for generation %q", profile.GenerationID)
		}
		signatures[profile.GenerationID] = hex.EncodeToString(sig)
	}

	if *outPath != "" {
		formatted, err := json.MarshalIndent(signatures, "", "  ")
		if err != nil {
			return err
		}
		return writeFileAtomic(*outPath, append(formatted, '\n'))
	}
	return emit(e, "deployment-profile-sign", signatures)
}

func orderSign(args []string) error {
	fs := flag.NewFlagSet("order sign", flag.ExitOnError)
	e := commonFlags(fs)
	role := fs.String("merchant-role", "kiosk", "keystore role that holds the test merchant key")
	orderID := fs.String("order-id", "", "32-byte order id (0x-hex)")
	amount := fs.String("amount", "", "amount in token base units")
	payout := fs.String("payout", "", "payout address")
	expiry := fs.Uint64("expiry", 0, "expiry (unix seconds)")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	p, err := address(*payout, "payout")
	if err != nil {
		return err
	}
	amt, ok := new(big.Int).SetString(*amount, 10)
	id, idErr := hexutil.Decode(*orderID)
	if !ok || idErr != nil || len(id) != 32 || *expiry == 0 {
		return errors.New("--order-id (32 bytes), --amount and --expiry are required")
	}
	key, err := e.roleKey(*role)
	if err != nil {
		return err
	}
	o := ops.MerchantOrder{OrderID: common.BytesToHash(id), Token: e.dep.Token, Amount: amt, Payout: p, Expiry: *expiry}
	sig, err := ops.SignMerchantOrder(e.dep.Domain(), key, o)
	if err != nil {
		return err
	}
	return emit(e, "order-sign", map[string]any{"order": o, "merchant": core.Address(key), "merchantSignature": hexutil.Bytes(sig)})
}

func amountFlag(fs *flag.FlagSet) *string {
	return fs.String("amount", "", "amount in test token base units (6 decimals: 50000000 = 50)")
}

func parseAmount(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok || n.Sign() <= 0 {
		return nil, errors.New("--amount must be a positive integer of base units")
	}
	return n, nil
}

// rentalDeposit funds a device account (the depositFor step of rental provision, used alone
// for the development setup until the BLE setup session exists).
func rentalDeposit(args []string) error {
	fs := flag.NewFlagSet("rental deposit", flag.ExitOnError)
	e := commonFlags(fs)
	device := fs.String("device", "", "device address")
	withdraw := fs.String("withdraw", "", "renter's withdraw address (fixed on the first deposit)")
	amount := amountFlag(fs)
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	d, err := address(*device, "device")
	if err != nil {
		return err
	}
	w, err := address(*withdraw, "withdraw")
	if err != nil {
		return err
	}
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	tx, err := chain.Deposit(ctx, operator, d, amt, w)
	if err != nil {
		return err
	}
	return emit(e, "rental-deposit", map[string]any{"device": d, "amount": amt.String(), "withdraw": w, "tx": tx})
}

// openSetup finds the nearest device in setup reach over BLE and opens a setup session.
func openSetup(ctx context.Context, scan time.Duration) (*ble.Session, ble.Found, error) {
	return openSession(ctx, scan, "setup")
}

// openSession opens a session of the given mode with the nearest device over BLE.
func openSession(ctx context.Context, scan time.Duration, mode string) (*ble.Session, ble.Found, error) {
	fmt.Fprintln(os.Stderr, "scanning for the device...")
	found, err := ble.Scan(ctx, scan)
	if err != nil {
		return nil, found, err
	}
	fmt.Fprintf(os.Stderr, "connecting to %s (%s, RSSI %d)\n", found.Name, found.Address.String(), found.RSSI)
	link, err := ble.Connect(found)
	if err != nil {
		return nil, found, err
	}
	s, err := ble.Open(ctx, link, ble.Options{Mode: mode})
	if err != nil {
		_ = link.Close()
		return nil, found, err
	}
	return s, found, nil
}

// returnChain binds the operator key to the chain calls the return makes.
type returnChain struct {
	*core.Chain
	operator *ecdsa.PrivateKey
}

func (c returnChain) CloseAccount(ctx context.Context, device common.Address) (common.Hash, error) {
	return c.Chain.CloseAccount(ctx, c.operator, device)
}

// rentalReturn closes the device account, waits until AccountClosed is final and only then
// wipes the device with an operator-signed device.reset (P05-FR-07). Without the device at
// hand it stops after the close; run it again with the device to finish.
func rentalReturn(args []string) error {
	fs := flag.NewFlagSet("rental return", flag.ExitOnError)
	e := commonFlags(fs)
	device := fs.String("device", "", "device address being returned")
	scan := fs.Duration("scan", 10*time.Second, "how long to scan for the device")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	d, err := address(*device, "device")
	if err != nil {
		return err
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	res, err := ops.Return(ctx, returnChain{chain, operator}, func(ctx context.Context) (ops.ResetSession, error) {
		// A READY device refuses setup sessions; device.reset is accepted in a payment session.
		s, _, err := openSession(ctx, *scan, "payment")
		return s, err
	}, ops.ReturnParams{Domain: e.dep.Domain(), Operator: operator, Device: d,
		Progress: func(step string) { fmt.Fprintln(os.Stderr, "return:", step) }})
	if err != nil {
		return err
	}
	return emit(e, "rental-return", res)
}

// rentalProvision runs the rental setup over BLE (payment-protocol.md 5): the renter confirms the
// operator values and sets the PIN on the device; opsctl anchors it and deposits for it.
func rentalProvision(args []string) error {
	fs := flag.NewFlagSet("rental provision", flag.ExitOnError)
	e := commonFlags(fs)
	withdraw := fs.String("withdraw", "", "renter's withdraw address (fixed on the first deposit)")
	amount := amountFlag(fs)
	passkey := fs.Int("passkey", -1, "pairing passkey 0-999999 for the label (default: random)")
	scan := fs.Duration("scan", 10*time.Second, "how long to scan for the device")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	w, err := address(*withdraw, "withdraw")
	if err != nil {
		return err
	}
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	pk := *passkey
	if pk < 0 {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return err
		}
		pk = int(n.Int64())
	}
	if pk > 999999 {
		return errors.New("--passkey has at most six digits")
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	s, found, err := openSetup(ctx, *scan)
	if err != nil {
		return err
	}
	defer s.Close()
	if s.State != "UNPROVISIONED" {
		return fmt.Errorf("the device is %s, not UNPROVISIONED: use rental re-anchor, or return it first", s.State)
	}
	res, err := ops.Provision(ctx, s, ops.ProvisionParams{
		Domain: e.dep.Domain(), Operator: operator, Passkey: uint32(pk), Amount: amt, Withdraw: w,
		Progress: func(step string) { fmt.Fprintln(os.Stderr, "renter:", step) },
	}, chain.FinalizedTime, func(ctx context.Context, d common.Address, a *big.Int, w common.Address) (common.Hash, error) {
		return chain.Deposit(ctx, operator, d, a, w)
	})
	if err != nil {
		return err
	}
	// The label QR carries the BLE address and the passkey for the renter app's bonding (P02 design 1).
	return emit(e, "rental-provision", map[string]any{"result": res, "bleAddress": found.Address.String(),
		"label": fmt.Sprintf("nu54://bond?addr=%s&passkey=%s", strings.ToUpper(found.Address.String()), res.Passkey), "withdraw": w, "amount": amt.String()})
}

// rentalReanchor gives a PROVISIONED_NO_ANCHOR device a fresh TimeAnchor after a reset.
func rentalReanchor(args []string) error {
	fs := flag.NewFlagSet("rental re-anchor", flag.ExitOnError)
	e := commonFlags(fs)
	scan := fs.Duration("scan", 10*time.Second, "how long to scan for the device")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	operator, err := e.roleKey("operator")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	s, _, err := openSetup(ctx, *scan)
	if err != nil {
		return err
	}
	defer s.Close()
	if s.State != "PROVISIONED_NO_ANCHOR" || !common.IsHexAddress(s.Device) {
		return fmt.Errorf("the device is %s: re-anchor is for PROVISIONED_NO_ANCHOR", s.State)
	}
	ts, err := chain.FinalizedTime(ctx)
	if err != nil {
		return err
	}
	device := common.HexToAddress(s.Device)
	a, err := ops.SignTimeAnchor(e.dep.Domain(), operator, device, ts, s.LastAnchor)
	if err != nil {
		return err
	}
	last, err := s.SendTimeAnchor(ctx, strings.ToLower(device.Hex()), ts, a.OperatorSignature)
	if err != nil {
		return err
	}
	return emit(e, "rental-re-anchor", map[string]any{"device": device, "anchor": ts, "lastAnchor": last})
}

// refusalHost connects to the device like a kiosk (no pairing) and sends what it must refuse:
// signing requests outside the schema (UNSUPPORTED_TYPE) and a forged merchant (MERCHANT_FORGED).
// The kiosk's release build never carries these requests (W12-05, P05 design 4).
func refusalHost(args []string) error {
	fs := flag.NewFlagSet("refusal host", flag.ExitOnError)
	e := commonFlags(fs)
	kind := fs.String("kind", "all", "unsupported, forged, or all")
	merchant := fs.String("merchant", "", "the kiosk's registered merchant (forged: its genuine attestation is used)")
	payout := fs.String("payout", "", "that merchant's registry payout")
	name := fs.String("name", "NU54 Test Cafe", "merchant name in the genuine attestation")
	scan := fs.Duration("scan", 10*time.Second, "how long to scan for the device")
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	ctx := context.Background()
	open := func(ctx context.Context) (ops.RefusalSession, error) {
		s, _, err := openSession(ctx, *scan, "payment")
		return s, err
	}
	var cases []ops.RefusalCase
	if *kind == "unsupported" || *kind == "all" {
		got, err := ops.RefuseUnsupported(ctx, open)
		cases = append(cases, got...)
		if err != nil {
			return err
		}
	}
	if *kind == "forged" || *kind == "all" {
		m, err := address(*merchant, "merchant")
		if err != nil {
			return err
		}
		p, err := address(*payout, "payout")
		if err != nil {
			return err
		}
		operator, err := e.roleKey("operator")
		if err != nil {
			return err
		}
		chain, err := e.dial(ctx)
		if err != nil {
			return err
		}
		now, err := chain.FinalizedTime(ctx)
		if err != nil {
			return err
		}
		genuine, err := ops.IssueAttestation(chain, e.dep.Domain(), operator, m, p, *name, now, 86400)
		if err != nil {
			return err
		}
		forger, err := crypto.GenerateKey() // signs in place of the operator and the merchant
		if err != nil {
			return err
		}
		var order common.Hash
		if _, err := rand.Read(order[:]); err != nil {
			return err
		}
		got, err := ops.RefuseForged(ctx, open, ops.ForgedInputs{Domain: e.dep.Domain(), Genuine: genuine, Forger: forger,
			OrderID: order, Token: e.dep.Token, Amount: big.NewInt(1), Expiry: now + 60, ForgedPayout: crypto.PubkeyToAddress(forger.PublicKey)})
		cases = append(cases, got...)
		if err != nil {
			return err
		}
	}
	if err := emit(e, "refusal-host", cases); err != nil {
		return err
	}
	for _, c := range cases {
		if !c.Pass {
			return fmt.Errorf("%s: expected %s, got %s", c.Case, c.Expected, c.Got)
		}
	}
	return nil
}

func tokenMint(args []string) error {
	fs := flag.NewFlagSet("token mint", flag.ExitOnError)
	e := commonFlags(fs)
	to := fs.String("to", "", "recipient (refusal mode must be off)")
	amount := amountFlag(fs)
	_ = fs.Parse(args)
	if err := e.load(); err != nil {
		return err
	}
	t, err := address(*to, "to")
	if err != nil {
		return err
	}
	amt, err := parseAmount(*amount)
	if err != nil {
		return err
	}
	owner, err := e.roleKey("token-owner")
	if err != nil {
		return err
	}
	ctx := context.Background()
	chain, err := e.dial(ctx)
	if err != nil {
		return err
	}
	tx, err := chain.MintTestToken(ctx, owner, t, amt)
	if err != nil {
		return err
	}
	return emit(e, "token-mint", map[string]any{"to": t, "amount": amt.String(), "tx": tx})
}
