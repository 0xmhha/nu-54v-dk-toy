// Run offline. An independent oracle for the spending wallet's seed and accounts: Go's PBKDF2 and
// HMAC, decred secp256k1 for BIP-32, go-ethereum for Keccak and ecrecover, x/crypto RIPEMD-160 and a
// bech32 encoder checked against BIP-173. It first checks itself against published values (BIP-44
// and BIP-84 examples, Hardhat's first account), then compares the board code's own output
// (test_spending_hd --vectors) line by line.
package main

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/crypto/ripemd160"
)

const hardened = uint32(0x80000000)

type chain struct {
	code             int
	evm              bool
	chainID          uint64
	purpose, coin    uint32
}

var chains = map[int]chain{
	1: {1, true, 8283, 44, 60},
	2: {2, true, 11155111, 44, 60},
	3: {3, false, 0, 84, 1},
}

func seedOf(sentence string) []byte {
	key, err := pbkdf2.Key(sha512.New, sentence, []byte("mnemonic"), 2048, 64)
	if err != nil {
		log.Fatal(err)
	}
	return key
}

func hmac512(key, data []byte) []byte {
	mac := hmac.New(sha512.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// derive follows BIP-32 private derivation with modular arithmetic on big integers.
func derive(seed []byte, path []uint32) *secp256k1.PrivateKey {
	order := secp256k1.S256().N
	node := hmac512([]byte("Bitcoin seed"), seed)
	k, code := new(big.Int).SetBytes(node[:32]), node[32:]
	for _, index := range path {
		var data []byte
		if index&hardened != 0 {
			data = append([]byte{0}, leftPad(k.Bytes())...)
		} else {
			data = secp256k1.PrivKeyFromBytes(leftPad(k.Bytes())).PubKey().SerializeCompressed()
		}
		data = binary.BigEndian.AppendUint32(data, index)
		child := hmac512(code, data)
		tweak := new(big.Int).SetBytes(child[:32])
		if tweak.Cmp(order) >= 0 {
			log.Fatal("invalid child")
		}
		k = new(big.Int).Mod(new(big.Int).Add(k, tweak), order)
		if k.Sign() == 0 {
			log.Fatal("invalid child")
		}
		code = child[32:]
	}
	return secp256k1.PrivKeyFromBytes(leftPad(k.Bytes()))
}

func leftPad(b []byte) []byte { return append(make([]byte, 32-len(b)), b...) }

func path(c chain, index uint32) []uint32 {
	return []uint32{hardened | c.purpose, hardened | c.coin, hardened, 0, index}
}

func hash160(data []byte) []byte {
	first := sha256.Sum256(data)
	r := ripemd160.New()
	r.Write(first[:])
	return r.Sum(nil)
}

func addressHash(c chain, key *secp256k1.PrivateKey) []byte {
	if c.evm {
		pub, err := crypto.UnmarshalPubkey(key.PubKey().SerializeUncompressed())
		if err != nil {
			log.Fatal(err)
		}
		return crypto.PubkeyToAddress(*pub).Bytes()
	}
	return hash160(key.PubKey().SerializeCompressed())
}

// bech32 (BIP-173) for a version 0 witness program.
func segwit(hrp string, program []byte) string {
	const charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
	data := []byte{0}
	acc, bits := 0, 0
	for _, b := range program {
		acc = acc<<8 | int(b)
		bits += 8
		for bits >= 5 {
			bits -= 5
			data = append(data, byte(acc>>bits&31))
		}
	}
	if bits > 0 {
		data = append(data, byte(acc<<(5-bits)&31))
	}
	polymod := func(values []byte) int {
		gen := []int{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
		chk := 1
		for _, v := range values {
			top := chk >> 25
			chk = (chk&0x1ffffff)<<5 ^ int(v)
			for i := 0; i < 5; i++ {
				if top>>i&1 == 1 {
					chk ^= gen[i]
				}
			}
		}
		return chk
	}
	var expand []byte
	for _, c := range hrp {
		expand = append(expand, byte(c>>5))
	}
	expand = append(expand, 0)
	for _, c := range hrp {
		expand = append(expand, byte(c&31))
	}
	values := append(append(expand, data...), 0, 0, 0, 0, 0, 0)
	mod := polymod(values) ^ 1
	out := hrp + "1"
	for _, d := range data {
		out += string(charset[d])
	}
	for i := 0; i < 6; i++ {
		out += string(charset[mod>>(5*(5-i))&31])
	}
	return out
}

func keccakText(text string) []byte { return crypto.Keccak256([]byte(text)) }

func word(v uint64) []byte { return leftPad(new(big.Int).SetUint64(v).Bytes()) }

func proofDigest(c chain, hash, challenge []byte) []byte {
	if c.evm {
		domain := crypto.Keccak256(keccakText("EIP712Domain(string name,string version,uint256 chainId)"),
			keccakText("NU54 Wallet Account"), keccakText("1"), word(c.chainID))
		body := crypto.Keccak256(keccakText("AccountProof(address account,bytes32 challenge)"),
			leftPad(hash), challenge)
		return crypto.Keccak256([]byte{0x19, 1}, domain, body)
	}
	text := "NU54 account proof v1\n" + hex.EncodeToString(challenge)
	message := append([]byte("\x18Bitcoin Signed Message:\n"), byte(len(text)))
	message = append(message, text...)
	first := sha256.Sum256(message)
	second := sha256.Sum256(first[:])
	return second[:]
}

func must(ok bool, format string, args ...any) {
	if !ok {
		log.Fatalf(format, args...)
	}
}

func selfCheck() {
	// BIP-173: P2WPKH of the generator point.
	g := secp256k1.PrivKeyFromBytes(leftPad([]byte{1})).PubKey().SerializeCompressed()
	must(segwit("bc", hash160(g)) == "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", "bech32 self-check")
	abandon := seedOf(strings.Repeat("abandon ", 11) + "about")
	// BIP-44 Ethereum account 0 of the 12-word "abandon ... about" sentence.
	must(bytes.Equal(addressHash(chains[1], derive(abandon, path(chains[1], 0))),
		common("9858EfFD232B4033E47d90003D41EC34EcaEda94")), "BIP-44 self-check")
	// BIP-84 (mainnet coin 0) first receiving address of the same sentence.
	btc := chain{0, false, 0, 84, 0}
	must(segwit("bc", addressHash(btc, derive(abandon, path(btc, 0)))) ==
		"bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu", "BIP-84 self-check")
	// Hardhat's first account: "test test ... junk".
	junk := seedOf(strings.Repeat("test ", 11) + "junk")
	must(bytes.Equal(addressHash(chains[1], derive(junk, path(chains[1], 0))),
		common("f39Fd6e51aad88F6F4ce6aB8827279cffFb92266")), "Hardhat self-check")
}

func common(text string) []byte {
	b, err := hex.DecodeString(text)
	if err != nil {
		log.Fatal(err)
	}
	return b
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: spend_accounts_vectors.go TEST_SPENDING_HD")
	}
	selfCheck()
	out, err := exec.Command(os.Args[1], "--vectors").Output()
	if err != nil {
		log.Fatal(err)
	}
	var seed []byte
	checked := 0
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		f := strings.Fields(scanner.Text())
		switch f[0] {
		case "sentence":
			seed = seedOf(strings.Join(f[1:], " "))
		case "seed":
			must(hex.EncodeToString(seed) == f[1], "seed differs")
			checked++
		case "account", "proof":
			code, _ := strconv.Atoi(f[1])
			index, _ := strconv.ParseUint(f[2], 10, 32)
			c := chains[code]
			key := derive(seed, path(c, uint32(index)))
			hash := addressHash(c, key)
			must(f[3] == hex.EncodeToString(key.PubKey().SerializeCompressed()), "public key %d/%d", code, index)
			must(f[4] == hex.EncodeToString(hash), "address %d/%d", code, index)
			if f[0] == "proof" {
				digest := proofDigest(c, hash, common(f[5]))
				must(f[6] == hex.EncodeToString(digest), "proof digest %d/%d", code, index)
				sig := common(f[7])
				must(len(sig) == 65 && (sig[64] == 27 || sig[64] == 28), "proof v %d/%d", code, index)
				recovered, err := crypto.SigToPub(digest, append(sig[:64:64], sig[64]-27))
				must(err == nil && bytes.Equal(crypto.CompressPubkey(recovered), key.PubKey().SerializeCompressed()),
					"proof signer %d/%d", code, index)
			}
			name := "0x" + hex.EncodeToString(hash)
			if !c.evm {
				name = segwit("tb", hash)
			}
			fmt.Printf("chain %d index %d %s\n", code, index, name)
			checked++
		}
	}
	must(checked >= 10, "only %d lines checked", checked)
	fmt.Printf("spend accounts: %d lines agree with the independent oracle\n", checked)
}
