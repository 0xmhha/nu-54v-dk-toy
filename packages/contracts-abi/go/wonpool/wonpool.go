// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package wonpool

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

// WonPoolConfig is an auto generated low-level Go binding around an user-defined struct.
type WonPoolConfig struct {
	Asset         common.Address
	AssetDecimals uint8
	AssetIsCoin   bool
	Treasury      common.Address
	ChainId       *big.Int
	MinWon        *big.Int
	MinRate       *big.Int
	MaxRate       *big.Int
	Limits        WonPoolLimits
	Origin        WonPoolOrigin
}

// WonPoolConfirmation is an auto generated low-level Go binding around an user-defined struct.
type WonPoolConfirmation struct {
	Fast            bool
	SourceBlockHash [32]byte
	Until           *big.Int
}

// WonPoolLimits is an auto generated low-level Go binding around an user-defined struct.
type WonPoolLimits struct {
	PerPayout     *big.Int
	AccountDaily  *big.Int
	TotalDaily    *big.Int
	FastPerPayout *big.Int
	FastDaily     *big.Int
}

// WonPoolOrigin is an auto generated low-level Go binding around an user-defined struct.
type WonPoolOrigin struct {
	ChainId *big.Int
	Deposit common.Address
}

// WonPoolPayout is an auto generated low-level Go binding around an user-defined struct.
type WonPoolPayout struct {
	Board     common.Address
	Payer     common.Address
	WonAmount *big.Int
	PaidAt    uint64
	Fast      bool
}

// WonpoolMetaData contains all meta data concerning the Wonpool contract.
var WonpoolMetaData = &bind.MetaData{
	ABI: "[{\"inputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"quoter\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"witness\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"pauser\",\"type\":\"address\"},{\"internalType\":\"address[3]\",\"name\":\"signers\",\"type\":\"address[3]\"}],\"internalType\":\"structChargeGovernance.Keys\",\"name\":\"keys\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"address\",\"name\":\"asset\",\"type\":\"address\"},{\"internalType\":\"uint8\",\"name\":\"assetDecimals\",\"type\":\"uint8\"},{\"internalType\":\"bool\",\"name\":\"assetIsCoin\",\"type\":\"bool\"},{\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"minWon\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"},{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastPerPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastDaily\",\"type\":\"uint256\"}],\"internalType\":\"structWonPool.Limits\",\"name\":\"limits\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"}],\"internalType\":\"structWonPool.Origin\",\"name\":\"origin\",\"type\":\"tuple\"}],\"internalType\":\"structWonPool.Config\",\"name\":\"config\",\"type\":\"tuple\"}],\"stateMutability\":\"nonpayable\",\"type\":\"constructor\"},{\"stateMutability\":\"payable\",\"type\":\"receive\"},{\"inputs\":[],\"name\":\"BUCKETS\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"LONGEST_SIGNATURE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"acceptSeat\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"acceptSeatDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"subject\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"actionDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"actionOf\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"pure\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"addOrigin\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"asset\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"assetDecimals\",\"outputs\":[{\"internalType\":\"uint8\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"assetIsCoin\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"cancelEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"cancelProposal\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"chainId\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"bool\",\"name\":\"fast\",\"type\":\"bool\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"confirmationDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"}],\"name\":\"disableKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"domainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"emergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"emergencyExitStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitProposedAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"generation\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"}],\"name\":\"isOrigin\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"limits\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"perPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastPerPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastDaily\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastPerPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastDaily\",\"type\":\"uint256\"}],\"internalType\":\"structWonPool.Limits\",\"name\":\"next\",\"type\":\"tuple\"}],\"name\":\"lowerLimits\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"maxRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minWon\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"}],\"name\":\"narrowRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pausePays\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"pausePaysBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauser\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauserRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"}],\"internalType\":\"structWonPool.Origin\",\"name\":\"origin\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"uint8\",\"name\":\"method\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"usdc\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"wonChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"pool\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"won\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"feeWon\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"expiresAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"payBy\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"number\",\"type\":\"bytes32\"}],\"internalType\":\"structChargeTypes.Quote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoteSignature\",\"type\":\"bytes\"},{\"components\":[{\"internalType\":\"bool\",\"name\":\"fast\",\"type\":\"bool\"},{\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"internalType\":\"structWonPool.Confirmation\",\"name\":\"confirmation\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"witnessSignature\",\"type\":\"bytes\"}],\"name\":\"pay\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"}],\"internalType\":\"structWonPool.Origin\",\"name\":\"origin\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"uint8\",\"name\":\"method\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"usdc\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"wonChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"pool\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"won\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"feeWon\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"expiresAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"payBy\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"number\",\"type\":\"bytes32\"}],\"internalType\":\"structChargeTypes.Quote\",\"name\":\"quote\",\"type\":\"tuple\"}],\"name\":\"payoutId\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"pure\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"}],\"name\":\"payoutOf\",\"outputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"paidAt\",\"type\":\"uint64\"},{\"internalType\":\"bool\",\"name\":\"fast\",\"type\":\"bool\"}],\"internalType\":\"structWonPool.Payout\",\"name\":\"\",\"type\":\"tuple\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"paysPaused\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"}],\"name\":\"proposalRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"proposalStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"proposals\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"proposedAt\",\"type\":\"uint64\"},{\"internalType\":\"enumChargeGovernance.ProposalState\",\"name\":\"state\",\"type\":\"uint8\"},{\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"replaces\",\"type\":\"uint8\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"propose\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"proposeEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"quoter\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastPerPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastDaily\",\"type\":\"uint256\"}],\"internalType\":\"structWonPool.Limits\",\"name\":\"next\",\"type\":\"tuple\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"raiseLimits\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"relay\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"}],\"name\":\"removeOrigin\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"token\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"returnToken\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"seatAccepted\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setSigner\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"name\":\"signers\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"treasury\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"unitScale\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"unpausePays\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"}],\"name\":\"usedByBoard\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"}],\"name\":\"usedByPayer\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"usedFast\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"usedTotal\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"voidPauserReplacements\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"assetAmount\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"withdraw\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"witness\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"ChangeApplied\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"ChangeCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"ChangeProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"from\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"CoinReceived\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"EmergencyExitProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitTaken\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"KeyChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDaily\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastPerPayout\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"fastDaily\",\"type\":\"uint256\"}],\"indexed\":false,\"internalType\":\"structWonPool.Limits\",\"name\":\"limits\",\"type\":\"tuple\"}],\"name\":\"LimitsChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"deposit\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"allowed\",\"type\":\"bool\"}],\"name\":\"OriginSet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"payer\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"assetAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"fast\",\"type\":\"bool\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"sourceDeposit\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"}],\"name\":\"Paid\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"PauserReplacementsVoided\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"paused\",\"type\":\"bool\"}],\"name\":\"PaysPausedSet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"}],\"name\":\"RatesChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SeatAccepted\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SignerChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"token\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"TokenReturned\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"assetAmount\",\"type\":\"uint256\"}],\"name\":\"Withdrawn\",\"type\":\"event\"},{\"inputs\":[],\"name\":\"AlreadyPaid\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"CoinNotAccepted\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidAmount\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidParameters\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidQuote\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidState\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidTime\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"LimitExceeded\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"PaysPaused\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Reentered\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"SignersNotDistinct\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenBalanceMismatch\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenTransferFailed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Unauthorized\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"UnknownOrigin\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"WrongChain\",\"type\":\"error\"}]",
}

// WonpoolABI is the input ABI used to generate the binding from.
// Deprecated: Use WonpoolMetaData.ABI instead.
var WonpoolABI = WonpoolMetaData.ABI

// Wonpool is an auto generated Go binding around an Ethereum contract.
type Wonpool struct {
	WonpoolCaller     // Read-only binding to the contract
	WonpoolTransactor // Write-only binding to the contract
	WonpoolFilterer   // Log filterer for contract events
}

// WonpoolCaller is an auto generated read-only Go binding around an Ethereum contract.
type WonpoolCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonpoolTransactor is an auto generated write-only Go binding around an Ethereum contract.
type WonpoolTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonpoolFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type WonpoolFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonpoolSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type WonpoolSession struct {
	Contract     *Wonpool          // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// WonpoolCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type WonpoolCallerSession struct {
	Contract *WonpoolCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts  // Call options to use throughout this session
}

// WonpoolTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type WonpoolTransactorSession struct {
	Contract     *WonpoolTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts  // Transaction auth options to use throughout this session
}

// WonpoolRaw is an auto generated low-level Go binding around an Ethereum contract.
type WonpoolRaw struct {
	Contract *Wonpool // Generic contract binding to access the raw methods on
}

// WonpoolCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type WonpoolCallerRaw struct {
	Contract *WonpoolCaller // Generic read-only contract binding to access the raw methods on
}

// WonpoolTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type WonpoolTransactorRaw struct {
	Contract *WonpoolTransactor // Generic write-only contract binding to access the raw methods on
}

