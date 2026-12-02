// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package chargedeposit

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/event"
)

// Reference imports to suppress errors if they are not otherwise used.
var (
	_ = errors.New
	_ = big.NewInt
	_ = strings.NewReader
	_ = ethereum.NotFound
	_ = bind.Bind
	_ = common.Big1
	_ = types.BloomLookup
	_ = event.NewSubscription
	_ = abi.ConvertType
	_ = time.Tick
	_ = context.Background
)

// ChargeDepositConfig is an auto generated low-level Go binding around an user-defined struct.
type ChargeDepositConfig struct {
	Usdc       common.Address
	ChainId    *big.Int
	WonChainId *big.Int
	Pool       common.Address
	Won        common.Address
	Treasury   common.Address
	MinWon     *big.Int
	MaxWon     *big.Int
	MinRate    *big.Int
	MaxRate    *big.Int
}

// ChargeDepositDeposit is an auto generated low-level Go binding around an user-defined struct.
type ChargeDepositDeposit struct {
	Payer       common.Address
	Board       common.Address
	UsdcAmount  *big.Int
	Left        *big.Int
	WonAmount   *big.Int
	Rate        *big.Int
	DepositedAt uint64
	PayBy       uint64
	CompletedAt uint64
	RejectedAt  uint64
	ContestedAt uint64
	Round       uint32
	Rejected    bool
	Settled     bool
	State       uint8
}

// ChargeGovernanceKeys is an auto generated low-level Go binding around an user-defined struct.
type ChargeGovernanceKeys struct {
	Relay   common.Address
	Quoter  common.Address
	Witness common.Address
	Pauser  common.Address
	Signers [3]common.Address
}

// ChargeTypesQuote is an auto generated low-level Go binding around an user-defined struct.
type ChargeTypesQuote struct {
	Method     uint8
	Usdc       common.Address
	Payer      common.Address
	UsdcAmount *big.Int
	WonChainId *big.Int
	Pool       common.Address
	Won        common.Address
	Board      common.Address
	WonAmount  *big.Int
	Rate       *big.Int
	FeeWon     *big.Int
	ExpiresAt  uint64
	PayBy      uint64
	Number     [32]byte
}

// ChargedepositMetaData contains all meta data concerning the Chargedeposit contract.
var ChargedepositMetaData = &bind.MetaData{
	ABI: "[{\"inputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"quoter\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"witness\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"pauser\",\"type\":\"address\"},{\"internalType\":\"address[3]\",\"name\":\"signers\",\"type\":\"address[3]\"}],\"internalType\":\"structChargeGovernance.Keys\",\"name\":\"keys\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"address\",\"name\":\"usdc\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"wonChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"pool\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"won\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"minWon\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxWon\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"}],\"internalType\":\"structChargeDeposit.Config\",\"name\":\"config\",\"type\":\"tuple\"}],\"stateMutability\":\"nonpayable\",\"type\":\"constructor\"},{\"inputs\":[],\"name\":\"ANSWER_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CONTEST_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"LONGEST_SIGNATURE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"MAX_QUOTE_LIFE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"REJECTED_REFUND_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"SELF_REFUND_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"SIGNED_REFUND_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"acceptSeat\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"acceptSeatDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"subject\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"actionDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"actionOf\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"pure\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"cancelEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"cancelProposal\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"chainId\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"clearSpender\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"wonBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"witnessSignature\",\"type\":\"bytes\"}],\"name\":\"complete\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"completeBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"confirmPaid\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"payerSignature\",\"type\":\"bytes\"}],\"name\":\"contest\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"contestDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"name\":\"creditOf\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"depositOf\",\"outputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"left\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"depositedAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"payBy\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"completedAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"rejectedAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"contestedAt\",\"type\":\"uint64\"},{\"internalType\":\"uint32\",\"name\":\"round\",\"type\":\"uint32\"},{\"internalType\":\"bool\",\"name\":\"rejected\",\"type\":\"bool\"},{\"internalType\":\"bool\",\"name\":\"settled\",\"type\":\"bool\"},{\"internalType\":\"enumChargeDeposit.State\",\"name\":\"state\",\"type\":\"uint8\"}],\"internalType\":\"structChargeDeposit.Deposit\",\"name\":\"\",\"type\":\"tuple\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint8\",\"name\":\"method\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"usdc\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"wonChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"pool\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"won\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"feeWon\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"expiresAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"payBy\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"number\",\"type\":\"bytes32\"}],\"internalType\":\"structChargeTypes.Quote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoteSignature\",\"type\":\"bytes\"},{\"internalType\":\"bytes\",\"name\":\"authorization\",\"type\":\"bytes\"}],\"name\":\"depositWithAuthorization\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"depositsPaused\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"}],\"name\":\"disableKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"domainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32[]\",\"name\":\"ids\",\"type\":\"bytes32[]\"}],\"name\":\"emergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"emergencyExitStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitProposedAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"generation\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"maxWon_\",\"type\":\"uint256\"}],\"name\":\"lowerLimit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"maxRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"maxWon\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minWon\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"}],\"name\":\"narrowRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"wonBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"paidDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseDeposits\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauser\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauserRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pool\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"}],\"name\":\"proposalRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"proposalStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"proposals\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"proposedAt\",\"type\":\"uint64\"},{\"internalType\":\"enumChargeGovernance.ProposalState\",\"name\":\"state\",\"type\":\"uint8\"},{\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"replaces\",\"type\":\"uint8\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"propose\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"proposeEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint8\",\"name\":\"method\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"usdc\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"wonChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"pool\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"won\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"feeWon\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"expiresAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"payBy\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"number\",\"type\":\"bytes32\"}],\"internalType\":\"structChargeTypes.Quote\",\"name\":\"quote\",\"type\":\"tuple\"}],\"name\":\"quoteDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"quoter\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"maxWon_\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"raiseLimit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"wonBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"refundBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"refundSelf\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"refundToCredit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"reject\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"relay\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"token\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"txHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"logIndex\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"returnStray\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"seatAccepted\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"selfRefundAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setSigner\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"codeHash\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setSpender\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"name\":\"signers\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"}],\"name\":\"spend\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"spender\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"spenderCodeHash\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"strayReturned\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"totalCredited\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"totalHeld\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"treasury\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"unpauseDeposits\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"usdc\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"voidPauserReplacements\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"}],\"name\":\"withdrawCredit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"witness\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"won\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"wonChainId\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"ChangeApplied\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"ChangeCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"ChangeProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"wonBlockHash\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"bySigners\",\"type\":\"bool\"}],\"name\":\"Completed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"CompletionRejected\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"ContestAnswered\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"answerBy\",\"type\":\"uint64\"}],\"name\":\"Contested\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"CreditWithdrawn\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint8\",\"name\":\"method\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"expiresAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"payBy\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"number\",\"type\":\"bytes32\"}],\"name\":\"Deposited\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"paused\",\"type\":\"bool\"}],\"name\":\"DepositsPausedSet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"EmergencyExitProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitTaken\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"KeyChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"maxWon\",\"type\":\"uint256\"}],\"name\":\"LimitChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"PauserReplacementsVoided\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"}],\"name\":\"RatesChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"enumChargeDeposit.RefundReason\",\"name\":\"reason\",\"type\":\"uint8\"}],\"name\":\"RefundCredited\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"enumChargeDeposit.RefundReason\",\"name\":\"reason\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"wonBlockHash\",\"type\":\"bytes32\"}],\"name\":\"Refunded\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SeatAccepted\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SignerChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"spender\",\"type\":\"address\"}],\"name\":\"SpenderChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"Spent\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"token\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"txHash\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"logIndex\",\"type\":\"uint256\"}],\"name\":\"StrayReturned\",\"type\":\"event\"},{\"inputs\":[],\"name\":\"AlreadyDeposited\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"AlreadyReturned\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"DepositsPaused\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidAmount\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidParameters\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidQuote\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidState\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidTime\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"NothingStray\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Reentered\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"SignersNotDistinct\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"SpenderCodeChanged\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenBalanceMismatch\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenTransferFailed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Unauthorized\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"WrongChain\",\"type\":\"error\"}]",
}

// ChargedepositABI is the input ABI used to generate the binding from.
// Deprecated: Use ChargedepositMetaData.ABI instead.
var ChargedepositABI = ChargedepositMetaData.ABI

// Chargedeposit is an auto generated Go binding around an Ethereum contract.
type Chargedeposit struct {
	ChargedepositCaller     // Read-only binding to the contract
	ChargedepositTransactor // Write-only binding to the contract
	ChargedepositFilterer   // Log filterer for contract events
}

// ChargedepositCaller is an auto generated read-only Go binding around an Ethereum contract.
type ChargedepositCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// ChargedepositTransactor is an auto generated write-only Go binding around an Ethereum contract.
type ChargedepositTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// ChargedepositFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type ChargedepositFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// ChargedepositSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type ChargedepositSession struct {
	Contract     *Chargedeposit    // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// ChargedepositCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type ChargedepositCallerSession struct {
	Contract *ChargedepositCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts        // Call options to use throughout this session
}

// ChargedepositTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type ChargedepositTransactorSession struct {
	Contract     *ChargedepositTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts        // Transaction auth options to use throughout this session
}

// ChargedepositRaw is an auto generated low-level Go binding around an Ethereum contract.
type ChargedepositRaw struct {
	Contract *Chargedeposit // Generic contract binding to access the raw methods on
}

// ChargedepositCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type ChargedepositCallerRaw struct {
	Contract *ChargedepositCaller // Generic read-only contract binding to access the raw methods on
}

// ChargedepositTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type ChargedepositTransactorRaw struct {
	Contract *ChargedepositTransactor // Generic write-only contract binding to access the raw methods on
}

// NewChargedeposit creates a new instance of Chargedeposit, bound to a specific deployed contract.
func NewChargedeposit(address common.Address, backend bind.ContractBackend) (*Chargedeposit, error) {
	contract, err := bindChargedeposit(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Chargedeposit{ChargedepositCaller: ChargedepositCaller{contract: contract}, ChargedepositTransactor: ChargedepositTransactor{contract: contract}, ChargedepositFilterer: ChargedepositFilterer{contract: contract}}, nil
}

// NewChargedepositCaller creates a new read-only instance of Chargedeposit, bound to a specific deployed contract.
func NewChargedepositCaller(address common.Address, caller bind.ContractCaller) (*ChargedepositCaller, error) {
	contract, err := bindChargedeposit(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &ChargedepositCaller{contract: contract}, nil
}

// NewChargedepositTransactor creates a new write-only instance of Chargedeposit, bound to a specific deployed contract.
func NewChargedepositTransactor(address common.Address, transactor bind.ContractTransactor) (*ChargedepositTransactor, error) {
	contract, err := bindChargedeposit(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &ChargedepositTransactor{contract: contract}, nil
}

// NewChargedepositFilterer creates a new log filterer instance of Chargedeposit, bound to a specific deployed contract.
func NewChargedepositFilterer(address common.Address, filterer bind.ContractFilterer) (*ChargedepositFilterer, error) {
	contract, err := bindChargedeposit(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &ChargedepositFilterer{contract: contract}, nil
}

// bindChargedeposit binds a generic wrapper to an already deployed contract.
func bindChargedeposit(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := ChargedepositMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Chargedeposit *ChargedepositRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Chargedeposit.Contract.ChargedepositCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Chargedeposit *ChargedepositRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ChargedepositTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Chargedeposit *ChargedepositRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ChargedepositTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Chargedeposit *ChargedepositCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Chargedeposit.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Chargedeposit *ChargedepositTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Chargedeposit.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Chargedeposit *ChargedepositTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Chargedeposit.Contract.contract.Transact(opts, method, params...)
}

// ANSWERWINDOW is a free data retrieval call binding the contract method 0x05dfc472.
//
// Solidity: function ANSWER_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) ANSWERWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "ANSWER_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// ANSWERWINDOW is a free data retrieval call binding the contract method 0x05dfc472.
//
// Solidity: function ANSWER_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) ANSWERWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.ANSWERWINDOW(&_Chargedeposit.CallOpts)
}

// ANSWERWINDOW is a free data retrieval call binding the contract method 0x05dfc472.
//
// Solidity: function ANSWER_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) ANSWERWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.ANSWERWINDOW(&_Chargedeposit.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) CHANGEDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "CHANGE_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) CHANGEDELAY() (uint64, error) {
	return _Chargedeposit.Contract.CHANGEDELAY(&_Chargedeposit.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) CHANGEDELAY() (uint64, error) {
	return _Chargedeposit.Contract.CHANGEDELAY(&_Chargedeposit.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) CHANGEWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "CHANGE_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) CHANGEWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.CHANGEWINDOW(&_Chargedeposit.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) CHANGEWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.CHANGEWINDOW(&_Chargedeposit.CallOpts)
}

// CONTESTWINDOW is a free data retrieval call binding the contract method 0x3cb39682.
//
// Solidity: function CONTEST_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) CONTESTWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "CONTEST_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CONTESTWINDOW is a free data retrieval call binding the contract method 0x3cb39682.
//
// Solidity: function CONTEST_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) CONTESTWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.CONTESTWINDOW(&_Chargedeposit.CallOpts)
}

// CONTESTWINDOW is a free data retrieval call binding the contract method 0x3cb39682.
//
// Solidity: function CONTEST_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) CONTESTWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.CONTESTWINDOW(&_Chargedeposit.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) EMERGENCYDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "EMERGENCY_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) EMERGENCYDELAY() (uint64, error) {
	return _Chargedeposit.Contract.EMERGENCYDELAY(&_Chargedeposit.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) EMERGENCYDELAY() (uint64, error) {
	return _Chargedeposit.Contract.EMERGENCYDELAY(&_Chargedeposit.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) EMERGENCYWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "EMERGENCY_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) EMERGENCYWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.EMERGENCYWINDOW(&_Chargedeposit.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) EMERGENCYWINDOW() (uint64, error) {
	return _Chargedeposit.Contract.EMERGENCYWINDOW(&_Chargedeposit.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) LONGESTSIGNATURE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "LONGEST_SIGNATURE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) LONGESTSIGNATURE() (uint64, error) {
	return _Chargedeposit.Contract.LONGESTSIGNATURE(&_Chargedeposit.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) LONGESTSIGNATURE() (uint64, error) {
	return _Chargedeposit.Contract.LONGESTSIGNATURE(&_Chargedeposit.CallOpts)
}

// MAXQUOTELIFE is a free data retrieval call binding the contract method 0x87f70837.
//
// Solidity: function MAX_QUOTE_LIFE() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) MAXQUOTELIFE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "MAX_QUOTE_LIFE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// MAXQUOTELIFE is a free data retrieval call binding the contract method 0x87f70837.
//
// Solidity: function MAX_QUOTE_LIFE() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) MAXQUOTELIFE() (uint64, error) {
	return _Chargedeposit.Contract.MAXQUOTELIFE(&_Chargedeposit.CallOpts)
}

// MAXQUOTELIFE is a free data retrieval call binding the contract method 0x87f70837.
//
// Solidity: function MAX_QUOTE_LIFE() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) MAXQUOTELIFE() (uint64, error) {
	return _Chargedeposit.Contract.MAXQUOTELIFE(&_Chargedeposit.CallOpts)
}

// REJECTEDREFUNDDELAY is a free data retrieval call binding the contract method 0xdb318e3a.
//
// Solidity: function REJECTED_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) REJECTEDREFUNDDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "REJECTED_REFUND_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// REJECTEDREFUNDDELAY is a free data retrieval call binding the contract method 0xdb318e3a.
//
// Solidity: function REJECTED_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) REJECTEDREFUNDDELAY() (uint64, error) {
	return _Chargedeposit.Contract.REJECTEDREFUNDDELAY(&_Chargedeposit.CallOpts)
}

