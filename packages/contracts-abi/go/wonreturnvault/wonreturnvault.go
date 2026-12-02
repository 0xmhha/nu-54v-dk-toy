// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package wonreturnvault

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

// RedeemTypesRedeemOrderQuote is an auto generated low-level Go binding around an user-defined struct.
type RedeemTypesRedeemOrderQuote struct {
	OriginDepositId [32]byte
	Board           common.Address
	Beneficiary     common.Address
	WonAmount       *big.Int
	UsdcAmount      *big.Int
	Rate            *big.Int
	QuoteExpiry     uint64
	Salt            [32]byte
}

// WonReturnVaultConfig is an auto generated low-level Go binding around an user-defined struct.
type WonReturnVaultConfig struct {
	Asset         common.Address
	AssetDecimals uint8
	ReserveSink   common.Address
	Treasury      common.Address
	ChainId       *big.Int
	MinWon        *big.Int
	MaxWon        *big.Int
	MinRate       *big.Int
	MaxRate       *big.Int
}

// WonReturnVaultRedeemRecord is an auto generated low-level Go binding around an user-defined struct.
type WonReturnVaultRedeemRecord struct {
	OriginDepositId [32]byte
	Board           common.Address
	Beneficiary     common.Address
	WonAmount       *big.Int
	AssetAmount     *big.Int
	UsdcAmount      *big.Int
	Rate            *big.Int
	QuoteExpiry     uint64
	InitiatedAt     uint64
	Round           uint32
	State           uint8
}

// WonreturnvaultMetaData contains all meta data concerning the Wonreturnvault contract.
var WonreturnvaultMetaData = &bind.MetaData{
	ABI: "[{\"inputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"quoter\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"witness\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"pauser\",\"type\":\"address\"},{\"internalType\":\"address[3]\",\"name\":\"signers\",\"type\":\"address[3]\"}],\"internalType\":\"structChargeGovernance.Keys\",\"name\":\"keys\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"address\",\"name\":\"asset\",\"type\":\"address\"},{\"internalType\":\"uint8\",\"name\":\"assetDecimals\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"reserveSink\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"minWon\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxWon\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"}],\"internalType\":\"structWonReturnVault.Config\",\"name\":\"config\",\"type\":\"tuple\"}],\"stateMutability\":\"nonpayable\",\"type\":\"constructor\"},{\"inputs\":[],\"name\":\"CHANGE_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"LONGEST_SIGNATURE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"MAX_QUOTE_LIFE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"REDEEM_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"SIGNED_REFUND_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"acceptSeat\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"acceptSeatDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"subject\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"actionDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"actionOf\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"pure\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"asset\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"assetDecimals\",\"outputs\":[{\"internalType\":\"uint8\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"cancelEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"cancelProposal\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"chainId\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"sepoliaBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"completeDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"sepoliaBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"witnessSignature\",\"type\":\"bytes\"}],\"name\":\"completeRedeem\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"sepoliaBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"completeRedeemBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"}],\"name\":\"disableKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"domainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"emergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"emergencyExitStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitProposedAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"generation\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoterSig\",\"type\":\"bytes\"}],\"name\":\"initiateRedeem\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoterSig\",\"type\":\"bytes\"},{\"internalType\":\"uint256\",\"name\":\"validAfter\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"validBefore\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"authNonce\",\"type\":\"bytes32\"},{\"internalType\":\"uint8\",\"name\":\"v\",\"type\":\"uint8\"},{\"internalType\":\"bytes32\",\"name\":\"r\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"s\",\"type\":\"bytes32\"}],\"name\":\"initiateRedeemWithAuthorization\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoterSig\",\"type\":\"bytes\"},{\"internalType\":\"uint256\",\"name\":\"validAfter\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"validBefore\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"authNonce\",\"type\":\"bytes32\"},{\"internalType\":\"uint8\",\"name\":\"v\",\"type\":\"uint8\"},{\"internalType\":\"bytes32\",\"name\":\"r\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"s\",\"type\":\"bytes32\"}],\"name\":\"initiateRedeemWithReceiveAuthorization\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"initiated\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"maxWon_\",\"type\":\"uint256\"}],\"name\":\"lowerLimit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"maxRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"maxWon\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minWon\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"}],\"name\":\"narrowRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseRedeems\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"pauseRedeemsBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauser\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauserRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"}],\"name\":\"proposalRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"proposalStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"proposals\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"proposedAt\",\"type\":\"uint64\"},{\"internalType\":\"enumChargeGovernance.ProposalState\",\"name\":\"state\",\"type\":\"uint8\"},{\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"replaces\",\"type\":\"uint8\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"propose\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"proposeEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"}],\"name\":\"quoteDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"quoter\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"maxWon_\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"raiseLimit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"redeemDomainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"name\":\"redeemOf\",\"outputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"assetAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"initiatedAt\",\"type\":\"uint64\"},{\"internalType\":\"uint32\",\"name\":\"round\",\"type\":\"uint32\"},{\"internalType\":\"enumWonReturnVault.State\",\"name\":\"state\",\"type\":\"uint8\"}],\"internalType\":\"structWonReturnVault.RedeemRecord\",\"name\":\"\",\"type\":\"tuple\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"redeemsPaused\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"name\":\"refundOpensAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"sepoliaBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"refundRedeemBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"relay\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"reserveSink\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"token\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"txHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"logIndex\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"returnStray\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"seatAccepted\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"nextSink\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setReserveSink\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setSigner\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"name\":\"signers\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"strayReturned\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"totalLocked\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"treasury\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"unitScale\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"unpauseRedeems\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"voidPauserReplacements\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"witness\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"ChangeApplied\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"ChangeCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"ChangeProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"EmergencyExitProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitTaken\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"KeyChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"maxWon\",\"type\":\"uint256\"}],\"name\":\"LimitChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"PauserReplacementsVoided\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"}],\"name\":\"RatesChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"reserveSink\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"assetAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"sepoliaBlockHash\",\"type\":\"bytes32\"}],\"name\":\"RedeemCompleted\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"}],\"name\":\"RedeemInitiated\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"assetAmount\",\"type\":\"uint256\"}],\"name\":\"RedeemRefunded\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"paused\",\"type\":\"bool\"}],\"name\":\"RedeemsPausedSet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"reserveSink\",\"type\":\"address\"}],\"name\":\"ReserveSinkChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SeatAccepted\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SignerChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"token\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"txHash\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"logIndex\",\"type\":\"uint256\"}],\"name\":\"StrayReturned\",\"type\":\"event\"},{\"inputs\":[],\"name\":\"AlreadyInitiated\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"AlreadyReturned\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidAmount\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidParameters\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidQuote\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidState\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidTime\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"MathOverflow\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"NothingStray\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"RedeemsPaused\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Reentered\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"SignersNotDistinct\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenBalanceMismatch\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenTransferFailed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Unauthorized\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"WrongChain\",\"type\":\"error\"}]",
}

// WonreturnvaultABI is the input ABI used to generate the binding from.
// Deprecated: Use WonreturnvaultMetaData.ABI instead.
var WonreturnvaultABI = WonreturnvaultMetaData.ABI

// Wonreturnvault is an auto generated Go binding around an Ethereum contract.
type Wonreturnvault struct {
	WonreturnvaultCaller     // Read-only binding to the contract
	WonreturnvaultTransactor // Write-only binding to the contract
	WonreturnvaultFilterer   // Log filterer for contract events
}

// WonreturnvaultCaller is an auto generated read-only Go binding around an Ethereum contract.
type WonreturnvaultCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonreturnvaultTransactor is an auto generated write-only Go binding around an Ethereum contract.
type WonreturnvaultTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonreturnvaultFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type WonreturnvaultFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonreturnvaultSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type WonreturnvaultSession struct {
	Contract     *Wonreturnvault   // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// WonreturnvaultCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type WonreturnvaultCallerSession struct {
	Contract *WonreturnvaultCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts         // Call options to use throughout this session
}

// WonreturnvaultTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type WonreturnvaultTransactorSession struct {
	Contract     *WonreturnvaultTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts         // Transaction auth options to use throughout this session
}

// WonreturnvaultRaw is an auto generated low-level Go binding around an Ethereum contract.
type WonreturnvaultRaw struct {
	Contract *Wonreturnvault // Generic contract binding to access the raw methods on
}

// WonreturnvaultCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type WonreturnvaultCallerRaw struct {
	Contract *WonreturnvaultCaller // Generic read-only contract binding to access the raw methods on
}

// WonreturnvaultTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type WonreturnvaultTransactorRaw struct {
	Contract *WonreturnvaultTransactor // Generic write-only contract binding to access the raw methods on
}