// NewWonpool creates a new instance of Wonpool, bound to a specific deployed contract.
func NewWonpool(address common.Address, backend bind.ContractBackend) (*Wonpool, error) {
	contract, err := bindWonpool(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Wonpool{WonpoolCaller: WonpoolCaller{contract: contract}, WonpoolTransactor: WonpoolTransactor{contract: contract}, WonpoolFilterer: WonpoolFilterer{contract: contract}}, nil
}

// NewWonpoolCaller creates a new read-only instance of Wonpool, bound to a specific deployed contract.
func NewWonpoolCaller(address common.Address, caller bind.ContractCaller) (*WonpoolCaller, error) {
	contract, err := bindWonpool(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &WonpoolCaller{contract: contract}, nil
}

// NewWonpoolTransactor creates a new write-only instance of Wonpool, bound to a specific deployed contract.
func NewWonpoolTransactor(address common.Address, transactor bind.ContractTransactor) (*WonpoolTransactor, error) {
	contract, err := bindWonpool(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &WonpoolTransactor{contract: contract}, nil
}

// NewWonpoolFilterer creates a new log filterer instance of Wonpool, bound to a specific deployed contract.
func NewWonpoolFilterer(address common.Address, filterer bind.ContractFilterer) (*WonpoolFilterer, error) {
	contract, err := bindWonpool(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &WonpoolFilterer{contract: contract}, nil
}

// bindWonpool binds a generic wrapper to an already deployed contract.
func bindWonpool(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := WonpoolMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Wonpool *WonpoolRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Wonpool.Contract.WonpoolCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Wonpool *WonpoolRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonpool.Contract.WonpoolTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Wonpool *WonpoolRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Wonpool.Contract.WonpoolTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Wonpool *WonpoolCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Wonpool.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Wonpool *WonpoolTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonpool.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Wonpool *WonpoolTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Wonpool.Contract.contract.Transact(opts, method, params...)
}

// BUCKETS is a free data retrieval call binding the contract method 0x04491038.
//
// Solidity: function BUCKETS() view returns(uint256)
func (_Wonpool *WonpoolCaller) BUCKETS(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "BUCKETS")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// BUCKETS is a free data retrieval call binding the contract method 0x04491038.
//
// Solidity: function BUCKETS() view returns(uint256)
func (_Wonpool *WonpoolSession) BUCKETS() (*big.Int, error) {
	return _Wonpool.Contract.BUCKETS(&_Wonpool.CallOpts)
}

// BUCKETS is a free data retrieval call binding the contract method 0x04491038.
//
// Solidity: function BUCKETS() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) BUCKETS() (*big.Int, error) {
	return _Wonpool.Contract.BUCKETS(&_Wonpool.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonpool *WonpoolCaller) CHANGEDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "CHANGE_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonpool *WonpoolSession) CHANGEDELAY() (uint64, error) {
	return _Wonpool.Contract.CHANGEDELAY(&_Wonpool.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonpool *WonpoolCallerSession) CHANGEDELAY() (uint64, error) {
	return _Wonpool.Contract.CHANGEDELAY(&_Wonpool.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonpool *WonpoolCaller) CHANGEWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "CHANGE_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonpool *WonpoolSession) CHANGEWINDOW() (uint64, error) {
	return _Wonpool.Contract.CHANGEWINDOW(&_Wonpool.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonpool *WonpoolCallerSession) CHANGEWINDOW() (uint64, error) {
	return _Wonpool.Contract.CHANGEWINDOW(&_Wonpool.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonpool *WonpoolCaller) EMERGENCYDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "EMERGENCY_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonpool *WonpoolSession) EMERGENCYDELAY() (uint64, error) {
	return _Wonpool.Contract.EMERGENCYDELAY(&_Wonpool.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonpool *WonpoolCallerSession) EMERGENCYDELAY() (uint64, error) {
	return _Wonpool.Contract.EMERGENCYDELAY(&_Wonpool.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonpool *WonpoolCaller) EMERGENCYWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "EMERGENCY_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonpool *WonpoolSession) EMERGENCYWINDOW() (uint64, error) {
	return _Wonpool.Contract.EMERGENCYWINDOW(&_Wonpool.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonpool *WonpoolCallerSession) EMERGENCYWINDOW() (uint64, error) {
	return _Wonpool.Contract.EMERGENCYWINDOW(&_Wonpool.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonpool *WonpoolCaller) LONGESTSIGNATURE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "LONGEST_SIGNATURE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonpool *WonpoolSession) LONGESTSIGNATURE() (uint64, error) {
	return _Wonpool.Contract.LONGESTSIGNATURE(&_Wonpool.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonpool *WonpoolCallerSession) LONGESTSIGNATURE() (uint64, error) {
	return _Wonpool.Contract.LONGESTSIGNATURE(&_Wonpool.CallOpts)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolCaller) AcceptSeatDigest(opts *bind.CallOpts, index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "acceptSeatDigest", index, to, salt, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonpool.Contract.AcceptSeatDigest(&_Wonpool.CallOpts, index, to, salt, until)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolCallerSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonpool.Contract.AcceptSeatDigest(&_Wonpool.CallOpts, index, to, salt, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolCaller) ActionDigest(opts *bind.CallOpts, kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "actionDigest", kind, subject, round, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Wonpool.Contract.ActionDigest(&_Wonpool.CallOpts, kind, subject, round, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolCallerSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Wonpool.Contract.ActionDigest(&_Wonpool.CallOpts, kind, subject, round, until)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonpool *WonpoolCaller) ActionOf(opts *bind.CallOpts, kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "actionOf", kind, arguments, salt)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonpool *WonpoolSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Wonpool.Contract.ActionOf(&_Wonpool.CallOpts, kind, arguments, salt)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonpool *WonpoolCallerSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Wonpool.Contract.ActionOf(&_Wonpool.CallOpts, kind, arguments, salt)
}

// Asset is a free data retrieval call binding the contract method 0x38d52e0f.
//
// Solidity: function asset() view returns(address)
func (_Wonpool *WonpoolCaller) Asset(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "asset")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Asset is a free data retrieval call binding the contract method 0x38d52e0f.
//
// Solidity: function asset() view returns(address)
func (_Wonpool *WonpoolSession) Asset() (common.Address, error) {
	return _Wonpool.Contract.Asset(&_Wonpool.CallOpts)
}

// Asset is a free data retrieval call binding the contract method 0x38d52e0f.
//
// Solidity: function asset() view returns(address)
func (_Wonpool *WonpoolCallerSession) Asset() (common.Address, error) {
	return _Wonpool.Contract.Asset(&_Wonpool.CallOpts)
}

// AssetDecimals is a free data retrieval call binding the contract method 0xc2d41601.
//
// Solidity: function assetDecimals() view returns(uint8)
func (_Wonpool *WonpoolCaller) AssetDecimals(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "assetDecimals")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// AssetDecimals is a free data retrieval call binding the contract method 0xc2d41601.
//
// Solidity: function assetDecimals() view returns(uint8)
func (_Wonpool *WonpoolSession) AssetDecimals() (uint8, error) {
	return _Wonpool.Contract.AssetDecimals(&_Wonpool.CallOpts)
}

// AssetDecimals is a free data retrieval call binding the contract method 0xc2d41601.
//
// Solidity: function assetDecimals() view returns(uint8)
func (_Wonpool *WonpoolCallerSession) AssetDecimals() (uint8, error) {
	return _Wonpool.Contract.AssetDecimals(&_Wonpool.CallOpts)
}

// AssetIsCoin is a free data retrieval call binding the contract method 0x9dfe0422.
//
// Solidity: function assetIsCoin() view returns(bool)
func (_Wonpool *WonpoolCaller) AssetIsCoin(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "assetIsCoin")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// AssetIsCoin is a free data retrieval call binding the contract method 0x9dfe0422.
//
// Solidity: function assetIsCoin() view returns(bool)
func (_Wonpool *WonpoolSession) AssetIsCoin() (bool, error) {
	return _Wonpool.Contract.AssetIsCoin(&_Wonpool.CallOpts)
}

// AssetIsCoin is a free data retrieval call binding the contract method 0x9dfe0422.
//
// Solidity: function assetIsCoin() view returns(bool)
func (_Wonpool *WonpoolCallerSession) AssetIsCoin() (bool, error) {
	return _Wonpool.Contract.AssetIsCoin(&_Wonpool.CallOpts)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonpool *WonpoolCaller) ChainId(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "chainId")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonpool *WonpoolSession) ChainId() (*big.Int, error) {
	return _Wonpool.Contract.ChainId(&_Wonpool.CallOpts)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) ChainId() (*big.Int, error) {
	return _Wonpool.Contract.ChainId(&_Wonpool.CallOpts)
}

// ConfirmationDigest is a free data retrieval call binding the contract method 0x0d751774.
//
// Solidity: function confirmationDigest(bytes32 id, bytes32 sourceBlockHash, bool fast, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolCaller) ConfirmationDigest(opts *bind.CallOpts, id [32]byte, sourceBlockHash [32]byte, fast bool, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "confirmationDigest", id, sourceBlockHash, fast, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ConfirmationDigest is a free data retrieval call binding the contract method 0x0d751774.
//
// Solidity: function confirmationDigest(bytes32 id, bytes32 sourceBlockHash, bool fast, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolSession) ConfirmationDigest(id [32]byte, sourceBlockHash [32]byte, fast bool, until *big.Int) ([32]byte, error) {
	return _Wonpool.Contract.ConfirmationDigest(&_Wonpool.CallOpts, id, sourceBlockHash, fast, until)
}

// ConfirmationDigest is a free data retrieval call binding the contract method 0x0d751774.
//
// Solidity: function confirmationDigest(bytes32 id, bytes32 sourceBlockHash, bool fast, uint256 until) view returns(bytes32)
func (_Wonpool *WonpoolCallerSession) ConfirmationDigest(id [32]byte, sourceBlockHash [32]byte, fast bool, until *big.Int) ([32]byte, error) {
	return _Wonpool.Contract.ConfirmationDigest(&_Wonpool.CallOpts, id, sourceBlockHash, fast, until)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonpool *WonpoolCaller) DomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "domainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonpool *WonpoolSession) DomainSeparator() ([32]byte, error) {
	return _Wonpool.Contract.DomainSeparator(&_Wonpool.CallOpts)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonpool *WonpoolCallerSession) DomainSeparator() ([32]byte, error) {
	return _Wonpool.Contract.DomainSeparator(&_Wonpool.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonpool *WonpoolCaller) EmergencyExitStatus(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "emergencyExitStatus")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonpool *WonpoolSession) EmergencyExitStatus() (uint8, error) {
	return _Wonpool.Contract.EmergencyExitStatus(&_Wonpool.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonpool *WonpoolCallerSession) EmergencyExitStatus() (uint8, error) {
	return _Wonpool.Contract.EmergencyExitStatus(&_Wonpool.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonpool *WonpoolCaller) ExitProposedAt(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "exitProposedAt")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonpool *WonpoolSession) ExitProposedAt() (uint64, error) {
	return _Wonpool.Contract.ExitProposedAt(&_Wonpool.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonpool *WonpoolCallerSession) ExitProposedAt() (uint64, error) {
	return _Wonpool.Contract.ExitProposedAt(&_Wonpool.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonpool *WonpoolCaller) ExitRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "exitRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonpool *WonpoolSession) ExitRound() (*big.Int, error) {
	return _Wonpool.Contract.ExitRound(&_Wonpool.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) ExitRound() (*big.Int, error) {
	return _Wonpool.Contract.ExitRound(&_Wonpool.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonpool *WonpoolCaller) Generation(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "generation")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonpool *WonpoolSession) Generation() (*big.Int, error) {
	return _Wonpool.Contract.Generation(&_Wonpool.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) Generation() (*big.Int, error) {
	return _Wonpool.Contract.Generation(&_Wonpool.CallOpts)
}

// IsOrigin is a free data retrieval call binding the contract method 0xaa679847.
//
// Solidity: function isOrigin(uint256 sourceChainId, address deposit) view returns(bool)
func (_Wonpool *WonpoolCaller) IsOrigin(opts *bind.CallOpts, sourceChainId *big.Int, deposit common.Address) (bool, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "isOrigin", sourceChainId, deposit)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// IsOrigin is a free data retrieval call binding the contract method 0xaa679847.
//
// Solidity: function isOrigin(uint256 sourceChainId, address deposit) view returns(bool)
func (_Wonpool *WonpoolSession) IsOrigin(sourceChainId *big.Int, deposit common.Address) (bool, error) {
	return _Wonpool.Contract.IsOrigin(&_Wonpool.CallOpts, sourceChainId, deposit)
}

// IsOrigin is a free data retrieval call binding the contract method 0xaa679847.
//
// Solidity: function isOrigin(uint256 sourceChainId, address deposit) view returns(bool)
func (_Wonpool *WonpoolCallerSession) IsOrigin(sourceChainId *big.Int, deposit common.Address) (bool, error) {
	return _Wonpool.Contract.IsOrigin(&_Wonpool.CallOpts, sourceChainId, deposit)
}

// Limits is a free data retrieval call binding the contract method 0x860aefcf.
//
// Solidity: function limits() view returns(uint256 perPayout, uint256 accountDaily, uint256 totalDaily, uint256 fastPerPayout, uint256 fastDaily)
func (_Wonpool *WonpoolCaller) Limits(opts *bind.CallOpts) (struct {
	PerPayout     *big.Int
	AccountDaily  *big.Int
	TotalDaily    *big.Int
	FastPerPayout *big.Int
	FastDaily     *big.Int
}, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "limits")

	outstruct := new(struct {
		PerPayout     *big.Int
		AccountDaily  *big.Int
		TotalDaily    *big.Int
		FastPerPayout *big.Int
		FastDaily     *big.Int
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.PerPayout = *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)
	outstruct.AccountDaily = *abi.ConvertType(out[1], new(*big.Int)).(**big.Int)
	outstruct.TotalDaily = *abi.ConvertType(out[2], new(*big.Int)).(**big.Int)
	outstruct.FastPerPayout = *abi.ConvertType(out[3], new(*big.Int)).(**big.Int)
	outstruct.FastDaily = *abi.ConvertType(out[4], new(*big.Int)).(**big.Int)

	return *outstruct, err

}

// Limits is a free data retrieval call binding the contract method 0x860aefcf.
//
// Solidity: function limits() view returns(uint256 perPayout, uint256 accountDaily, uint256 totalDaily, uint256 fastPerPayout, uint256 fastDaily)
func (_Wonpool *WonpoolSession) Limits() (struct {
	PerPayout     *big.Int
	AccountDaily  *big.Int
	TotalDaily    *big.Int
	FastPerPayout *big.Int
	FastDaily     *big.Int
}, error) {
	return _Wonpool.Contract.Limits(&_Wonpool.CallOpts)
}

// Limits is a free data retrieval call binding the contract method 0x860aefcf.
//
// Solidity: function limits() view returns(uint256 perPayout, uint256 accountDaily, uint256 totalDaily, uint256 fastPerPayout, uint256 fastDaily)
func (_Wonpool *WonpoolCallerSession) Limits() (struct {
	PerPayout     *big.Int
	AccountDaily  *big.Int
	TotalDaily    *big.Int
	FastPerPayout *big.Int
	FastDaily     *big.Int
}, error) {
	return _Wonpool.Contract.Limits(&_Wonpool.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonpool *WonpoolCaller) MaxRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "maxRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonpool *WonpoolSession) MaxRate() (*big.Int, error) {
	return _Wonpool.Contract.MaxRate(&_Wonpool.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) MaxRate() (*big.Int, error) {
	return _Wonpool.Contract.MaxRate(&_Wonpool.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonpool *WonpoolCaller) MinRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "minRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonpool *WonpoolSession) MinRate() (*big.Int, error) {
	return _Wonpool.Contract.MinRate(&_Wonpool.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) MinRate() (*big.Int, error) {
	return _Wonpool.Contract.MinRate(&_Wonpool.CallOpts)
}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Wonpool *WonpoolCaller) MinWon(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "minWon")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Wonpool *WonpoolSession) MinWon() (*big.Int, error) {
	return _Wonpool.Contract.MinWon(&_Wonpool.CallOpts)
}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) MinWon() (*big.Int, error) {
	return _Wonpool.Contract.MinWon(&_Wonpool.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonpool *WonpoolCaller) PauseRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "pauseRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonpool *WonpoolSession) PauseRound() (*big.Int, error) {
	return _Wonpool.Contract.PauseRound(&_Wonpool.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) PauseRound() (*big.Int, error) {
	return _Wonpool.Contract.PauseRound(&_Wonpool.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonpool *WonpoolCaller) Pauser(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "pauser")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonpool *WonpoolSession) Pauser() (common.Address, error) {
	return _Wonpool.Contract.Pauser(&_Wonpool.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonpool *WonpoolCallerSession) Pauser() (common.Address, error) {
	return _Wonpool.Contract.Pauser(&_Wonpool.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonpool *WonpoolCaller) PauserRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "pauserRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonpool *WonpoolSession) PauserRound() (*big.Int, error) {
	return _Wonpool.Contract.PauserRound(&_Wonpool.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) PauserRound() (*big.Int, error) {
	return _Wonpool.Contract.PauserRound(&_Wonpool.CallOpts)
}

// PayoutId is a free data retrieval call binding the contract method 0x921376d1.
//
// Solidity: function payoutId((uint256,address) origin, (uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote) pure returns(bytes32)
func (_Wonpool *WonpoolCaller) PayoutId(opts *bind.CallOpts, origin WonPoolOrigin, quote ChargeTypesQuote) ([32]byte, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "payoutId", origin, quote)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// PayoutId is a free data retrieval call binding the contract method 0x921376d1.
//
// Solidity: function payoutId((uint256,address) origin, (uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote) pure returns(bytes32)
func (_Wonpool *WonpoolSession) PayoutId(origin WonPoolOrigin, quote ChargeTypesQuote) ([32]byte, error) {
	return _Wonpool.Contract.PayoutId(&_Wonpool.CallOpts, origin, quote)
}

// PayoutId is a free data retrieval call binding the contract method 0x921376d1.
//
// Solidity: function payoutId((uint256,address) origin, (uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote) pure returns(bytes32)
func (_Wonpool *WonpoolCallerSession) PayoutId(origin WonPoolOrigin, quote ChargeTypesQuote) ([32]byte, error) {
	return _Wonpool.Contract.PayoutId(&_Wonpool.CallOpts, origin, quote)
}

// PayoutOf is a free data retrieval call binding the contract method 0xc2a2fde2.
//
// Solidity: function payoutOf(bytes32 id) view returns((address,address,uint256,uint64,bool))
func (_Wonpool *WonpoolCaller) PayoutOf(opts *bind.CallOpts, id [32]byte) (WonPoolPayout, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "payoutOf", id)

	if err != nil {
		return *new(WonPoolPayout), err
	}

	out0 := *abi.ConvertType(out[0], new(WonPoolPayout)).(*WonPoolPayout)

	return out0, err

}

// PayoutOf is a free data retrieval call binding the contract method 0xc2a2fde2.
//
// Solidity: function payoutOf(bytes32 id) view returns((address,address,uint256,uint64,bool))
func (_Wonpool *WonpoolSession) PayoutOf(id [32]byte) (WonPoolPayout, error) {
	return _Wonpool.Contract.PayoutOf(&_Wonpool.CallOpts, id)
}

// PayoutOf is a free data retrieval call binding the contract method 0xc2a2fde2.
//
// Solidity: function payoutOf(bytes32 id) view returns((address,address,uint256,uint64,bool))
func (_Wonpool *WonpoolCallerSession) PayoutOf(id [32]byte) (WonPoolPayout, error) {
	return _Wonpool.Contract.PayoutOf(&_Wonpool.CallOpts, id)
}

// PaysPaused is a free data retrieval call binding the contract method 0xae823425.
//
// Solidity: function paysPaused() view returns(bool)
func (_Wonpool *WonpoolCaller) PaysPaused(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "paysPaused")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// PaysPaused is a free data retrieval call binding the contract method 0xae823425.
//
// Solidity: function paysPaused() view returns(bool)
func (_Wonpool *WonpoolSession) PaysPaused() (bool, error) {
	return _Wonpool.Contract.PaysPaused(&_Wonpool.CallOpts)
}

// PaysPaused is a free data retrieval call binding the contract method 0xae823425.
//
// Solidity: function paysPaused() view returns(bool)
func (_Wonpool *WonpoolCallerSession) PaysPaused() (bool, error) {
	return _Wonpool.Contract.PaysPaused(&_Wonpool.CallOpts)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonpool *WonpoolCaller) ProposalRound(opts *bind.CallOpts, kind [32]byte, arguments []byte) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "proposalRound", kind, arguments)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonpool *WonpoolSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Wonpool.Contract.ProposalRound(&_Wonpool.CallOpts, kind, arguments)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonpool *WonpoolCallerSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Wonpool.Contract.ProposalRound(&_Wonpool.CallOpts, kind, arguments)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonpool *WonpoolCaller) ProposalStatus(opts *bind.CallOpts, action [32]byte) (uint8, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "proposalStatus", action)

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonpool *WonpoolSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Wonpool.Contract.ProposalStatus(&_Wonpool.CallOpts, action)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonpool *WonpoolCallerSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Wonpool.Contract.ProposalStatus(&_Wonpool.CallOpts, action)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Wonpool *WonpoolCaller) Proposals(opts *bind.CallOpts, arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "proposals", arg0)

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
func (_Wonpool *WonpoolSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Wonpool.Contract.Proposals(&_Wonpool.CallOpts, arg0)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Wonpool *WonpoolCallerSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Wonpool.Contract.Proposals(&_Wonpool.CallOpts, arg0)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonpool *WonpoolCaller) Quoter(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "quoter")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonpool *WonpoolSession) Quoter() (common.Address, error) {
	return _Wonpool.Contract.Quoter(&_Wonpool.CallOpts)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonpool *WonpoolCallerSession) Quoter() (common.Address, error) {
	return _Wonpool.Contract.Quoter(&_Wonpool.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonpool *WonpoolCaller) Relay(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "relay")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonpool *WonpoolSession) Relay() (common.Address, error) {
	return _Wonpool.Contract.Relay(&_Wonpool.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonpool *WonpoolCallerSession) Relay() (common.Address, error) {
	return _Wonpool.Contract.Relay(&_Wonpool.CallOpts)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonpool *WonpoolCaller) SeatAccepted(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "seatAccepted", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonpool *WonpoolSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Wonpool.Contract.SeatAccepted(&_Wonpool.CallOpts, arg0)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonpool *WonpoolCallerSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Wonpool.Contract.SeatAccepted(&_Wonpool.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonpool *WonpoolCaller) Signers(opts *bind.CallOpts, arg0 *big.Int) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "signers", arg0)

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonpool *WonpoolSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Wonpool.Contract.Signers(&_Wonpool.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonpool *WonpoolCallerSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Wonpool.Contract.Signers(&_Wonpool.CallOpts, arg0)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonpool *WonpoolCaller) Treasury(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "treasury")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonpool *WonpoolSession) Treasury() (common.Address, error) {
	return _Wonpool.Contract.Treasury(&_Wonpool.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonpool *WonpoolCallerSession) Treasury() (common.Address, error) {
	return _Wonpool.Contract.Treasury(&_Wonpool.CallOpts)
}

// UnitScale is a free data retrieval call binding the contract method 0x18969fcc.
//
// Solidity: function unitScale() view returns(uint256)
func (_Wonpool *WonpoolCaller) UnitScale(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "unitScale")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UnitScale is a free data retrieval call binding the contract method 0x18969fcc.
//
// Solidity: function unitScale() view returns(uint256)
func (_Wonpool *WonpoolSession) UnitScale() (*big.Int, error) {
	return _Wonpool.Contract.UnitScale(&_Wonpool.CallOpts)
}

// UnitScale is a free data retrieval call binding the contract method 0x18969fcc.
//
// Solidity: function unitScale() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) UnitScale() (*big.Int, error) {
	return _Wonpool.Contract.UnitScale(&_Wonpool.CallOpts)
}

// UsedByBoard is a free data retrieval call binding the contract method 0xfa7328dc.
//
// Solidity: function usedByBoard(address board) view returns(uint256)
func (_Wonpool *WonpoolCaller) UsedByBoard(opts *bind.CallOpts, board common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "usedByBoard", board)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedByBoard is a free data retrieval call binding the contract method 0xfa7328dc.
//
// Solidity: function usedByBoard(address board) view returns(uint256)
func (_Wonpool *WonpoolSession) UsedByBoard(board common.Address) (*big.Int, error) {
	return _Wonpool.Contract.UsedByBoard(&_Wonpool.CallOpts, board)
}

// UsedByBoard is a free data retrieval call binding the contract method 0xfa7328dc.
//
// Solidity: function usedByBoard(address board) view returns(uint256)
func (_Wonpool *WonpoolCallerSession) UsedByBoard(board common.Address) (*big.Int, error) {
	return _Wonpool.Contract.UsedByBoard(&_Wonpool.CallOpts, board)
}

// UsedByPayer is a free data retrieval call binding the contract method 0x7bebb729.
//
// Solidity: function usedByPayer(address payer) view returns(uint256)
func (_Wonpool *WonpoolCaller) UsedByPayer(opts *bind.CallOpts, payer common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "usedByPayer", payer)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedByPayer is a free data retrieval call binding the contract method 0x7bebb729.
//
// Solidity: function usedByPayer(address payer) view returns(uint256)
func (_Wonpool *WonpoolSession) UsedByPayer(payer common.Address) (*big.Int, error) {
	return _Wonpool.Contract.UsedByPayer(&_Wonpool.CallOpts, payer)
}

// UsedByPayer is a free data retrieval call binding the contract method 0x7bebb729.
//
// Solidity: function usedByPayer(address payer) view returns(uint256)
func (_Wonpool *WonpoolCallerSession) UsedByPayer(payer common.Address) (*big.Int, error) {
	return _Wonpool.Contract.UsedByPayer(&_Wonpool.CallOpts, payer)
}

// UsedFast is a free data retrieval call binding the contract method 0x64ed9b20.
//
// Solidity: function usedFast() view returns(uint256)
func (_Wonpool *WonpoolCaller) UsedFast(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "usedFast")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedFast is a free data retrieval call binding the contract method 0x64ed9b20.
//
// Solidity: function usedFast() view returns(uint256)
func (_Wonpool *WonpoolSession) UsedFast() (*big.Int, error) {
	return _Wonpool.Contract.UsedFast(&_Wonpool.CallOpts)
}

// UsedFast is a free data retrieval call binding the contract method 0x64ed9b20.
//
// Solidity: function usedFast() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) UsedFast() (*big.Int, error) {
	return _Wonpool.Contract.UsedFast(&_Wonpool.CallOpts)
}

// UsedTotal is a free data retrieval call binding the contract method 0x25294095.
//
// Solidity: function usedTotal() view returns(uint256)
func (_Wonpool *WonpoolCaller) UsedTotal(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "usedTotal")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedTotal is a free data retrieval call binding the contract method 0x25294095.
//
// Solidity: function usedTotal() view returns(uint256)
func (_Wonpool *WonpoolSession) UsedTotal() (*big.Int, error) {
	return _Wonpool.Contract.UsedTotal(&_Wonpool.CallOpts)
}

// UsedTotal is a free data retrieval call binding the contract method 0x25294095.
//
// Solidity: function usedTotal() view returns(uint256)
func (_Wonpool *WonpoolCallerSession) UsedTotal() (*big.Int, error) {
	return _Wonpool.Contract.UsedTotal(&_Wonpool.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonpool *WonpoolCaller) Witness(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonpool.contract.Call(opts, &out, "witness")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonpool *WonpoolSession) Witness() (common.Address, error) {
	return _Wonpool.Contract.Witness(&_Wonpool.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonpool *WonpoolCallerSession) Witness() (common.Address, error) {
	return _Wonpool.Contract.Witness(&_Wonpool.CallOpts)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolTransactor) AcceptSeat(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "acceptSeat", index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.AcceptSeat(&_Wonpool.TransactOpts, index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolTransactorSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.AcceptSeat(&_Wonpool.TransactOpts, index, to, salt, until, signature)
}

// AddOrigin is a paid mutator transaction binding the contract method 0x9b360a29.
//
// Solidity: function addOrigin(uint256 sourceChainId, address deposit, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) AddOrigin(opts *bind.TransactOpts, sourceChainId *big.Int, deposit common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "addOrigin", sourceChainId, deposit, salt)
}

// AddOrigin is a paid mutator transaction binding the contract method 0x9b360a29.
//
// Solidity: function addOrigin(uint256 sourceChainId, address deposit, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) AddOrigin(sourceChainId *big.Int, deposit common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.AddOrigin(&_Wonpool.TransactOpts, sourceChainId, deposit, salt)
}

// AddOrigin is a paid mutator transaction binding the contract method 0x9b360a29.
//
// Solidity: function addOrigin(uint256 sourceChainId, address deposit, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) AddOrigin(sourceChainId *big.Int, deposit common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.AddOrigin(&_Wonpool.TransactOpts, sourceChainId, deposit, salt)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactor) CancelEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "cancelEmergencyExit", until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.CancelEmergencyExit(&_Wonpool.TransactOpts, until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactorSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.CancelEmergencyExit(&_Wonpool.TransactOpts, until, signatures)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolTransactor) CancelProposal(opts *bind.TransactOpts, action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "cancelProposal", action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.CancelProposal(&_Wonpool.TransactOpts, action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolTransactorSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.CancelProposal(&_Wonpool.TransactOpts, action, until, signature)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonpool *WonpoolTransactor) DisableKey(opts *bind.TransactOpts, which uint8) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "disableKey", which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonpool *WonpoolSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Wonpool.Contract.DisableKey(&_Wonpool.TransactOpts, which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonpool *WonpoolTransactorSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Wonpool.Contract.DisableKey(&_Wonpool.TransactOpts, which)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0x5641ec03.
//
// Solidity: function emergencyExit() returns()
func (_Wonpool *WonpoolTransactor) EmergencyExit(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "emergencyExit")
}

// EmergencyExit is a paid mutator transaction binding the contract method 0x5641ec03.
//
// Solidity: function emergencyExit() returns()
func (_Wonpool *WonpoolSession) EmergencyExit() (*types.Transaction, error) {
	return _Wonpool.Contract.EmergencyExit(&_Wonpool.TransactOpts)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0x5641ec03.
//
// Solidity: function emergencyExit() returns()
func (_Wonpool *WonpoolTransactorSession) EmergencyExit() (*types.Transaction, error) {
	return _Wonpool.Contract.EmergencyExit(&_Wonpool.TransactOpts)
}

// LowerLimits is a paid mutator transaction binding the contract method 0x704e88e9.
//
// Solidity: function lowerLimits((uint256,uint256,uint256,uint256,uint256) next) returns()
func (_Wonpool *WonpoolTransactor) LowerLimits(opts *bind.TransactOpts, next WonPoolLimits) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "lowerLimits", next)
}

// LowerLimits is a paid mutator transaction binding the contract method 0x704e88e9.
//
// Solidity: function lowerLimits((uint256,uint256,uint256,uint256,uint256) next) returns()
func (_Wonpool *WonpoolSession) LowerLimits(next WonPoolLimits) (*types.Transaction, error) {
	return _Wonpool.Contract.LowerLimits(&_Wonpool.TransactOpts, next)
}

// LowerLimits is a paid mutator transaction binding the contract method 0x704e88e9.
//
// Solidity: function lowerLimits((uint256,uint256,uint256,uint256,uint256) next) returns()
func (_Wonpool *WonpoolTransactorSession) LowerLimits(next WonPoolLimits) (*types.Transaction, error) {
	return _Wonpool.Contract.LowerLimits(&_Wonpool.TransactOpts, next)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonpool *WonpoolTransactor) NarrowRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "narrowRates", minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonpool *WonpoolSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonpool.Contract.NarrowRates(&_Wonpool.TransactOpts, minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonpool *WonpoolTransactorSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonpool.Contract.NarrowRates(&_Wonpool.TransactOpts, minRate_, maxRate_)
}

// PausePays is a paid mutator transaction binding the contract method 0x6867e4d5.
//
// Solidity: function pausePays() returns()
func (_Wonpool *WonpoolTransactor) PausePays(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "pausePays")
}

// PausePays is a paid mutator transaction binding the contract method 0x6867e4d5.
//
// Solidity: function pausePays() returns()
func (_Wonpool *WonpoolSession) PausePays() (*types.Transaction, error) {
	return _Wonpool.Contract.PausePays(&_Wonpool.TransactOpts)
}

// PausePays is a paid mutator transaction binding the contract method 0x6867e4d5.
//
// Solidity: function pausePays() returns()
func (_Wonpool *WonpoolTransactorSession) PausePays() (*types.Transaction, error) {
	return _Wonpool.Contract.PausePays(&_Wonpool.TransactOpts)
}

// PausePaysBySigners is a paid mutator transaction binding the contract method 0x199d7a90.
//
// Solidity: function pausePaysBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactor) PausePaysBySigners(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "pausePaysBySigners", until, signatures)
}

// PausePaysBySigners is a paid mutator transaction binding the contract method 0x199d7a90.
//
// Solidity: function pausePaysBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolSession) PausePaysBySigners(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.PausePaysBySigners(&_Wonpool.TransactOpts, until, signatures)
}

// PausePaysBySigners is a paid mutator transaction binding the contract method 0x199d7a90.
//
// Solidity: function pausePaysBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactorSession) PausePaysBySigners(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.PausePaysBySigners(&_Wonpool.TransactOpts, until, signatures)
}

// Pay is a paid mutator transaction binding the contract method 0xa59876e9.
//
// Solidity: function pay((uint256,address) origin, (uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote, bytes quoteSignature, (bool,bytes32,uint256) confirmation, bytes witnessSignature) returns()
func (_Wonpool *WonpoolTransactor) Pay(opts *bind.TransactOpts, origin WonPoolOrigin, quote ChargeTypesQuote, quoteSignature []byte, confirmation WonPoolConfirmation, witnessSignature []byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "pay", origin, quote, quoteSignature, confirmation, witnessSignature)
}