// REJECTEDREFUNDDELAY is a free data retrieval call binding the contract method 0xdb318e3a.
//
// Solidity: function REJECTED_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) REJECTEDREFUNDDELAY() (uint64, error) {
	return _Chargedeposit.Contract.REJECTEDREFUNDDELAY(&_Chargedeposit.CallOpts)
}

// SELFREFUNDDELAY is a free data retrieval call binding the contract method 0xb83c6c82.
//
// Solidity: function SELF_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) SELFREFUNDDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "SELF_REFUND_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// SELFREFUNDDELAY is a free data retrieval call binding the contract method 0xb83c6c82.
//
// Solidity: function SELF_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) SELFREFUNDDELAY() (uint64, error) {
	return _Chargedeposit.Contract.SELFREFUNDDELAY(&_Chargedeposit.CallOpts)
}

// SELFREFUNDDELAY is a free data retrieval call binding the contract method 0xb83c6c82.
//
// Solidity: function SELF_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) SELFREFUNDDELAY() (uint64, error) {
	return _Chargedeposit.Contract.SELFREFUNDDELAY(&_Chargedeposit.CallOpts)
}

// SIGNEDREFUNDDELAY is a free data retrieval call binding the contract method 0x631e5beb.
//
// Solidity: function SIGNED_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) SIGNEDREFUNDDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "SIGNED_REFUND_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// SIGNEDREFUNDDELAY is a free data retrieval call binding the contract method 0x631e5beb.
//
// Solidity: function SIGNED_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) SIGNEDREFUNDDELAY() (uint64, error) {
	return _Chargedeposit.Contract.SIGNEDREFUNDDELAY(&_Chargedeposit.CallOpts)
}

// SIGNEDREFUNDDELAY is a free data retrieval call binding the contract method 0x631e5beb.
//
// Solidity: function SIGNED_REFUND_DELAY() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) SIGNEDREFUNDDELAY() (uint64, error) {
	return _Chargedeposit.Contract.SIGNEDREFUNDDELAY(&_Chargedeposit.CallOpts)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) AcceptSeatDigest(opts *bind.CallOpts, index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "acceptSeatDigest", index, to, salt, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.AcceptSeatDigest(&_Chargedeposit.CallOpts, index, to, salt, until)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.AcceptSeatDigest(&_Chargedeposit.CallOpts, index, to, salt, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) ActionDigest(opts *bind.CallOpts, kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "actionDigest", kind, subject, round, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.ActionDigest(&_Chargedeposit.CallOpts, kind, subject, round, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.ActionDigest(&_Chargedeposit.CallOpts, kind, subject, round, until)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) ActionOf(opts *bind.CallOpts, kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "actionOf", kind, arguments, salt)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Chargedeposit *ChargedepositSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Chargedeposit.Contract.ActionOf(&_Chargedeposit.CallOpts, kind, arguments, salt)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Chargedeposit.Contract.ActionOf(&_Chargedeposit.CallOpts, kind, arguments, salt)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) ChainId(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "chainId")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) ChainId() (*big.Int, error) {
	return _Chargedeposit.Contract.ChainId(&_Chargedeposit.CallOpts)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) ChainId() (*big.Int, error) {
	return _Chargedeposit.Contract.ChainId(&_Chargedeposit.CallOpts)
}

// ContestDigest is a free data retrieval call binding the contract method 0x891549dc.
//
// Solidity: function contestDigest(bytes32 id, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) ContestDigest(opts *bind.CallOpts, id [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "contestDigest", id, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ContestDigest is a free data retrieval call binding the contract method 0x891549dc.
//
// Solidity: function contestDigest(bytes32 id, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) ContestDigest(id [32]byte, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.ContestDigest(&_Chargedeposit.CallOpts, id, until)
}

// ContestDigest is a free data retrieval call binding the contract method 0x891549dc.
//
// Solidity: function contestDigest(bytes32 id, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) ContestDigest(id [32]byte, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.ContestDigest(&_Chargedeposit.CallOpts, id, until)
}

// CreditOf is a free data retrieval call binding the contract method 0x75807250.
//
// Solidity: function creditOf(address ) view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) CreditOf(opts *bind.CallOpts, arg0 common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "creditOf", arg0)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// CreditOf is a free data retrieval call binding the contract method 0x75807250.
//
// Solidity: function creditOf(address ) view returns(uint256)
func (_Chargedeposit *ChargedepositSession) CreditOf(arg0 common.Address) (*big.Int, error) {
	return _Chargedeposit.Contract.CreditOf(&_Chargedeposit.CallOpts, arg0)
}

// CreditOf is a free data retrieval call binding the contract method 0x75807250.
//
// Solidity: function creditOf(address ) view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) CreditOf(arg0 common.Address) (*big.Int, error) {
	return _Chargedeposit.Contract.CreditOf(&_Chargedeposit.CallOpts, arg0)
}

// DepositOf is a free data retrieval call binding the contract method 0xcca304de.
//
// Solidity: function depositOf(bytes32 id) view returns((address,address,uint256,uint256,uint256,uint256,uint64,uint64,uint64,uint64,uint64,uint32,bool,bool,uint8))
func (_Chargedeposit *ChargedepositCaller) DepositOf(opts *bind.CallOpts, id [32]byte) (ChargeDepositDeposit, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "depositOf", id)

	if err != nil {
		return *new(ChargeDepositDeposit), err
	}

	out0 := *abi.ConvertType(out[0], new(ChargeDepositDeposit)).(*ChargeDepositDeposit)

	return out0, err

}

// DepositOf is a free data retrieval call binding the contract method 0xcca304de.
//
// Solidity: function depositOf(bytes32 id) view returns((address,address,uint256,uint256,uint256,uint256,uint64,uint64,uint64,uint64,uint64,uint32,bool,bool,uint8))
func (_Chargedeposit *ChargedepositSession) DepositOf(id [32]byte) (ChargeDepositDeposit, error) {
	return _Chargedeposit.Contract.DepositOf(&_Chargedeposit.CallOpts, id)
}

// DepositOf is a free data retrieval call binding the contract method 0xcca304de.
//
// Solidity: function depositOf(bytes32 id) view returns((address,address,uint256,uint256,uint256,uint256,uint64,uint64,uint64,uint64,uint64,uint32,bool,bool,uint8))
func (_Chargedeposit *ChargedepositCallerSession) DepositOf(id [32]byte) (ChargeDepositDeposit, error) {
	return _Chargedeposit.Contract.DepositOf(&_Chargedeposit.CallOpts, id)
}

// DepositsPaused is a free data retrieval call binding the contract method 0x60da3e83.
//
// Solidity: function depositsPaused() view returns(bool)
func (_Chargedeposit *ChargedepositCaller) DepositsPaused(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "depositsPaused")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// DepositsPaused is a free data retrieval call binding the contract method 0x60da3e83.
//
// Solidity: function depositsPaused() view returns(bool)
func (_Chargedeposit *ChargedepositSession) DepositsPaused() (bool, error) {
	return _Chargedeposit.Contract.DepositsPaused(&_Chargedeposit.CallOpts)
}

// DepositsPaused is a free data retrieval call binding the contract method 0x60da3e83.
//
// Solidity: function depositsPaused() view returns(bool)
func (_Chargedeposit *ChargedepositCallerSession) DepositsPaused() (bool, error) {
	return _Chargedeposit.Contract.DepositsPaused(&_Chargedeposit.CallOpts)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) DomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "domainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) DomainSeparator() ([32]byte, error) {
	return _Chargedeposit.Contract.DomainSeparator(&_Chargedeposit.CallOpts)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) DomainSeparator() ([32]byte, error) {
	return _Chargedeposit.Contract.DomainSeparator(&_Chargedeposit.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Chargedeposit *ChargedepositCaller) EmergencyExitStatus(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "emergencyExitStatus")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Chargedeposit *ChargedepositSession) EmergencyExitStatus() (uint8, error) {
	return _Chargedeposit.Contract.EmergencyExitStatus(&_Chargedeposit.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Chargedeposit *ChargedepositCallerSession) EmergencyExitStatus() (uint8, error) {
	return _Chargedeposit.Contract.EmergencyExitStatus(&_Chargedeposit.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) ExitProposedAt(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "exitProposedAt")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Chargedeposit *ChargedepositSession) ExitProposedAt() (uint64, error) {
	return _Chargedeposit.Contract.ExitProposedAt(&_Chargedeposit.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) ExitProposedAt() (uint64, error) {
	return _Chargedeposit.Contract.ExitProposedAt(&_Chargedeposit.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) ExitRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "exitRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) ExitRound() (*big.Int, error) {
	return _Chargedeposit.Contract.ExitRound(&_Chargedeposit.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) ExitRound() (*big.Int, error) {
	return _Chargedeposit.Contract.ExitRound(&_Chargedeposit.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) Generation(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "generation")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) Generation() (*big.Int, error) {
	return _Chargedeposit.Contract.Generation(&_Chargedeposit.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) Generation() (*big.Int, error) {
	return _Chargedeposit.Contract.Generation(&_Chargedeposit.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) MaxRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "maxRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) MaxRate() (*big.Int, error) {
	return _Chargedeposit.Contract.MaxRate(&_Chargedeposit.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) MaxRate() (*big.Int, error) {
	return _Chargedeposit.Contract.MaxRate(&_Chargedeposit.CallOpts)
}

// MaxWon is a free data retrieval call binding the contract method 0xddce0905.
//
// Solidity: function maxWon() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) MaxWon(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "maxWon")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MaxWon is a free data retrieval call binding the contract method 0xddce0905.
//
// Solidity: function maxWon() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) MaxWon() (*big.Int, error) {
	return _Chargedeposit.Contract.MaxWon(&_Chargedeposit.CallOpts)
}

// MaxWon is a free data retrieval call binding the contract method 0xddce0905.
//
// Solidity: function maxWon() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) MaxWon() (*big.Int, error) {
	return _Chargedeposit.Contract.MaxWon(&_Chargedeposit.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) MinRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "minRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) MinRate() (*big.Int, error) {
	return _Chargedeposit.Contract.MinRate(&_Chargedeposit.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) MinRate() (*big.Int, error) {
	return _Chargedeposit.Contract.MinRate(&_Chargedeposit.CallOpts)
}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) MinWon(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "minWon")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) MinWon() (*big.Int, error) {
	return _Chargedeposit.Contract.MinWon(&_Chargedeposit.CallOpts)
}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) MinWon() (*big.Int, error) {
	return _Chargedeposit.Contract.MinWon(&_Chargedeposit.CallOpts)
}

// PaidDigest is a free data retrieval call binding the contract method 0x10206a4c.
//
// Solidity: function paidDigest(bytes32 id, bytes32 wonBlockHash, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) PaidDigest(opts *bind.CallOpts, id [32]byte, wonBlockHash [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "paidDigest", id, wonBlockHash, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// PaidDigest is a free data retrieval call binding the contract method 0x10206a4c.
//
// Solidity: function paidDigest(bytes32 id, bytes32 wonBlockHash, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) PaidDigest(id [32]byte, wonBlockHash [32]byte, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.PaidDigest(&_Chargedeposit.CallOpts, id, wonBlockHash, until)
}