// NewWonreturnvault creates a new instance of Wonreturnvault, bound to a specific deployed contract.
func NewWonreturnvault(address common.Address, backend bind.ContractBackend) (*Wonreturnvault, error) {
	contract, err := bindWonreturnvault(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Wonreturnvault{WonreturnvaultCaller: WonreturnvaultCaller{contract: contract}, WonreturnvaultTransactor: WonreturnvaultTransactor{contract: contract}, WonreturnvaultFilterer: WonreturnvaultFilterer{contract: contract}}, nil
}

// NewWonreturnvaultCaller creates a new read-only instance of Wonreturnvault, bound to a specific deployed contract.
func NewWonreturnvaultCaller(address common.Address, caller bind.ContractCaller) (*WonreturnvaultCaller, error) {
	contract, err := bindWonreturnvault(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultCaller{contract: contract}, nil
}

// NewWonreturnvaultTransactor creates a new write-only instance of Wonreturnvault, bound to a specific deployed contract.
func NewWonreturnvaultTransactor(address common.Address, transactor bind.ContractTransactor) (*WonreturnvaultTransactor, error) {
	contract, err := bindWonreturnvault(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultTransactor{contract: contract}, nil
}

// NewWonreturnvaultFilterer creates a new log filterer instance of Wonreturnvault, bound to a specific deployed contract.
func NewWonreturnvaultFilterer(address common.Address, filterer bind.ContractFilterer) (*WonreturnvaultFilterer, error) {
	contract, err := bindWonreturnvault(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultFilterer{contract: contract}, nil
}

// bindWonreturnvault binds a generic wrapper to an already deployed contract.
func bindWonreturnvault(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := WonreturnvaultMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Wonreturnvault *WonreturnvaultRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Wonreturnvault.Contract.WonreturnvaultCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Wonreturnvault *WonreturnvaultRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.WonreturnvaultTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Wonreturnvault *WonreturnvaultRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.WonreturnvaultTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Wonreturnvault *WonreturnvaultCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Wonreturnvault.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Wonreturnvault *WonreturnvaultTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Wonreturnvault *WonreturnvaultTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.contract.Transact(opts, method, params...)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) CHANGEDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "CHANGE_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) CHANGEDELAY() (uint64, error) {
	return _Wonreturnvault.Contract.CHANGEDELAY(&_Wonreturnvault.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) CHANGEDELAY() (uint64, error) {
	return _Wonreturnvault.Contract.CHANGEDELAY(&_Wonreturnvault.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) CHANGEWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "CHANGE_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) CHANGEWINDOW() (uint64, error) {
	return _Wonreturnvault.Contract.CHANGEWINDOW(&_Wonreturnvault.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) CHANGEWINDOW() (uint64, error) {
	return _Wonreturnvault.Contract.CHANGEWINDOW(&_Wonreturnvault.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) EMERGENCYDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "EMERGENCY_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) EMERGENCYDELAY() (uint64, error) {
	return _Wonreturnvault.Contract.EMERGENCYDELAY(&_Wonreturnvault.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) EMERGENCYDELAY() (uint64, error) {
	return _Wonreturnvault.Contract.EMERGENCYDELAY(&_Wonreturnvault.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) EMERGENCYWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "EMERGENCY_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) EMERGENCYWINDOW() (uint64, error) {
	return _Wonreturnvault.Contract.EMERGENCYWINDOW(&_Wonreturnvault.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) EMERGENCYWINDOW() (uint64, error) {
	return _Wonreturnvault.Contract.EMERGENCYWINDOW(&_Wonreturnvault.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) LONGESTSIGNATURE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "LONGEST_SIGNATURE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) LONGESTSIGNATURE() (uint64, error) {
	return _Wonreturnvault.Contract.LONGESTSIGNATURE(&_Wonreturnvault.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) LONGESTSIGNATURE() (uint64, error) {
	return _Wonreturnvault.Contract.LONGESTSIGNATURE(&_Wonreturnvault.CallOpts)
}

// MAXQUOTELIFE is a free data retrieval call binding the contract method 0x87f70837.
//
// Solidity: function MAX_QUOTE_LIFE() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) MAXQUOTELIFE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "MAX_QUOTE_LIFE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// MAXQUOTELIFE is a free data retrieval call binding the contract method 0x87f70837.
//
// Solidity: function MAX_QUOTE_LIFE() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) MAXQUOTELIFE() (uint64, error) {
	return _Wonreturnvault.Contract.MAXQUOTELIFE(&_Wonreturnvault.CallOpts)
}

// MAXQUOTELIFE is a free data retrieval call binding the contract method 0x87f70837.
//
// Solidity: function MAX_QUOTE_LIFE() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) MAXQUOTELIFE() (uint64, error) {
	return _Wonreturnvault.Contract.MAXQUOTELIFE(&_Wonreturnvault.CallOpts)
}

// REDEEMWINDOW is a free data retrieval call binding the contract method 0xb37346cf.
//
// Solidity: function REDEEM_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) REDEEMWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "REDEEM_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// REDEEMWINDOW is a free data retrieval call binding the contract method 0xb37346cf.
//
// Solidity: function REDEEM_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) REDEEMWINDOW() (uint64, error) {
	return _Wonreturnvault.Contract.REDEEMWINDOW(&_Wonreturnvault.CallOpts)
}

// REDEEMWINDOW is a free data retrieval call binding the contract method 0xb37346cf.
//
// Solidity: function REDEEM_WINDOW() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) REDEEMWINDOW() (uint64, error) {
	return _Wonreturnvault.Contract.REDEEMWINDOW(&_Wonreturnvault.CallOpts)
}

// SIGNEDREFUNDDELAY is a free data retrieval call binding the contract method 0x631e5beb.
//
// Solidity: function SIGNED_REFUND_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) SIGNEDREFUNDDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "SIGNED_REFUND_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// SIGNEDREFUNDDELAY is a free data retrieval call binding the contract method 0x631e5beb.
//
// Solidity: function SIGNED_REFUND_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) SIGNEDREFUNDDELAY() (uint64, error) {
	return _Wonreturnvault.Contract.SIGNEDREFUNDDELAY(&_Wonreturnvault.CallOpts)
}

// SIGNEDREFUNDDELAY is a free data retrieval call binding the contract method 0x631e5beb.
//
// Solidity: function SIGNED_REFUND_DELAY() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) SIGNEDREFUNDDELAY() (uint64, error) {
	return _Wonreturnvault.Contract.SIGNEDREFUNDDELAY(&_Wonreturnvault.CallOpts)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) AcceptSeatDigest(opts *bind.CallOpts, index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "acceptSeatDigest", index, to, salt, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonreturnvault.Contract.AcceptSeatDigest(&_Wonreturnvault.CallOpts, index, to, salt, until)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonreturnvault.Contract.AcceptSeatDigest(&_Wonreturnvault.CallOpts, index, to, salt, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) ActionDigest(opts *bind.CallOpts, kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "actionDigest", kind, subject, round, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Wonreturnvault.Contract.ActionDigest(&_Wonreturnvault.CallOpts, kind, subject, round, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Wonreturnvault.Contract.ActionDigest(&_Wonreturnvault.CallOpts, kind, subject, round, until)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) ActionOf(opts *bind.CallOpts, kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "actionOf", kind, arguments, salt)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Wonreturnvault.Contract.ActionOf(&_Wonreturnvault.CallOpts, kind, arguments, salt)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Wonreturnvault.Contract.ActionOf(&_Wonreturnvault.CallOpts, kind, arguments, salt)
}

// Asset is a free data retrieval call binding the contract method 0x38d52e0f.
//
// Solidity: function asset() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Asset(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "asset")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Asset is a free data retrieval call binding the contract method 0x38d52e0f.
//
// Solidity: function asset() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Asset() (common.Address, error) {
	return _Wonreturnvault.Contract.Asset(&_Wonreturnvault.CallOpts)
}

// Asset is a free data retrieval call binding the contract method 0x38d52e0f.
//
// Solidity: function asset() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Asset() (common.Address, error) {
	return _Wonreturnvault.Contract.Asset(&_Wonreturnvault.CallOpts)
}

// AssetDecimals is a free data retrieval call binding the contract method 0xc2d41601.
//
// Solidity: function assetDecimals() view returns(uint8)
func (_Wonreturnvault *WonreturnvaultCaller) AssetDecimals(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "assetDecimals")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// AssetDecimals is a free data retrieval call binding the contract method 0xc2d41601.
//
// Solidity: function assetDecimals() view returns(uint8)
func (_Wonreturnvault *WonreturnvaultSession) AssetDecimals() (uint8, error) {
	return _Wonreturnvault.Contract.AssetDecimals(&_Wonreturnvault.CallOpts)
}

// AssetDecimals is a free data retrieval call binding the contract method 0xc2d41601.
//
// Solidity: function assetDecimals() view returns(uint8)
func (_Wonreturnvault *WonreturnvaultCallerSession) AssetDecimals() (uint8, error) {
	return _Wonreturnvault.Contract.AssetDecimals(&_Wonreturnvault.CallOpts)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) ChainId(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "chainId")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) ChainId() (*big.Int, error) {
	return _Wonreturnvault.Contract.ChainId(&_Wonreturnvault.CallOpts)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) ChainId() (*big.Int, error) {
	return _Wonreturnvault.Contract.ChainId(&_Wonreturnvault.CallOpts)
}

// CompleteDigest is a free data retrieval call binding the contract method 0x6aa972a3.
//
// Solidity: function completeDigest(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) CompleteDigest(opts *bind.CallOpts, redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "completeDigest", redeemId, sepoliaBlockHash, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// CompleteDigest is a free data retrieval call binding the contract method 0x6aa972a3.
//
// Solidity: function completeDigest(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) CompleteDigest(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonreturnvault.Contract.CompleteDigest(&_Wonreturnvault.CallOpts, redeemId, sepoliaBlockHash, until)
}

// CompleteDigest is a free data retrieval call binding the contract method 0x6aa972a3.
//
// Solidity: function completeDigest(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) CompleteDigest(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonreturnvault.Contract.CompleteDigest(&_Wonreturnvault.CallOpts, redeemId, sepoliaBlockHash, until)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) DomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "domainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) DomainSeparator() ([32]byte, error) {
	return _Wonreturnvault.Contract.DomainSeparator(&_Wonreturnvault.CallOpts)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) DomainSeparator() ([32]byte, error) {
	return _Wonreturnvault.Contract.DomainSeparator(&_Wonreturnvault.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonreturnvault *WonreturnvaultCaller) EmergencyExitStatus(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "emergencyExitStatus")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonreturnvault *WonreturnvaultSession) EmergencyExitStatus() (uint8, error) {
	return _Wonreturnvault.Contract.EmergencyExitStatus(&_Wonreturnvault.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonreturnvault *WonreturnvaultCallerSession) EmergencyExitStatus() (uint8, error) {
	return _Wonreturnvault.Contract.EmergencyExitStatus(&_Wonreturnvault.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) ExitProposedAt(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "exitProposedAt")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) ExitProposedAt() (uint64, error) {
	return _Wonreturnvault.Contract.ExitProposedAt(&_Wonreturnvault.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) ExitProposedAt() (uint64, error) {
	return _Wonreturnvault.Contract.ExitProposedAt(&_Wonreturnvault.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) ExitRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "exitRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) ExitRound() (*big.Int, error) {
	return _Wonreturnvault.Contract.ExitRound(&_Wonreturnvault.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) ExitRound() (*big.Int, error) {
	return _Wonreturnvault.Contract.ExitRound(&_Wonreturnvault.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) Generation(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "generation")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) Generation() (*big.Int, error) {
	return _Wonreturnvault.Contract.Generation(&_Wonreturnvault.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) Generation() (*big.Int, error) {
	return _Wonreturnvault.Contract.Generation(&_Wonreturnvault.CallOpts)
}

// Initiated is a free data retrieval call binding the contract method 0xf3950899.
//
// Solidity: function initiated(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultCaller) Initiated(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "initiated", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// Initiated is a free data retrieval call binding the contract method 0xf3950899.
//
// Solidity: function initiated(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultSession) Initiated(arg0 [32]byte) (bool, error) {
	return _Wonreturnvault.Contract.Initiated(&_Wonreturnvault.CallOpts, arg0)
}

// Initiated is a free data retrieval call binding the contract method 0xf3950899.
//
// Solidity: function initiated(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultCallerSession) Initiated(arg0 [32]byte) (bool, error) {
	return _Wonreturnvault.Contract.Initiated(&_Wonreturnvault.CallOpts, arg0)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) MaxRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "maxRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) MaxRate() (*big.Int, error) {
	return _Wonreturnvault.Contract.MaxRate(&_Wonreturnvault.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) MaxRate() (*big.Int, error) {
	return _Wonreturnvault.Contract.MaxRate(&_Wonreturnvault.CallOpts)
}

// MaxWon is a free data retrieval call binding the contract method 0xddce0905.
//
// Solidity: function maxWon() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) MaxWon(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "maxWon")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MaxWon is a free data retrieval call binding the contract method 0xddce0905.
//
// Solidity: function maxWon() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) MaxWon() (*big.Int, error) {
	return _Wonreturnvault.Contract.MaxWon(&_Wonreturnvault.CallOpts)
}

// MaxWon is a free data retrieval call binding the contract method 0xddce0905.
//
// Solidity: function maxWon() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) MaxWon() (*big.Int, error) {
	return _Wonreturnvault.Contract.MaxWon(&_Wonreturnvault.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) MinRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "minRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) MinRate() (*big.Int, error) {
	return _Wonreturnvault.Contract.MinRate(&_Wonreturnvault.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) MinRate() (*big.Int, error) {
	return _Wonreturnvault.Contract.MinRate(&_Wonreturnvault.CallOpts)
}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) MinWon(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "minWon")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) MinWon() (*big.Int, error) {
	return _Wonreturnvault.Contract.MinWon(&_Wonreturnvault.CallOpts)
}