// Pay is a paid mutator transaction binding the contract method 0xa59876e9.
//
// Solidity: function pay((uint256,address) origin, (uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote, bytes quoteSignature, (bool,bytes32,uint256) confirmation, bytes witnessSignature) returns()
func (_Wonpool *WonpoolSession) Pay(origin WonPoolOrigin, quote ChargeTypesQuote, quoteSignature []byte, confirmation WonPoolConfirmation, witnessSignature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.Pay(&_Wonpool.TransactOpts, origin, quote, quoteSignature, confirmation, witnessSignature)
}

// Pay is a paid mutator transaction binding the contract method 0xa59876e9.
//
// Solidity: function pay((uint256,address) origin, (uint8,address,address,uint256,uint256,address,address,address,uint256,uint256,uint256,uint64,uint64,bytes32) quote, bytes quoteSignature, (bool,bytes32,uint256) confirmation, bytes witnessSignature) returns()
func (_Wonpool *WonpoolTransactorSession) Pay(origin WonPoolOrigin, quote ChargeTypesQuote, quoteSignature []byte, confirmation WonPoolConfirmation, witnessSignature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.Pay(&_Wonpool.TransactOpts, origin, quote, quoteSignature, confirmation, witnessSignature)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonpool *WonpoolTransactor) Propose(opts *bind.TransactOpts, kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "propose", kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonpool *WonpoolSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.Propose(&_Wonpool.TransactOpts, kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonpool *WonpoolTransactorSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.Propose(&_Wonpool.TransactOpts, kind, arguments, salt, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactor) ProposeEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "proposeEmergencyExit", until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.ProposeEmergencyExit(&_Wonpool.TransactOpts, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactorSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.ProposeEmergencyExit(&_Wonpool.TransactOpts, until, signatures)
}

// RaiseLimits is a paid mutator transaction binding the contract method 0xdc2000c5.
//
// Solidity: function raiseLimits((uint256,uint256,uint256,uint256,uint256) next, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) RaiseLimits(opts *bind.TransactOpts, next WonPoolLimits, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "raiseLimits", next, salt)
}

// RaiseLimits is a paid mutator transaction binding the contract method 0xdc2000c5.
//
// Solidity: function raiseLimits((uint256,uint256,uint256,uint256,uint256) next, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) RaiseLimits(next WonPoolLimits, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.RaiseLimits(&_Wonpool.TransactOpts, next, salt)
}