// PaidDigest is a free data retrieval call binding the contract method 0x10206a4c.
//
// Solidity: function paidDigest(bytes32 id, bytes32 wonBlockHash, uint256 until) view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) PaidDigest(id [32]byte, wonBlockHash [32]byte, until *big.Int) ([32]byte, error) {
	return _Chargedeposit.Contract.PaidDigest(&_Chargedeposit.CallOpts, id, wonBlockHash, until)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) PauseRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "pauseRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) PauseRound() (*big.Int, error) {
	return _Chargedeposit.Contract.PauseRound(&_Chargedeposit.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) PauseRound() (*big.Int, error) {
	return _Chargedeposit.Contract.PauseRound(&_Chargedeposit.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Pauser(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "pauser")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Chargedeposit *ChargedepositSession) Pauser() (common.Address, error) {
	return _Chargedeposit.Contract.Pauser(&_Chargedeposit.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Pauser() (common.Address, error) {
	return _Chargedeposit.Contract.Pauser(&_Chargedeposit.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) PauserRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "pauserRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) PauserRound() (*big.Int, error) {
	return _Chargedeposit.Contract.PauserRound(&_Chargedeposit.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) PauserRound() (*big.Int, error) {
	return _Chargedeposit.Contract.PauserRound(&_Chargedeposit.CallOpts)
}

// Pool is a free data retrieval call binding the contract method 0x16f0115b.
//
// Solidity: function pool() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Pool(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "pool")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Pool is a free data retrieval call binding the contract method 0x16f0115b.
//
// Solidity: function pool() view returns(address)
func (_Chargedeposit *ChargedepositSession) Pool() (common.Address, error) {
	return _Chargedeposit.Contract.Pool(&_Chargedeposit.CallOpts)
}

// Pool is a free data retrieval call binding the contract method 0x16f0115b.
//
// Solidity: function pool() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Pool() (common.Address, error) {
	return _Chargedeposit.Contract.Pool(&_Chargedeposit.CallOpts)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) ProposalRound(opts *bind.CallOpts, kind [32]byte, arguments []byte) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "proposalRound", kind, arguments)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Chargedeposit *ChargedepositSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Chargedeposit.Contract.ProposalRound(&_Chargedeposit.CallOpts, kind, arguments)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Chargedeposit.Contract.ProposalRound(&_Chargedeposit.CallOpts, kind, arguments)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Chargedeposit *ChargedepositCaller) ProposalStatus(opts *bind.CallOpts, action [32]byte) (uint8, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "proposalStatus", action)

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Chargedeposit *ChargedepositSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Chargedeposit.Contract.ProposalStatus(&_Chargedeposit.CallOpts, action)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Chargedeposit *ChargedepositCallerSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Chargedeposit.Contract.ProposalStatus(&_Chargedeposit.CallOpts, action)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Chargedeposit *ChargedepositCaller) Proposals(opts *bind.CallOpts, arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "proposals", arg0)

	outstruct := new(struct {
		ProposedAt uint64
		State      uint8
		Replaces   uint8
		Round      *big.Int
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.ProposedAt = *abi.ConvertType(out[0], new(uint64)).(*uint64)
	outstruct.State = *abi.ConvertType(out[1], new(uint8)).(*uint8)
	outstruct.Replaces = *abi.ConvertType(out[2], new(uint8)).(*uint8)
	outstruct.Round = *abi.ConvertType(out[3], new(*big.Int)).(**big.Int)

	return *outstruct, err

}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Chargedeposit *ChargedepositSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Chargedeposit.Contract.Proposals(&_Chargedeposit.CallOpts, arg0)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Chargedeposit *ChargedepositCallerSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Chargedeposit.Contract.Proposals(&_Chargedeposit.CallOpts, arg0)
}

// QuoteDigest is a free data retrieval call binding the contract method 0xe63032fd.
//
// Solidity: function quoteDigest((uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote) view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) QuoteDigest(opts *bind.CallOpts, quote ChargeTypesQuote) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "quoteDigest", quote)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// QuoteDigest is a free data retrieval call binding the contract method 0xe63032fd.
//
// Solidity: function quoteDigest((uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote) view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) QuoteDigest(quote ChargeTypesQuote) ([32]byte, error) {
	return _Chargedeposit.Contract.QuoteDigest(&_Chargedeposit.CallOpts, quote)
}

// QuoteDigest is a free data retrieval call binding the contract method 0xe63032fd.
//
// Solidity: function quoteDigest((uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote) view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) QuoteDigest(quote ChargeTypesQuote) ([32]byte, error) {
	return _Chargedeposit.Contract.QuoteDigest(&_Chargedeposit.CallOpts, quote)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Quoter(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "quoter")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Chargedeposit *ChargedepositSession) Quoter() (common.Address, error) {
	return _Chargedeposit.Contract.Quoter(&_Chargedeposit.CallOpts)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Quoter() (common.Address, error) {
	return _Chargedeposit.Contract.Quoter(&_Chargedeposit.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Relay(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "relay")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Chargedeposit *ChargedepositSession) Relay() (common.Address, error) {
	return _Chargedeposit.Contract.Relay(&_Chargedeposit.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Relay() (common.Address, error) {
	return _Chargedeposit.Contract.Relay(&_Chargedeposit.CallOpts)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Chargedeposit *ChargedepositCaller) SeatAccepted(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "seatAccepted", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Chargedeposit *ChargedepositSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Chargedeposit.Contract.SeatAccepted(&_Chargedeposit.CallOpts, arg0)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Chargedeposit *ChargedepositCallerSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Chargedeposit.Contract.SeatAccepted(&_Chargedeposit.CallOpts, arg0)
}

// SelfRefundAt is a free data retrieval call binding the contract method 0xe745cd79.
//
// Solidity: function selfRefundAt(bytes32 id) view returns(uint64)
func (_Chargedeposit *ChargedepositCaller) SelfRefundAt(opts *bind.CallOpts, id [32]byte) (uint64, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "selfRefundAt", id)

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// SelfRefundAt is a free data retrieval call binding the contract method 0xe745cd79.
//
// Solidity: function selfRefundAt(bytes32 id) view returns(uint64)
func (_Chargedeposit *ChargedepositSession) SelfRefundAt(id [32]byte) (uint64, error) {
	return _Chargedeposit.Contract.SelfRefundAt(&_Chargedeposit.CallOpts, id)
}

// SelfRefundAt is a free data retrieval call binding the contract method 0xe745cd79.
//
// Solidity: function selfRefundAt(bytes32 id) view returns(uint64)
func (_Chargedeposit *ChargedepositCallerSession) SelfRefundAt(id [32]byte) (uint64, error) {
	return _Chargedeposit.Contract.SelfRefundAt(&_Chargedeposit.CallOpts, id)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Chargedeposit *ChargedepositCaller) Signers(opts *bind.CallOpts, arg0 *big.Int) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "signers", arg0)

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Chargedeposit *ChargedepositSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Chargedeposit.Contract.Signers(&_Chargedeposit.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Chargedeposit.Contract.Signers(&_Chargedeposit.CallOpts, arg0)
}

// Spender is a free data retrieval call binding the contract method 0xe8edc816.
//
// Solidity: function spender() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Spender(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "spender")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Spender is a free data retrieval call binding the contract method 0xe8edc816.
//
// Solidity: function spender() view returns(address)
func (_Chargedeposit *ChargedepositSession) Spender() (common.Address, error) {
	return _Chargedeposit.Contract.Spender(&_Chargedeposit.CallOpts)
}

// Spender is a free data retrieval call binding the contract method 0xe8edc816.
//
// Solidity: function spender() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Spender() (common.Address, error) {
	return _Chargedeposit.Contract.Spender(&_Chargedeposit.CallOpts)
}

// SpenderCodeHash is a free data retrieval call binding the contract method 0x1defe756.
//
// Solidity: function spenderCodeHash() view returns(bytes32)
func (_Chargedeposit *ChargedepositCaller) SpenderCodeHash(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "spenderCodeHash")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// SpenderCodeHash is a free data retrieval call binding the contract method 0x1defe756.
//
// Solidity: function spenderCodeHash() view returns(bytes32)
func (_Chargedeposit *ChargedepositSession) SpenderCodeHash() ([32]byte, error) {
	return _Chargedeposit.Contract.SpenderCodeHash(&_Chargedeposit.CallOpts)
}

// SpenderCodeHash is a free data retrieval call binding the contract method 0x1defe756.
//
// Solidity: function spenderCodeHash() view returns(bytes32)
func (_Chargedeposit *ChargedepositCallerSession) SpenderCodeHash() ([32]byte, error) {
	return _Chargedeposit.Contract.SpenderCodeHash(&_Chargedeposit.CallOpts)
}

// StrayReturned is a free data retrieval call binding the contract method 0x11f609c6.
//
// Solidity: function strayReturned(bytes32 ) view returns(bool)
func (_Chargedeposit *ChargedepositCaller) StrayReturned(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "strayReturned", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// StrayReturned is a free data retrieval call binding the contract method 0x11f609c6.
//
// Solidity: function strayReturned(bytes32 ) view returns(bool)
func (_Chargedeposit *ChargedepositSession) StrayReturned(arg0 [32]byte) (bool, error) {
	return _Chargedeposit.Contract.StrayReturned(&_Chargedeposit.CallOpts, arg0)
}

// StrayReturned is a free data retrieval call binding the contract method 0x11f609c6.
//
// Solidity: function strayReturned(bytes32 ) view returns(bool)
func (_Chargedeposit *ChargedepositCallerSession) StrayReturned(arg0 [32]byte) (bool, error) {
	return _Chargedeposit.Contract.StrayReturned(&_Chargedeposit.CallOpts, arg0)
}

// TotalCredited is a free data retrieval call binding the contract method 0x067b23c3.
//
// Solidity: function totalCredited() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) TotalCredited(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "totalCredited")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// TotalCredited is a free data retrieval call binding the contract method 0x067b23c3.
//
// Solidity: function totalCredited() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) TotalCredited() (*big.Int, error) {
	return _Chargedeposit.Contract.TotalCredited(&_Chargedeposit.CallOpts)
}

// TotalCredited is a free data retrieval call binding the contract method 0x067b23c3.
//
// Solidity: function totalCredited() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) TotalCredited() (*big.Int, error) {
	return _Chargedeposit.Contract.TotalCredited(&_Chargedeposit.CallOpts)
}

// TotalHeld is a free data retrieval call binding the contract method 0xf43cc773.
//
// Solidity: function totalHeld() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) TotalHeld(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "totalHeld")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// TotalHeld is a free data retrieval call binding the contract method 0xf43cc773.
//
// Solidity: function totalHeld() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) TotalHeld() (*big.Int, error) {
	return _Chargedeposit.Contract.TotalHeld(&_Chargedeposit.CallOpts)
}

// TotalHeld is a free data retrieval call binding the contract method 0xf43cc773.
//
// Solidity: function totalHeld() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) TotalHeld() (*big.Int, error) {
	return _Chargedeposit.Contract.TotalHeld(&_Chargedeposit.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Treasury(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "treasury")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Chargedeposit *ChargedepositSession) Treasury() (common.Address, error) {
	return _Chargedeposit.Contract.Treasury(&_Chargedeposit.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Treasury() (common.Address, error) {
	return _Chargedeposit.Contract.Treasury(&_Chargedeposit.CallOpts)
}

// Usdc is a free data retrieval call binding the contract method 0x3e413bee.
//
// Solidity: function usdc() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Usdc(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "usdc")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Usdc is a free data retrieval call binding the contract method 0x3e413bee.
//
// Solidity: function usdc() view returns(address)
func (_Chargedeposit *ChargedepositSession) Usdc() (common.Address, error) {
	return _Chargedeposit.Contract.Usdc(&_Chargedeposit.CallOpts)
}

// Usdc is a free data retrieval call binding the contract method 0x3e413bee.
//
// Solidity: function usdc() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Usdc() (common.Address, error) {
	return _Chargedeposit.Contract.Usdc(&_Chargedeposit.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Witness(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "witness")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Chargedeposit *ChargedepositSession) Witness() (common.Address, error) {
	return _Chargedeposit.Contract.Witness(&_Chargedeposit.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Witness() (common.Address, error) {
	return _Chargedeposit.Contract.Witness(&_Chargedeposit.CallOpts)
}

// Won is a free data retrieval call binding the contract method 0x12c8052f.
//
// Solidity: function won() view returns(address)
func (_Chargedeposit *ChargedepositCaller) Won(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "won")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Won is a free data retrieval call binding the contract method 0x12c8052f.
//
// Solidity: function won() view returns(address)
func (_Chargedeposit *ChargedepositSession) Won() (common.Address, error) {
	return _Chargedeposit.Contract.Won(&_Chargedeposit.CallOpts)
}

// Won is a free data retrieval call binding the contract method 0x12c8052f.
//
// Solidity: function won() view returns(address)
func (_Chargedeposit *ChargedepositCallerSession) Won() (common.Address, error) {
	return _Chargedeposit.Contract.Won(&_Chargedeposit.CallOpts)
}

// WonChainId is a free data retrieval call binding the contract method 0x72023e61.
//
// Solidity: function wonChainId() view returns(uint256)
func (_Chargedeposit *ChargedepositCaller) WonChainId(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Chargedeposit.contract.Call(opts, &out, "wonChainId")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// WonChainId is a free data retrieval call binding the contract method 0x72023e61.
//
// Solidity: function wonChainId() view returns(uint256)
func (_Chargedeposit *ChargedepositSession) WonChainId() (*big.Int, error) {
	return _Chargedeposit.Contract.WonChainId(&_Chargedeposit.CallOpts)
}

// WonChainId is a free data retrieval call binding the contract method 0x72023e61.
//
// Solidity: function wonChainId() view returns(uint256)
func (_Chargedeposit *ChargedepositCallerSession) WonChainId() (*big.Int, error) {
	return _Chargedeposit.Contract.WonChainId(&_Chargedeposit.CallOpts)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositTransactor) AcceptSeat(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "acceptSeat", index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.AcceptSeat(&_Chargedeposit.TransactOpts, index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositTransactorSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.AcceptSeat(&_Chargedeposit.TransactOpts, index, to, salt, until, signature)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) CancelEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "cancelEmergencyExit", until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.CancelEmergencyExit(&_Chargedeposit.TransactOpts, until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.CancelEmergencyExit(&_Chargedeposit.TransactOpts, until, signatures)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositTransactor) CancelProposal(opts *bind.TransactOpts, action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "cancelProposal", action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.CancelProposal(&_Chargedeposit.TransactOpts, action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositTransactorSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.CancelProposal(&_Chargedeposit.TransactOpts, action, until, signature)
}

// ClearSpender is a paid mutator transaction binding the contract method 0xf692b720.
//
// Solidity: function clearSpender() returns()
func (_Chargedeposit *ChargedepositTransactor) ClearSpender(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "clearSpender")
}

// ClearSpender is a paid mutator transaction binding the contract method 0xf692b720.
//
// Solidity: function clearSpender() returns()
func (_Chargedeposit *ChargedepositSession) ClearSpender() (*types.Transaction, error) {
	return _Chargedeposit.Contract.ClearSpender(&_Chargedeposit.TransactOpts)
}

// ClearSpender is a paid mutator transaction binding the contract method 0xf692b720.
//
// Solidity: function clearSpender() returns()
func (_Chargedeposit *ChargedepositTransactorSession) ClearSpender() (*types.Transaction, error) {
	return _Chargedeposit.Contract.ClearSpender(&_Chargedeposit.TransactOpts)
}

// Complete is a paid mutator transaction binding the contract method 0xffd3f16c.
//
// Solidity: function complete(bytes32 id, bytes32 wonBlockHash, uint256 until, bytes witnessSignature) returns()
func (_Chargedeposit *ChargedepositTransactor) Complete(opts *bind.TransactOpts, id [32]byte, wonBlockHash [32]byte, until *big.Int, witnessSignature []byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "complete", id, wonBlockHash, until, witnessSignature)
}

// Complete is a paid mutator transaction binding the contract method 0xffd3f16c.
//
// Solidity: function complete(bytes32 id, bytes32 wonBlockHash, uint256 until, bytes witnessSignature) returns()
func (_Chargedeposit *ChargedepositSession) Complete(id [32]byte, wonBlockHash [32]byte, until *big.Int, witnessSignature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Complete(&_Chargedeposit.TransactOpts, id, wonBlockHash, until, witnessSignature)
}

// Complete is a paid mutator transaction binding the contract method 0xffd3f16c.
//
// Solidity: function complete(bytes32 id, bytes32 wonBlockHash, uint256 until, bytes witnessSignature) returns()
func (_Chargedeposit *ChargedepositTransactorSession) Complete(id [32]byte, wonBlockHash [32]byte, until *big.Int, witnessSignature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Complete(&_Chargedeposit.TransactOpts, id, wonBlockHash, until, witnessSignature)
}

// CompleteBySigners is a paid mutator transaction binding the contract method 0xef56d3c6.
//
// Solidity: function completeBySigners(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) CompleteBySigners(opts *bind.TransactOpts, id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "completeBySigners", id, until, signatures)
}

// CompleteBySigners is a paid mutator transaction binding the contract method 0xef56d3c6.
//
// Solidity: function completeBySigners(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) CompleteBySigners(id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.CompleteBySigners(&_Chargedeposit.TransactOpts, id, until, signatures)
}

// CompleteBySigners is a paid mutator transaction binding the contract method 0xef56d3c6.
//
// Solidity: function completeBySigners(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) CompleteBySigners(id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.CompleteBySigners(&_Chargedeposit.TransactOpts, id, until, signatures)
}

// ConfirmPaid is a paid mutator transaction binding the contract method 0xce2ec1ca.
//
// Solidity: function confirmPaid(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) ConfirmPaid(opts *bind.TransactOpts, id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "confirmPaid", id, until, signatures)
}

// ConfirmPaid is a paid mutator transaction binding the contract method 0xce2ec1ca.
//
// Solidity: function confirmPaid(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) ConfirmPaid(id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ConfirmPaid(&_Chargedeposit.TransactOpts, id, until, signatures)
}