// MinWon is a free data retrieval call binding the contract method 0x33dd8225.
//
// Solidity: function minWon() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) MinWon() (*big.Int, error) {
	return _Wonreturnvault.Contract.MinWon(&_Wonreturnvault.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) PauseRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "pauseRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) PauseRound() (*big.Int, error) {
	return _Wonreturnvault.Contract.PauseRound(&_Wonreturnvault.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) PauseRound() (*big.Int, error) {
	return _Wonreturnvault.Contract.PauseRound(&_Wonreturnvault.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Pauser(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "pauser")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Pauser() (common.Address, error) {
	return _Wonreturnvault.Contract.Pauser(&_Wonreturnvault.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Pauser() (common.Address, error) {
	return _Wonreturnvault.Contract.Pauser(&_Wonreturnvault.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) PauserRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "pauserRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) PauserRound() (*big.Int, error) {
	return _Wonreturnvault.Contract.PauserRound(&_Wonreturnvault.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) PauserRound() (*big.Int, error) {
	return _Wonreturnvault.Contract.PauserRound(&_Wonreturnvault.CallOpts)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) ProposalRound(opts *bind.CallOpts, kind [32]byte, arguments []byte) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "proposalRound", kind, arguments)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Wonreturnvault.Contract.ProposalRound(&_Wonreturnvault.CallOpts, kind, arguments)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Wonreturnvault.Contract.ProposalRound(&_Wonreturnvault.CallOpts, kind, arguments)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonreturnvault *WonreturnvaultCaller) ProposalStatus(opts *bind.CallOpts, action [32]byte) (uint8, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "proposalStatus", action)

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonreturnvault *WonreturnvaultSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Wonreturnvault.Contract.ProposalStatus(&_Wonreturnvault.CallOpts, action)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonreturnvault *WonreturnvaultCallerSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Wonreturnvault.Contract.ProposalStatus(&_Wonreturnvault.CallOpts, action)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Wonreturnvault *WonreturnvaultCaller) Proposals(opts *bind.CallOpts, arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "proposals", arg0)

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
func (_Wonreturnvault *WonreturnvaultSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Wonreturnvault.Contract.Proposals(&_Wonreturnvault.CallOpts, arg0)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Wonreturnvault *WonreturnvaultCallerSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Wonreturnvault.Contract.Proposals(&_Wonreturnvault.CallOpts, arg0)
}

// QuoteDigest is a free data retrieval call binding the contract method 0xeb3cfc8e.
//
// Solidity: function quoteDigest((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) QuoteDigest(opts *bind.CallOpts, quote RedeemTypesRedeemOrderQuote) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "quoteDigest", quote)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// QuoteDigest is a free data retrieval call binding the contract method 0xeb3cfc8e.
//
// Solidity: function quoteDigest((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) QuoteDigest(quote RedeemTypesRedeemOrderQuote) ([32]byte, error) {
	return _Wonreturnvault.Contract.QuoteDigest(&_Wonreturnvault.CallOpts, quote)
}

// QuoteDigest is a free data retrieval call binding the contract method 0xeb3cfc8e.
//
// Solidity: function quoteDigest((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote) view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) QuoteDigest(quote RedeemTypesRedeemOrderQuote) ([32]byte, error) {
	return _Wonreturnvault.Contract.QuoteDigest(&_Wonreturnvault.CallOpts, quote)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Quoter(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "quoter")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Quoter() (common.Address, error) {
	return _Wonreturnvault.Contract.Quoter(&_Wonreturnvault.CallOpts)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Quoter() (common.Address, error) {
	return _Wonreturnvault.Contract.Quoter(&_Wonreturnvault.CallOpts)
}

// RedeemDomainSeparator is a free data retrieval call binding the contract method 0x42a5b464.
//
// Solidity: function redeemDomainSeparator() view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCaller) RedeemDomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "redeemDomainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// RedeemDomainSeparator is a free data retrieval call binding the contract method 0x42a5b464.
//
// Solidity: function redeemDomainSeparator() view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultSession) RedeemDomainSeparator() ([32]byte, error) {
	return _Wonreturnvault.Contract.RedeemDomainSeparator(&_Wonreturnvault.CallOpts)
}

// RedeemDomainSeparator is a free data retrieval call binding the contract method 0x42a5b464.
//
// Solidity: function redeemDomainSeparator() view returns(bytes32)
func (_Wonreturnvault *WonreturnvaultCallerSession) RedeemDomainSeparator() ([32]byte, error) {
	return _Wonreturnvault.Contract.RedeemDomainSeparator(&_Wonreturnvault.CallOpts)
}

// RedeemOf is a free data retrieval call binding the contract method 0x0e056472.
//
// Solidity: function redeemOf(bytes32 redeemId) view returns((bytes32,address,address,uint256,uint256,uint256,uint256,uint64,uint64,uint32,uint8))
func (_Wonreturnvault *WonreturnvaultCaller) RedeemOf(opts *bind.CallOpts, redeemId [32]byte) (WonReturnVaultRedeemRecord, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "redeemOf", redeemId)

	if err != nil {
		return *new(WonReturnVaultRedeemRecord), err
	}

	out0 := *abi.ConvertType(out[0], new(WonReturnVaultRedeemRecord)).(*WonReturnVaultRedeemRecord)

	return out0, err

}

// RedeemOf is a free data retrieval call binding the contract method 0x0e056472.
//
// Solidity: function redeemOf(bytes32 redeemId) view returns((bytes32,address,address,uint256,uint256,uint256,uint256,uint64,uint64,uint32,uint8))
func (_Wonreturnvault *WonreturnvaultSession) RedeemOf(redeemId [32]byte) (WonReturnVaultRedeemRecord, error) {
	return _Wonreturnvault.Contract.RedeemOf(&_Wonreturnvault.CallOpts, redeemId)
}

// RedeemOf is a free data retrieval call binding the contract method 0x0e056472.
//
// Solidity: function redeemOf(bytes32 redeemId) view returns((bytes32,address,address,uint256,uint256,uint256,uint256,uint64,uint64,uint32,uint8))
func (_Wonreturnvault *WonreturnvaultCallerSession) RedeemOf(redeemId [32]byte) (WonReturnVaultRedeemRecord, error) {
	return _Wonreturnvault.Contract.RedeemOf(&_Wonreturnvault.CallOpts, redeemId)
}

// RedeemsPaused is a free data retrieval call binding the contract method 0x95d97cbd.
//
// Solidity: function redeemsPaused() view returns(bool)
func (_Wonreturnvault *WonreturnvaultCaller) RedeemsPaused(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "redeemsPaused")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// RedeemsPaused is a free data retrieval call binding the contract method 0x95d97cbd.
//
// Solidity: function redeemsPaused() view returns(bool)
func (_Wonreturnvault *WonreturnvaultSession) RedeemsPaused() (bool, error) {
	return _Wonreturnvault.Contract.RedeemsPaused(&_Wonreturnvault.CallOpts)
}

// RedeemsPaused is a free data retrieval call binding the contract method 0x95d97cbd.
//
// Solidity: function redeemsPaused() view returns(bool)
func (_Wonreturnvault *WonreturnvaultCallerSession) RedeemsPaused() (bool, error) {
	return _Wonreturnvault.Contract.RedeemsPaused(&_Wonreturnvault.CallOpts)
}

// RefundOpensAt is a free data retrieval call binding the contract method 0x8cb2c7e2.
//
// Solidity: function refundOpensAt(bytes32 redeemId) view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCaller) RefundOpensAt(opts *bind.CallOpts, redeemId [32]byte) (uint64, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "refundOpensAt", redeemId)

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// RefundOpensAt is a free data retrieval call binding the contract method 0x8cb2c7e2.
//
// Solidity: function refundOpensAt(bytes32 redeemId) view returns(uint64)
func (_Wonreturnvault *WonreturnvaultSession) RefundOpensAt(redeemId [32]byte) (uint64, error) {
	return _Wonreturnvault.Contract.RefundOpensAt(&_Wonreturnvault.CallOpts, redeemId)
}

// RefundOpensAt is a free data retrieval call binding the contract method 0x8cb2c7e2.
//
// Solidity: function refundOpensAt(bytes32 redeemId) view returns(uint64)
func (_Wonreturnvault *WonreturnvaultCallerSession) RefundOpensAt(redeemId [32]byte) (uint64, error) {
	return _Wonreturnvault.Contract.RefundOpensAt(&_Wonreturnvault.CallOpts, redeemId)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Relay(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "relay")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Relay() (common.Address, error) {
	return _Wonreturnvault.Contract.Relay(&_Wonreturnvault.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Relay() (common.Address, error) {
	return _Wonreturnvault.Contract.Relay(&_Wonreturnvault.CallOpts)
}

// ReserveSink is a free data retrieval call binding the contract method 0x95e89219.
//
// Solidity: function reserveSink() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) ReserveSink(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "reserveSink")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// ReserveSink is a free data retrieval call binding the contract method 0x95e89219.
//
// Solidity: function reserveSink() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) ReserveSink() (common.Address, error) {
	return _Wonreturnvault.Contract.ReserveSink(&_Wonreturnvault.CallOpts)
}

// ReserveSink is a free data retrieval call binding the contract method 0x95e89219.
//
// Solidity: function reserveSink() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) ReserveSink() (common.Address, error) {
	return _Wonreturnvault.Contract.ReserveSink(&_Wonreturnvault.CallOpts)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultCaller) SeatAccepted(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "seatAccepted", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Wonreturnvault.Contract.SeatAccepted(&_Wonreturnvault.CallOpts, arg0)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultCallerSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Wonreturnvault.Contract.SeatAccepted(&_Wonreturnvault.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Signers(opts *bind.CallOpts, arg0 *big.Int) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "signers", arg0)

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Wonreturnvault.Contract.Signers(&_Wonreturnvault.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Wonreturnvault.Contract.Signers(&_Wonreturnvault.CallOpts, arg0)
}

// StrayReturned is a free data retrieval call binding the contract method 0x11f609c6.
//
// Solidity: function strayReturned(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultCaller) StrayReturned(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "strayReturned", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// StrayReturned is a free data retrieval call binding the contract method 0x11f609c6.
//
// Solidity: function strayReturned(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultSession) StrayReturned(arg0 [32]byte) (bool, error) {
	return _Wonreturnvault.Contract.StrayReturned(&_Wonreturnvault.CallOpts, arg0)
}

// StrayReturned is a free data retrieval call binding the contract method 0x11f609c6.
//
// Solidity: function strayReturned(bytes32 ) view returns(bool)
func (_Wonreturnvault *WonreturnvaultCallerSession) StrayReturned(arg0 [32]byte) (bool, error) {
	return _Wonreturnvault.Contract.StrayReturned(&_Wonreturnvault.CallOpts, arg0)
}

// TotalLocked is a free data retrieval call binding the contract method 0x56891412.
//
// Solidity: function totalLocked() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) TotalLocked(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "totalLocked")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// TotalLocked is a free data retrieval call binding the contract method 0x56891412.
//
// Solidity: function totalLocked() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) TotalLocked() (*big.Int, error) {
	return _Wonreturnvault.Contract.TotalLocked(&_Wonreturnvault.CallOpts)
}