// RaiseLimits is a paid mutator transaction binding the contract method 0xdc2000c5.
//
// Solidity: function raiseLimits((uint256,uint256,uint256,uint256,uint256) next, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) RaiseLimits(next WonPoolLimits, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.RaiseLimits(&_Wonpool.TransactOpts, next, salt)
}

// RemoveOrigin is a paid mutator transaction binding the contract method 0xee1fb9d2.
//
// Solidity: function removeOrigin(uint256 sourceChainId, address deposit) returns()
func (_Wonpool *WonpoolTransactor) RemoveOrigin(opts *bind.TransactOpts, sourceChainId *big.Int, deposit common.Address) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "removeOrigin", sourceChainId, deposit)
}

// RemoveOrigin is a paid mutator transaction binding the contract method 0xee1fb9d2.
//
// Solidity: function removeOrigin(uint256 sourceChainId, address deposit) returns()
func (_Wonpool *WonpoolSession) RemoveOrigin(sourceChainId *big.Int, deposit common.Address) (*types.Transaction, error) {
	return _Wonpool.Contract.RemoveOrigin(&_Wonpool.TransactOpts, sourceChainId, deposit)
}

// RemoveOrigin is a paid mutator transaction binding the contract method 0xee1fb9d2.
//
// Solidity: function removeOrigin(uint256 sourceChainId, address deposit) returns()
func (_Wonpool *WonpoolTransactorSession) RemoveOrigin(sourceChainId *big.Int, deposit common.Address) (*types.Transaction, error) {
	return _Wonpool.Contract.RemoveOrigin(&_Wonpool.TransactOpts, sourceChainId, deposit)
}