// ConfirmPaid is a paid mutator transaction binding the contract method 0xce2ec1ca.
//
// Solidity: function confirmPaid(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) ConfirmPaid(id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ConfirmPaid(&_Chargedeposit.TransactOpts, id, until, signatures)
}

// Contest is a paid mutator transaction binding the contract method 0x09e8c107.
//
// Solidity: function contest(bytes32 id, uint256 until, bytes payerSignature) returns()
func (_Chargedeposit *ChargedepositTransactor) Contest(opts *bind.TransactOpts, id [32]byte, until *big.Int, payerSignature []byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "contest", id, until, payerSignature)
}

// Contest is a paid mutator transaction binding the contract method 0x09e8c107.
//
// Solidity: function contest(bytes32 id, uint256 until, bytes payerSignature) returns()
func (_Chargedeposit *ChargedepositSession) Contest(id [32]byte, until *big.Int, payerSignature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Contest(&_Chargedeposit.TransactOpts, id, until, payerSignature)
}

// Contest is a paid mutator transaction binding the contract method 0x09e8c107.
//
// Solidity: function contest(bytes32 id, uint256 until, bytes payerSignature) returns()
func (_Chargedeposit *ChargedepositTransactorSession) Contest(id [32]byte, until *big.Int, payerSignature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Contest(&_Chargedeposit.TransactOpts, id, until, payerSignature)
}

// DepositWithAuthorization is a paid mutator transaction binding the contract method 0x0ec6fd52.
//
// Solidity: function depositWithAuthorization((uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote, bytes quoteSignature, bytes authorization) returns(bytes32 id)
func (_Chargedeposit *ChargedepositTransactor) DepositWithAuthorization(opts *bind.TransactOpts, quote ChargeTypesQuote, quoteSignature []byte, authorization []byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "depositWithAuthorization", quote, quoteSignature, authorization)
}

// DepositWithAuthorization is a paid mutator transaction binding the contract method 0x0ec6fd52.
//
// Solidity: function depositWithAuthorization((uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote, bytes quoteSignature, bytes authorization) returns(bytes32 id)
func (_Chargedeposit *ChargedepositSession) DepositWithAuthorization(quote ChargeTypesQuote, quoteSignature []byte, authorization []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.DepositWithAuthorization(&_Chargedeposit.TransactOpts, quote, quoteSignature, authorization)
}

// DepositWithAuthorization is a paid mutator transaction binding the contract method 0x0ec6fd52.
//
// Solidity: function depositWithAuthorization((uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote, bytes quoteSignature, bytes authorization) returns(bytes32 id)
func (_Chargedeposit *ChargedepositTransactorSession) DepositWithAuthorization(quote ChargeTypesQuote, quoteSignature []byte, authorization []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.DepositWithAuthorization(&_Chargedeposit.TransactOpts, quote, quoteSignature, authorization)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Chargedeposit *ChargedepositTransactor) DisableKey(opts *bind.TransactOpts, which uint8) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "disableKey", which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Chargedeposit *ChargedepositSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Chargedeposit.Contract.DisableKey(&_Chargedeposit.TransactOpts, which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Chargedeposit *ChargedepositTransactorSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Chargedeposit.Contract.DisableKey(&_Chargedeposit.TransactOpts, which)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0xf1629ce5.
//
// Solidity: function emergencyExit(bytes32[] ids) returns()
func (_Chargedeposit *ChargedepositTransactor) EmergencyExit(opts *bind.TransactOpts, ids [][32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "emergencyExit", ids)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0xf1629ce5.
//
// Solidity: function emergencyExit(bytes32[] ids) returns()
func (_Chargedeposit *ChargedepositSession) EmergencyExit(ids [][32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.EmergencyExit(&_Chargedeposit.TransactOpts, ids)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0xf1629ce5.
//
// Solidity: function emergencyExit(bytes32[] ids) returns()
func (_Chargedeposit *ChargedepositTransactorSession) EmergencyExit(ids [][32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.EmergencyExit(&_Chargedeposit.TransactOpts, ids)
}

// LowerLimit is a paid mutator transaction binding the contract method 0xb5cc9ad2.
//
// Solidity: function lowerLimit(uint256 maxWon_) returns()
func (_Chargedeposit *ChargedepositTransactor) LowerLimit(opts *bind.TransactOpts, maxWon_ *big.Int) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "lowerLimit", maxWon_)
}

// LowerLimit is a paid mutator transaction binding the contract method 0xb5cc9ad2.
//
// Solidity: function lowerLimit(uint256 maxWon_) returns()
func (_Chargedeposit *ChargedepositSession) LowerLimit(maxWon_ *big.Int) (*types.Transaction, error) {
	return _Chargedeposit.Contract.LowerLimit(&_Chargedeposit.TransactOpts, maxWon_)
}

// LowerLimit is a paid mutator transaction binding the contract method 0xb5cc9ad2.
//
// Solidity: function lowerLimit(uint256 maxWon_) returns()
func (_Chargedeposit *ChargedepositTransactorSession) LowerLimit(maxWon_ *big.Int) (*types.Transaction, error) {
	return _Chargedeposit.Contract.LowerLimit(&_Chargedeposit.TransactOpts, maxWon_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Chargedeposit *ChargedepositTransactor) NarrowRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "narrowRates", minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Chargedeposit *ChargedepositSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Chargedeposit.Contract.NarrowRates(&_Chargedeposit.TransactOpts, minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Chargedeposit *ChargedepositTransactorSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Chargedeposit.Contract.NarrowRates(&_Chargedeposit.TransactOpts, minRate_, maxRate_)
}

// PauseDeposits is a paid mutator transaction binding the contract method 0x02191980.
//
// Solidity: function pauseDeposits() returns()
func (_Chargedeposit *ChargedepositTransactor) PauseDeposits(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "pauseDeposits")
}

// PauseDeposits is a paid mutator transaction binding the contract method 0x02191980.
//
// Solidity: function pauseDeposits() returns()
func (_Chargedeposit *ChargedepositSession) PauseDeposits() (*types.Transaction, error) {
	return _Chargedeposit.Contract.PauseDeposits(&_Chargedeposit.TransactOpts)
}

// PauseDeposits is a paid mutator transaction binding the contract method 0x02191980.
//
// Solidity: function pauseDeposits() returns()
func (_Chargedeposit *ChargedepositTransactorSession) PauseDeposits() (*types.Transaction, error) {
	return _Chargedeposit.Contract.PauseDeposits(&_Chargedeposit.TransactOpts)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Chargedeposit *ChargedepositTransactor) Propose(opts *bind.TransactOpts, kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "propose", kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Chargedeposit *ChargedepositSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Propose(&_Chargedeposit.TransactOpts, kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Chargedeposit *ChargedepositTransactorSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Propose(&_Chargedeposit.TransactOpts, kind, arguments, salt, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) ProposeEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "proposeEmergencyExit", until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ProposeEmergencyExit(&_Chargedeposit.TransactOpts, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ProposeEmergencyExit(&_Chargedeposit.TransactOpts, until, signatures)
}

// RaiseLimit is a paid mutator transaction binding the contract method 0xa9373000.
//
// Solidity: function raiseLimit(uint256 maxWon_, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactor) RaiseLimit(opts *bind.TransactOpts, maxWon_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "raiseLimit", maxWon_, salt)
}

// RaiseLimit is a paid mutator transaction binding the contract method 0xa9373000.
//
// Solidity: function raiseLimit(uint256 maxWon_, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositSession) RaiseLimit(maxWon_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RaiseLimit(&_Chargedeposit.TransactOpts, maxWon_, salt)
}

// RaiseLimit is a paid mutator transaction binding the contract method 0xa9373000.
//
// Solidity: function raiseLimit(uint256 maxWon_, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactorSession) RaiseLimit(maxWon_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RaiseLimit(&_Chargedeposit.TransactOpts, maxWon_, salt)
}

// RefundBySigners is a paid mutator transaction binding the contract method 0xab57c0d6.
//
// Solidity: function refundBySigners(bytes32 id, bytes32 wonBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) RefundBySigners(opts *bind.TransactOpts, id [32]byte, wonBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "refundBySigners", id, wonBlockHash, until, signatures)
}

// RefundBySigners is a paid mutator transaction binding the contract method 0xab57c0d6.
//
// Solidity: function refundBySigners(bytes32 id, bytes32 wonBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) RefundBySigners(id [32]byte, wonBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RefundBySigners(&_Chargedeposit.TransactOpts, id, wonBlockHash, until, signatures)
}

// RefundBySigners is a paid mutator transaction binding the contract method 0xab57c0d6.
//
// Solidity: function refundBySigners(bytes32 id, bytes32 wonBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) RefundBySigners(id [32]byte, wonBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RefundBySigners(&_Chargedeposit.TransactOpts, id, wonBlockHash, until, signatures)
}

// RefundSelf is a paid mutator transaction binding the contract method 0x9511d7ec.
//
// Solidity: function refundSelf(bytes32 id) returns()
func (_Chargedeposit *ChargedepositTransactor) RefundSelf(opts *bind.TransactOpts, id [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "refundSelf", id)
}

// RefundSelf is a paid mutator transaction binding the contract method 0x9511d7ec.
//
// Solidity: function refundSelf(bytes32 id) returns()
func (_Chargedeposit *ChargedepositSession) RefundSelf(id [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RefundSelf(&_Chargedeposit.TransactOpts, id)
}

// RefundSelf is a paid mutator transaction binding the contract method 0x9511d7ec.
//
// Solidity: function refundSelf(bytes32 id) returns()
func (_Chargedeposit *ChargedepositTransactorSession) RefundSelf(id [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RefundSelf(&_Chargedeposit.TransactOpts, id)
}

// RefundToCredit is a paid mutator transaction binding the contract method 0xca5f7112.
//
// Solidity: function refundToCredit(bytes32 id) returns()
func (_Chargedeposit *ChargedepositTransactor) RefundToCredit(opts *bind.TransactOpts, id [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "refundToCredit", id)
}

// RefundToCredit is a paid mutator transaction binding the contract method 0xca5f7112.
//
// Solidity: function refundToCredit(bytes32 id) returns()
func (_Chargedeposit *ChargedepositSession) RefundToCredit(id [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RefundToCredit(&_Chargedeposit.TransactOpts, id)
}

// RefundToCredit is a paid mutator transaction binding the contract method 0xca5f7112.
//
// Solidity: function refundToCredit(bytes32 id) returns()
func (_Chargedeposit *ChargedepositTransactorSession) RefundToCredit(id [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.RefundToCredit(&_Chargedeposit.TransactOpts, id)
}

// Reject is a paid mutator transaction binding the contract method 0x4d8e6729.
//
// Solidity: function reject(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) Reject(opts *bind.TransactOpts, id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "reject", id, until, signatures)
}

// Reject is a paid mutator transaction binding the contract method 0x4d8e6729.
//
// Solidity: function reject(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) Reject(id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Reject(&_Chargedeposit.TransactOpts, id, until, signatures)
}

// Reject is a paid mutator transaction binding the contract method 0x4d8e6729.
//
// Solidity: function reject(bytes32 id, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) Reject(id [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Reject(&_Chargedeposit.TransactOpts, id, until, signatures)
}

// ReturnStray is a paid mutator transaction binding the contract method 0x7602b495.
//
// Solidity: function returnStray(address token, address to, uint256 amount, bytes32 txHash, uint256 logIndex, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) ReturnStray(opts *bind.TransactOpts, token common.Address, to common.Address, amount *big.Int, txHash [32]byte, logIndex *big.Int, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "returnStray", token, to, amount, txHash, logIndex, until, signatures)
}