// TotalLocked is a free data retrieval call binding the contract method 0x56891412.
//
// Solidity: function totalLocked() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) TotalLocked() (*big.Int, error) {
	return _Wonreturnvault.Contract.TotalLocked(&_Wonreturnvault.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Treasury(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "treasury")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Treasury() (common.Address, error) {
	return _Wonreturnvault.Contract.Treasury(&_Wonreturnvault.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Treasury() (common.Address, error) {
	return _Wonreturnvault.Contract.Treasury(&_Wonreturnvault.CallOpts)
}

// UnitScale is a free data retrieval call binding the contract method 0x18969fcc.
//
// Solidity: function unitScale() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCaller) UnitScale(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "unitScale")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UnitScale is a free data retrieval call binding the contract method 0x18969fcc.
//
// Solidity: function unitScale() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultSession) UnitScale() (*big.Int, error) {
	return _Wonreturnvault.Contract.UnitScale(&_Wonreturnvault.CallOpts)
}

// UnitScale is a free data retrieval call binding the contract method 0x18969fcc.
//
// Solidity: function unitScale() view returns(uint256)
func (_Wonreturnvault *WonreturnvaultCallerSession) UnitScale() (*big.Int, error) {
	return _Wonreturnvault.Contract.UnitScale(&_Wonreturnvault.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonreturnvault *WonreturnvaultCaller) Witness(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonreturnvault.contract.Call(opts, &out, "witness")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonreturnvault *WonreturnvaultSession) Witness() (common.Address, error) {
	return _Wonreturnvault.Contract.Witness(&_Wonreturnvault.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonreturnvault *WonreturnvaultCallerSession) Witness() (common.Address, error) {
	return _Wonreturnvault.Contract.Witness(&_Wonreturnvault.CallOpts)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) AcceptSeat(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "acceptSeat", index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.AcceptSeat(&_Wonreturnvault.TransactOpts, index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.AcceptSeat(&_Wonreturnvault.TransactOpts, index, to, salt, until, signature)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) CancelEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "cancelEmergencyExit", until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CancelEmergencyExit(&_Wonreturnvault.TransactOpts, until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CancelEmergencyExit(&_Wonreturnvault.TransactOpts, until, signatures)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) CancelProposal(opts *bind.TransactOpts, action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "cancelProposal", action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CancelProposal(&_Wonreturnvault.TransactOpts, action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CancelProposal(&_Wonreturnvault.TransactOpts, action, until, signature)
}

// CompleteRedeem is a paid mutator transaction binding the contract method 0x50751ba1.
//
// Solidity: function completeRedeem(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes witnessSignature) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) CompleteRedeem(opts *bind.TransactOpts, redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, witnessSignature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "completeRedeem", redeemId, sepoliaBlockHash, until, witnessSignature)
}

// CompleteRedeem is a paid mutator transaction binding the contract method 0x50751ba1.
//
// Solidity: function completeRedeem(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes witnessSignature) returns()
func (_Wonreturnvault *WonreturnvaultSession) CompleteRedeem(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, witnessSignature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CompleteRedeem(&_Wonreturnvault.TransactOpts, redeemId, sepoliaBlockHash, until, witnessSignature)
}

// CompleteRedeem is a paid mutator transaction binding the contract method 0x50751ba1.
//
// Solidity: function completeRedeem(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes witnessSignature) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) CompleteRedeem(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, witnessSignature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CompleteRedeem(&_Wonreturnvault.TransactOpts, redeemId, sepoliaBlockHash, until, witnessSignature)
}

// CompleteRedeemBySigners is a paid mutator transaction binding the contract method 0x9628f4a2.
//
// Solidity: function completeRedeemBySigners(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) CompleteRedeemBySigners(opts *bind.TransactOpts, redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "completeRedeemBySigners", redeemId, sepoliaBlockHash, until, signatures)
}

// CompleteRedeemBySigners is a paid mutator transaction binding the contract method 0x9628f4a2.
//
// Solidity: function completeRedeemBySigners(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) CompleteRedeemBySigners(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CompleteRedeemBySigners(&_Wonreturnvault.TransactOpts, redeemId, sepoliaBlockHash, until, signatures)
}

// CompleteRedeemBySigners is a paid mutator transaction binding the contract method 0x9628f4a2.
//
// Solidity: function completeRedeemBySigners(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) CompleteRedeemBySigners(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.CompleteRedeemBySigners(&_Wonreturnvault.TransactOpts, redeemId, sepoliaBlockHash, until, signatures)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) DisableKey(opts *bind.TransactOpts, which uint8) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "disableKey", which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonreturnvault *WonreturnvaultSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.DisableKey(&_Wonreturnvault.TransactOpts, which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.DisableKey(&_Wonreturnvault.TransactOpts, which)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0x5641ec03.
//
// Solidity: function emergencyExit() returns()
func (_Wonreturnvault *WonreturnvaultTransactor) EmergencyExit(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "emergencyExit")
}

// EmergencyExit is a paid mutator transaction binding the contract method 0x5641ec03.
//
// Solidity: function emergencyExit() returns()
func (_Wonreturnvault *WonreturnvaultSession) EmergencyExit() (*types.Transaction, error) {
	return _Wonreturnvault.Contract.EmergencyExit(&_Wonreturnvault.TransactOpts)
}

// EmergencyExit is a paid mutator transaction binding the contract method 0x5641ec03.
//
// Solidity: function emergencyExit() returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) EmergencyExit() (*types.Transaction, error) {
	return _Wonreturnvault.Contract.EmergencyExit(&_Wonreturnvault.TransactOpts)
}

// InitiateRedeem is a paid mutator transaction binding the contract method 0x5f858f47.
//
// Solidity: function initiateRedeem((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultTransactor) InitiateRedeem(opts *bind.TransactOpts, quote RedeemTypesRedeemOrderQuote, quoterSig []byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "initiateRedeem", quote, quoterSig)
}

// InitiateRedeem is a paid mutator transaction binding the contract method 0x5f858f47.
//
// Solidity: function initiateRedeem((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultSession) InitiateRedeem(quote RedeemTypesRedeemOrderQuote, quoterSig []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.InitiateRedeem(&_Wonreturnvault.TransactOpts, quote, quoterSig)
}

// InitiateRedeem is a paid mutator transaction binding the contract method 0x5f858f47.
//
// Solidity: function initiateRedeem((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultTransactorSession) InitiateRedeem(quote RedeemTypesRedeemOrderQuote, quoterSig []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.InitiateRedeem(&_Wonreturnvault.TransactOpts, quote, quoterSig)
}

// InitiateRedeemWithAuthorization is a paid mutator transaction binding the contract method 0xec288501.
//
// Solidity: function initiateRedeemWithAuthorization((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultTransactor) InitiateRedeemWithAuthorization(opts *bind.TransactOpts, quote RedeemTypesRedeemOrderQuote, quoterSig []byte, validAfter *big.Int, validBefore *big.Int, authNonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "initiateRedeemWithAuthorization", quote, quoterSig, validAfter, validBefore, authNonce, v, r, s)
}

// InitiateRedeemWithAuthorization is a paid mutator transaction binding the contract method 0xec288501.
//
// Solidity: function initiateRedeemWithAuthorization((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultSession) InitiateRedeemWithAuthorization(quote RedeemTypesRedeemOrderQuote, quoterSig []byte, validAfter *big.Int, validBefore *big.Int, authNonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.InitiateRedeemWithAuthorization(&_Wonreturnvault.TransactOpts, quote, quoterSig, validAfter, validBefore, authNonce, v, r, s)
}

// InitiateRedeemWithAuthorization is a paid mutator transaction binding the contract method 0xec288501.
//
// Solidity: function initiateRedeemWithAuthorization((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultTransactorSession) InitiateRedeemWithAuthorization(quote RedeemTypesRedeemOrderQuote, quoterSig []byte, validAfter *big.Int, validBefore *big.Int, authNonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.InitiateRedeemWithAuthorization(&_Wonreturnvault.TransactOpts, quote, quoterSig, validAfter, validBefore, authNonce, v, r, s)
}

// InitiateRedeemWithReceiveAuthorization is a paid mutator transaction binding the contract method 0x34be9cbf.
//
// Solidity: function initiateRedeemWithReceiveAuthorization((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultTransactor) InitiateRedeemWithReceiveAuthorization(opts *bind.TransactOpts, quote RedeemTypesRedeemOrderQuote, quoterSig []byte, validAfter *big.Int, validBefore *big.Int, authNonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "initiateRedeemWithReceiveAuthorization", quote, quoterSig, validAfter, validBefore, authNonce, v, r, s)
}

// InitiateRedeemWithReceiveAuthorization is a paid mutator transaction binding the contract method 0x34be9cbf.
//
// Solidity: function initiateRedeemWithReceiveAuthorization((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultSession) InitiateRedeemWithReceiveAuthorization(quote RedeemTypesRedeemOrderQuote, quoterSig []byte, validAfter *big.Int, validBefore *big.Int, authNonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.InitiateRedeemWithReceiveAuthorization(&_Wonreturnvault.TransactOpts, quote, quoterSig, validAfter, validBefore, authNonce, v, r, s)
}

// InitiateRedeemWithReceiveAuthorization is a paid mutator transaction binding the contract method 0x34be9cbf.
//
// Solidity: function initiateRedeemWithReceiveAuthorization((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s) returns(bytes32 redeemId)
func (_Wonreturnvault *WonreturnvaultTransactorSession) InitiateRedeemWithReceiveAuthorization(quote RedeemTypesRedeemOrderQuote, quoterSig []byte, validAfter *big.Int, validBefore *big.Int, authNonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.InitiateRedeemWithReceiveAuthorization(&_Wonreturnvault.TransactOpts, quote, quoterSig, validAfter, validBefore, authNonce, v, r, s)
}

// LowerLimit is a paid mutator transaction binding the contract method 0xb5cc9ad2.
//
// Solidity: function lowerLimit(uint256 maxWon_) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) LowerLimit(opts *bind.TransactOpts, maxWon_ *big.Int) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "lowerLimit", maxWon_)
}

// LowerLimit is a paid mutator transaction binding the contract method 0xb5cc9ad2.
//
// Solidity: function lowerLimit(uint256 maxWon_) returns()
func (_Wonreturnvault *WonreturnvaultSession) LowerLimit(maxWon_ *big.Int) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.LowerLimit(&_Wonreturnvault.TransactOpts, maxWon_)
}