// ReturnToken is a paid mutator transaction binding the contract method 0xbae0bed6.
//
// Solidity: function returnToken(address token, uint256 amount, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) ReturnToken(opts *bind.TransactOpts, token common.Address, amount *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "returnToken", token, amount, salt)
}

// ReturnToken is a paid mutator transaction binding the contract method 0xbae0bed6.
//
// Solidity: function returnToken(address token, uint256 amount, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) ReturnToken(token common.Address, amount *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.ReturnToken(&_Wonpool.TransactOpts, token, amount, salt)
}

// ReturnToken is a paid mutator transaction binding the contract method 0xbae0bed6.
//
// Solidity: function returnToken(address token, uint256 amount, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) ReturnToken(token common.Address, amount *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.ReturnToken(&_Wonpool.TransactOpts, token, amount, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) SetKey(opts *bind.TransactOpts, which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "setKey", which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.SetKey(&_Wonpool.TransactOpts, which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.SetKey(&_Wonpool.TransactOpts, which, to, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) SetRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "setRates", minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.SetRates(&_Wonpool.TransactOpts, minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.SetRates(&_Wonpool.TransactOpts, minRate_, maxRate_, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) SetSigner(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "setSigner", index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.SetSigner(&_Wonpool.TransactOpts, index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.SetSigner(&_Wonpool.TransactOpts, index, to, salt)
}

// UnpausePays is a paid mutator transaction binding the contract method 0xa4a0e983.
//
// Solidity: function unpausePays(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactor) UnpausePays(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "unpausePays", until, signatures)
}

// UnpausePays is a paid mutator transaction binding the contract method 0xa4a0e983.
//
// Solidity: function unpausePays(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolSession) UnpausePays(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.UnpausePays(&_Wonpool.TransactOpts, until, signatures)
}

// UnpausePays is a paid mutator transaction binding the contract method 0xa4a0e983.
//
// Solidity: function unpausePays(uint256 until, bytes[2] signatures) returns()
func (_Wonpool *WonpoolTransactorSession) UnpausePays(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.UnpausePays(&_Wonpool.TransactOpts, until, signatures)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolTransactor) VoidPauserReplacements(opts *bind.TransactOpts, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "voidPauserReplacements", until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.VoidPauserReplacements(&_Wonpool.TransactOpts, until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonpool *WonpoolTransactorSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonpool.Contract.VoidPauserReplacements(&_Wonpool.TransactOpts, until, signature)
}

// Withdraw is a paid mutator transaction binding the contract method 0xa8d2021a.
//
// Solidity: function withdraw(uint256 assetAmount, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactor) Withdraw(opts *bind.TransactOpts, assetAmount *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.contract.Transact(opts, "withdraw", assetAmount, salt)
}

// Withdraw is a paid mutator transaction binding the contract method 0xa8d2021a.
//
// Solidity: function withdraw(uint256 assetAmount, bytes32 salt) returns()
func (_Wonpool *WonpoolSession) Withdraw(assetAmount *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.Withdraw(&_Wonpool.TransactOpts, assetAmount, salt)
}

// Withdraw is a paid mutator transaction binding the contract method 0xa8d2021a.
//
// Solidity: function withdraw(uint256 assetAmount, bytes32 salt) returns()
func (_Wonpool *WonpoolTransactorSession) Withdraw(assetAmount *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonpool.Contract.Withdraw(&_Wonpool.TransactOpts, assetAmount, salt)
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_Wonpool *WonpoolTransactor) Receive(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonpool.contract.RawTransact(opts, nil) // calldata is disallowed for receive function
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_Wonpool *WonpoolSession) Receive() (*types.Transaction, error) {
	return _Wonpool.Contract.Receive(&_Wonpool.TransactOpts)
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_Wonpool *WonpoolTransactorSession) Receive() (*types.Transaction, error) {
	return _Wonpool.Contract.Receive(&_Wonpool.TransactOpts)
}

