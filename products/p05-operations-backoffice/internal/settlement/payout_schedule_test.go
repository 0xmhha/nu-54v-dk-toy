package settlement

import (
	"bytes"
	"testing"

	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// The worker looks up its scheduled rotation with the same key the contract stores: the kind and the three
// arguments of rotateMerchant without the open digests, ABI-encoded as three words.
func TestScheduledRotationArgumentsAreThreeWords(t *testing.T) {
	merchant := [32]byte{31: 7}
	signer := common.HexToAddress("0x00000000000000000000000000000000000000aa")
	payout := common.HexToAddress("0x00000000000000000000000000000000000000bb")
	got, err := rotationArguments(merchant, signer, payout)
	if err != nil {
		t.Fatal(err)
	}
	want := append(append(merchant[:], common.LeftPadBytes(signer.Bytes(), 32)...), common.LeftPadBytes(payout.Bytes(), 32)...)
	if !bytes.Equal(got, want) {
		t.Fatalf("arguments %x, want %x", got, want)
	}
	if rotationKind != [32]byte(crypto.Keccak256([]byte("rotateMerchant"))) {
		t.Fatal("rotation kind differs from ROTATE_MERCHANT")
	}
}

// The schedule and the cutover are two calls of the generated binding; a renamed or reshaped function would make
// the worker sign a call the contract does not have.
func TestTheWorkerCallsExistOnTheContract(t *testing.T) {
	codec, err := v2.Settlementv2MetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	for name, inputs := range map[string]int{"scheduleMerchantRotation": 3, "rotateMerchant": 4, "pendingChange": 2} {
		method, ok := codec.Methods[name]
		if !ok || len(method.Inputs) != inputs {
			t.Fatalf("%s missing or reshaped", name)
		}
	}
	if _, ok := codec.Events["ChangeScheduled"]; !ok {
		t.Fatal("ChangeScheduled missing")
	}
}