// LowerLimit is a paid mutator transaction binding the contract method 0xb5cc9ad2.
//
// Solidity: function lowerLimit(uint256 maxWon_) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) LowerLimit(maxWon_ *big.Int) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.LowerLimit(&_Wonreturnvault.TransactOpts, maxWon_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) NarrowRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "narrowRates", minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonreturnvault *WonreturnvaultSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.NarrowRates(&_Wonreturnvault.TransactOpts, minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.NarrowRates(&_Wonreturnvault.TransactOpts, minRate_, maxRate_)
}

// PauseRedeems is a paid mutator transaction binding the contract method 0x36666810.
//
// Solidity: function pauseRedeems() returns()
func (_Wonreturnvault *WonreturnvaultTransactor) PauseRedeems(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "pauseRedeems")
}

// PauseRedeems is a paid mutator transaction binding the contract method 0x36666810.
//
// Solidity: function pauseRedeems() returns()
func (_Wonreturnvault *WonreturnvaultSession) PauseRedeems() (*types.Transaction, error) {
	return _Wonreturnvault.Contract.PauseRedeems(&_Wonreturnvault.TransactOpts)
}

// PauseRedeems is a paid mutator transaction binding the contract method 0x36666810.
//
// Solidity: function pauseRedeems() returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) PauseRedeems() (*types.Transaction, error) {
	return _Wonreturnvault.Contract.PauseRedeems(&_Wonreturnvault.TransactOpts)
}

// PauseRedeemsBySigners is a paid mutator transaction binding the contract method 0x2561ba6d.
//
// Solidity: function pauseRedeemsBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) PauseRedeemsBySigners(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "pauseRedeemsBySigners", until, signatures)
}

// PauseRedeemsBySigners is a paid mutator transaction binding the contract method 0x2561ba6d.
//
// Solidity: function pauseRedeemsBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) PauseRedeemsBySigners(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.PauseRedeemsBySigners(&_Wonreturnvault.TransactOpts, until, signatures)
}

// PauseRedeemsBySigners is a paid mutator transaction binding the contract method 0x2561ba6d.
//
// Solidity: function pauseRedeemsBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) PauseRedeemsBySigners(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.PauseRedeemsBySigners(&_Wonreturnvault.TransactOpts, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonreturnvault *WonreturnvaultTransactor) Propose(opts *bind.TransactOpts, kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "propose", kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonreturnvault *WonreturnvaultSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.Propose(&_Wonreturnvault.TransactOpts, kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonreturnvault *WonreturnvaultTransactorSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.Propose(&_Wonreturnvault.TransactOpts, kind, arguments, salt, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) ProposeEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "proposeEmergencyExit", until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.ProposeEmergencyExit(&_Wonreturnvault.TransactOpts, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.ProposeEmergencyExit(&_Wonreturnvault.TransactOpts, until, signatures)
}

// RaiseLimit is a paid mutator transaction binding the contract method 0xa9373000.
//
// Solidity: function raiseLimit(uint256 maxWon_, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) RaiseLimit(opts *bind.TransactOpts, maxWon_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "raiseLimit", maxWon_, salt)
}

// RaiseLimit is a paid mutator transaction binding the contract method 0xa9373000.
//
// Solidity: function raiseLimit(uint256 maxWon_, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultSession) RaiseLimit(maxWon_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.RaiseLimit(&_Wonreturnvault.TransactOpts, maxWon_, salt)
}

// RaiseLimit is a paid mutator transaction binding the contract method 0xa9373000.
//
// Solidity: function raiseLimit(uint256 maxWon_, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) RaiseLimit(maxWon_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.RaiseLimit(&_Wonreturnvault.TransactOpts, maxWon_, salt)
}

// RefundRedeemBySigners is a paid mutator transaction binding the contract method 0x5174da1e.
//
// Solidity: function refundRedeemBySigners(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) RefundRedeemBySigners(opts *bind.TransactOpts, redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "refundRedeemBySigners", redeemId, sepoliaBlockHash, until, signatures)
}

// RefundRedeemBySigners is a paid mutator transaction binding the contract method 0x5174da1e.
//
// Solidity: function refundRedeemBySigners(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) RefundRedeemBySigners(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.RefundRedeemBySigners(&_Wonreturnvault.TransactOpts, redeemId, sepoliaBlockHash, until, signatures)
}

// RefundRedeemBySigners is a paid mutator transaction binding the contract method 0x5174da1e.
//
// Solidity: function refundRedeemBySigners(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) RefundRedeemBySigners(redeemId [32]byte, sepoliaBlockHash [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.RefundRedeemBySigners(&_Wonreturnvault.TransactOpts, redeemId, sepoliaBlockHash, until, signatures)
}

// ReturnStray is a paid mutator transaction binding the contract method 0x7602b495.
//
// Solidity: function returnStray(address token, address to, uint256 amount, bytes32 txHash, uint256 logIndex, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) ReturnStray(opts *bind.TransactOpts, token common.Address, to common.Address, amount *big.Int, txHash [32]byte, logIndex *big.Int, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "returnStray", token, to, amount, txHash, logIndex, until, signatures)
}

// ReturnStray is a paid mutator transaction binding the contract method 0x7602b495.
//
// Solidity: function returnStray(address token, address to, uint256 amount, bytes32 txHash, uint256 logIndex, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) ReturnStray(token common.Address, to common.Address, amount *big.Int, txHash [32]byte, logIndex *big.Int, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.ReturnStray(&_Wonreturnvault.TransactOpts, token, to, amount, txHash, logIndex, until, signatures)
}

// ReturnStray is a paid mutator transaction binding the contract method 0x7602b495.
//
// Solidity: function returnStray(address token, address to, uint256 amount, bytes32 txHash, uint256 logIndex, uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) ReturnStray(token common.Address, to common.Address, amount *big.Int, txHash [32]byte, logIndex *big.Int, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.ReturnStray(&_Wonreturnvault.TransactOpts, token, to, amount, txHash, logIndex, until, signatures)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) SetKey(opts *bind.TransactOpts, which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "setKey", which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetKey(&_Wonreturnvault.TransactOpts, which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetKey(&_Wonreturnvault.TransactOpts, which, to, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) SetRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "setRates", minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetRates(&_Wonreturnvault.TransactOpts, minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetRates(&_Wonreturnvault.TransactOpts, minRate_, maxRate_, salt)
}

// SetReserveSink is a paid mutator transaction binding the contract method 0x474e382c.
//
// Solidity: function setReserveSink(address nextSink, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) SetReserveSink(opts *bind.TransactOpts, nextSink common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "setReserveSink", nextSink, salt)
}

// SetReserveSink is a paid mutator transaction binding the contract method 0x474e382c.
//
// Solidity: function setReserveSink(address nextSink, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultSession) SetReserveSink(nextSink common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetReserveSink(&_Wonreturnvault.TransactOpts, nextSink, salt)
}

// SetReserveSink is a paid mutator transaction binding the contract method 0x474e382c.
//
// Solidity: function setReserveSink(address nextSink, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) SetReserveSink(nextSink common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetReserveSink(&_Wonreturnvault.TransactOpts, nextSink, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) SetSigner(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "setSigner", index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetSigner(&_Wonreturnvault.TransactOpts, index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.SetSigner(&_Wonreturnvault.TransactOpts, index, to, salt)
}

// UnpauseRedeems is a paid mutator transaction binding the contract method 0x1fe82005.
//
// Solidity: function unpauseRedeems(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) UnpauseRedeems(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "unpauseRedeems", until, signatures)
}

// UnpauseRedeems is a paid mutator transaction binding the contract method 0x1fe82005.
//
// Solidity: function unpauseRedeems(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultSession) UnpauseRedeems(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.UnpauseRedeems(&_Wonreturnvault.TransactOpts, until, signatures)
}

// UnpauseRedeems is a paid mutator transaction binding the contract method 0x1fe82005.
//
// Solidity: function unpauseRedeems(uint256 until, bytes[2] signatures) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) UnpauseRedeems(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.UnpauseRedeems(&_Wonreturnvault.TransactOpts, until, signatures)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultTransactor) VoidPauserReplacements(opts *bind.TransactOpts, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.contract.Transact(opts, "voidPauserReplacements", until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.VoidPauserReplacements(&_Wonreturnvault.TransactOpts, until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonreturnvault *WonreturnvaultTransactorSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonreturnvault.Contract.VoidPauserReplacements(&_Wonreturnvault.TransactOpts, until, signature)
}