// WonpoolChangeAppliedIterator is returned from FilterChangeApplied and is used to iterate over the raw logs and unpacked data for ChangeApplied events raised by the Wonpool contract.
type WonpoolChangeAppliedIterator struct {
	Event *WonpoolChangeApplied // Event containing the contract specifics and raw log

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
func (it *WonpoolChangeAppliedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolChangeApplied)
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
		it.Event = new(WonpoolChangeApplied)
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
func (it *WonpoolChangeAppliedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolChangeAppliedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolChangeApplied represents a ChangeApplied event raised by the Wonpool contract.
type WonpoolChangeApplied struct {
	Action [32]byte
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeApplied is a free log retrieval operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Wonpool *WonpoolFilterer) FilterChangeApplied(opts *bind.FilterOpts, action [][32]byte) (*WonpoolChangeAppliedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolChangeAppliedIterator{contract: _Wonpool.contract, event: "ChangeApplied", logs: logs, sub: sub}, nil
}

// WatchChangeApplied is a free log subscription operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Wonpool *WonpoolFilterer) WatchChangeApplied(opts *bind.WatchOpts, sink chan<- *WonpoolChangeApplied, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolChangeApplied)
				if err := _Wonpool.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseChangeApplied(log types.Log) (*WonpoolChangeApplied, error) {
	event := new(WonpoolChangeApplied)
	if err := _Wonpool.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolChangeCancelledIterator is returned from FilterChangeCancelled and is used to iterate over the raw logs and unpacked data for ChangeCancelled events raised by the Wonpool contract.
type WonpoolChangeCancelledIterator struct {
	Event *WonpoolChangeCancelled // Event containing the contract specifics and raw log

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
func (it *WonpoolChangeCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolChangeCancelled)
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
		it.Event = new(WonpoolChangeCancelled)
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
func (it *WonpoolChangeCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolChangeCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolChangeCancelled represents a ChangeCancelled event raised by the Wonpool contract.
type WonpoolChangeCancelled struct {
	Action [32]byte
	By     uint8
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeCancelled is a free log retrieval operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Wonpool *WonpoolFilterer) FilterChangeCancelled(opts *bind.FilterOpts, action [][32]byte) (*WonpoolChangeCancelledIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolChangeCancelledIterator{contract: _Wonpool.contract, event: "ChangeCancelled", logs: logs, sub: sub}, nil
}

// WatchChangeCancelled is a free log subscription operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Wonpool *WonpoolFilterer) WatchChangeCancelled(opts *bind.WatchOpts, sink chan<- *WonpoolChangeCancelled, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolChangeCancelled)
				if err := _Wonpool.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseChangeCancelled(log types.Log) (*WonpoolChangeCancelled, error) {
	event := new(WonpoolChangeCancelled)
	if err := _Wonpool.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolChangeProposedIterator is returned from FilterChangeProposed and is used to iterate over the raw logs and unpacked data for ChangeProposed events raised by the Wonpool contract.
type WonpoolChangeProposedIterator struct {
	Event *WonpoolChangeProposed // Event containing the contract specifics and raw log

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
func (it *WonpoolChangeProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolChangeProposed)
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
		it.Event = new(WonpoolChangeProposed)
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
func (it *WonpoolChangeProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolChangeProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolChangeProposed represents a ChangeProposed event raised by the Wonpool contract.
type WonpoolChangeProposed struct {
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
func (_Wonpool *WonpoolFilterer) FilterChangeProposed(opts *bind.FilterOpts, action [][32]byte, kind [][32]byte) (*WonpoolChangeProposedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolChangeProposedIterator{contract: _Wonpool.contract, event: "ChangeProposed", logs: logs, sub: sub}, nil
}

// WatchChangeProposed is a free log subscription operation binding the contract event 0xc4bd86b935a32e76c0ad31585e16e47a0fecccd70846cfde7e3ca01da785dbe8.
//
// Solidity: event ChangeProposed(bytes32 indexed action, bytes32 indexed kind, bytes arguments, bytes32 salt, uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonpool *WonpoolFilterer) WatchChangeProposed(opts *bind.WatchOpts, sink chan<- *WonpoolChangeProposed, action [][32]byte, kind [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolChangeProposed)
				if err := _Wonpool.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseChangeProposed(log types.Log) (*WonpoolChangeProposed, error) {
	event := new(WonpoolChangeProposed)
	if err := _Wonpool.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolCoinReceivedIterator is returned from FilterCoinReceived and is used to iterate over the raw logs and unpacked data for CoinReceived events raised by the Wonpool contract.
type WonpoolCoinReceivedIterator struct {
	Event *WonpoolCoinReceived // Event containing the contract specifics and raw log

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
func (it *WonpoolCoinReceivedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolCoinReceived)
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
		it.Event = new(WonpoolCoinReceived)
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
func (it *WonpoolCoinReceivedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolCoinReceivedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolCoinReceived represents a CoinReceived event raised by the Wonpool contract.
type WonpoolCoinReceived struct {
	From   common.Address
	Amount *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterCoinReceived is a free log retrieval operation binding the contract event 0xb2217585c246e507e3fcadd4d32d0177479d19c83452fabed3d7650cac3b0420.
//
// Solidity: event CoinReceived(address indexed from, uint256 amount)
func (_Wonpool *WonpoolFilterer) FilterCoinReceived(opts *bind.FilterOpts, from []common.Address) (*WonpoolCoinReceivedIterator, error) {

	var fromRule []interface{}
	for _, fromItem := range from {
		fromRule = append(fromRule, fromItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "CoinReceived", fromRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolCoinReceivedIterator{contract: _Wonpool.contract, event: "CoinReceived", logs: logs, sub: sub}, nil
}

// WatchCoinReceived is a free log subscription operation binding the contract event 0xb2217585c246e507e3fcadd4d32d0177479d19c83452fabed3d7650cac3b0420.
//
// Solidity: event CoinReceived(address indexed from, uint256 amount)
func (_Wonpool *WonpoolFilterer) WatchCoinReceived(opts *bind.WatchOpts, sink chan<- *WonpoolCoinReceived, from []common.Address) (event.Subscription, error) {

	var fromRule []interface{}
	for _, fromItem := range from {
		fromRule = append(fromRule, fromItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "CoinReceived", fromRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolCoinReceived)
				if err := _Wonpool.contract.UnpackLog(event, "CoinReceived", log); err != nil {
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

// ParseCoinReceived is a log parse operation binding the contract event 0xb2217585c246e507e3fcadd4d32d0177479d19c83452fabed3d7650cac3b0420.
//
// Solidity: event CoinReceived(address indexed from, uint256 amount)
func (_Wonpool *WonpoolFilterer) ParseCoinReceived(log types.Log) (*WonpoolCoinReceived, error) {
	event := new(WonpoolCoinReceived)
	if err := _Wonpool.contract.UnpackLog(event, "CoinReceived", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolEmergencyExitCancelledIterator is returned from FilterEmergencyExitCancelled and is used to iterate over the raw logs and unpacked data for EmergencyExitCancelled events raised by the Wonpool contract.
type WonpoolEmergencyExitCancelledIterator struct {
	Event *WonpoolEmergencyExitCancelled // Event containing the contract specifics and raw log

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
func (it *WonpoolEmergencyExitCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolEmergencyExitCancelled)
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
		it.Event = new(WonpoolEmergencyExitCancelled)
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
func (it *WonpoolEmergencyExitCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolEmergencyExitCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolEmergencyExitCancelled represents a EmergencyExitCancelled event raised by the Wonpool contract.
type WonpoolEmergencyExitCancelled struct {
	Round *big.Int
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitCancelled is a free log retrieval operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Wonpool *WonpoolFilterer) FilterEmergencyExitCancelled(opts *bind.FilterOpts) (*WonpoolEmergencyExitCancelledIterator, error) {

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return &WonpoolEmergencyExitCancelledIterator{contract: _Wonpool.contract, event: "EmergencyExitCancelled", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitCancelled is a free log subscription operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Wonpool *WonpoolFilterer) WatchEmergencyExitCancelled(opts *bind.WatchOpts, sink chan<- *WonpoolEmergencyExitCancelled) (event.Subscription, error) {

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolEmergencyExitCancelled)
				if err := _Wonpool.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseEmergencyExitCancelled(log types.Log) (*WonpoolEmergencyExitCancelled, error) {
	event := new(WonpoolEmergencyExitCancelled)
	if err := _Wonpool.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolEmergencyExitProposedIterator is returned from FilterEmergencyExitProposed and is used to iterate over the raw logs and unpacked data for EmergencyExitProposed events raised by the Wonpool contract.
type WonpoolEmergencyExitProposedIterator struct {
	Event *WonpoolEmergencyExitProposed // Event containing the contract specifics and raw log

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
func (it *WonpoolEmergencyExitProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolEmergencyExitProposed)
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
		it.Event = new(WonpoolEmergencyExitProposed)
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
func (it *WonpoolEmergencyExitProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolEmergencyExitProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolEmergencyExitProposed represents a EmergencyExitProposed event raised by the Wonpool contract.
type WonpoolEmergencyExitProposed struct {
	Round    *big.Int
	ReadyAt  uint64
	LapsesAt uint64
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitProposed is a free log retrieval operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonpool *WonpoolFilterer) FilterEmergencyExitProposed(opts *bind.FilterOpts) (*WonpoolEmergencyExitProposedIterator, error) {

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return &WonpoolEmergencyExitProposedIterator{contract: _Wonpool.contract, event: "EmergencyExitProposed", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitProposed is a free log subscription operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonpool *WonpoolFilterer) WatchEmergencyExitProposed(opts *bind.WatchOpts, sink chan<- *WonpoolEmergencyExitProposed) (event.Subscription, error) {

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolEmergencyExitProposed)
				if err := _Wonpool.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseEmergencyExitProposed(log types.Log) (*WonpoolEmergencyExitProposed, error) {
	event := new(WonpoolEmergencyExitProposed)
	if err := _Wonpool.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolEmergencyExitTakenIterator is returned from FilterEmergencyExitTaken and is used to iterate over the raw logs and unpacked data for EmergencyExitTaken events raised by the Wonpool contract.
type WonpoolEmergencyExitTakenIterator struct {
	Event *WonpoolEmergencyExitTaken // Event containing the contract specifics and raw log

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
func (it *WonpoolEmergencyExitTakenIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolEmergencyExitTaken)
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
		it.Event = new(WonpoolEmergencyExitTaken)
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
func (it *WonpoolEmergencyExitTakenIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolEmergencyExitTakenIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolEmergencyExitTaken represents a EmergencyExitTaken event raised by the Wonpool contract.
type WonpoolEmergencyExitTaken struct {
	Id       [32]byte
	Treasury common.Address
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitTaken is a free log retrieval operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Wonpool *WonpoolFilterer) FilterEmergencyExitTaken(opts *bind.FilterOpts, id [][32]byte, treasury []common.Address) (*WonpoolEmergencyExitTakenIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolEmergencyExitTakenIterator{contract: _Wonpool.contract, event: "EmergencyExitTaken", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitTaken is a free log subscription operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Wonpool *WonpoolFilterer) WatchEmergencyExitTaken(opts *bind.WatchOpts, sink chan<- *WonpoolEmergencyExitTaken, id [][32]byte, treasury []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolEmergencyExitTaken)
				if err := _Wonpool.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseEmergencyExitTaken(log types.Log) (*WonpoolEmergencyExitTaken, error) {
	event := new(WonpoolEmergencyExitTaken)
	if err := _Wonpool.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolKeyChangedIterator is returned from FilterKeyChanged and is used to iterate over the raw logs and unpacked data for KeyChanged events raised by the Wonpool contract.
type WonpoolKeyChangedIterator struct {
	Event *WonpoolKeyChanged // Event containing the contract specifics and raw log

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
func (it *WonpoolKeyChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolKeyChanged)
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
		it.Event = new(WonpoolKeyChanged)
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
func (it *WonpoolKeyChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolKeyChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolKeyChanged represents a KeyChanged event raised by the Wonpool contract.
type WonpoolKeyChanged struct {
	Which   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterKeyChanged is a free log retrieval operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Wonpool *WonpoolFilterer) FilterKeyChanged(opts *bind.FilterOpts, which []uint8) (*WonpoolKeyChangedIterator, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolKeyChangedIterator{contract: _Wonpool.contract, event: "KeyChanged", logs: logs, sub: sub}, nil
}

// WatchKeyChanged is a free log subscription operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Wonpool *WonpoolFilterer) WatchKeyChanged(opts *bind.WatchOpts, sink chan<- *WonpoolKeyChanged, which []uint8) (event.Subscription, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolKeyChanged)
				if err := _Wonpool.contract.UnpackLog(event, "KeyChanged", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseKeyChanged(log types.Log) (*WonpoolKeyChanged, error) {
	event := new(WonpoolKeyChanged)
	if err := _Wonpool.contract.UnpackLog(event, "KeyChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolLimitsChangedIterator is returned from FilterLimitsChanged and is used to iterate over the raw logs and unpacked data for LimitsChanged events raised by the Wonpool contract.
type WonpoolLimitsChangedIterator struct {
	Event *WonpoolLimitsChanged // Event containing the contract specifics and raw log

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
func (it *WonpoolLimitsChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolLimitsChanged)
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
		it.Event = new(WonpoolLimitsChanged)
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
func (it *WonpoolLimitsChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolLimitsChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolLimitsChanged represents a LimitsChanged event raised by the Wonpool contract.
type WonpoolLimitsChanged struct {
	Limits WonPoolLimits
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterLimitsChanged is a free log retrieval operation binding the contract event 0xdb60a0da49aa058bb769caba7c2d4f69d5c5742ca5366cde3823024e1593757e.
//
// Solidity: event LimitsChanged((uint256,uint256,uint256,uint256,uint256) limits)
func (_Wonpool *WonpoolFilterer) FilterLimitsChanged(opts *bind.FilterOpts) (*WonpoolLimitsChangedIterator, error) {

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "LimitsChanged")
	if err != nil {
		return nil, err
	}
	return &WonpoolLimitsChangedIterator{contract: _Wonpool.contract, event: "LimitsChanged", logs: logs, sub: sub}, nil
}

// WatchLimitsChanged is a free log subscription operation binding the contract event 0xdb60a0da49aa058bb769caba7c2d4f69d5c5742ca5366cde3823024e1593757e.
//
// Solidity: event LimitsChanged((uint256,uint256,uint256,uint256,uint256) limits)
func (_Wonpool *WonpoolFilterer) WatchLimitsChanged(opts *bind.WatchOpts, sink chan<- *WonpoolLimitsChanged) (event.Subscription, error) {

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "LimitsChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolLimitsChanged)
				if err := _Wonpool.contract.UnpackLog(event, "LimitsChanged", log); err != nil {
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

// ParseLimitsChanged is a log parse operation binding the contract event 0xdb60a0da49aa058bb769caba7c2d4f69d5c5742ca5366cde3823024e1593757e.
//
// Solidity: event LimitsChanged((uint256,uint256,uint256,uint256,uint256) limits)
func (_Wonpool *WonpoolFilterer) ParseLimitsChanged(log types.Log) (*WonpoolLimitsChanged, error) {
	event := new(WonpoolLimitsChanged)
	if err := _Wonpool.contract.UnpackLog(event, "LimitsChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolOriginSetIterator is returned from FilterOriginSet and is used to iterate over the raw logs and unpacked data for OriginSet events raised by the Wonpool contract.
type WonpoolOriginSetIterator struct {
	Event *WonpoolOriginSet // Event containing the contract specifics and raw log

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
func (it *WonpoolOriginSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolOriginSet)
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
		it.Event = new(WonpoolOriginSet)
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
func (it *WonpoolOriginSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolOriginSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolOriginSet represents a OriginSet event raised by the Wonpool contract.
type WonpoolOriginSet struct {
	ChainId *big.Int
	Deposit common.Address
	Allowed bool
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterOriginSet is a free log retrieval operation binding the contract event 0x0eef6bfccd446195f4a9772b2bc55c52d5656b1a0323bee20d26bb857477c351.
//
// Solidity: event OriginSet(uint256 indexed chainId, address indexed deposit, bool allowed)
func (_Wonpool *WonpoolFilterer) FilterOriginSet(opts *bind.FilterOpts, chainId []*big.Int, deposit []common.Address) (*WonpoolOriginSetIterator, error) {

	var chainIdRule []interface{}
	for _, chainIdItem := range chainId {
		chainIdRule = append(chainIdRule, chainIdItem)
	}
	var depositRule []interface{}
	for _, depositItem := range deposit {
		depositRule = append(depositRule, depositItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "OriginSet", chainIdRule, depositRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolOriginSetIterator{contract: _Wonpool.contract, event: "OriginSet", logs: logs, sub: sub}, nil
}

// WatchOriginSet is a free log subscription operation binding the contract event 0x0eef6bfccd446195f4a9772b2bc55c52d5656b1a0323bee20d26bb857477c351.
//
// Solidity: event OriginSet(uint256 indexed chainId, address indexed deposit, bool allowed)
func (_Wonpool *WonpoolFilterer) WatchOriginSet(opts *bind.WatchOpts, sink chan<- *WonpoolOriginSet, chainId []*big.Int, deposit []common.Address) (event.Subscription, error) {

	var chainIdRule []interface{}
	for _, chainIdItem := range chainId {
		chainIdRule = append(chainIdRule, chainIdItem)
	}
	var depositRule []interface{}
	for _, depositItem := range deposit {
		depositRule = append(depositRule, depositItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "OriginSet", chainIdRule, depositRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolOriginSet)
				if err := _Wonpool.contract.UnpackLog(event, "OriginSet", log); err != nil {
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

// ParseOriginSet is a log parse operation binding the contract event 0x0eef6bfccd446195f4a9772b2bc55c52d5656b1a0323bee20d26bb857477c351.
//
// Solidity: event OriginSet(uint256 indexed chainId, address indexed deposit, bool allowed)
func (_Wonpool *WonpoolFilterer) ParseOriginSet(log types.Log) (*WonpoolOriginSet, error) {
	event := new(WonpoolOriginSet)
	if err := _Wonpool.contract.UnpackLog(event, "OriginSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolPaidIterator is returned from FilterPaid and is used to iterate over the raw logs and unpacked data for Paid events raised by the Wonpool contract.
type WonpoolPaidIterator struct {
	Event *WonpoolPaid // Event containing the contract specifics and raw log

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
func (it *WonpoolPaidIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolPaid)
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
		it.Event = new(WonpoolPaid)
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
func (it *WonpoolPaidIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolPaidIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolPaid represents a Paid event raised by the Wonpool contract.
type WonpoolPaid struct {
	Id              [32]byte
	Board           common.Address
	Payer           common.Address
	WonAmount       *big.Int
	AssetAmount     *big.Int
	Rate            *big.Int
	Fast            bool
	SourceChainId   *big.Int
	SourceDeposit   common.Address
	SourceBlockHash [32]byte
	Raw             types.Log // Blockchain specific contextual infos
}

// FilterPaid is a free log retrieval operation binding the contract event 0xd6768b5ad9612722b5b61d81d09ef35d5492e2b2189215b41f498785c6f25f43.
//
// Solidity: event Paid(bytes32 indexed id, address indexed board, address indexed payer, uint256 wonAmount, uint256 assetAmount, uint256 rate, bool fast, uint256 sourceChainId, address sourceDeposit, bytes32 sourceBlockHash)
func (_Wonpool *WonpoolFilterer) FilterPaid(opts *bind.FilterOpts, id [][32]byte, board []common.Address, payer []common.Address) (*WonpoolPaidIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "Paid", idRule, boardRule, payerRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolPaidIterator{contract: _Wonpool.contract, event: "Paid", logs: logs, sub: sub}, nil
}

// WatchPaid is a free log subscription operation binding the contract event 0xd6768b5ad9612722b5b61d81d09ef35d5492e2b2189215b41f498785c6f25f43.
//
// Solidity: event Paid(bytes32 indexed id, address indexed board, address indexed payer, uint256 wonAmount, uint256 assetAmount, uint256 rate, bool fast, uint256 sourceChainId, address sourceDeposit, bytes32 sourceBlockHash)
func (_Wonpool *WonpoolFilterer) WatchPaid(opts *bind.WatchOpts, sink chan<- *WonpoolPaid, id [][32]byte, board []common.Address, payer []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "Paid", idRule, boardRule, payerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolPaid)
				if err := _Wonpool.contract.UnpackLog(event, "Paid", log); err != nil {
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

// ParsePaid is a log parse operation binding the contract event 0xd6768b5ad9612722b5b61d81d09ef35d5492e2b2189215b41f498785c6f25f43.
//
// Solidity: event Paid(bytes32 indexed id, address indexed board, address indexed payer, uint256 wonAmount, uint256 assetAmount, uint256 rate, bool fast, uint256 sourceChainId, address sourceDeposit, bytes32 sourceBlockHash)
func (_Wonpool *WonpoolFilterer) ParsePaid(log types.Log) (*WonpoolPaid, error) {
	event := new(WonpoolPaid)
	if err := _Wonpool.contract.UnpackLog(event, "Paid", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolPauserReplacementsVoidedIterator is returned from FilterPauserReplacementsVoided and is used to iterate over the raw logs and unpacked data for PauserReplacementsVoided events raised by the Wonpool contract.
type WonpoolPauserReplacementsVoidedIterator struct {
	Event *WonpoolPauserReplacementsVoided // Event containing the contract specifics and raw log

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
func (it *WonpoolPauserReplacementsVoidedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolPauserReplacementsVoided)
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
		it.Event = new(WonpoolPauserReplacementsVoided)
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
func (it *WonpoolPauserReplacementsVoidedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolPauserReplacementsVoidedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolPauserReplacementsVoided represents a PauserReplacementsVoided event raised by the Wonpool contract.
type WonpoolPauserReplacementsVoided struct {
	Round *big.Int
	By    uint8
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterPauserReplacementsVoided is a free log retrieval operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Wonpool *WonpoolFilterer) FilterPauserReplacementsVoided(opts *bind.FilterOpts) (*WonpoolPauserReplacementsVoidedIterator, error) {

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return &WonpoolPauserReplacementsVoidedIterator{contract: _Wonpool.contract, event: "PauserReplacementsVoided", logs: logs, sub: sub}, nil
}

// WatchPauserReplacementsVoided is a free log subscription operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Wonpool *WonpoolFilterer) WatchPauserReplacementsVoided(opts *bind.WatchOpts, sink chan<- *WonpoolPauserReplacementsVoided) (event.Subscription, error) {

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolPauserReplacementsVoided)
				if err := _Wonpool.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParsePauserReplacementsVoided(log types.Log) (*WonpoolPauserReplacementsVoided, error) {
	event := new(WonpoolPauserReplacementsVoided)
	if err := _Wonpool.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolPaysPausedSetIterator is returned from FilterPaysPausedSet and is used to iterate over the raw logs and unpacked data for PaysPausedSet events raised by the Wonpool contract.
type WonpoolPaysPausedSetIterator struct {
	Event *WonpoolPaysPausedSet // Event containing the contract specifics and raw log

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
func (it *WonpoolPaysPausedSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolPaysPausedSet)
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
		it.Event = new(WonpoolPaysPausedSet)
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
func (it *WonpoolPaysPausedSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolPaysPausedSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolPaysPausedSet represents a PaysPausedSet event raised by the Wonpool contract.
type WonpoolPaysPausedSet struct {
	Paused bool
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterPaysPausedSet is a free log retrieval operation binding the contract event 0xbe62f0f843dcb2649a935e47d0c2992132b091d6177cfdfa3028489d43a53af4.
//
// Solidity: event PaysPausedSet(bool paused)
func (_Wonpool *WonpoolFilterer) FilterPaysPausedSet(opts *bind.FilterOpts) (*WonpoolPaysPausedSetIterator, error) {

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "PaysPausedSet")
	if err != nil {
		return nil, err
	}
	return &WonpoolPaysPausedSetIterator{contract: _Wonpool.contract, event: "PaysPausedSet", logs: logs, sub: sub}, nil
}

// WatchPaysPausedSet is a free log subscription operation binding the contract event 0xbe62f0f843dcb2649a935e47d0c2992132b091d6177cfdfa3028489d43a53af4.
//
// Solidity: event PaysPausedSet(bool paused)
func (_Wonpool *WonpoolFilterer) WatchPaysPausedSet(opts *bind.WatchOpts, sink chan<- *WonpoolPaysPausedSet) (event.Subscription, error) {

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "PaysPausedSet")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolPaysPausedSet)
				if err := _Wonpool.contract.UnpackLog(event, "PaysPausedSet", log); err != nil {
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

// ParsePaysPausedSet is a log parse operation binding the contract event 0xbe62f0f843dcb2649a935e47d0c2992132b091d6177cfdfa3028489d43a53af4.
//
// Solidity: event PaysPausedSet(bool paused)
func (_Wonpool *WonpoolFilterer) ParsePaysPausedSet(log types.Log) (*WonpoolPaysPausedSet, error) {
	event := new(WonpoolPaysPausedSet)
	if err := _Wonpool.contract.UnpackLog(event, "PaysPausedSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolRatesChangedIterator is returned from FilterRatesChanged and is used to iterate over the raw logs and unpacked data for RatesChanged events raised by the Wonpool contract.
type WonpoolRatesChangedIterator struct {
	Event *WonpoolRatesChanged // Event containing the contract specifics and raw log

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
func (it *WonpoolRatesChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolRatesChanged)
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
		it.Event = new(WonpoolRatesChanged)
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
func (it *WonpoolRatesChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolRatesChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolRatesChanged represents a RatesChanged event raised by the Wonpool contract.
type WonpoolRatesChanged struct {
	MinRate *big.Int
	MaxRate *big.Int
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterRatesChanged is a free log retrieval operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Wonpool *WonpoolFilterer) FilterRatesChanged(opts *bind.FilterOpts) (*WonpoolRatesChangedIterator, error) {

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return &WonpoolRatesChangedIterator{contract: _Wonpool.contract, event: "RatesChanged", logs: logs, sub: sub}, nil
}

// WatchRatesChanged is a free log subscription operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Wonpool *WonpoolFilterer) WatchRatesChanged(opts *bind.WatchOpts, sink chan<- *WonpoolRatesChanged) (event.Subscription, error) {

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolRatesChanged)
				if err := _Wonpool.contract.UnpackLog(event, "RatesChanged", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseRatesChanged(log types.Log) (*WonpoolRatesChanged, error) {
	event := new(WonpoolRatesChanged)
	if err := _Wonpool.contract.UnpackLog(event, "RatesChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolSeatAcceptedIterator is returned from FilterSeatAccepted and is used to iterate over the raw logs and unpacked data for SeatAccepted events raised by the Wonpool contract.
type WonpoolSeatAcceptedIterator struct {
	Event *WonpoolSeatAccepted // Event containing the contract specifics and raw log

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
func (it *WonpoolSeatAcceptedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolSeatAccepted)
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
		it.Event = new(WonpoolSeatAccepted)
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
func (it *WonpoolSeatAcceptedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolSeatAcceptedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolSeatAccepted represents a SeatAccepted event raised by the Wonpool contract.
type WonpoolSeatAccepted struct {
	Action  [32]byte
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSeatAccepted is a free log retrieval operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Wonpool *WonpoolFilterer) FilterSeatAccepted(opts *bind.FilterOpts, action [][32]byte) (*WonpoolSeatAcceptedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolSeatAcceptedIterator{contract: _Wonpool.contract, event: "SeatAccepted", logs: logs, sub: sub}, nil
}

// WatchSeatAccepted is a free log subscription operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Wonpool *WonpoolFilterer) WatchSeatAccepted(opts *bind.WatchOpts, sink chan<- *WonpoolSeatAccepted, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolSeatAccepted)
				if err := _Wonpool.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseSeatAccepted(log types.Log) (*WonpoolSeatAccepted, error) {
	event := new(WonpoolSeatAccepted)
	if err := _Wonpool.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolSignerChangedIterator is returned from FilterSignerChanged and is used to iterate over the raw logs and unpacked data for SignerChanged events raised by the Wonpool contract.
type WonpoolSignerChangedIterator struct {
	Event *WonpoolSignerChanged // Event containing the contract specifics and raw log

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
func (it *WonpoolSignerChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolSignerChanged)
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
		it.Event = new(WonpoolSignerChanged)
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
func (it *WonpoolSignerChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolSignerChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolSignerChanged represents a SignerChanged event raised by the Wonpool contract.
type WonpoolSignerChanged struct {
	Index   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSignerChanged is a free log retrieval operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Wonpool *WonpoolFilterer) FilterSignerChanged(opts *bind.FilterOpts, index []uint8) (*WonpoolSignerChangedIterator, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolSignerChangedIterator{contract: _Wonpool.contract, event: "SignerChanged", logs: logs, sub: sub}, nil
}

// WatchSignerChanged is a free log subscription operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Wonpool *WonpoolFilterer) WatchSignerChanged(opts *bind.WatchOpts, sink chan<- *WonpoolSignerChanged, index []uint8) (event.Subscription, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolSignerChanged)
				if err := _Wonpool.contract.UnpackLog(event, "SignerChanged", log); err != nil {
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
func (_Wonpool *WonpoolFilterer) ParseSignerChanged(log types.Log) (*WonpoolSignerChanged, error) {
	event := new(WonpoolSignerChanged)
	if err := _Wonpool.contract.UnpackLog(event, "SignerChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolTokenReturnedIterator is returned from FilterTokenReturned and is used to iterate over the raw logs and unpacked data for TokenReturned events raised by the Wonpool contract.
type WonpoolTokenReturnedIterator struct {
	Event *WonpoolTokenReturned // Event containing the contract specifics and raw log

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
func (it *WonpoolTokenReturnedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolTokenReturned)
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
		it.Event = new(WonpoolTokenReturned)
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
func (it *WonpoolTokenReturnedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolTokenReturnedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolTokenReturned represents a TokenReturned event raised by the Wonpool contract.
type WonpoolTokenReturned struct {
	Token    common.Address
	Treasury common.Address
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterTokenReturned is a free log retrieval operation binding the contract event 0xc62601be576475f219c14a5d8e984b57d800e74ac6f243c7cc65eba318681595.
//
// Solidity: event TokenReturned(address indexed token, address indexed treasury, uint256 amount)
func (_Wonpool *WonpoolFilterer) FilterTokenReturned(opts *bind.FilterOpts, token []common.Address, treasury []common.Address) (*WonpoolTokenReturnedIterator, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "TokenReturned", tokenRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolTokenReturnedIterator{contract: _Wonpool.contract, event: "TokenReturned", logs: logs, sub: sub}, nil
}

// WatchTokenReturned is a free log subscription operation binding the contract event 0xc62601be576475f219c14a5d8e984b57d800e74ac6f243c7cc65eba318681595.
//
// Solidity: event TokenReturned(address indexed token, address indexed treasury, uint256 amount)
func (_Wonpool *WonpoolFilterer) WatchTokenReturned(opts *bind.WatchOpts, sink chan<- *WonpoolTokenReturned, token []common.Address, treasury []common.Address) (event.Subscription, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "TokenReturned", tokenRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolTokenReturned)
				if err := _Wonpool.contract.UnpackLog(event, "TokenReturned", log); err != nil {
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

// ParseTokenReturned is a log parse operation binding the contract event 0xc62601be576475f219c14a5d8e984b57d800e74ac6f243c7cc65eba318681595.
//
// Solidity: event TokenReturned(address indexed token, address indexed treasury, uint256 amount)
func (_Wonpool *WonpoolFilterer) ParseTokenReturned(log types.Log) (*WonpoolTokenReturned, error) {
	event := new(WonpoolTokenReturned)
	if err := _Wonpool.contract.UnpackLog(event, "TokenReturned", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonpoolWithdrawnIterator is returned from FilterWithdrawn and is used to iterate over the raw logs and unpacked data for Withdrawn events raised by the Wonpool contract.
type WonpoolWithdrawnIterator struct {
	Event *WonpoolWithdrawn // Event containing the contract specifics and raw log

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
func (it *WonpoolWithdrawnIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonpoolWithdrawn)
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
		it.Event = new(WonpoolWithdrawn)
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
func (it *WonpoolWithdrawnIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonpoolWithdrawnIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonpoolWithdrawn represents a Withdrawn event raised by the Wonpool contract.
type WonpoolWithdrawn struct {
	Treasury    common.Address
	AssetAmount *big.Int
	Raw         types.Log // Blockchain specific contextual infos
}

// FilterWithdrawn is a free log retrieval operation binding the contract event 0x7084f5476618d8e60b11ef0d7d3f06914655adb8793e28ff7f018d4c76d505d5.
//
// Solidity: event Withdrawn(address indexed treasury, uint256 assetAmount)
func (_Wonpool *WonpoolFilterer) FilterWithdrawn(opts *bind.FilterOpts, treasury []common.Address) (*WonpoolWithdrawnIterator, error) {

	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonpool.contract.FilterLogs(opts, "Withdrawn", treasuryRule)
	if err != nil {
		return nil, err
	}
	return &WonpoolWithdrawnIterator{contract: _Wonpool.contract, event: "Withdrawn", logs: logs, sub: sub}, nil
}

// WatchWithdrawn is a free log subscription operation binding the contract event 0x7084f5476618d8e60b11ef0d7d3f06914655adb8793e28ff7f018d4c76d505d5.
//
// Solidity: event Withdrawn(address indexed treasury, uint256 assetAmount)
func (_Wonpool *WonpoolFilterer) WatchWithdrawn(opts *bind.WatchOpts, sink chan<- *WonpoolWithdrawn, treasury []common.Address) (event.Subscription, error) {

	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonpool.contract.WatchLogs(opts, "Withdrawn", treasuryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonpoolWithdrawn)
				if err := _Wonpool.contract.UnpackLog(event, "Withdrawn", log); err != nil {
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

// ParseWithdrawn is a log parse operation binding the contract event 0x7084f5476618d8e60b11ef0d7d3f06914655adb8793e28ff7f018d4c76d505d5.
//
// Solidity: event Withdrawn(address indexed treasury, uint256 assetAmount)
func (_Wonpool *WonpoolFilterer) ParseWithdrawn(log types.Log) (*WonpoolWithdrawn, error) {
	event := new(WonpoolWithdrawn)
	if err := _Wonpool.contract.UnpackLog(event, "Withdrawn", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