// ReturnStray is a paid mutator transaction binding the contract method 0x7602b495.
//
// Solidity: function returnStray(address token, address to, uint256 amount, bytes32 txHash, uint256 logIndex, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) ReturnStray(token common.Address, to common.Address, amount *big.Int, txHash [32]byte, logIndex *big.Int, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ReturnStray(&_Chargedeposit.TransactOpts, token, to, amount, txHash, logIndex, until, signatures)
}

// ReturnStray is a paid mutator transaction binding the contract method 0x7602b495.
//
// Solidity: function returnStray(address token, address to, uint256 amount, bytes32 txHash, uint256 logIndex, uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) ReturnStray(token common.Address, to common.Address, amount *big.Int, txHash [32]byte, logIndex *big.Int, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.ReturnStray(&_Chargedeposit.TransactOpts, token, to, amount, txHash, logIndex, until, signatures)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactor) SetKey(opts *bind.TransactOpts, which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "setKey", which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetKey(&_Chargedeposit.TransactOpts, which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactorSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetKey(&_Chargedeposit.TransactOpts, which, to, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactor) SetRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "setRates", minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetRates(&_Chargedeposit.TransactOpts, minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactorSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetRates(&_Chargedeposit.TransactOpts, minRate_, maxRate_, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactor) SetSigner(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "setSigner", index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetSigner(&_Chargedeposit.TransactOpts, index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactorSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetSigner(&_Chargedeposit.TransactOpts, index, to, salt)
}

// SetSpender is a paid mutator transaction binding the contract method 0x80a7512b.
//
// Solidity: function setSpender(address to, bytes32 codeHash, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactor) SetSpender(opts *bind.TransactOpts, to common.Address, codeHash [32]byte, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "setSpender", to, codeHash, salt)
}

// SetSpender is a paid mutator transaction binding the contract method 0x80a7512b.
//
// Solidity: function setSpender(address to, bytes32 codeHash, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositSession) SetSpender(to common.Address, codeHash [32]byte, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetSpender(&_Chargedeposit.TransactOpts, to, codeHash, salt)
}

// SetSpender is a paid mutator transaction binding the contract method 0x80a7512b.
//
// Solidity: function setSpender(address to, bytes32 codeHash, bytes32 salt) returns()
func (_Chargedeposit *ChargedepositTransactorSession) SetSpender(to common.Address, codeHash [32]byte, salt [32]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.SetSpender(&_Chargedeposit.TransactOpts, to, codeHash, salt)
}

// Spend is a paid mutator transaction binding the contract method 0xde86ff13.
//
// Solidity: function spend(bytes32 id, uint256 amount, address to) returns()
func (_Chargedeposit *ChargedepositTransactor) Spend(opts *bind.TransactOpts, id [32]byte, amount *big.Int, to common.Address) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "spend", id, amount, to)
}

// Spend is a paid mutator transaction binding the contract method 0xde86ff13.
//
// Solidity: function spend(bytes32 id, uint256 amount, address to) returns()
func (_Chargedeposit *ChargedepositSession) Spend(id [32]byte, amount *big.Int, to common.Address) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Spend(&_Chargedeposit.TransactOpts, id, amount, to)
}

// Spend is a paid mutator transaction binding the contract method 0xde86ff13.
//
// Solidity: function spend(bytes32 id, uint256 amount, address to) returns()
func (_Chargedeposit *ChargedepositTransactorSession) Spend(id [32]byte, amount *big.Int, to common.Address) (*types.Transaction, error) {
	return _Chargedeposit.Contract.Spend(&_Chargedeposit.TransactOpts, id, amount, to)
}

// UnpauseDeposits is a paid mutator transaction binding the contract method 0x808a5d94.
//
// Solidity: function unpauseDeposits(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactor) UnpauseDeposits(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "unpauseDeposits", until, signatures)
}

// UnpauseDeposits is a paid mutator transaction binding the contract method 0x808a5d94.
//
// Solidity: function unpauseDeposits(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositSession) UnpauseDeposits(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.UnpauseDeposits(&_Chargedeposit.TransactOpts, until, signatures)
}