// WonreturnvaultChangeAppliedIterator is returned from FilterChangeApplied and is used to iterate over the raw logs and unpacked data for ChangeApplied events raised by the Wonreturnvault contract.
type WonreturnvaultChangeAppliedIterator struct {
	Event *WonreturnvaultChangeApplied // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultChangeAppliedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultChangeApplied)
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
		it.Event = new(WonreturnvaultChangeApplied)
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
func (it *WonreturnvaultChangeAppliedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultChangeAppliedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultChangeApplied represents a ChangeApplied event raised by the Wonreturnvault contract.
type WonreturnvaultChangeApplied struct {
	Action [32]byte
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeApplied is a free log retrieval operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterChangeApplied(opts *bind.FilterOpts, action [][32]byte) (*WonreturnvaultChangeAppliedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultChangeAppliedIterator{contract: _Wonreturnvault.contract, event: "ChangeApplied", logs: logs, sub: sub}, nil
}

// WatchChangeApplied is a free log subscription operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchChangeApplied(opts *bind.WatchOpts, sink chan<- *WonreturnvaultChangeApplied, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultChangeApplied)
				if err := _Wonreturnvault.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseChangeApplied(log types.Log) (*WonreturnvaultChangeApplied, error) {
	event := new(WonreturnvaultChangeApplied)
	if err := _Wonreturnvault.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultChangeCancelledIterator is returned from FilterChangeCancelled and is used to iterate over the raw logs and unpacked data for ChangeCancelled events raised by the Wonreturnvault contract.
type WonreturnvaultChangeCancelledIterator struct {
	Event *WonreturnvaultChangeCancelled // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultChangeCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultChangeCancelled)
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
		it.Event = new(WonreturnvaultChangeCancelled)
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
func (it *WonreturnvaultChangeCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultChangeCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultChangeCancelled represents a ChangeCancelled event raised by the Wonreturnvault contract.
type WonreturnvaultChangeCancelled struct {
	Action [32]byte
	By     uint8
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeCancelled is a free log retrieval operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterChangeCancelled(opts *bind.FilterOpts, action [][32]byte) (*WonreturnvaultChangeCancelledIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultChangeCancelledIterator{contract: _Wonreturnvault.contract, event: "ChangeCancelled", logs: logs, sub: sub}, nil
}

// WatchChangeCancelled is a free log subscription operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchChangeCancelled(opts *bind.WatchOpts, sink chan<- *WonreturnvaultChangeCancelled, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultChangeCancelled)
				if err := _Wonreturnvault.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseChangeCancelled(log types.Log) (*WonreturnvaultChangeCancelled, error) {
	event := new(WonreturnvaultChangeCancelled)
	if err := _Wonreturnvault.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultChangeProposedIterator is returned from FilterChangeProposed and is used to iterate over the raw logs and unpacked data for ChangeProposed events raised by the Wonreturnvault contract.
type WonreturnvaultChangeProposedIterator struct {
	Event *WonreturnvaultChangeProposed // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultChangeProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultChangeProposed)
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
		it.Event = new(WonreturnvaultChangeProposed)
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
func (it *WonreturnvaultChangeProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultChangeProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultChangeProposed represents a ChangeProposed event raised by the Wonreturnvault contract.
type WonreturnvaultChangeProposed struct {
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
func (_Wonreturnvault *WonreturnvaultFilterer) FilterChangeProposed(opts *bind.FilterOpts, action [][32]byte, kind [][32]byte) (*WonreturnvaultChangeProposedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultChangeProposedIterator{contract: _Wonreturnvault.contract, event: "ChangeProposed", logs: logs, sub: sub}, nil
}

// WatchChangeProposed is a free log subscription operation binding the contract event 0xc4bd86b935a32e76c0ad31585e16e47a0fecccd70846cfde7e3ca01da785dbe8.
//
// Solidity: event ChangeProposed(bytes32 indexed action, bytes32 indexed kind, bytes arguments, bytes32 salt, uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchChangeProposed(opts *bind.WatchOpts, sink chan<- *WonreturnvaultChangeProposed, action [][32]byte, kind [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultChangeProposed)
				if err := _Wonreturnvault.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseChangeProposed(log types.Log) (*WonreturnvaultChangeProposed, error) {
	event := new(WonreturnvaultChangeProposed)
	if err := _Wonreturnvault.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultEmergencyExitCancelledIterator is returned from FilterEmergencyExitCancelled and is used to iterate over the raw logs and unpacked data for EmergencyExitCancelled events raised by the Wonreturnvault contract.
type WonreturnvaultEmergencyExitCancelledIterator struct {
	Event *WonreturnvaultEmergencyExitCancelled // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultEmergencyExitCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultEmergencyExitCancelled)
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
		it.Event = new(WonreturnvaultEmergencyExitCancelled)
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
func (it *WonreturnvaultEmergencyExitCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultEmergencyExitCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultEmergencyExitCancelled represents a EmergencyExitCancelled event raised by the Wonreturnvault contract.
type WonreturnvaultEmergencyExitCancelled struct {
	Round *big.Int
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitCancelled is a free log retrieval operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterEmergencyExitCancelled(opts *bind.FilterOpts) (*WonreturnvaultEmergencyExitCancelledIterator, error) {

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultEmergencyExitCancelledIterator{contract: _Wonreturnvault.contract, event: "EmergencyExitCancelled", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitCancelled is a free log subscription operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchEmergencyExitCancelled(opts *bind.WatchOpts, sink chan<- *WonreturnvaultEmergencyExitCancelled) (event.Subscription, error) {

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultEmergencyExitCancelled)
				if err := _Wonreturnvault.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseEmergencyExitCancelled(log types.Log) (*WonreturnvaultEmergencyExitCancelled, error) {
	event := new(WonreturnvaultEmergencyExitCancelled)
	if err := _Wonreturnvault.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultEmergencyExitProposedIterator is returned from FilterEmergencyExitProposed and is used to iterate over the raw logs and unpacked data for EmergencyExitProposed events raised by the Wonreturnvault contract.
type WonreturnvaultEmergencyExitProposedIterator struct {
	Event *WonreturnvaultEmergencyExitProposed // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultEmergencyExitProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultEmergencyExitProposed)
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
		it.Event = new(WonreturnvaultEmergencyExitProposed)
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
func (it *WonreturnvaultEmergencyExitProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultEmergencyExitProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultEmergencyExitProposed represents a EmergencyExitProposed event raised by the Wonreturnvault contract.
type WonreturnvaultEmergencyExitProposed struct {
	Round    *big.Int
	ReadyAt  uint64
	LapsesAt uint64
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitProposed is a free log retrieval operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterEmergencyExitProposed(opts *bind.FilterOpts) (*WonreturnvaultEmergencyExitProposedIterator, error) {

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultEmergencyExitProposedIterator{contract: _Wonreturnvault.contract, event: "EmergencyExitProposed", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitProposed is a free log subscription operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchEmergencyExitProposed(opts *bind.WatchOpts, sink chan<- *WonreturnvaultEmergencyExitProposed) (event.Subscription, error) {

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultEmergencyExitProposed)
				if err := _Wonreturnvault.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseEmergencyExitProposed(log types.Log) (*WonreturnvaultEmergencyExitProposed, error) {
	event := new(WonreturnvaultEmergencyExitProposed)
	if err := _Wonreturnvault.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultEmergencyExitTakenIterator is returned from FilterEmergencyExitTaken and is used to iterate over the raw logs and unpacked data for EmergencyExitTaken events raised by the Wonreturnvault contract.
type WonreturnvaultEmergencyExitTakenIterator struct {
	Event *WonreturnvaultEmergencyExitTaken // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultEmergencyExitTakenIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultEmergencyExitTaken)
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
		it.Event = new(WonreturnvaultEmergencyExitTaken)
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
func (it *WonreturnvaultEmergencyExitTakenIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultEmergencyExitTakenIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultEmergencyExitTaken represents a EmergencyExitTaken event raised by the Wonreturnvault contract.
type WonreturnvaultEmergencyExitTaken struct {
	Id       [32]byte
	Treasury common.Address
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitTaken is a free log retrieval operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterEmergencyExitTaken(opts *bind.FilterOpts, id [][32]byte, treasury []common.Address) (*WonreturnvaultEmergencyExitTakenIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultEmergencyExitTakenIterator{contract: _Wonreturnvault.contract, event: "EmergencyExitTaken", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitTaken is a free log subscription operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchEmergencyExitTaken(opts *bind.WatchOpts, sink chan<- *WonreturnvaultEmergencyExitTaken, id [][32]byte, treasury []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultEmergencyExitTaken)
				if err := _Wonreturnvault.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseEmergencyExitTaken(log types.Log) (*WonreturnvaultEmergencyExitTaken, error) {
	event := new(WonreturnvaultEmergencyExitTaken)
	if err := _Wonreturnvault.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultKeyChangedIterator is returned from FilterKeyChanged and is used to iterate over the raw logs and unpacked data for KeyChanged events raised by the Wonreturnvault contract.
type WonreturnvaultKeyChangedIterator struct {
	Event *WonreturnvaultKeyChanged // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultKeyChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultKeyChanged)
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
		it.Event = new(WonreturnvaultKeyChanged)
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
func (it *WonreturnvaultKeyChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultKeyChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultKeyChanged represents a KeyChanged event raised by the Wonreturnvault contract.
type WonreturnvaultKeyChanged struct {
	Which   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterKeyChanged is a free log retrieval operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterKeyChanged(opts *bind.FilterOpts, which []uint8) (*WonreturnvaultKeyChangedIterator, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultKeyChangedIterator{contract: _Wonreturnvault.contract, event: "KeyChanged", logs: logs, sub: sub}, nil
}

// WatchKeyChanged is a free log subscription operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchKeyChanged(opts *bind.WatchOpts, sink chan<- *WonreturnvaultKeyChanged, which []uint8) (event.Subscription, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultKeyChanged)
				if err := _Wonreturnvault.contract.UnpackLog(event, "KeyChanged", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseKeyChanged(log types.Log) (*WonreturnvaultKeyChanged, error) {
	event := new(WonreturnvaultKeyChanged)
	if err := _Wonreturnvault.contract.UnpackLog(event, "KeyChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultLimitChangedIterator is returned from FilterLimitChanged and is used to iterate over the raw logs and unpacked data for LimitChanged events raised by the Wonreturnvault contract.
type WonreturnvaultLimitChangedIterator struct {
	Event *WonreturnvaultLimitChanged // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultLimitChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultLimitChanged)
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
		it.Event = new(WonreturnvaultLimitChanged)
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
func (it *WonreturnvaultLimitChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultLimitChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultLimitChanged represents a LimitChanged event raised by the Wonreturnvault contract.
type WonreturnvaultLimitChanged struct {
	MaxWon *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterLimitChanged is a free log retrieval operation binding the contract event 0x731fdc8a8140915101c3d3ae63d64a7301a9bfdfd82f2230e59b21a12bedc72c.
//
// Solidity: event LimitChanged(uint256 maxWon)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterLimitChanged(opts *bind.FilterOpts) (*WonreturnvaultLimitChangedIterator, error) {

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "LimitChanged")
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultLimitChangedIterator{contract: _Wonreturnvault.contract, event: "LimitChanged", logs: logs, sub: sub}, nil
}

// WatchLimitChanged is a free log subscription operation binding the contract event 0x731fdc8a8140915101c3d3ae63d64a7301a9bfdfd82f2230e59b21a12bedc72c.
//
// Solidity: event LimitChanged(uint256 maxWon)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchLimitChanged(opts *bind.WatchOpts, sink chan<- *WonreturnvaultLimitChanged) (event.Subscription, error) {

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "LimitChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultLimitChanged)
				if err := _Wonreturnvault.contract.UnpackLog(event, "LimitChanged", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseLimitChanged(log types.Log) (*WonreturnvaultLimitChanged, error) {
	event := new(WonreturnvaultLimitChanged)
	if err := _Wonreturnvault.contract.UnpackLog(event, "LimitChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultPauserReplacementsVoidedIterator is returned from FilterPauserReplacementsVoided and is used to iterate over the raw logs and unpacked data for PauserReplacementsVoided events raised by the Wonreturnvault contract.
type WonreturnvaultPauserReplacementsVoidedIterator struct {
	Event *WonreturnvaultPauserReplacementsVoided // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultPauserReplacementsVoidedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultPauserReplacementsVoided)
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
		it.Event = new(WonreturnvaultPauserReplacementsVoided)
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
func (it *WonreturnvaultPauserReplacementsVoidedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultPauserReplacementsVoidedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultPauserReplacementsVoided represents a PauserReplacementsVoided event raised by the Wonreturnvault contract.
type WonreturnvaultPauserReplacementsVoided struct {
	Round *big.Int
	By    uint8
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterPauserReplacementsVoided is a free log retrieval operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterPauserReplacementsVoided(opts *bind.FilterOpts) (*WonreturnvaultPauserReplacementsVoidedIterator, error) {

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultPauserReplacementsVoidedIterator{contract: _Wonreturnvault.contract, event: "PauserReplacementsVoided", logs: logs, sub: sub}, nil
}

// WatchPauserReplacementsVoided is a free log subscription operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchPauserReplacementsVoided(opts *bind.WatchOpts, sink chan<- *WonreturnvaultPauserReplacementsVoided) (event.Subscription, error) {

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultPauserReplacementsVoided)
				if err := _Wonreturnvault.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParsePauserReplacementsVoided(log types.Log) (*WonreturnvaultPauserReplacementsVoided, error) {
	event := new(WonreturnvaultPauserReplacementsVoided)
	if err := _Wonreturnvault.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultRatesChangedIterator is returned from FilterRatesChanged and is used to iterate over the raw logs and unpacked data for RatesChanged events raised by the Wonreturnvault contract.
type WonreturnvaultRatesChangedIterator struct {
	Event *WonreturnvaultRatesChanged // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultRatesChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultRatesChanged)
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
		it.Event = new(WonreturnvaultRatesChanged)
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
func (it *WonreturnvaultRatesChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultRatesChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultRatesChanged represents a RatesChanged event raised by the Wonreturnvault contract.
type WonreturnvaultRatesChanged struct {
	MinRate *big.Int
	MaxRate *big.Int
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterRatesChanged is a free log retrieval operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterRatesChanged(opts *bind.FilterOpts) (*WonreturnvaultRatesChangedIterator, error) {

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultRatesChangedIterator{contract: _Wonreturnvault.contract, event: "RatesChanged", logs: logs, sub: sub}, nil
}

// WatchRatesChanged is a free log subscription operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchRatesChanged(opts *bind.WatchOpts, sink chan<- *WonreturnvaultRatesChanged) (event.Subscription, error) {

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultRatesChanged)
				if err := _Wonreturnvault.contract.UnpackLog(event, "RatesChanged", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseRatesChanged(log types.Log) (*WonreturnvaultRatesChanged, error) {
	event := new(WonreturnvaultRatesChanged)
	if err := _Wonreturnvault.contract.UnpackLog(event, "RatesChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultRedeemCompletedIterator is returned from FilterRedeemCompleted and is used to iterate over the raw logs and unpacked data for RedeemCompleted events raised by the Wonreturnvault contract.
type WonreturnvaultRedeemCompletedIterator struct {
	Event *WonreturnvaultRedeemCompleted // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultRedeemCompletedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultRedeemCompleted)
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
		it.Event = new(WonreturnvaultRedeemCompleted)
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
func (it *WonreturnvaultRedeemCompletedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultRedeemCompletedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultRedeemCompleted represents a RedeemCompleted event raised by the Wonreturnvault contract.
type WonreturnvaultRedeemCompleted struct {
	RedeemId         [32]byte
	ReserveSink      common.Address
	WonAmount        *big.Int
	AssetAmount      *big.Int
	SepoliaBlockHash [32]byte
	Raw              types.Log // Blockchain specific contextual infos
}

// FilterRedeemCompleted is a free log retrieval operation binding the contract event 0x5a1bb5d9d29172fc592cae3fe6ce794166eb491fb3455ad44573921bed11cf3b.
//
// Solidity: event RedeemCompleted(bytes32 indexed redeemId, address indexed reserveSink, uint256 wonAmount, uint256 assetAmount, bytes32 sepoliaBlockHash)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterRedeemCompleted(opts *bind.FilterOpts, redeemId [][32]byte, reserveSink []common.Address) (*WonreturnvaultRedeemCompletedIterator, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var reserveSinkRule []interface{}
	for _, reserveSinkItem := range reserveSink {
		reserveSinkRule = append(reserveSinkRule, reserveSinkItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "RedeemCompleted", redeemIdRule, reserveSinkRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultRedeemCompletedIterator{contract: _Wonreturnvault.contract, event: "RedeemCompleted", logs: logs, sub: sub}, nil
}

// WatchRedeemCompleted is a free log subscription operation binding the contract event 0x5a1bb5d9d29172fc592cae3fe6ce794166eb491fb3455ad44573921bed11cf3b.
//
// Solidity: event RedeemCompleted(bytes32 indexed redeemId, address indexed reserveSink, uint256 wonAmount, uint256 assetAmount, bytes32 sepoliaBlockHash)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchRedeemCompleted(opts *bind.WatchOpts, sink chan<- *WonreturnvaultRedeemCompleted, redeemId [][32]byte, reserveSink []common.Address) (event.Subscription, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var reserveSinkRule []interface{}
	for _, reserveSinkItem := range reserveSink {
		reserveSinkRule = append(reserveSinkRule, reserveSinkItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "RedeemCompleted", redeemIdRule, reserveSinkRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultRedeemCompleted)
				if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemCompleted", log); err != nil {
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

// ParseRedeemCompleted is a log parse operation binding the contract event 0x5a1bb5d9d29172fc592cae3fe6ce794166eb491fb3455ad44573921bed11cf3b.
//
// Solidity: event RedeemCompleted(bytes32 indexed redeemId, address indexed reserveSink, uint256 wonAmount, uint256 assetAmount, bytes32 sepoliaBlockHash)
func (_Wonreturnvault *WonreturnvaultFilterer) ParseRedeemCompleted(log types.Log) (*WonreturnvaultRedeemCompleted, error) {
	event := new(WonreturnvaultRedeemCompleted)
	if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemCompleted", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultRedeemInitiatedIterator is returned from FilterRedeemInitiated and is used to iterate over the raw logs and unpacked data for RedeemInitiated events raised by the Wonreturnvault contract.
type WonreturnvaultRedeemInitiatedIterator struct {
	Event *WonreturnvaultRedeemInitiated // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultRedeemInitiatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultRedeemInitiated)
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
		it.Event = new(WonreturnvaultRedeemInitiated)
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
func (it *WonreturnvaultRedeemInitiatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultRedeemInitiatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultRedeemInitiated represents a RedeemInitiated event raised by the Wonreturnvault contract.
type WonreturnvaultRedeemInitiated struct {
	RedeemId        [32]byte
	OriginDepositId [32]byte
	Board           common.Address
	Beneficiary     common.Address
	WonAmount       *big.Int
	UsdcAmount      *big.Int
	Rate            *big.Int
	QuoteExpiry     uint64
	Raw             types.Log // Blockchain specific contextual infos
}

// FilterRedeemInitiated is a free log retrieval operation binding the contract event 0x924379d30b1f57598dd2a48b324fb3302d1ce1fe7a5aec85e61002cda5fb78c7.
//
// Solidity: event RedeemInitiated(bytes32 indexed redeemId, bytes32 indexed originDepositId, address indexed board, address beneficiary, uint256 wonAmount, uint256 usdcAmount, uint256 rate, uint64 quoteExpiry)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterRedeemInitiated(opts *bind.FilterOpts, redeemId [][32]byte, originDepositId [][32]byte, board []common.Address) (*WonreturnvaultRedeemInitiatedIterator, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var originDepositIdRule []interface{}
	for _, originDepositIdItem := range originDepositId {
		originDepositIdRule = append(originDepositIdRule, originDepositIdItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "RedeemInitiated", redeemIdRule, originDepositIdRule, boardRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultRedeemInitiatedIterator{contract: _Wonreturnvault.contract, event: "RedeemInitiated", logs: logs, sub: sub}, nil
}

// WatchRedeemInitiated is a free log subscription operation binding the contract event 0x924379d30b1f57598dd2a48b324fb3302d1ce1fe7a5aec85e61002cda5fb78c7.
//
// Solidity: event RedeemInitiated(bytes32 indexed redeemId, bytes32 indexed originDepositId, address indexed board, address beneficiary, uint256 wonAmount, uint256 usdcAmount, uint256 rate, uint64 quoteExpiry)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchRedeemInitiated(opts *bind.WatchOpts, sink chan<- *WonreturnvaultRedeemInitiated, redeemId [][32]byte, originDepositId [][32]byte, board []common.Address) (event.Subscription, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var originDepositIdRule []interface{}
	for _, originDepositIdItem := range originDepositId {
		originDepositIdRule = append(originDepositIdRule, originDepositIdItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "RedeemInitiated", redeemIdRule, originDepositIdRule, boardRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultRedeemInitiated)
				if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemInitiated", log); err != nil {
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

// ParseRedeemInitiated is a log parse operation binding the contract event 0x924379d30b1f57598dd2a48b324fb3302d1ce1fe7a5aec85e61002cda5fb78c7.
//
// Solidity: event RedeemInitiated(bytes32 indexed redeemId, bytes32 indexed originDepositId, address indexed board, address beneficiary, uint256 wonAmount, uint256 usdcAmount, uint256 rate, uint64 quoteExpiry)
func (_Wonreturnvault *WonreturnvaultFilterer) ParseRedeemInitiated(log types.Log) (*WonreturnvaultRedeemInitiated, error) {
	event := new(WonreturnvaultRedeemInitiated)
	if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemInitiated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultRedeemRefundedIterator is returned from FilterRedeemRefunded and is used to iterate over the raw logs and unpacked data for RedeemRefunded events raised by the Wonreturnvault contract.
type WonreturnvaultRedeemRefundedIterator struct {
	Event *WonreturnvaultRedeemRefunded // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultRedeemRefundedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultRedeemRefunded)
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
		it.Event = new(WonreturnvaultRedeemRefunded)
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
func (it *WonreturnvaultRedeemRefundedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultRedeemRefundedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultRedeemRefunded represents a RedeemRefunded event raised by the Wonreturnvault contract.
type WonreturnvaultRedeemRefunded struct {
	RedeemId    [32]byte
	Board       common.Address
	WonAmount   *big.Int
	AssetAmount *big.Int
	Raw         types.Log // Blockchain specific contextual infos
}

// FilterRedeemRefunded is a free log retrieval operation binding the contract event 0x04d6fb6d4c5424a764d53574d91a7cba938e2ced0f80650fb3b26705133a1b3c.
//
// Solidity: event RedeemRefunded(bytes32 indexed redeemId, address indexed board, uint256 wonAmount, uint256 assetAmount)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterRedeemRefunded(opts *bind.FilterOpts, redeemId [][32]byte, board []common.Address) (*WonreturnvaultRedeemRefundedIterator, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "RedeemRefunded", redeemIdRule, boardRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultRedeemRefundedIterator{contract: _Wonreturnvault.contract, event: "RedeemRefunded", logs: logs, sub: sub}, nil
}

// WatchRedeemRefunded is a free log subscription operation binding the contract event 0x04d6fb6d4c5424a764d53574d91a7cba938e2ced0f80650fb3b26705133a1b3c.
//
// Solidity: event RedeemRefunded(bytes32 indexed redeemId, address indexed board, uint256 wonAmount, uint256 assetAmount)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchRedeemRefunded(opts *bind.WatchOpts, sink chan<- *WonreturnvaultRedeemRefunded, redeemId [][32]byte, board []common.Address) (event.Subscription, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var boardRule []interface{}
	for _, boardItem := range board {
		boardRule = append(boardRule, boardItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "RedeemRefunded", redeemIdRule, boardRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultRedeemRefunded)
				if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemRefunded", log); err != nil {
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

// ParseRedeemRefunded is a log parse operation binding the contract event 0x04d6fb6d4c5424a764d53574d91a7cba938e2ced0f80650fb3b26705133a1b3c.
//
// Solidity: event RedeemRefunded(bytes32 indexed redeemId, address indexed board, uint256 wonAmount, uint256 assetAmount)
func (_Wonreturnvault *WonreturnvaultFilterer) ParseRedeemRefunded(log types.Log) (*WonreturnvaultRedeemRefunded, error) {
	event := new(WonreturnvaultRedeemRefunded)
	if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemRefunded", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultRedeemsPausedSetIterator is returned from FilterRedeemsPausedSet and is used to iterate over the raw logs and unpacked data for RedeemsPausedSet events raised by the Wonreturnvault contract.
type WonreturnvaultRedeemsPausedSetIterator struct {
	Event *WonreturnvaultRedeemsPausedSet // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultRedeemsPausedSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultRedeemsPausedSet)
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
		it.Event = new(WonreturnvaultRedeemsPausedSet)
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
func (it *WonreturnvaultRedeemsPausedSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultRedeemsPausedSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultRedeemsPausedSet represents a RedeemsPausedSet event raised by the Wonreturnvault contract.
type WonreturnvaultRedeemsPausedSet struct {
	Paused bool
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterRedeemsPausedSet is a free log retrieval operation binding the contract event 0x7975326b8fc250367754dce5c3cc024bf4608bca35586967ebfb7a040fc9464a.
//
// Solidity: event RedeemsPausedSet(bool paused)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterRedeemsPausedSet(opts *bind.FilterOpts) (*WonreturnvaultRedeemsPausedSetIterator, error) {

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "RedeemsPausedSet")
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultRedeemsPausedSetIterator{contract: _Wonreturnvault.contract, event: "RedeemsPausedSet", logs: logs, sub: sub}, nil
}

// WatchRedeemsPausedSet is a free log subscription operation binding the contract event 0x7975326b8fc250367754dce5c3cc024bf4608bca35586967ebfb7a040fc9464a.
//
// Solidity: event RedeemsPausedSet(bool paused)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchRedeemsPausedSet(opts *bind.WatchOpts, sink chan<- *WonreturnvaultRedeemsPausedSet) (event.Subscription, error) {

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "RedeemsPausedSet")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultRedeemsPausedSet)
				if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemsPausedSet", log); err != nil {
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

// ParseRedeemsPausedSet is a log parse operation binding the contract event 0x7975326b8fc250367754dce5c3cc024bf4608bca35586967ebfb7a040fc9464a.
//
// Solidity: event RedeemsPausedSet(bool paused)
func (_Wonreturnvault *WonreturnvaultFilterer) ParseRedeemsPausedSet(log types.Log) (*WonreturnvaultRedeemsPausedSet, error) {
	event := new(WonreturnvaultRedeemsPausedSet)
	if err := _Wonreturnvault.contract.UnpackLog(event, "RedeemsPausedSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultReserveSinkChangedIterator is returned from FilterReserveSinkChanged and is used to iterate over the raw logs and unpacked data for ReserveSinkChanged events raised by the Wonreturnvault contract.
type WonreturnvaultReserveSinkChangedIterator struct {
	Event *WonreturnvaultReserveSinkChanged // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultReserveSinkChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultReserveSinkChanged)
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
		it.Event = new(WonreturnvaultReserveSinkChanged)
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
func (it *WonreturnvaultReserveSinkChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultReserveSinkChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultReserveSinkChanged represents a ReserveSinkChanged event raised by the Wonreturnvault contract.
type WonreturnvaultReserveSinkChanged struct {
	ReserveSink common.Address
	Raw         types.Log // Blockchain specific contextual infos
}

// FilterReserveSinkChanged is a free log retrieval operation binding the contract event 0xb1be9b6215aac2dbce0e2b07021eb81efee916f56ee58abb5270ebc5e40f7fb9.
//
// Solidity: event ReserveSinkChanged(address indexed reserveSink)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterReserveSinkChanged(opts *bind.FilterOpts, reserveSink []common.Address) (*WonreturnvaultReserveSinkChangedIterator, error) {

	var reserveSinkRule []interface{}
	for _, reserveSinkItem := range reserveSink {
		reserveSinkRule = append(reserveSinkRule, reserveSinkItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "ReserveSinkChanged", reserveSinkRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultReserveSinkChangedIterator{contract: _Wonreturnvault.contract, event: "ReserveSinkChanged", logs: logs, sub: sub}, nil
}

// WatchReserveSinkChanged is a free log subscription operation binding the contract event 0xb1be9b6215aac2dbce0e2b07021eb81efee916f56ee58abb5270ebc5e40f7fb9.
//
// Solidity: event ReserveSinkChanged(address indexed reserveSink)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchReserveSinkChanged(opts *bind.WatchOpts, sink chan<- *WonreturnvaultReserveSinkChanged, reserveSink []common.Address) (event.Subscription, error) {

	var reserveSinkRule []interface{}
	for _, reserveSinkItem := range reserveSink {
		reserveSinkRule = append(reserveSinkRule, reserveSinkItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "ReserveSinkChanged", reserveSinkRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultReserveSinkChanged)
				if err := _Wonreturnvault.contract.UnpackLog(event, "ReserveSinkChanged", log); err != nil {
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

// ParseReserveSinkChanged is a log parse operation binding the contract event 0xb1be9b6215aac2dbce0e2b07021eb81efee916f56ee58abb5270ebc5e40f7fb9.
//
// Solidity: event ReserveSinkChanged(address indexed reserveSink)
func (_Wonreturnvault *WonreturnvaultFilterer) ParseReserveSinkChanged(log types.Log) (*WonreturnvaultReserveSinkChanged, error) {
	event := new(WonreturnvaultReserveSinkChanged)
	if err := _Wonreturnvault.contract.UnpackLog(event, "ReserveSinkChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultSeatAcceptedIterator is returned from FilterSeatAccepted and is used to iterate over the raw logs and unpacked data for SeatAccepted events raised by the Wonreturnvault contract.
type WonreturnvaultSeatAcceptedIterator struct {
	Event *WonreturnvaultSeatAccepted // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultSeatAcceptedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultSeatAccepted)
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
		it.Event = new(WonreturnvaultSeatAccepted)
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
func (it *WonreturnvaultSeatAcceptedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultSeatAcceptedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultSeatAccepted represents a SeatAccepted event raised by the Wonreturnvault contract.
type WonreturnvaultSeatAccepted struct {
	Action  [32]byte
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSeatAccepted is a free log retrieval operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterSeatAccepted(opts *bind.FilterOpts, action [][32]byte) (*WonreturnvaultSeatAcceptedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultSeatAcceptedIterator{contract: _Wonreturnvault.contract, event: "SeatAccepted", logs: logs, sub: sub}, nil
}

// WatchSeatAccepted is a free log subscription operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchSeatAccepted(opts *bind.WatchOpts, sink chan<- *WonreturnvaultSeatAccepted, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultSeatAccepted)
				if err := _Wonreturnvault.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseSeatAccepted(log types.Log) (*WonreturnvaultSeatAccepted, error) {
	event := new(WonreturnvaultSeatAccepted)
	if err := _Wonreturnvault.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultSignerChangedIterator is returned from FilterSignerChanged and is used to iterate over the raw logs and unpacked data for SignerChanged events raised by the Wonreturnvault contract.
type WonreturnvaultSignerChangedIterator struct {
	Event *WonreturnvaultSignerChanged // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultSignerChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultSignerChanged)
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
		it.Event = new(WonreturnvaultSignerChanged)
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
func (it *WonreturnvaultSignerChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultSignerChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultSignerChanged represents a SignerChanged event raised by the Wonreturnvault contract.
type WonreturnvaultSignerChanged struct {
	Index   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSignerChanged is a free log retrieval operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Wonreturnvault *WonreturnvaultFilterer) FilterSignerChanged(opts *bind.FilterOpts, index []uint8) (*WonreturnvaultSignerChangedIterator, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultSignerChangedIterator{contract: _Wonreturnvault.contract, event: "SignerChanged", logs: logs, sub: sub}, nil
}

// WatchSignerChanged is a free log subscription operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchSignerChanged(opts *bind.WatchOpts, sink chan<- *WonreturnvaultSignerChanged, index []uint8) (event.Subscription, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultSignerChanged)
				if err := _Wonreturnvault.contract.UnpackLog(event, "SignerChanged", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseSignerChanged(log types.Log) (*WonreturnvaultSignerChanged, error) {
	event := new(WonreturnvaultSignerChanged)
	if err := _Wonreturnvault.contract.UnpackLog(event, "SignerChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonreturnvaultStrayReturnedIterator is returned from FilterStrayReturned and is used to iterate over the raw logs and unpacked data for StrayReturned events raised by the Wonreturnvault contract.
type WonreturnvaultStrayReturnedIterator struct {
	Event *WonreturnvaultStrayReturned // Event containing the contract specifics and raw log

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
func (it *WonreturnvaultStrayReturnedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonreturnvaultStrayReturned)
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
		it.Event = new(WonreturnvaultStrayReturned)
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
func (it *WonreturnvaultStrayReturnedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonreturnvaultStrayReturnedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonreturnvaultStrayReturned represents a StrayReturned event raised by the Wonreturnvault contract.
type WonreturnvaultStrayReturned struct {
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
func (_Wonreturnvault *WonreturnvaultFilterer) FilterStrayReturned(opts *bind.FilterOpts, token []common.Address, to []common.Address) (*WonreturnvaultStrayReturnedIterator, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _Wonreturnvault.contract.FilterLogs(opts, "StrayReturned", tokenRule, toRule)
	if err != nil {
		return nil, err
	}
	return &WonreturnvaultStrayReturnedIterator{contract: _Wonreturnvault.contract, event: "StrayReturned", logs: logs, sub: sub}, nil
}

// WatchStrayReturned is a free log subscription operation binding the contract event 0x8983460eff719180146d9c3a123b9e558f64ce65bdbe8b46f9b3919466ee8b74.
//
// Solidity: event StrayReturned(address indexed token, address indexed to, uint256 amount, bytes32 txHash, uint256 logIndex)
func (_Wonreturnvault *WonreturnvaultFilterer) WatchStrayReturned(opts *bind.WatchOpts, sink chan<- *WonreturnvaultStrayReturned, token []common.Address, to []common.Address) (event.Subscription, error) {

	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _Wonreturnvault.contract.WatchLogs(opts, "StrayReturned", tokenRule, toRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonreturnvaultStrayReturned)
				if err := _Wonreturnvault.contract.UnpackLog(event, "StrayReturned", log); err != nil {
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
func (_Wonreturnvault *WonreturnvaultFilterer) ParseStrayReturned(log types.Log) (*WonreturnvaultStrayReturned, error) {
	event := new(WonreturnvaultStrayReturned)
	if err := _Wonreturnvault.contract.UnpackLog(event, "StrayReturned", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
