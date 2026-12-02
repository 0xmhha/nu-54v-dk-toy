package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/deploymentconfig"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/pkg/deployment"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestDeploymentConfigSignFromAppOrderPayment(t *testing.T) {
	tmp := t.TempDir()
	keyBytes := crypto.Keccak256([]byte("opsctl deployment config test key"))
	keyHex := hex.EncodeToString(keyBytes)
	ecdsaKey, err := crypto.ToECDSA(keyBytes)
	if err != nil {
		t.Fatal(err)
	}
	operator := crypto.PubkeyToAddress(ecdsaKey.PublicKey)

	inFile := filepath.Join(tmp, "app-order-payment.json")
	appOrderPayment := `{
  "OrderEscrow tUSDC": {
    "chain": 8283,
    "contract": "0x19470d31730d4e37026b83a699b668abec435acc",
    "asset": "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
    "rpc": "https://api.test.stablenet.network/"
  },
  "OrderEscrow tKRW": {
    "chain": 8283,
    "contract": "0x7f331e90121513ec0246331509bdc58a15668997",
    "asset": "0x6cc9a40694b62d37708c498f4f767f13807765ea",
    "token": {
      "name": "NU54 Test KRW",
      "symbol": "tKRW",
      "label": "tKRW",
      "decimals": 2
    },
    "rpc": "https://api.test.stablenet.network/"
  }
}`
	if err := os.WriteFile(inFile, []byte(appOrderPayment), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Sign tUSDC using direct hex --key and default sequence = last-sequence + 1.
	outUSD := filepath.Join(tmp, "deployment-config-usd.json")
	if err := deploymentConfigSign([]string{
		"--in", inFile,
		"--contract", "OrderEscrow tUSDC",
		"--last-sequence", "4",
		"--key", "0x" + keyHex,
		"--issued-at", "1799999000",
		"--expires-at", "1802592000",
		"--out", outUSD,
	}); err != nil {
		t.Fatalf("deploymentConfigSign tUSDC failed: %v", err)
	}

	rawUSD, err := os.ReadFile(outUSD)
	if err != nil {
		t.Fatal(err)
	}
	_, cfgUSD, err := deploymentconfig.Read(rawUSD, operator, time.Unix(1800000000, 0), 4)
	if err != nil {
		t.Fatalf("Read tUSDC failed: %v", err)
	}
	if cfgUSD.Sequence != 5 || cfgUSD.ChainID != 8283 ||
		cfgUSD.Contract != "0x19470d31730d4e37026b83a699b668abec435acc" ||
		cfgUSD.Asset != "0x31a89de62bcd75b32f8294c71afb657eb574c35d" ||
		cfgUSD.ABISha256 != deploymentconfig.OrderEscrowABIHash ||
		cfgUSD.Token != nil {
		t.Fatalf("unexpected tUSDC config: %+v", cfgUSD)
	}

	// 2. Sign tKRW using a hex key file and explicit --abi-sha256.
	keyFile := filepath.Join(tmp, "operator.key")
	if err := os.WriteFile(keyFile, []byte(keyHex+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outKRW := filepath.Join(tmp, "deployment-config-krw.json")
	if err := deploymentConfigSign([]string{
		"--in", inFile,
		"--contract", "OrderEscrow tKRW",
		"--last-sequence", "5",
		"--sequence", "9",
		"--key", keyFile,
		"--abi-sha256", deploymentconfig.NamedTokenABIHash,
		"--issued-at", "1799999000",
		"--expires-at", "1802592000",
		"--out", outKRW,
	}); err != nil {
		t.Fatalf("deploymentConfigSign tKRW failed: %v", err)
	}

	rawKRW, err := os.ReadFile(outKRW)
	if err != nil {
		t.Fatal(err)
	}
	_, cfgKRW, err := deploymentconfig.Read(rawKRW, operator, time.Unix(1800000000, 0), 8)
	if err != nil {
		t.Fatalf("Read tKRW failed: %v", err)
	}
	if cfgKRW.Sequence != 9 || cfgKRW.Token == nil || cfgKRW.Token.Symbol != "tKRW" ||
		cfgKRW.Token.Decimals == nil || *cfgKRW.Token.Decimals != 2 ||
		cfgKRW.ABISha256 != deploymentconfig.NamedTokenABIHash {
		t.Fatalf("unexpected tKRW config: %+v", cfgKRW)
	}

	// 3. Sign single-config JSON directly (without --contract) using raw 32-byte key file.
	rawKeyFile := filepath.Join(tmp, "operator.raw")
	if err := os.WriteFile(rawKeyFile, keyBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	singleIn := filepath.Join(tmp, "single.json")
	singleOut := filepath.Join(tmp, "single-signed.json")
	singleBody := `{"v":1,"issuedAt":1799999000,"expiresAt":1802592000,"sequence":10,"chainId":8283,"contract":"0x19470d31730d4e37026b83a699b668abec435acc","asset":"0x31a89de62bcd75b32f8294c71afb657eb574c35d","abiSha256":"` + deploymentconfig.OrderEscrowABIHash + `"}`
	if err := os.WriteFile(singleIn, []byte(singleBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := deploymentConfigSign([]string{
		"--in", singleIn,
		"--last-sequence", "9",
		"--key", rawKeyFile,
		"--issued-at", "1799999000",
		"--out", singleOut,
	}); err != nil {
		t.Fatalf("single deploymentConfigSign failed: %v", err)
	}
	rawSingle, err := os.ReadFile(singleOut)
	if err != nil {
		t.Fatal(err)
	}
	if _, cfgSingle, err := deploymentconfig.Read(rawSingle, operator, time.Unix(1800000000, 0), 10); err != nil || cfgSingle.Sequence != 10 {
		t.Fatalf("Read single failed: %+v %v", cfgSingle, err)
	}
}

func TestDeploymentConfigSignRejectsInvalidInputs(t *testing.T) {
	tmp := t.TempDir()
	keyHex := hex.EncodeToString(crypto.Keccak256([]byte("opsctl deployment config test key")))
	inFile := filepath.Join(tmp, "app-order-payment.json")
	if err := os.WriteFile(inFile, []byte(`{
  "OrderEscrow tUSDC": {
    "chain": 8283,
    "contract": "0x19470d31730d4e37026b83a699b668abec435acc",
    "asset": "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
    "rpc": "https://api.test.stablenet.network/"
  }
}`), 0o600); err != nil {
		t.Fatal(err)
	}

	unknownFieldFile := filepath.Join(tmp, "unknown.json")
	if err := os.WriteFile(unknownFieldFile, []byte(`{
  "OrderEscrow tUSDC": {
    "chain": 8283,
    "contract": "0x19470d31730d4e37026b83a699b668abec435acc",
    "asset": "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
    "unexpected": true
  }
}`), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(tmp, "out.json")
	cases := map[string][]string{
		"missing in":         {"--contract", "OrderEscrow tUSDC", "--key", keyHex, "--out", out},
		"missing contract":   {"--in", inFile, "--contract", "NoSuchContract", "--key", keyHex, "--out", out},
		"sequence equal":     {"--in", inFile, "--contract", "OrderEscrow tUSDC", "--last-sequence", "5", "--sequence", "5", "--key", keyHex, "--issued-at", "1799999000", "--expires-at", "1802592000", "--out", out},
		"sequence rollback":  {"--in", inFile, "--contract", "OrderEscrow tUSDC", "--last-sequence", "5", "--sequence", "4", "--key", keyHex, "--issued-at", "1799999000", "--expires-at", "1802592000", "--out", out},
		"negative last seq":  {"--in", inFile, "--contract", "OrderEscrow tUSDC", "--last-sequence", "-1", "--key", keyHex, "--out", out},
		"unknown abi":        {"--in", inFile, "--contract", "OrderEscrow tUSDC", "--abi-sha256", strings.Repeat("f", 64), "--key", keyHex, "--issued-at", "1799999000", "--expires-at", "1802592000", "--out", out},
		"expires <= issued":  {"--in", inFile, "--contract", "OrderEscrow tUSDC", "--key", keyHex, "--issued-at", "1800000000", "--expires-at", "1800000000", "--out", out},
		"unknown json field": {"--in", unknownFieldFile, "--contract", "OrderEscrow tUSDC", "--key", keyHex, "--issued-at", "1799999000", "--expires-at", "1802592000", "--out", out},
		"bad hex key":        {"--in", inFile, "--contract", "OrderEscrow tUSDC", "--key", "not-a-key", "--issued-at", "1799999000", "--expires-at", "1802592000", "--out", out},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if err := deploymentConfigSign(args); err == nil {
				t.Fatalf("%s: expected error, got nil", name)
			}
		})
	}
}

func TestDeploymentProfileSignVerifiedByP07AndRejectsAnyFieldTamper(t *testing.T) {
	tmp := t.TempDir()
	seed := bytes.Repeat([]byte{0x42}, ed25519.SeedSize)
	privKey := ed25519.NewKeyFromSeed(seed)
	pubKey := privKey.Public().(ed25519.PublicKey)

	// Load the real 8283-v2 consumer deployment profiles from the repo.
	profilesPath := filepath.Join("..", "..", "..", "p06-stablenet-contracts", "deployments", "consumers", "8283-v2", "deployment-profiles.json")
	profilesRaw, err := os.ReadFile(profilesPath)
	if err != nil {
		t.Fatalf("read repo deployment-profiles.json: %v", err)
	}
	var profiles []deployment.Profile
	if err := json.Unmarshal(profilesRaw, &profiles); err != nil {
		t.Fatal(err)
	}
	if len(profiles) < 3 {
		t.Fatalf("expected at least 3 profiles, got %d", len(profiles))
	}

	// Test all 4 supported Ed25519 key file encodings produce identical valid signatures.
	pkcs8DER, err := x509.MarshalPKCS8PrivateKey(privKey)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8DER})

	keyFormats := map[string][]byte{
		"hex-seed":     []byte(hex.EncodeToString(seed) + "\n"),
		"hex-full-key": []byte("0x" + hex.EncodeToString(privKey) + "\n"),
		"pkcs8-pem":    pemBytes,
		"raw-seed":     seed,
	}

	var referenceSigs map[string]string
	for formatName, keyData := range keyFormats {
		t.Run(formatName, func(t *testing.T) {
			keyFile := filepath.Join(tmp, formatName+".key")
			outFile := filepath.Join(tmp, formatName+".sigs.json")
			if err := os.WriteFile(keyFile, keyData, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := deploymentProfileSign([]string{
				"--in", profilesPath,
				"--key", keyFile,
				"--out", outFile,
			}); err != nil {
				t.Fatalf("deploymentProfileSign(%s) failed: %v", formatName, err)
			}

			outRaw, err := os.ReadFile(outFile)
			if err != nil {
				t.Fatal(err)
			}
			sigs := map[string]string{}
			if err := json.Unmarshal(outRaw, &sigs); err != nil {
				t.Fatal(err)
			}
			if len(sigs) != len(profiles) {
				t.Fatalf("signature count %d != profile count %d", len(sigs), len(profiles))
			}

			for _, profile := range profiles {
				sigHex, ok := sigs[profile.GenerationID]
				if !ok {
					t.Fatalf("missing signature for generation %s", profile.GenerationID)
				}
				sigBytes, err := hex.DecodeString(sigHex)
				if err != nil || len(sigBytes) != ed25519.SignatureSize {
					t.Fatalf("invalid signature hex for %s: %v", profile.GenerationID, err)
				}
				if !deployment.Verify(profile, pubKey, sigBytes) {
					t.Fatalf("deployment.Verify rejected valid signature for %s", profile.GenerationID)
				}
			}

			if referenceSigs == nil {
				referenceSigs = sigs
			} else {
				for gen, want := range referenceSigs {
					if sigs[gen] != want {
						t.Fatalf("signature for %s differed between key formats", gen)
					}
				}
			}
		})
	}

	// Verify tampering ANY single field of a profile causes deployment.Verify to reject it.
	target := profiles[0]
	sigBytes, err := hex.DecodeString(referenceSigs[target.GenerationID])
	if err != nil {
		t.Fatal(err)
	}
	otherPub := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x99}, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	if deployment.Verify(target, otherPub, sigBytes) {
		t.Fatal("deployment.Verify accepted signature under a different public key")
	}

	altDecimals := uint8(18)
	tampers := map[string]func(*deployment.Profile){
		"streamId":     func(p *deployment.Profile) { p.StreamID = "00000000-0000-5000-8000-000000000001" },
		"generationId": func(p *deployment.Profile) { p.GenerationID = "00000000-0000-5000-8000-000000000002" },
		"version":      func(p *deployment.Profile) { p.Version++ },
		"chainId":      func(p *deployment.Profile) { p.ChainID++ },
		"contract": func(p *deployment.Profile) {
			p.Contract = common.HexToAddress("0x000000000000000000000000000000000000dead")
		},
		"asset": func(p *deployment.Profile) {
			p.Asset = common.HexToAddress("0x000000000000000000000000000000000000beef")
		},
		"assetDecimals":  func(p *deployment.Profile) { p.AssetDecimals = &altDecimals },
		"assetDecNil":    func(p *deployment.Profile) { p.AssetDecimals = nil },
		"abiSha256":      func(p *deployment.Profile) { p.ABIHash = strings.Repeat("0", 64) },
		"manifestSha256": func(p *deployment.Profile) { p.Manifest = strings.Repeat("f", 64) },
		"codeHash":       func(p *deployment.Profile) { p.CodeHash[0] ^= 0xff },
		"startHeight":    func(p *deployment.Profile) { p.StartHeight++ },
		"startHash":      func(p *deployment.Profile) { p.StartHash[0] ^= 0xff },
	}
	for field, mutate := range tampers {
		t.Run("tamper-"+field, func(t *testing.T) {
			tampered := target
			if target.AssetDecimals != nil {
				d := *target.AssetDecimals
				tampered.AssetDecimals = &d
			}
			mutate(&tampered)
			if deployment.Verify(tampered, pubKey, sigBytes) {
				t.Fatalf("deployment.Verify accepted tampered %s", field)
			}
		})
	}
}

func TestDeploymentProfileSignRejectsInvalidInputs(t *testing.T) {
	tmp := t.TempDir()
	goodSeed := bytes.Repeat([]byte{0x21}, ed25519.SeedSize)
	goodKeyFile := filepath.Join(tmp, "good.key")
	if err := os.WriteFile(goodKeyFile, []byte(hex.EncodeToString(goodSeed)), 0o600); err != nil {
		t.Fatal(err)
	}
	zeroKeyFile := filepath.Join(tmp, "zero.key")
	if err := os.WriteFile(zeroKeyFile, []byte(hex.EncodeToString(make([]byte, ed25519.SeedSize))), 0o600); err != nil {
		t.Fatal(err)
	}
	badFullKey := append(bytes.Clone(goodSeed), make([]byte, ed25519.PublicKeySize)...)
	badFullKeyFile := filepath.Join(tmp, "badfull.key")
	if err := os.WriteFile(badFullKeyFile, []byte(hex.EncodeToString(badFullKey)), 0o600); err != nil {
		t.Fatal(err)
	}

	profilesPath := filepath.Join("..", "..", "..", "p06-stablenet-contracts", "deployments", "consumers", "8283-v2", "deployment-profiles.json")
	profilesRaw, err := os.ReadFile(profilesPath)
	if err != nil {
		t.Fatal(err)
	}
	var profiles []deployment.Profile
	if err := json.Unmarshal(profilesRaw, &profiles); err != nil {
		t.Fatal(err)
	}

	dupPath := filepath.Join(tmp, "dup.json")
	dupRaw, _ := json.Marshal([]deployment.Profile{profiles[0], profiles[0]})
	if err := os.WriteFile(dupPath, dupRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	emptyPath := filepath.Join(tmp, "empty.json")
	if err := os.WriteFile(emptyPath, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	unknownPath := filepath.Join(tmp, "unknown.json")
	if err := os.WriteFile(unknownPath, []byte(`[{"streamId":"s","generationId":"g","unknown":1}]`), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(tmp, "out.json")
	cases := map[string][]string{
		"missing in":      {"--key", goodKeyFile, "--out", out},
		"missing key":     {"--in", profilesPath, "--out", out},
		"zero seed key":   {"--in", profilesPath, "--key", zeroKeyFile, "--out", out},
		"mismatched 64b":  {"--in", profilesPath, "--key", badFullKeyFile, "--out", out},
		"duplicate genId": {"--in", dupPath, "--key", goodKeyFile, "--out", out},
		"empty list":      {"--in", emptyPath, "--key", goodKeyFile, "--out", out},
		"unknown field":   {"--in", unknownPath, "--key", goodKeyFile, "--out", out},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if err := deploymentProfileSign(args); err == nil {
				t.Fatalf("%s: expected error, got nil", name)
			}
		})
	}
}