// UnpauseDeposits is a paid mutator transaction binding the contract method 0x808a5d94.
//
// Solidity: function unpauseDeposits(uint256 until, bytes[2] signatures) returns()
func (_Chargedeposit *ChargedepositTransactorSession) UnpauseDeposits(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.UnpauseDeposits(&_Chargedeposit.TransactOpts, until, signatures)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositTransactor) VoidPauserReplacements(opts *bind.TransactOpts, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "voidPauserReplacements", until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.VoidPauserReplacements(&_Chargedeposit.TransactOpts, until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Chargedeposit *ChargedepositTransactorSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Chargedeposit.Contract.VoidPauserReplacements(&_Chargedeposit.TransactOpts, until, signature)
}

// WithdrawCredit is a paid mutator transaction binding the contract method 0x6c8cc9d9.
//
// Solidity: function withdrawCredit(address payer) returns()
func (_Chargedeposit *ChargedepositTransactor) WithdrawCredit(opts *bind.TransactOpts, payer common.Address) (*types.Transaction, error) {
	return _Chargedeposit.contract.Transact(opts, "withdrawCredit", payer)
}

// WithdrawCredit is a paid mutator transaction binding the contract method 0x6c8cc9d9.
//
// Solidity: function withdrawCredit(address payer) returns()
func (_Chargedeposit *ChargedepositSession) WithdrawCredit(payer common.Address) (*types.Transaction, error) {
	return _Chargedeposit.Contract.WithdrawCredit(&_Chargedeposit.TransactOpts, payer)
}

// WithdrawCredit is a paid mutator transaction binding the contract method 0x6c8cc9d9.
//
// Solidity: function withdrawCredit(address payer) returns()
func (_Chargedeposit *ChargedepositTransactorSession) WithdrawCredit(payer common.Address) (*types.Transaction, error) {
	return _Chargedeposit.Contract.WithdrawCredit(&_Chargedeposit.TransactOpts, payer)
}

// ChargedepositChangeAppliedIterator is returned from FilterChangeApplied and is used to iterate over the raw logs and unpacked data for ChangeApplied events raised by the Chargedeposit contract.
type ChargedepositChangeAppliedIterator struct {
	Event *ChargedepositChangeApplied // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositChangeAppliedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositChangeApplied)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositChangeApplied)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositChangeAppliedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositChangeAppliedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositChangeApplied represents a ChangeApplied event raised by the Chargedeposit contract.
type ChargedepositChangeApplied struct {
	Action [32]byte
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeApplied is a free log retrieval operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Chargedeposit *ChargedepositFilterer) FilterChangeApplied(opts *bind.FilterOpts, action [][32]byte) (*ChargedepositChangeAppliedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositChangeAppliedIterator{contract: _Chargedeposit.contract, event: "ChangeApplied", logs: logs, sub: sub}, nil
}

// WatchChangeApplied is a free log subscription operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Chargedeposit *ChargedepositFilterer) WatchChangeApplied(opts *bind.WatchOpts, sink chan<- *ChargedepositChangeApplied, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositChangeApplied)
				if err := _Chargedeposit.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseChangeApplied is a log parse operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Chargedeposit *ChargedepositFilterer) ParseChangeApplied(log types.Log) (*ChargedepositChangeApplied, error) {
	event := new(ChargedepositChangeApplied)
	if err := _Chargedeposit.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositChangeCancelledIterator is returned from FilterChangeCancelled and is used to iterate over the raw logs and unpacked data for ChangeCancelled events raised by the Chargedeposit contract.
type ChargedepositChangeCancelledIterator struct {
	Event *ChargedepositChangeCancelled // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositChangeCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositChangeCancelled)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositChangeCancelled)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositChangeCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositChangeCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositChangeCancelled represents a ChangeCancelled event raised by the Chargedeposit contract.
type ChargedepositChangeCancelled struct {
	Action [32]byte
	By     uint8
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeCancelled is a free log retrieval operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Chargedeposit *ChargedepositFilterer) FilterChangeCancelled(opts *bind.FilterOpts, action [][32]byte) (*ChargedepositChangeCancelledIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositChangeCancelledIterator{contract: _Chargedeposit.contract, event: "ChangeCancelled", logs: logs, sub: sub}, nil
}

// WatchChangeCancelled is a free log subscription operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Chargedeposit *ChargedepositFilterer) WatchChangeCancelled(opts *bind.WatchOpts, sink chan<- *ChargedepositChangeCancelled, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositChangeCancelled)
				if err := _Chargedeposit.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseChangeCancelled is a log parse operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Chargedeposit *ChargedepositFilterer) ParseChangeCancelled(log types.Log) (*ChargedepositChangeCancelled, error) {
	event := new(ChargedepositChangeCancelled)
	if err := _Chargedeposit.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositChangeProposedIterator is returned from FilterChangeProposed and is used to iterate over the raw logs and unpacked data for ChangeProposed events raised by the Chargedeposit contract.
type ChargedepositChangeProposedIterator struct {
	Event *ChargedepositChangeProposed // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositChangeProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositChangeProposed)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositChangeProposed)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositChangeProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositChangeProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositChangeProposed represents a ChangeProposed event raised by the Chargedeposit contract.
type ChargedepositChangeProposed struct {
	Action    [32]byte
	Kind      [32]byte
	Arguments []byte
	Salt      [32]byte
	Round     *big.Int
	ReadyAt   uint64
	LapsesAt  uint64
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterChangeProposed is a free log retrieval operation binding the contract event 0xc4bd86b935a32e76c0ad31585e16e47a0fecccd70846cfde7e3ca01da785dbe8.
//
// Solidity: event ChangeProposed(bytes32 indexed action, bytes32 indexed kind, bytes arguments, bytes32 salt, uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Chargedeposit *ChargedepositFilterer) FilterChangeProposed(opts *bind.FilterOpts, action [][32]byte, kind [][32]byte) (*ChargedepositChangeProposedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositChangeProposedIterator{contract: _Chargedeposit.contract, event: "ChangeProposed", logs: logs, sub: sub}, nil
}

// WatchChangeProposed is a free log subscription operation binding the contract event 0xc4bd86b935a32e76c0ad31585e16e47a0fecccd70846cfde7e3ca01da785dbe8.
//
// Solidity: event ChangeProposed(bytes32 indexed action, bytes32 indexed kind, bytes arguments, bytes32 salt, uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Chargedeposit *ChargedepositFilterer) WatchChangeProposed(opts *bind.WatchOpts, sink chan<- *ChargedepositChangeProposed, action [][32]byte, kind [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositChangeProposed)
				if err := _Chargedeposit.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseChangeProposed is a log parse operation binding the contract event 0xc4bd86b935a32e76c0ad31585e16e47a0fecccd70846cfde7e3ca01da785dbe8.
//
// Solidity: event ChangeProposed(bytes32 indexed action, bytes32 indexed kind, bytes arguments, bytes32 salt, uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Chargedeposit *ChargedepositFilterer) ParseChangeProposed(log types.Log) (*ChargedepositChangeProposed, error) {
	event := new(ChargedepositChangeProposed)
	if err := _Chargedeposit.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositCompletedIterator is returned from FilterCompleted and is used to iterate over the raw logs and unpacked data for Completed events raised by the Chargedeposit contract.
type ChargedepositCompletedIterator struct {
	Event *ChargedepositCompleted // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositCompletedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositCompleted)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositCompleted)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositCompletedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositCompletedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositCompleted represents a Completed event raised by the Chargedeposit contract.
type ChargedepositCompleted struct {
	Id           [32]byte
	WonBlockHash [32]byte
	BySigners    bool
	Raw          types.Log // Blockchain specific contextual infos
}

// FilterCompleted is a free log retrieval operation binding the contract event 0xfcec28149dcf1e2b7d8ba9f98b6d6829a0f6cc1b0ffe9184fb4fabf7fc12ad45.
//
// Solidity: event Completed(bytes32 indexed id, bytes32 wonBlockHash, bool bySigners)
func (_Chargedeposit *ChargedepositFilterer) FilterCompleted(opts *bind.FilterOpts, id [][32]byte) (*ChargedepositCompletedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "Completed", idRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositCompletedIterator{contract: _Chargedeposit.contract, event: "Completed", logs: logs, sub: sub}, nil
}

// WatchCompleted is a free log subscription operation binding the contract event 0xfcec28149dcf1e2b7d8ba9f98b6d6829a0f6cc1b0ffe9184fb4fabf7fc12ad45.
//
// Solidity: event Completed(bytes32 indexed id, bytes32 wonBlockHash, bool bySigners)
func (_Chargedeposit *ChargedepositFilterer) WatchCompleted(opts *bind.WatchOpts, sink chan<- *ChargedepositCompleted, id [][32]byte) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "Completed", idRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositCompleted)
				if err := _Chargedeposit.contract.UnpackLog(event, "Completed", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseCompleted is a log parse operation binding the contract event 0xfcec28149dcf1e2b7d8ba9f98b6d6829a0f6cc1b0ffe9184fb4fabf7fc12ad45.
//
// Solidity: event Completed(bytes32 indexed id, bytes32 wonBlockHash, bool bySigners)
func (_Chargedeposit *ChargedepositFilterer) ParseCompleted(log types.Log) (*ChargedepositCompleted, error) {
	event := new(ChargedepositCompleted)
	if err := _Chargedeposit.contract.UnpackLog(event, "Completed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositCompletionRejectedIterator is returned from FilterCompletionRejected and is used to iterate over the raw logs and unpacked data for CompletionRejected events raised by the Chargedeposit contract.
type ChargedepositCompletionRejectedIterator struct {
	Event *ChargedepositCompletionRejected // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositCompletionRejectedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositCompletionRejected)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositCompletionRejected)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositCompletionRejectedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositCompletionRejectedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositCompletionRejected represents a CompletionRejected event raised by the Chargedeposit contract.
type ChargedepositCompletionRejected struct {
	Id  [32]byte
	Raw types.Log // Blockchain specific contextual infos
}

// FilterCompletionRejected is a free log retrieval operation binding the contract event 0x0fad6462d00cbcb5a5adaeee43d49a869f9336d39239e0cfc2e15c0441682c83.
//
// Solidity: event CompletionRejected(bytes32 indexed id)
func (_Chargedeposit *ChargedepositFilterer) FilterCompletionRejected(opts *bind.FilterOpts, id [][32]byte) (*ChargedepositCompletionRejectedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "CompletionRejected", idRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositCompletionRejectedIterator{contract: _Chargedeposit.contract, event: "CompletionRejected", logs: logs, sub: sub}, nil
}

// WatchCompletionRejected is a free log subscription operation binding the contract event 0x0fad6462d00cbcb5a5adaeee43d49a869f9336d39239e0cfc2e15c0441682c83.
//
// Solidity: event CompletionRejected(bytes32 indexed id)
func (_Chargedeposit *ChargedepositFilterer) WatchCompletionRejected(opts *bind.WatchOpts, sink chan<- *ChargedepositCompletionRejected, id [][32]byte) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "CompletionRejected", idRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositCompletionRejected)
				if err := _Chargedeposit.contract.UnpackLog(event, "CompletionRejected", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseCompletionRejected is a log parse operation binding the contract event 0x0fad6462d00cbcb5a5adaeee43d49a869f9336d39239e0cfc2e15c0441682c83.
//
// Solidity: event CompletionRejected(bytes32 indexed id)
func (_Chargedeposit *ChargedepositFilterer) ParseCompletionRejected(log types.Log) (*ChargedepositCompletionRejected, error) {
	event := new(ChargedepositCompletionRejected)
	if err := _Chargedeposit.contract.UnpackLog(event, "CompletionRejected", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositContestAnsweredIterator is returned from FilterContestAnswered and is used to iterate over the raw logs and unpacked data for ContestAnswered events raised by the Chargedeposit contract.
type ChargedepositContestAnsweredIterator struct {
	Event *ChargedepositContestAnswered // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositContestAnsweredIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositContestAnswered)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositContestAnswered)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositContestAnsweredIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositContestAnsweredIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositContestAnswered represents a ContestAnswered event raised by the Chargedeposit contract.
type ChargedepositContestAnswered struct {
	Id  [32]byte
	Raw types.Log // Blockchain specific contextual infos
}

// FilterContestAnswered is a free log retrieval operation binding the contract event 0xa8cab13bec2ea7df0e253a79a0846eb7ed0f2b3535fcd20097d81aeca12b0d73.
//
// Solidity: event ContestAnswered(bytes32 indexed id)
func (_Chargedeposit *ChargedepositFilterer) FilterContestAnswered(opts *bind.FilterOpts, id [][32]byte) (*ChargedepositContestAnsweredIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "ContestAnswered", idRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositContestAnsweredIterator{contract: _Chargedeposit.contract, event: "ContestAnswered", logs: logs, sub: sub}, nil
}

// WatchContestAnswered is a free log subscription operation binding the contract event 0xa8cab13bec2ea7df0e253a79a0846eb7ed0f2b3535fcd20097d81aeca12b0d73.
//
// Solidity: event ContestAnswered(bytes32 indexed id)
func (_Chargedeposit *ChargedepositFilterer) WatchContestAnswered(opts *bind.WatchOpts, sink chan<- *ChargedepositContestAnswered, id [][32]byte) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "ContestAnswered", idRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositContestAnswered)
				if err := _Chargedeposit.contract.UnpackLog(event, "ContestAnswered", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseContestAnswered is a log parse operation binding the contract event 0xa8cab13bec2ea7df0e253a79a0846eb7ed0f2b3535fcd20097d81aeca12b0d73.
//
// Solidity: event ContestAnswered(bytes32 indexed id)
func (_Chargedeposit *ChargedepositFilterer) ParseContestAnswered(log types.Log) (*ChargedepositContestAnswered, error) {
	event := new(ChargedepositContestAnswered)
	if err := _Chargedeposit.contract.UnpackLog(event, "ContestAnswered", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositContestedIterator is returned from FilterContested and is used to iterate over the raw logs and unpacked data for Contested events raised by the Chargedeposit contract.
type ChargedepositContestedIterator struct {
	Event *ChargedepositContested // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositContestedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositContested)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositContested)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositContestedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositContestedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositContested represents a Contested event raised by the Chargedeposit contract.
type ChargedepositContested struct {
	Id       [32]byte
	AnswerBy uint64
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterContested is a free log retrieval operation binding the contract event 0xdc6c12541ed48a3d110f61ee849827783d8664e9b2c81b4349cf7bfffecb926b.
//
// Solidity: event Contested(bytes32 indexed id, uint64 answerBy)
func (_Chargedeposit *ChargedepositFilterer) FilterContested(opts *bind.FilterOpts, id [][32]byte) (*ChargedepositContestedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "Contested", idRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositContestedIterator{contract: _Chargedeposit.contract, event: "Contested", logs: logs, sub: sub}, nil
}

// WatchContested is a free log subscription operation binding the contract event 0xdc6c12541ed48a3d110f61ee849827783d8664e9b2c81b4349cf7bfffecb926b.
//
// Solidity: event Contested(bytes32 indexed id, uint64 answerBy)
func (_Chargedeposit *ChargedepositFilterer) WatchContested(opts *bind.WatchOpts, sink chan<- *ChargedepositContested, id [][32]byte) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "Contested", idRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositContested)
				if err := _Chargedeposit.contract.UnpackLog(event, "Contested", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseContested is a log parse operation binding the contract event 0xdc6c12541ed48a3d110f61ee849827783d8664e9b2c81b4349cf7bfffecb926b.
//
// Solidity: event Contested(bytes32 indexed id, uint64 answerBy)
func (_Chargedeposit *ChargedepositFilterer) ParseContested(log types.Log) (*ChargedepositContested, error) {
	event := new(ChargedepositContested)
	if err := _Chargedeposit.contract.UnpackLog(event, "Contested", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositCreditWithdrawnIterator is returned from FilterCreditWithdrawn and is used to iterate over the raw logs and unpacked data for CreditWithdrawn events raised by the Chargedeposit contract.
type ChargedepositCreditWithdrawnIterator struct {
	Event *ChargedepositCreditWithdrawn // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositCreditWithdrawnIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositCreditWithdrawn)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositCreditWithdrawn)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositCreditWithdrawnIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositCreditWithdrawnIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositCreditWithdrawn represents a CreditWithdrawn event raised by the Chargedeposit contract.
type ChargedepositCreditWithdrawn struct {
	Payer  common.Address
	Amount *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterCreditWithdrawn is a free log retrieval operation binding the contract event 0x6b00960292e7976c9eb5434816470b38a441061eee645921536131ccb937cafe.
//
// Solidity: event CreditWithdrawn(address indexed payer, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) FilterCreditWithdrawn(opts *bind.FilterOpts, payer []common.Address) (*ChargedepositCreditWithdrawnIterator, error) {

	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "CreditWithdrawn", payerRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositCreditWithdrawnIterator{contract: _Chargedeposit.contract, event: "CreditWithdrawn", logs: logs, sub: sub}, nil
}

// WatchCreditWithdrawn is a free log subscription operation binding the contract event 0x6b00960292e7976c9eb5434816470b38a441061eee645921536131ccb937cafe.
//
// Solidity: event CreditWithdrawn(address indexed payer, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) WatchCreditWithdrawn(opts *bind.WatchOpts, sink chan<- *ChargedepositCreditWithdrawn, payer []common.Address) (event.Subscription, error) {

	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "CreditWithdrawn", payerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositCreditWithdrawn)
				if err := _Chargedeposit.contract.UnpackLog(event, "CreditWithdrawn", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseCreditWithdrawn is a log parse operation binding the contract event 0x6b00960292e7976c9eb5434816470b38a441061eee645921536131ccb937cafe.
//
// Solidity: event CreditWithdrawn(address indexed payer, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) ParseCreditWithdrawn(log types.Log) (*ChargedepositCreditWithdrawn, error) {
	event := new(ChargedepositCreditWithdrawn)
	if err := _Chargedeposit.contract.UnpackLog(event, "CreditWithdrawn", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositDepositedIterator is returned from FilterDeposited and is used to iterate over the raw logs and unpacked data for Deposited events raised by the Chargedeposit contract.
type ChargedepositDepositedIterator struct {
	Event *ChargedepositDeposited // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositDepositedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositDeposited)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositDeposited)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositDepositedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositDepositedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositDeposited represents a Deposited event raised by the Chargedeposit contract.
type ChargedepositDeposited struct {
	Id         [32]byte
	Payer      common.Address
	Board      common.Address
	UsdcAmount *big.Int
	WonAmount  *big.Int
	Rate       *big.Int
	Method     uint8
	ExpiresAt  uint64
	PayBy      uint64
	Number     [32]byte
	Raw        types.Log // Blockchain specific contextual infos
}

// FilterDeposited is a free log retrieval operation binding the contract event 0xa26d28023842d10ff27d4a10332befa1bb4923adffb7ee22bddc00b1fdea1c8c.
//
// Solidity: event Deposited(bytes32 indexed id, address indexed payer, address indexed board, uint256 usdcAmount, uint256 wonAmount, uint256 rate, uint8 method, uint64 expiresAt, uint64 payBy, bytes32 number)
func (_Chargedeposit *ChargedepositFilterer) FilterDeposited(opts *bind.FilterOpts, id [][32]byte, payer []common.Address, board []common.Address) (*ChargedepositDepositedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "Deposited", idRule, payerRule, boardRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositDepositedIterator{contract: _Chargedeposit.contract, event: "Deposited", logs: logs, sub: sub}, nil
}

// WatchDeposited is a free log subscription operation binding the contract event 0xa26d28023842d10ff27d4a10332befa1bb4923adffb7ee22bddc00b1fdea1c8c.
//
// Solidity: event Deposited(bytes32 indexed id, address indexed payer, address indexed board, uint256 usdcAmount, uint256 wonAmount, uint256 rate, uint8 method, uint64 expiresAt, uint64 payBy, bytes32 number)
func (_Chargedeposit *ChargedepositFilterer) WatchDeposited(opts *bind.WatchOpts, sink chan<- *ChargedepositDeposited, id [][32]byte, payer []common.Address, board []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "Deposited", idRule, payerRule, boardRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositDeposited)
				if err := _Chargedeposit.contract.UnpackLog(event, "Deposited", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseDeposited is a log parse operation binding the contract event 0xa26d28023842d10ff27d4a10332befa1bb4923adffb7ee22bddc00b1fdea1c8c.
//
// Solidity: event Deposited(bytes32 indexed id, address indexed payer, address indexed board, uint256 usdcAmount, uint256 wonAmount, uint256 rate, uint8 method, uint64 expiresAt, uint64 payBy, bytes32 number)
func (_Chargedeposit *ChargedepositFilterer) ParseDeposited(log types.Log) (*ChargedepositDeposited, error) {
	event := new(ChargedepositDeposited)
	if err := _Chargedeposit.contract.UnpackLog(event, "Deposited", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositDepositsPausedSetIterator is returned from FilterDepositsPausedSet and is used to iterate over the raw logs and unpacked data for DepositsPausedSet events raised by the Chargedeposit contract.
type ChargedepositDepositsPausedSetIterator struct {
	Event *ChargedepositDepositsPausedSet // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositDepositsPausedSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositDepositsPausedSet)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositDepositsPausedSet)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositDepositsPausedSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositDepositsPausedSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositDepositsPausedSet represents a DepositsPausedSet event raised by the Chargedeposit contract.
type ChargedepositDepositsPausedSet struct {
	Paused bool
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterDepositsPausedSet is a free log retrieval operation binding the contract event 0x9cc2044889457670dcf1b4f002e64d84b8507017b30f77aab31d88416a23c4cd.
//
// Solidity: event DepositsPausedSet(bool paused)
func (_Chargedeposit *ChargedepositFilterer) FilterDepositsPausedSet(opts *bind.FilterOpts) (*ChargedepositDepositsPausedSetIterator, error) {

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "DepositsPausedSet")
	if err != nil {
		return nil, err
	}
	return &ChargedepositDepositsPausedSetIterator{contract: _Chargedeposit.contract, event: "DepositsPausedSet", logs: logs, sub: sub}, nil
}

// WatchDepositsPausedSet is a free log subscription operation binding the contract event 0x9cc2044889457670dcf1b4f002e64d84b8507017b30f77aab31d88416a23c4cd.
//
// Solidity: event DepositsPausedSet(bool paused)
func (_Chargedeposit *ChargedepositFilterer) WatchDepositsPausedSet(opts *bind.WatchOpts, sink chan<- *ChargedepositDepositsPausedSet) (event.Subscription, error) {

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "DepositsPausedSet")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositDepositsPausedSet)
				if err := _Chargedeposit.contract.UnpackLog(event, "DepositsPausedSet", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseDepositsPausedSet is a log parse operation binding the contract event 0x9cc2044889457670dcf1b4f002e64d84b8507017b30f77aab31d88416a23c4cd.
//
// Solidity: event DepositsPausedSet(bool paused)
func (_Chargedeposit *ChargedepositFilterer) ParseDepositsPausedSet(log types.Log) (*ChargedepositDepositsPausedSet, error) {
	event := new(ChargedepositDepositsPausedSet)
	if err := _Chargedeposit.contract.UnpackLog(event, "DepositsPausedSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositEmergencyExitCancelledIterator is returned from FilterEmergencyExitCancelled and is used to iterate over the raw logs and unpacked data for EmergencyExitCancelled events raised by the Chargedeposit contract.
type ChargedepositEmergencyExitCancelledIterator struct {
	Event *ChargedepositEmergencyExitCancelled // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositEmergencyExitCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositEmergencyExitCancelled)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositEmergencyExitCancelled)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositEmergencyExitCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositEmergencyExitCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositEmergencyExitCancelled represents a EmergencyExitCancelled event raised by the Chargedeposit contract.
type ChargedepositEmergencyExitCancelled struct {
	Round *big.Int
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitCancelled is a free log retrieval operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Chargedeposit *ChargedepositFilterer) FilterEmergencyExitCancelled(opts *bind.FilterOpts) (*ChargedepositEmergencyExitCancelledIterator, error) {

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return &ChargedepositEmergencyExitCancelledIterator{contract: _Chargedeposit.contract, event: "EmergencyExitCancelled", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitCancelled is a free log subscription operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Chargedeposit *ChargedepositFilterer) WatchEmergencyExitCancelled(opts *bind.WatchOpts, sink chan<- *ChargedepositEmergencyExitCancelled) (event.Subscription, error) {

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositEmergencyExitCancelled)
				if err := _Chargedeposit.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseEmergencyExitCancelled is a log parse operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Chargedeposit *ChargedepositFilterer) ParseEmergencyExitCancelled(log types.Log) (*ChargedepositEmergencyExitCancelled, error) {
	event := new(ChargedepositEmergencyExitCancelled)
	if err := _Chargedeposit.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositEmergencyExitProposedIterator is returned from FilterEmergencyExitProposed and is used to iterate over the raw logs and unpacked data for EmergencyExitProposed events raised by the Chargedeposit contract.
type ChargedepositEmergencyExitProposedIterator struct {
	Event *ChargedepositEmergencyExitProposed // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositEmergencyExitProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositEmergencyExitProposed)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositEmergencyExitProposed)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositEmergencyExitProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositEmergencyExitProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositEmergencyExitProposed represents a EmergencyExitProposed event raised by the Chargedeposit contract.
type ChargedepositEmergencyExitProposed struct {
	Round    *big.Int
	ReadyAt  uint64
	LapsesAt uint64
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitProposed is a free log retrieval operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Chargedeposit *ChargedepositFilterer) FilterEmergencyExitProposed(opts *bind.FilterOpts) (*ChargedepositEmergencyExitProposedIterator, error) {

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return &ChargedepositEmergencyExitProposedIterator{contract: _Chargedeposit.contract, event: "EmergencyExitProposed", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitProposed is a free log subscription operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Chargedeposit *ChargedepositFilterer) WatchEmergencyExitProposed(opts *bind.WatchOpts, sink chan<- *ChargedepositEmergencyExitProposed) (event.Subscription, error) {

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositEmergencyExitProposed)
				if err := _Chargedeposit.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseEmergencyExitProposed is a log parse operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Chargedeposit *ChargedepositFilterer) ParseEmergencyExitProposed(log types.Log) (*ChargedepositEmergencyExitProposed, error) {
	event := new(ChargedepositEmergencyExitProposed)
	if err := _Chargedeposit.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositEmergencyExitTakenIterator is returned from FilterEmergencyExitTaken and is used to iterate over the raw logs and unpacked data for EmergencyExitTaken events raised by the Chargedeposit contract.
type ChargedepositEmergencyExitTakenIterator struct {
	Event *ChargedepositEmergencyExitTaken // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositEmergencyExitTakenIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositEmergencyExitTaken)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositEmergencyExitTaken)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositEmergencyExitTakenIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositEmergencyExitTakenIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositEmergencyExitTaken represents a EmergencyExitTaken event raised by the Chargedeposit contract.
type ChargedepositEmergencyExitTaken struct {
	Id       [32]byte
	Treasury common.Address
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitTaken is a free log retrieval operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) FilterEmergencyExitTaken(opts *bind.FilterOpts, id [][32]byte, treasury []common.Address) (*ChargedepositEmergencyExitTakenIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositEmergencyExitTakenIterator{contract: _Chargedeposit.contract, event: "EmergencyExitTaken", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitTaken is a free log subscription operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) WatchEmergencyExitTaken(opts *bind.WatchOpts, sink chan<- *ChargedepositEmergencyExitTaken, id [][32]byte, treasury []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositEmergencyExitTaken)
				if err := _Chargedeposit.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseEmergencyExitTaken is a log parse operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) ParseEmergencyExitTaken(log types.Log) (*ChargedepositEmergencyExitTaken, error) {
	event := new(ChargedepositEmergencyExitTaken)
	if err := _Chargedeposit.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositKeyChangedIterator is returned from FilterKeyChanged and is used to iterate over the raw logs and unpacked data for KeyChanged events raised by the Chargedeposit contract.
type ChargedepositKeyChangedIterator struct {
	Event *ChargedepositKeyChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositKeyChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositKeyChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositKeyChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositKeyChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositKeyChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositKeyChanged represents a KeyChanged event raised by the Chargedeposit contract.
type ChargedepositKeyChanged struct {
	Which   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterKeyChanged is a free log retrieval operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Chargedeposit *ChargedepositFilterer) FilterKeyChanged(opts *bind.FilterOpts, which []uint8) (*ChargedepositKeyChangedIterator, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositKeyChangedIterator{contract: _Chargedeposit.contract, event: "KeyChanged", logs: logs, sub: sub}, nil
}

// WatchKeyChanged is a free log subscription operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Chargedeposit *ChargedepositFilterer) WatchKeyChanged(opts *bind.WatchOpts, sink chan<- *ChargedepositKeyChanged, which []uint8) (event.Subscription, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositKeyChanged)
				if err := _Chargedeposit.contract.UnpackLog(event, "KeyChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseKeyChanged is a log parse operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Chargedeposit *ChargedepositFilterer) ParseKeyChanged(log types.Log) (*ChargedepositKeyChanged, error) {
	event := new(ChargedepositKeyChanged)
	if err := _Chargedeposit.contract.UnpackLog(event, "KeyChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositLimitChangedIterator is returned from FilterLimitChanged and is used to iterate over the raw logs and unpacked data for LimitChanged events raised by the Chargedeposit contract.
type ChargedepositLimitChangedIterator struct {
	Event *ChargedepositLimitChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositLimitChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositLimitChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositLimitChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositLimitChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositLimitChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositLimitChanged represents a LimitChanged event raised by the Chargedeposit contract.
type ChargedepositLimitChanged struct {
	MaxWon *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterLimitChanged is a free log retrieval operation binding the contract event 0x731fdc8a8140915101c3d3ae63d64a7301a9bfdfd82f2230e59b21a12bedc72c.
//
// Solidity: event LimitChanged(uint256 maxWon)
func (_Chargedeposit *ChargedepositFilterer) FilterLimitChanged(opts *bind.FilterOpts) (*ChargedepositLimitChangedIterator, error) {

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "LimitChanged")
	if err != nil {
		return nil, err
	}
	return &ChargedepositLimitChangedIterator{contract: _Chargedeposit.contract, event: "LimitChanged", logs: logs, sub: sub}, nil
}

// WatchLimitChanged is a free log subscription operation binding the contract event 0x731fdc8a8140915101c3d3ae63d64a7301a9bfdfd82f2230e59b21a12bedc72c.
//
// Solidity: event LimitChanged(uint256 maxWon)
func (_Chargedeposit *ChargedepositFilterer) WatchLimitChanged(opts *bind.WatchOpts, sink chan<- *ChargedepositLimitChanged) (event.Subscription, error) {

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "LimitChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositLimitChanged)
				if err := _Chargedeposit.contract.UnpackLog(event, "LimitChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseLimitChanged is a log parse operation binding the contract event 0x731fdc8a8140915101c3d3ae63d64a7301a9bfdfd82f2230e59b21a12bedc72c.
//
// Solidity: event LimitChanged(uint256 maxWon)
func (_Chargedeposit *ChargedepositFilterer) ParseLimitChanged(log types.Log) (*ChargedepositLimitChanged, error) {
	event := new(ChargedepositLimitChanged)
	if err := _Chargedeposit.contract.UnpackLog(event, "LimitChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositPauserReplacementsVoidedIterator is returned from FilterPauserReplacementsVoided and is used to iterate over the raw logs and unpacked data for PauserReplacementsVoided events raised by the Chargedeposit contract.
type ChargedepositPauserReplacementsVoidedIterator struct {
	Event *ChargedepositPauserReplacementsVoided // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositPauserReplacementsVoidedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositPauserReplacementsVoided)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositPauserReplacementsVoided)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositPauserReplacementsVoidedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositPauserReplacementsVoidedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositPauserReplacementsVoided represents a PauserReplacementsVoided event raised by the Chargedeposit contract.
type ChargedepositPauserReplacementsVoided struct {
	Round *big.Int
	By    uint8
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterPauserReplacementsVoided is a free log retrieval operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Chargedeposit *ChargedepositFilterer) FilterPauserReplacementsVoided(opts *bind.FilterOpts) (*ChargedepositPauserReplacementsVoidedIterator, error) {

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return &ChargedepositPauserReplacementsVoidedIterator{contract: _Chargedeposit.contract, event: "PauserReplacementsVoided", logs: logs, sub: sub}, nil
}

// WatchPauserReplacementsVoided is a free log subscription operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Chargedeposit *ChargedepositFilterer) WatchPauserReplacementsVoided(opts *bind.WatchOpts, sink chan<- *ChargedepositPauserReplacementsVoided) (event.Subscription, error) {

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositPauserReplacementsVoided)
				if err := _Chargedeposit.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParsePauserReplacementsVoided is a log parse operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Chargedeposit *ChargedepositFilterer) ParsePauserReplacementsVoided(log types.Log) (*ChargedepositPauserReplacementsVoided, error) {
	event := new(ChargedepositPauserReplacementsVoided)
	if err := _Chargedeposit.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositRatesChangedIterator is returned from FilterRatesChanged and is used to iterate over the raw logs and unpacked data for RatesChanged events raised by the Chargedeposit contract.
type ChargedepositRatesChangedIterator struct {
	Event *ChargedepositRatesChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositRatesChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositRatesChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositRatesChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositRatesChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositRatesChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositRatesChanged represents a RatesChanged event raised by the Chargedeposit contract.
type ChargedepositRatesChanged struct {
	MinRate *big.Int
	MaxRate *big.Int
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterRatesChanged is a free log retrieval operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Chargedeposit *ChargedepositFilterer) FilterRatesChanged(opts *bind.FilterOpts) (*ChargedepositRatesChangedIterator, error) {

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return &ChargedepositRatesChangedIterator{contract: _Chargedeposit.contract, event: "RatesChanged", logs: logs, sub: sub}, nil
}

// WatchRatesChanged is a free log subscription operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Chargedeposit *ChargedepositFilterer) WatchRatesChanged(opts *bind.WatchOpts, sink chan<- *ChargedepositRatesChanged) (event.Subscription, error) {

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositRatesChanged)
				if err := _Chargedeposit.contract.UnpackLog(event, "RatesChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseRatesChanged is a log parse operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Chargedeposit *ChargedepositFilterer) ParseRatesChanged(log types.Log) (*ChargedepositRatesChanged, error) {
	event := new(ChargedepositRatesChanged)
	if err := _Chargedeposit.contract.UnpackLog(event, "RatesChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositRefundCreditedIterator is returned from FilterRefundCredited and is used to iterate over the raw logs and unpacked data for RefundCredited events raised by the Chargedeposit contract.
type ChargedepositRefundCreditedIterator struct {
	Event *ChargedepositRefundCredited // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositRefundCreditedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositRefundCredited)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositRefundCredited)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositRefundCreditedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositRefundCreditedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositRefundCredited represents a RefundCredited event raised by the Chargedeposit contract.
type ChargedepositRefundCredited struct {
	Id     [32]byte
	Payer  common.Address
	Amount *big.Int
	Reason uint8
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterRefundCredited is a free log retrieval operation binding the contract event 0xfdaf64298ada609c635373fead9bad26462b4f7eaf8ab9aee40b75a403de3b75.
//
// Solidity: event RefundCredited(bytes32 indexed id, address indexed payer, uint256 amount, uint8 reason)
func (_Chargedeposit *ChargedepositFilterer) FilterRefundCredited(opts *bind.FilterOpts, id [][32]byte, payer []common.Address) (*ChargedepositRefundCreditedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "RefundCredited", idRule, payerRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositRefundCreditedIterator{contract: _Chargedeposit.contract, event: "RefundCredited", logs: logs, sub: sub}, nil
}

// WatchRefundCredited is a free log subscription operation binding the contract event 0xfdaf64298ada609c635373fead9bad26462b4f7eaf8ab9aee40b75a403de3b75.
//
// Solidity: event RefundCredited(bytes32 indexed id, address indexed payer, uint256 amount, uint8 reason)
func (_Chargedeposit *ChargedepositFilterer) WatchRefundCredited(opts *bind.WatchOpts, sink chan<- *ChargedepositRefundCredited, id [][32]byte, payer []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "RefundCredited", idRule, payerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositRefundCredited)
				if err := _Chargedeposit.contract.UnpackLog(event, "RefundCredited", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseRefundCredited is a log parse operation binding the contract event 0xfdaf64298ada609c635373fead9bad26462b4f7eaf8ab9aee40b75a403de3b75.
//
// Solidity: event RefundCredited(bytes32 indexed id, address indexed payer, uint256 amount, uint8 reason)
func (_Chargedeposit *ChargedepositFilterer) ParseRefundCredited(log types.Log) (*ChargedepositRefundCredited, error) {
	event := new(ChargedepositRefundCredited)
	if err := _Chargedeposit.contract.UnpackLog(event, "RefundCredited", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositRefundedIterator is returned from FilterRefunded and is used to iterate over the raw logs and unpacked data for Refunded events raised by the Chargedeposit contract.
type ChargedepositRefundedIterator struct {
	Event *ChargedepositRefunded // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositRefundedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositRefunded)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositRefunded)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositRefundedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositRefundedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositRefunded represents a Refunded event raised by the Chargedeposit contract.
type ChargedepositRefunded struct {
	Id           [32]byte
	Payer        common.Address
	Amount       *big.Int
	Reason       uint8
	WonBlockHash [32]byte
	Raw          types.Log // Blockchain specific contextual infos
}

// FilterRefunded is a free log retrieval operation binding the contract event 0x5edc805632abc37e1997faad024f37a2545527ad2471a9d2858273c6a095afa5.
//
// Solidity: event Refunded(bytes32 indexed id, address indexed payer, uint256 amount, uint8 reason, bytes32 wonBlockHash)
func (_Chargedeposit *ChargedepositFilterer) FilterRefunded(opts *bind.FilterOpts, id [][32]byte, payer []common.Address) (*ChargedepositRefundedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "Refunded", idRule, payerRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositRefundedIterator{contract: _Chargedeposit.contract, event: "Refunded", logs: logs, sub: sub}, nil
}

// WatchRefunded is a free log subscription operation binding the contract event 0x5edc805632abc37e1997faad024f37a2545527ad2471a9d2858273c6a095afa5.
//
// Solidity: event Refunded(bytes32 indexed id, address indexed payer, uint256 amount, uint8 reason, bytes32 wonBlockHash)
func (_Chargedeposit *ChargedepositFilterer) WatchRefunded(opts *bind.WatchOpts, sink chan<- *ChargedepositRefunded, id [][32]byte, payer []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "Refunded", idRule, payerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositRefunded)
				if err := _Chargedeposit.contract.UnpackLog(event, "Refunded", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseRefunded is a log parse operation binding the contract event 0x5edc805632abc37e1997faad024f37a2545527ad2471a9d2858273c6a095afa5.
//
// Solidity: event Refunded(bytes32 indexed id, address indexed payer, uint256 amount, uint8 reason, bytes32 wonBlockHash)
func (_Chargedeposit *ChargedepositFilterer) ParseRefunded(log types.Log) (*ChargedepositRefunded, error) {
	event := new(ChargedepositRefunded)
	if err := _Chargedeposit.contract.UnpackLog(event, "Refunded", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositSeatAcceptedIterator is returned from FilterSeatAccepted and is used to iterate over the raw logs and unpacked data for SeatAccepted events raised by the Chargedeposit contract.
type ChargedepositSeatAcceptedIterator struct {
	Event *ChargedepositSeatAccepted // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositSeatAcceptedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositSeatAccepted)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositSeatAccepted)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositSeatAcceptedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositSeatAcceptedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositSeatAccepted represents a SeatAccepted event raised by the Chargedeposit contract.
type ChargedepositSeatAccepted struct {
	Action  [32]byte
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSeatAccepted is a free log retrieval operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Chargedeposit *ChargedepositFilterer) FilterSeatAccepted(opts *bind.FilterOpts, action [][32]byte) (*ChargedepositSeatAcceptedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositSeatAcceptedIterator{contract: _Chargedeposit.contract, event: "SeatAccepted", logs: logs, sub: sub}, nil
}

// WatchSeatAccepted is a free log subscription operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Chargedeposit *ChargedepositFilterer) WatchSeatAccepted(opts *bind.WatchOpts, sink chan<- *ChargedepositSeatAccepted, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositSeatAccepted)
				if err := _Chargedeposit.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSeatAccepted is a log parse operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Chargedeposit *ChargedepositFilterer) ParseSeatAccepted(log types.Log) (*ChargedepositSeatAccepted, error) {
	event := new(ChargedepositSeatAccepted)
	if err := _Chargedeposit.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositSignerChangedIterator is returned from FilterSignerChanged and is used to iterate over the raw logs and unpacked data for SignerChanged events raised by the Chargedeposit contract.
type ChargedepositSignerChangedIterator struct {
	Event *ChargedepositSignerChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositSignerChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositSignerChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositSignerChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositSignerChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositSignerChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositSignerChanged represents a SignerChanged event raised by the Chargedeposit contract.
type ChargedepositSignerChanged struct {
	Index   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSignerChanged is a free log retrieval operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Chargedeposit *ChargedepositFilterer) FilterSignerChanged(opts *bind.FilterOpts, index []uint8) (*ChargedepositSignerChangedIterator, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositSignerChangedIterator{contract: _Chargedeposit.contract, event: "SignerChanged", logs: logs, sub: sub}, nil
}

// WatchSignerChanged is a free log subscription operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Chargedeposit *ChargedepositFilterer) WatchSignerChanged(opts *bind.WatchOpts, sink chan<- *ChargedepositSignerChanged, index []uint8) (event.Subscription, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositSignerChanged)
				if err := _Chargedeposit.contract.UnpackLog(event, "SignerChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSignerChanged is a log parse operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Chargedeposit *ChargedepositFilterer) ParseSignerChanged(log types.Log) (*ChargedepositSignerChanged, error) {
	event := new(ChargedepositSignerChanged)
	if err := _Chargedeposit.contract.UnpackLog(event, "SignerChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositSpenderChangedIterator is returned from FilterSpenderChanged and is used to iterate over the raw logs and unpacked data for SpenderChanged events raised by the Chargedeposit contract.
type ChargedepositSpenderChangedIterator struct {
	Event *ChargedepositSpenderChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositSpenderChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositSpenderChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositSpenderChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositSpenderChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositSpenderChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositSpenderChanged represents a SpenderChanged event raised by the Chargedeposit contract.
type ChargedepositSpenderChanged struct {
	Spender common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSpenderChanged is a free log retrieval operation binding the contract event 0x5d5e0d31bea6bbc3342fa3d030ec48d51fdb768c6e5bea9ad3fc35d91663c877.
//
// Solidity: event SpenderChanged(address indexed spender)
func (_Chargedeposit *ChargedepositFilterer) FilterSpenderChanged(opts *bind.FilterOpts, spender []common.Address) (*ChargedepositSpenderChangedIterator, error) {

	var spenderRule []interface{}
	for _, spenderItem := range spender {
		spenderRule = append(spenderRule, spenderItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "SpenderChanged", spenderRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositSpenderChangedIterator{contract: _Chargedeposit.contract, event: "SpenderChanged", logs: logs, sub: sub}, nil
}

// WatchSpenderChanged is a free log subscription operation binding the contract event 0x5d5e0d31bea6bbc3342fa3d030ec48d51fdb768c6e5bea9ad3fc35d91663c877.
//
// Solidity: event SpenderChanged(address indexed spender)
func (_Chargedeposit *ChargedepositFilterer) WatchSpenderChanged(opts *bind.WatchOpts, sink chan<- *ChargedepositSpenderChanged, spender []common.Address) (event.Subscription, error) {

	var spenderRule []interface{}
	for _, spenderItem := range spender {
		spenderRule = append(spenderRule, spenderItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "SpenderChanged", spenderRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositSpenderChanged)
				if err := _Chargedeposit.contract.UnpackLog(event, "SpenderChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSpenderChanged is a log parse operation binding the contract event 0x5d5e0d31bea6bbc3342fa3d030ec48d51fdb768c6e5bea9ad3fc35d91663c877.
//
// Solidity: event SpenderChanged(address indexed spender)
func (_Chargedeposit *ChargedepositFilterer) ParseSpenderChanged(log types.Log) (*ChargedepositSpenderChanged, error) {
	event := new(ChargedepositSpenderChanged)
	if err := _Chargedeposit.contract.UnpackLog(event, "SpenderChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositSpentIterator is returned from FilterSpent and is used to iterate over the raw logs and unpacked data for Spent events raised by the Chargedeposit contract.
type ChargedepositSpentIterator struct {
	Event *ChargedepositSpent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositSpentIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositSpent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositSpent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositSpentIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositSpentIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositSpent represents a Spent event raised by the Chargedeposit contract.
type ChargedepositSpent struct {
	Id     [32]byte
	To     common.Address
	Amount *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterSpent is a free log retrieval operation binding the contract event 0x55e87e2928f99783b098039511c2748e1bc3602aec92a3feec6d30789f14b641.
//
// Solidity: event Spent(bytes32 indexed id, address indexed to, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) FilterSpent(opts *bind.FilterOpts, id [][32]byte, to []common.Address) (*ChargedepositSpentIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "Spent", idRule, toRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositSpentIterator{contract: _Chargedeposit.contract, event: "Spent", logs: logs, sub: sub}, nil
}

// WatchSpent is a free log subscription operation binding the contract event 0x55e87e2928f99783b098039511c2748e1bc3602aec92a3feec6d30789f14b641.
//
// Solidity: event Spent(bytes32 indexed id, address indexed to, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) WatchSpent(opts *bind.WatchOpts, sink chan<- *ChargedepositSpent, id [][32]byte, to []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "Spent", idRule, toRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositSpent)
				if err := _Chargedeposit.contract.UnpackLog(event, "Spent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSpent is a log parse operation binding the contract event 0x55e87e2928f99783b098039511c2748e1bc3602aec92a3feec6d30789f14b641.
//
// Solidity: event Spent(bytes32 indexed id, address indexed to, uint256 amount)
func (_Chargedeposit *ChargedepositFilterer) ParseSpent(log types.Log) (*ChargedepositSpent, error) {
	event := new(ChargedepositSpent)
	if err := _Chargedeposit.contract.UnpackLog(event, "Spent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// ChargedepositStrayReturnedIterator is returned from FilterStrayReturned and is used to iterate over the raw logs and unpacked data for StrayReturned events raised by the Chargedeposit contract.
type ChargedepositStrayReturnedIterator struct {
	Event *ChargedepositStrayReturned // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *ChargedepositStrayReturnedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(ChargedepositStrayReturned)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(ChargedepositStrayReturned)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *ChargedepositStrayReturnedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *ChargedepositStrayReturnedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// ChargedepositStrayReturned represents a StrayReturned event raised by the Chargedeposit contract.
type ChargedepositStrayReturned struct {
	Token    common.Address
	To       common.Address
	Amount   *big.Int
	TxHash   [32]byte
	LogIndex *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterStrayReturned is a free log retrieval operation binding the contract event 0x8983460eff719180146d9c3a123b9e558f64ce65bdbe8b46f9b3919466ee8b74.
//
// Solidity: event StrayReturned(address indexed token, address indexed to, uint256 amount, bytes32 txHash, uint256 logIndex)
func (_Chargedeposit *ChargedepositFilterer) FilterStrayReturned(opts *bind.FilterOpts, token []common.Address, to []common.Address) (*ChargedepositStrayReturnedIterator, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _Chargedeposit.contract.FilterLogs(opts, "StrayReturned", tokenRule, toRule)
	if err != nil {
		return nil, err
	}
	return &ChargedepositStrayReturnedIterator{contract: _Chargedeposit.contract, event: "StrayReturned", logs: logs, sub: sub}, nil
}

// WatchStrayReturned is a free log subscription operation binding the contract event 0x8983460eff719180146d9c3a123b9e558f64ce65bdbe8b46f9b3919466ee8b74.
//
// Solidity: event StrayReturned(address indexed token, address indexed to, uint256 amount, bytes32 txHash, uint256 logIndex)
func (_Chargedeposit *ChargedepositFilterer) WatchStrayReturned(opts *bind.WatchOpts, sink chan<- *ChargedepositStrayReturned, token []common.Address, to []common.Address) (event.Subscription, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _Chargedeposit.contract.WatchLogs(opts, "StrayReturned", tokenRule, toRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(ChargedepositStrayReturned)
				if err := _Chargedeposit.contract.UnpackLog(event, "StrayReturned", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseStrayReturned is a log parse operation binding the contract event 0x8983460eff719180146d9c3a123b9e558f64ce65bdbe8b46f9b3919466ee8b74.
//
// Solidity: event StrayReturned(address indexed token, address indexed to, uint256 amount, bytes32 txHash, uint256 logIndex)
func (_Chargedeposit *ChargedepositFilterer) ParseStrayReturned(log types.Log) (*ChargedepositStrayReturned, error) {
	event := new(ChargedepositStrayReturned)
	if err := _Chargedeposit.contract.UnpackLog(event, "StrayReturned", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
