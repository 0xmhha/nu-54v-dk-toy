package deploymentconfig

import (
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type vectorFile struct {
	Description string          `json:"description"`
	TestKeySeed string          `json:"testKeySeed"`
	Operator    string          `json:"operator"`
	Now         int64           `json:"now"`
	Valid       []validVector   `json:"valid"`
	Invalid     []invalidVector `json:"invalid"`
}

type validVector struct {
	Name         string `json:"name"`
	Payload      string `json:"payload"`
	Digest       string `json:"digest"`
	Signature    string `json:"signature"`
	Now          int64  `json:"now"`
	LastSequence int64  `json:"lastSequence"`
}

type invalidVector struct {
	Name          string `json:"name"`
	Raw           string `json:"raw"`
	Operator      string `json:"operator"`
	Now           int64  `json:"now"`
	LastSequence  int64  `json:"lastSequence"`
	ExpectedError string `json:"expectedError"`
}

func loadVectors(t *testing.T) vectorFile {
	t.Helper()
	raw, err := os.ReadFile("../../vectors/deployment-config.vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vf vectorFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		t.Fatal(err)
	}
	return vf
}

func testKey(t *testing.T, seed string) *ecdsa.PrivateKey {
	t.Helper()
	key, err := crypto.ToECDSA(crypto.Keccak256([]byte(seed)))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func sealRaw(t *testing.T, key *ecdsa.PrivateKey, payload string) []byte {
	t.Helper()
	digest := Digest(payload)
	sig, err := crypto.Sign(digest[:], key)
	if err != nil {
		t.Fatal(err)
	}
	sig[64] += 27
	raw, err := json.Marshal(Envelope{Payload: payload, Signature: "0x" + hex.EncodeToString(sig)})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func expectedErrFor(t *testing.T, code string) error {
	t.Helper()
	switch code {
	case "SHAPE":
		return ErrShape
	case "SIGNATURE":
		return ErrSignature
	case "TIME":
		return ErrTime
	case "ROLLBACK":
		return ErrRollback
	case "ABI":
		return ErrUnknownABI
	default:
		t.Fatalf("unknown expectedError code %q", code)
		return nil
	}
}

func TestSharedVectorsValid(t *testing.T) {
	vf := loadVectors(t)
	key := testKey(t, vf.TestKeySeed)
	operator := common.HexToAddress(vf.Operator)
	if got := crypto.PubkeyToAddress(key.PublicKey); got != operator {
		t.Fatalf("derived operator %s != vector operator %s", got.Hex(), operator.Hex())
	}

	for _, tc := range vf.Valid {
		t.Run(tc.Name, func(t *testing.T) {
			if got := strings.ToLower(Digest(tc.Payload).Hex()); got != strings.ToLower(tc.Digest) {
				t.Fatalf("digest mismatch: got %s want %s", got, tc.Digest)
			}
			cfg, err := Parse([]byte(tc.Payload))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			canonical, err := cfg.Payload()
			if err != nil {
				t.Fatalf("Payload failed: %v", err)
			}
			if canonical != tc.Payload {
				t.Fatalf("canonical payload differs:\ngot:  %s\nwant: %s", canonical, tc.Payload)
			}
			env, err := Sign(cfg, key)
			if err != nil {
				t.Fatalf("Sign failed: %v", err)
			}
			if env.Signature != tc.Signature {
				t.Fatalf("deterministic signature mismatch:\ngot:  %s\nwant: %s", env.Signature, tc.Signature)
			}
			raw, err := json.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
			gotEnv, gotCfg, err := Read(raw, operator, time.Unix(tc.Now, 0), tc.LastSequence)
			if err != nil {
				t.Fatalf("Read failed: %v", err)
			}
			if gotEnv != env {
				t.Fatalf("envelope mismatch: %+v != %+v", gotEnv, env)
			}
			if gotCfg.ChainID != cfg.ChainID || gotCfg.Contract != cfg.Contract || gotCfg.Asset != cfg.Asset ||
				gotCfg.Sequence != cfg.Sequence || gotCfg.ABISha256 != cfg.ABISha256 || gotCfg.RPC != cfg.RPC {
				t.Fatalf("decoded config mismatch: %+v != %+v", gotCfg, cfg)
			}
		})
	}
}

func TestSharedVectorsInvalid(t *testing.T) {
	vf := loadVectors(t)
	for _, tc := range vf.Invalid {
		t.Run(tc.Name, func(t *testing.T) {
			want := expectedErrFor(t, tc.ExpectedError)
			_, _, err := Read([]byte(tc.Raw), common.HexToAddress(tc.Operator), time.Unix(tc.Now, 0), tc.LastSequence)
			if !errors.Is(err, want) {
				t.Fatalf("expected error %v, got %v", want, err)
			}
		})
	}
}

func TestReadAllowedCustomABIAndTokenEdgeCases(t *testing.T) {
	vf := loadVectors(t)
	key := testKey(t, vf.TestKeySeed)
	operator := common.HexToAddress(vf.Operator)
	now := time.Unix(vf.Now, 0)

	customABI := strings.Repeat("b", 64)
	decimals18 := 18
	board2 := 2
	cfg := Config{
		Version:   1,
		IssuedAt:  1799999000,
		ExpiresAt: 1802592000,
		Sequence:  12,
		ChainID:   8283,
		Contract:  "0x7f331e90121513ec0246331509bdc58a15668997",
		Asset:     "0x0000000000000000000000000000000000001000",
		Token: &Token{
			Name:          "WKRC",
			Symbol:        "WKRC",
			Label:         "KRWC",
			Decimals:      &decimals18,
			BoardDecimals: &board2,
		},
		RPC:       "https://api.test.stablenet.network/",
		ABISha256: customABI,
	}
	env, err := Sign(cfg, key)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}

	// Default Read rejects unknown custom ABI hash.
	if _, _, err := Read(raw, operator, now, 0); !errors.Is(err, ErrUnknownABI) {
		t.Fatalf("default Read expected ErrUnknownABI, got %v", err)
	}

	// ReadAllowed accepts the caller-supplied allowlist.
	_, got, err := ReadAllowed(raw, operator, []string{customABI}, now, 11)
	if err != nil {
		t.Fatalf("ReadAllowed failed: %v", err)
	}
	if got.Token == nil || got.Token.BoardDecimals == nil || *got.Token.BoardDecimals != 2 {
		t.Fatalf("unexpected token: %+v", got.Token)
	}

	// Empty allowlist rejects everything with ErrUnknownABI.
	if _, _, err := ReadAllowed(raw, operator, []string{}, now, 0); !errors.Is(err, ErrUnknownABI) {
		t.Fatalf("empty allowlist expected ErrUnknownABI, got %v", err)
	}

	// Malformed allowlist entry fails with ErrShape.
	if _, _, err := ReadAllowed(raw, operator, []string{"not-a-hash"}, now, 0); !errors.Is(err, ErrShape) {
		t.Fatalf("malformed allowlist expected ErrShape, got %v", err)
	}
}

func TestRefusesMalformedEnvelopesAndBoundaries(t *testing.T) {
	vf := loadVectors(t)
	key := testKey(t, vf.TestKeySeed)
	operator := common.HexToAddress(vf.Operator)
	now := time.Unix(vf.Now, 0)
	base := vf.Valid[0]

	if _, err := Sign(Config{}, nil); !errors.Is(err, ErrSignature) {
		t.Fatalf("nil key Sign expected ErrSignature, got %v", err)
	}

	// Envelope-level shape failures.
	for name, raw := range map[string]string{
		"empty":          "",
		"null":           "null",
		"empty object":   "{}",
		"missing sig":    `{"payload":"` + strings.ReplaceAll(base.Payload, `"`, `\"`) + `"}`,
		"uppercase sig":  `{"payload":"` + strings.ReplaceAll(base.Payload, `"`, `\"`) + `","signature":"` + strings.ToUpper(base.Signature) + `"}`,
		"trailing json":  string(sealRaw(t, key, base.Payload)) + `{}`,
		"oversized":      strings.Repeat(" ", Limit+1),
		"zero-v-invalid": `{"payload":"` + strings.ReplaceAll(base.Payload, `"`, `\"`) + `","signature":"0x` + strings.Repeat("11", 64) + `00"}`,
	} {
		if _, _, err := Read([]byte(raw), operator, now, 0); !errors.Is(err, ErrShape) {
			t.Errorf("%s: expected ErrShape, got %v", name, err)
		}
	}

	// Zero operator / negative lastSequence / invalid now.
	validRaw := sealRaw(t, key, base.Payload)
	if _, _, err := Read(validRaw, common.Address{}, now, 0); !errors.Is(err, ErrShape) {
		t.Fatalf("zero operator expected ErrShape, got %v", err)
	}
	if _, _, err := Read(validRaw, operator, now, -1); !errors.Is(err, ErrShape) {
		t.Fatalf("negative lastSequence expected ErrShape, got %v", err)
	}
	if _, _, err := Read(validRaw, operator, time.Unix(0, 0), 0); !errors.Is(err, ErrShape) {
		t.Fatalf("zero now expected ErrShape, got %v", err)
	}

	// Signed payloads with invalid token/field shapes.
	krwPayload := vf.Valid[2].Payload
	for name, change := range map[string][2]string{
		"rpc query":           {`network/"`, `network/?key=1"`},
		"rpc credentials":     {`https://api`, `https://user@api`},
		"empty rpc":           {`"rpc":"https://api.test.stablenet.network/"`, `"rpc":""`},
		"zero contract":       {`0x7f331e90121513ec0246331509bdc58a15668997`, `0x0000000000000000000000000000000000000000`},
		"zero asset":          {`0x6cc9a40694b62d37708c498f4f767f13807765ea`, `0x0000000000000000000000000000000000000000`},
		"token decimals 0":    {`"decimals":2`, `"decimals":0`},
		"token decimals 19":   {`"decimals":2`, `"decimals":19`},
		"boardDecimals <=8":   {`"decimals":2`, `"decimals":2,"boardDecimals":2`},
		"bad token symbol":    {`"symbol":"tKRW"`, `"symbol":"1KRW"`},
		"bad token label":     {`"label":"tKRW"`, `"label":"t KRW"`},
		"empty token label":   {`"label":"tKRW"`, `"label":""`},
		"leading space name":  {`"name":"NU54 Test KRW"`, `"name":" NU54 Test KRW"`},
		"null token":          {`"token":{"name":"NU54 Test KRW","symbol":"tKRW","label":"tKRW","decimals":2}`, `"token":null`},
		"unknown token field": {`"decimals":2}`, `"decimals":2,"extra":1}`},
		"reordered keys":      {`"v":1,"issuedAt":1799999000`, `"issuedAt":1799999000,"v":1`},
		"bad version":         {`"v":1`, `"v":2`},
		"zero chainId":        {`"chainId":8283`, `"chainId":0`},
		"short abiSha256":     {OrderEscrowABIHash, "abcd"},
		"uppercase abiSha256": {OrderEscrowABIHash, strings.ToUpper(OrderEscrowABIHash)},
	} {
		changed := strings.Replace(krwPayload, change[0], change[1], 1)
		if changed == krwPayload {
			t.Fatalf("%s did not change payload", name)
		}
		if _, _, err := Read(sealRaw(t, key, changed), operator, now, 0); !errors.Is(err, ErrShape) {
			t.Errorf("%s: expected ErrShape, got %v", name, err)
		}
	}

	// Domain separation check: NU54 Network List signature must not validate as Deployment Config.
	if Digest(base.Payload) == crypto.Keccak256Hash(
		[]byte{0x19, 0x01},
		crypto.Keccak256(text("EIP712Domain(string name,string version)"), text("NU54 Network List"), text("1")),
		crypto.Keccak256(text("NetworkList(string payload)"), text(base.Payload)),
	) {
		t.Fatal("deployment config digest collided with network list domain")
	}
}
