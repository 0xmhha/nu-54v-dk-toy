// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package wonredeem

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

// RedeemTypesWitnessAttestation is an auto generated low-level Go binding around an user-defined struct.
type RedeemTypesWitnessAttestation struct {
	RedeemId          [32]byte
	SourceChainId     *big.Int
	VaultContract     common.Address
	SourceBlockHash   [32]byte
	SourceBlockNumber uint64
	ValidUntil        uint64
}

// WonRedeemConfig is an auto generated low-level Go binding around an user-defined struct.
type WonRedeemConfig struct {
	ChargeDeposit common.Address
	ChainId       *big.Int
	SourceChainId *big.Int
	SourceVault   common.Address
	Treasury      common.Address
	MinRate       *big.Int
	MaxRate       *big.Int
	Limits        WonRedeemLimits
}

// WonRedeemLimits is an auto generated low-level Go binding around an user-defined struct.
type WonRedeemLimits struct {
	PerTxMaxUsdc     *big.Int
	AccountDailyUsdc *big.Int
	TotalDailyUsdc   *big.Int
}

// WonRedeemRedeemRecord is an auto generated low-level Go binding around an user-defined struct.
type WonRedeemRedeemRecord struct {
	OriginDepositId   [32]byte
	Board             common.Address
	Beneficiary       common.Address
	WonAmount         *big.Int
	UsdcAmount        *big.Int
	Rate              *big.Int
	RedeemedAt        uint64
	SourceBlockNumber uint64
	SourceBlockHash   [32]byte
}

// WonredeemMetaData contains all meta data concerning the Wonredeem contract.
var WonredeemMetaData = &bind.MetaData{
	ABI: "[{\"inputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"quoter\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"witness\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"pauser\",\"type\":\"address\"},{\"internalType\":\"address[3]\",\"name\":\"signers\",\"type\":\"address[3]\"}],\"internalType\":\"structChargeGovernance.Keys\",\"name\":\"keys\",\"type\":\"tuple\"},{\"components\":[{\"internalType\":\"address\",\"name\":\"chargeDeposit\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"chainId\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"sourceVault\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"},{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perTxMaxUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDailyUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDailyUsdc\",\"type\":\"uint256\"}],\"internalType\":\"structWonRedeem.Limits\",\"name\":\"limits\",\"type\":\"tuple\"}],\"internalType\":\"structWonRedeem.Config\",\"name\":\"config\",\"type\":\"tuple\"}],\"stateMutability\":\"nonpayable\",\"type\":\"constructor\"},{\"inputs\":[],\"name\":\"BUCKETS\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"EMERGENCY_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"LONGEST_SIGNATURE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"MAX_SPLIT_DEPOSITS\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"REDEEM_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"acceptSeat\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"acceptSeatDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes32\",\"name\":\"subject\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"}],\"name\":\"actionDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"actionOf\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"pure\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"vaultContract\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint64\",\"name\":\"sourceBlockNumber\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"validUntil\",\"type\":\"uint64\"}],\"internalType\":\"structRedeemTypes.WitnessAttestation\",\"name\":\"att\",\"type\":\"tuple\"}],\"name\":\"attestationDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"cancelEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"cancelProposal\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"chainId\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"chargeDeposit\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"dailyLimitUsdc\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"}],\"name\":\"disableKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"domainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"emergencyExitStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitProposedAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"exitRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"generation\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"limits\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"perTxMaxUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDailyUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDailyUsdc\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perTxMaxUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDailyUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDailyUsdc\",\"type\":\"uint256\"}],\"internalType\":\"structWonRedeem.Limits\",\"name\":\"next\",\"type\":\"tuple\"}],\"name\":\"lowerLimits\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"maxRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"minRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"}],\"name\":\"narrowRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseRedeems\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"pauseRedeemsBySigners\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauseRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauser\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pauserRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"perTxMaxUsdc\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"}],\"name\":\"proposalRound\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"proposalStatus\",\"outputs\":[{\"internalType\":\"enumChargeGovernance.Status\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"proposals\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"proposedAt\",\"type\":\"uint64\"},{\"internalType\":\"enumChargeGovernance.ProposalState\",\"name\":\"state\",\"type\":\"uint8\"},{\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"replaces\",\"type\":\"uint8\"},{\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"propose\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"proposeEmergencyExit\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"quoter\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perTxMaxUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDailyUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDailyUsdc\",\"type\":\"uint256\"}],\"internalType\":\"structWonRedeem.Limits\",\"name\":\"next\",\"type\":\"tuple\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"raiseLimits\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoterSig\",\"type\":\"bytes\"},{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"vaultContract\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint64\",\"name\":\"sourceBlockNumber\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"validUntil\",\"type\":\"uint64\"}],\"internalType\":\"structRedeemTypes.WitnessAttestation\",\"name\":\"att\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"witnessSig\",\"type\":\"bytes\"}],\"name\":\"redeem\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"redeemDomainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32[]\",\"name\":\"depositIds\",\"type\":\"bytes32[]\"},{\"internalType\":\"uint256[]\",\"name\":\"amounts\",\"type\":\"uint256[]\"},{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"quoterSig\",\"type\":\"bytes\"},{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"internalType\":\"uint256\",\"name\":\"sourceChainId\",\"type\":\"uint256\"},{\"internalType\":\"address\",\"name\":\"vaultContract\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"},{\"internalType\":\"uint64\",\"name\":\"sourceBlockNumber\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"validUntil\",\"type\":\"uint64\"}],\"internalType\":\"structRedeemTypes.WitnessAttestation\",\"name\":\"att\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"witnessSig\",\"type\":\"bytes\"}],\"name\":\"redeemFromMultipleDeposits\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"quoteExpiry\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"internalType\":\"structRedeemTypes.RedeemOrderQuote\",\"name\":\"quote\",\"type\":\"tuple\"}],\"name\":\"redeemIdOf\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"}],\"name\":\"redeemOf\",\"outputs\":[{\"components\":[{\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"rate\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"redeemedAt\",\"type\":\"uint64\"},{\"internalType\":\"uint64\",\"name\":\"sourceBlockNumber\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"}],\"internalType\":\"structWonRedeem.RedeemRecord\",\"name\":\"\",\"type\":\"tuple\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"redeemed\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"redeemsPaused\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"relay\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"seatAccepted\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setKey\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"minRate_\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"maxRate_\",\"type\":\"uint256\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setRates\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"internalType\":\"address\",\"name\":\"to\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"}],\"name\":\"setSigner\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"name\":\"signers\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"sourceChainId\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"sourceDomainSeparator\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"sourceVault\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"treasury\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes[2]\",\"name\":\"signatures\",\"type\":\"bytes[2]\"}],\"name\":\"unpauseRedeems\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"}],\"name\":\"usedByBeneficiary\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"board\",\"type\":\"address\"}],\"name\":\"usedByBoard\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"usedTotal\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"until\",\"type\":\"uint256\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"voidPauserReplacements\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"witness\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"}],\"name\":\"ChangeApplied\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"ChangeCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"salt\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"ChangeProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"EmergencyExitProposed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"id\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"treasury\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"amount\",\"type\":\"uint256\"}],\"name\":\"EmergencyExitTaken\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"enumChargeGovernance.Key\",\"name\":\"which\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"KeyChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"components\":[{\"internalType\":\"uint256\",\"name\":\"perTxMaxUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"accountDailyUsdc\",\"type\":\"uint256\"},{\"internalType\":\"uint256\",\"name\":\"totalDailyUsdc\",\"type\":\"uint256\"}],\"indexed\":false,\"internalType\":\"structWonRedeem.Limits\",\"name\":\"limits\",\"type\":\"tuple\"}],\"name\":\"LimitsChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"round\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"enumChargeGovernance.Seat\",\"name\":\"by\",\"type\":\"uint8\"}],\"name\":\"PauserReplacementsVoided\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"minRate\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"maxRate\",\"type\":\"uint256\"}],\"name\":\"RatesChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"depositId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"}],\"name\":\"RedeemSplitSpent\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"redeemId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"originDepositId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"beneficiary\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"sourceBlockHash\",\"type\":\"bytes32\"}],\"name\":\"Redeemed\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"paused\",\"type\":\"bool\"}],\"name\":\"RedeemsPausedSet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"action\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SeatAccepted\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"uint8\",\"name\":\"index\",\"type\":\"uint8\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"account\",\"type\":\"address\"}],\"name\":\"SignerChanged\",\"type\":\"event\"},{\"inputs\":[],\"name\":\"AlreadyRedeemed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidAmount\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidAttestation\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidParameters\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidQuote\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSplit\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidState\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidTime\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"LimitExceeded\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"MathOverflow\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"RedeemsPaused\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Reentered\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"SignersNotDistinct\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenBalanceMismatch\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"TokenTransferFailed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Unauthorized\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"WrongChain\",\"type\":\"error\"}]",
}

// WonredeemABI is the input ABI used to generate the binding from.
// Deprecated: Use WonredeemMetaData.ABI instead.
var WonredeemABI = WonredeemMetaData.ABI

// Wonredeem is an auto generated Go binding around an Ethereum contract.
type Wonredeem struct {
	WonredeemCaller     // Read-only binding to the contract
	WonredeemTransactor // Write-only binding to the contract
	WonredeemFilterer   // Log filterer for contract events
}

// WonredeemCaller is an auto generated read-only Go binding around an Ethereum contract.
type WonredeemCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonredeemTransactor is an auto generated write-only Go binding around an Ethereum contract.
type WonredeemTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonredeemFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type WonredeemFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// WonredeemSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type WonredeemSession struct {
	Contract     *Wonredeem        // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// WonredeemCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type WonredeemCallerSession struct {
	Contract *WonredeemCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts    // Call options to use throughout this session
}

// WonredeemTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type WonredeemTransactorSession struct {
	Contract     *WonredeemTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts    // Transaction auth options to use throughout this session
}

// WonredeemRaw is an auto generated low-level Go binding around an Ethereum contract.
type WonredeemRaw struct {
	Contract *Wonredeem // Generic contract binding to access the raw methods on
}

// WonredeemCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type WonredeemCallerRaw struct {
	Contract *WonredeemCaller // Generic read-only contract binding to access the raw methods on
}

// WonredeemTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type WonredeemTransactorRaw struct {
	Contract *WonredeemTransactor // Generic write-only contract binding to access the raw methods on
}

// NewWonredeem creates a new instance of Wonredeem, bound to a specific deployed contract.
func NewWonredeem(address common.Address, backend bind.ContractBackend) (*Wonredeem, error) {
	contract, err := bindWonredeem(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Wonredeem{WonredeemCaller: WonredeemCaller{contract: contract}, WonredeemTransactor: WonredeemTransactor{contract: contract}, WonredeemFilterer: WonredeemFilterer{contract: contract}}, nil
}

// NewWonredeemCaller creates a new read-only instance of Wonredeem, bound to a specific deployed contract.
func NewWonredeemCaller(address common.Address, caller bind.ContractCaller) (*WonredeemCaller, error) {
	contract, err := bindWonredeem(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &WonredeemCaller{contract: contract}, nil
}

// NewWonredeemTransactor creates a new write-only instance of Wonredeem, bound to a specific deployed contract.
func NewWonredeemTransactor(address common.Address, transactor bind.ContractTransactor) (*WonredeemTransactor, error) {
	contract, err := bindWonredeem(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &WonredeemTransactor{contract: contract}, nil
}

// NewWonredeemFilterer creates a new log filterer instance of Wonredeem, bound to a specific deployed contract.
func NewWonredeemFilterer(address common.Address, filterer bind.ContractFilterer) (*WonredeemFilterer, error) {
	contract, err := bindWonredeem(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &WonredeemFilterer{contract: contract}, nil
}

// bindWonredeem binds a generic wrapper to an already deployed contract.
func bindWonredeem(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := WonredeemMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Wonredeem *WonredeemRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Wonredeem.Contract.WonredeemCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Wonredeem *WonredeemRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonredeem.Contract.WonredeemTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Wonredeem *WonredeemRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Wonredeem.Contract.WonredeemTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Wonredeem *WonredeemCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Wonredeem.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Wonredeem *WonredeemTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonredeem.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Wonredeem *WonredeemTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Wonredeem.Contract.contract.Transact(opts, method, params...)
}

// BUCKETS is a free data retrieval call binding the contract method 0x04491038.
//
// Solidity: function BUCKETS() view returns(uint256)
func (_Wonredeem *WonredeemCaller) BUCKETS(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "BUCKETS")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// BUCKETS is a free data retrieval call binding the contract method 0x04491038.
//
// Solidity: function BUCKETS() view returns(uint256)
func (_Wonredeem *WonredeemSession) BUCKETS() (*big.Int, error) {
	return _Wonredeem.Contract.BUCKETS(&_Wonredeem.CallOpts)
}

// BUCKETS is a free data retrieval call binding the contract method 0x04491038.
//
// Solidity: function BUCKETS() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) BUCKETS() (*big.Int, error) {
	return _Wonredeem.Contract.BUCKETS(&_Wonredeem.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonredeem *WonredeemCaller) CHANGEDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "CHANGE_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonredeem *WonredeemSession) CHANGEDELAY() (uint64, error) {
	return _Wonredeem.Contract.CHANGEDELAY(&_Wonredeem.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) CHANGEDELAY() (uint64, error) {
	return _Wonredeem.Contract.CHANGEDELAY(&_Wonredeem.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemCaller) CHANGEWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "CHANGE_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemSession) CHANGEWINDOW() (uint64, error) {
	return _Wonredeem.Contract.CHANGEWINDOW(&_Wonredeem.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) CHANGEWINDOW() (uint64, error) {
	return _Wonredeem.Contract.CHANGEWINDOW(&_Wonredeem.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonredeem *WonredeemCaller) EMERGENCYDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "EMERGENCY_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonredeem *WonredeemSession) EMERGENCYDELAY() (uint64, error) {
	return _Wonredeem.Contract.EMERGENCYDELAY(&_Wonredeem.CallOpts)
}

// EMERGENCYDELAY is a free data retrieval call binding the contract method 0x82944e2d.
//
// Solidity: function EMERGENCY_DELAY() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) EMERGENCYDELAY() (uint64, error) {
	return _Wonredeem.Contract.EMERGENCYDELAY(&_Wonredeem.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemCaller) EMERGENCYWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "EMERGENCY_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemSession) EMERGENCYWINDOW() (uint64, error) {
	return _Wonredeem.Contract.EMERGENCYWINDOW(&_Wonredeem.CallOpts)
}

// EMERGENCYWINDOW is a free data retrieval call binding the contract method 0x31c19d50.
//
// Solidity: function EMERGENCY_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) EMERGENCYWINDOW() (uint64, error) {
	return _Wonredeem.Contract.EMERGENCYWINDOW(&_Wonredeem.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonredeem *WonredeemCaller) LONGESTSIGNATURE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "LONGEST_SIGNATURE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonredeem *WonredeemSession) LONGESTSIGNATURE() (uint64, error) {
	return _Wonredeem.Contract.LONGESTSIGNATURE(&_Wonredeem.CallOpts)
}

// LONGESTSIGNATURE is a free data retrieval call binding the contract method 0x12e9ab75.
//
// Solidity: function LONGEST_SIGNATURE() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) LONGESTSIGNATURE() (uint64, error) {
	return _Wonredeem.Contract.LONGESTSIGNATURE(&_Wonredeem.CallOpts)
}

// MAXSPLITDEPOSITS is a free data retrieval call binding the contract method 0x65b11162.
//
// Solidity: function MAX_SPLIT_DEPOSITS() view returns(uint256)
func (_Wonredeem *WonredeemCaller) MAXSPLITDEPOSITS(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "MAX_SPLIT_DEPOSITS")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MAXSPLITDEPOSITS is a free data retrieval call binding the contract method 0x65b11162.
//
// Solidity: function MAX_SPLIT_DEPOSITS() view returns(uint256)
func (_Wonredeem *WonredeemSession) MAXSPLITDEPOSITS() (*big.Int, error) {
	return _Wonredeem.Contract.MAXSPLITDEPOSITS(&_Wonredeem.CallOpts)
}

// MAXSPLITDEPOSITS is a free data retrieval call binding the contract method 0x65b11162.
//
// Solidity: function MAX_SPLIT_DEPOSITS() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) MAXSPLITDEPOSITS() (*big.Int, error) {
	return _Wonredeem.Contract.MAXSPLITDEPOSITS(&_Wonredeem.CallOpts)
}

// REDEEMWINDOW is a free data retrieval call binding the contract method 0xb37346cf.
//
// Solidity: function REDEEM_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemCaller) REDEEMWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "REDEEM_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// REDEEMWINDOW is a free data retrieval call binding the contract method 0xb37346cf.
//
// Solidity: function REDEEM_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemSession) REDEEMWINDOW() (uint64, error) {
	return _Wonredeem.Contract.REDEEMWINDOW(&_Wonredeem.CallOpts)
}

// REDEEMWINDOW is a free data retrieval call binding the contract method 0xb37346cf.
//
// Solidity: function REDEEM_WINDOW() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) REDEEMWINDOW() (uint64, error) {
	return _Wonredeem.Contract.REDEEMWINDOW(&_Wonredeem.CallOpts)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonredeem *WonredeemCaller) AcceptSeatDigest(opts *bind.CallOpts, index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "acceptSeatDigest", index, to, salt, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonredeem *WonredeemSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonredeem.Contract.AcceptSeatDigest(&_Wonredeem.CallOpts, index, to, salt, until)
}

// AcceptSeatDigest is a free data retrieval call binding the contract method 0x26fe6cfc.
//
// Solidity: function acceptSeatDigest(uint8 index, address to, bytes32 salt, uint256 until) view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) AcceptSeatDigest(index uint8, to common.Address, salt [32]byte, until *big.Int) ([32]byte, error) {
	return _Wonredeem.Contract.AcceptSeatDigest(&_Wonredeem.CallOpts, index, to, salt, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonredeem *WonredeemCaller) ActionDigest(opts *bind.CallOpts, kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "actionDigest", kind, subject, round, until)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonredeem *WonredeemSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Wonredeem.Contract.ActionDigest(&_Wonredeem.CallOpts, kind, subject, round, until)
}

// ActionDigest is a free data retrieval call binding the contract method 0xa29989b7.
//
// Solidity: function actionDigest(bytes32 kind, bytes32 subject, uint256 round, uint256 until) view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) ActionDigest(kind [32]byte, subject [32]byte, round *big.Int, until *big.Int) ([32]byte, error) {
	return _Wonredeem.Contract.ActionDigest(&_Wonredeem.CallOpts, kind, subject, round, until)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonredeem *WonredeemCaller) ActionOf(opts *bind.CallOpts, kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "actionOf", kind, arguments, salt)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonredeem *WonredeemSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Wonredeem.Contract.ActionOf(&_Wonredeem.CallOpts, kind, arguments, salt)
}

// ActionOf is a free data retrieval call binding the contract method 0xa6cf0848.
//
// Solidity: function actionOf(bytes32 kind, bytes arguments, bytes32 salt) pure returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) ActionOf(kind [32]byte, arguments []byte, salt [32]byte) ([32]byte, error) {
	return _Wonredeem.Contract.ActionOf(&_Wonredeem.CallOpts, kind, arguments, salt)
}

// AttestationDigest is a free data retrieval call binding the contract method 0x7e7fc34a.
//
// Solidity: function attestationDigest((bytes32,uint256,address,bytes32,uint64,uint64) att) view returns(bytes32)
func (_Wonredeem *WonredeemCaller) AttestationDigest(opts *bind.CallOpts, att RedeemTypesWitnessAttestation) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "attestationDigest", att)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// AttestationDigest is a free data retrieval call binding the contract method 0x7e7fc34a.
//
// Solidity: function attestationDigest((bytes32,uint256,address,bytes32,uint64,uint64) att) view returns(bytes32)
func (_Wonredeem *WonredeemSession) AttestationDigest(att RedeemTypesWitnessAttestation) ([32]byte, error) {
	return _Wonredeem.Contract.AttestationDigest(&_Wonredeem.CallOpts, att)
}

// AttestationDigest is a free data retrieval call binding the contract method 0x7e7fc34a.
//
// Solidity: function attestationDigest((bytes32,uint256,address,bytes32,uint64,uint64) att) view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) AttestationDigest(att RedeemTypesWitnessAttestation) ([32]byte, error) {
	return _Wonredeem.Contract.AttestationDigest(&_Wonredeem.CallOpts, att)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonredeem *WonredeemCaller) ChainId(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "chainId")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonredeem *WonredeemSession) ChainId() (*big.Int, error) {
	return _Wonredeem.Contract.ChainId(&_Wonredeem.CallOpts)
}

// ChainId is a free data retrieval call binding the contract method 0x9a8a0592.
//
// Solidity: function chainId() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) ChainId() (*big.Int, error) {
	return _Wonredeem.Contract.ChainId(&_Wonredeem.CallOpts)
}

// ChargeDeposit is a free data retrieval call binding the contract method 0x3a966bbe.
//
// Solidity: function chargeDeposit() view returns(address)
func (_Wonredeem *WonredeemCaller) ChargeDeposit(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "chargeDeposit")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// ChargeDeposit is a free data retrieval call binding the contract method 0x3a966bbe.
//
// Solidity: function chargeDeposit() view returns(address)
func (_Wonredeem *WonredeemSession) ChargeDeposit() (common.Address, error) {
	return _Wonredeem.Contract.ChargeDeposit(&_Wonredeem.CallOpts)
}

// ChargeDeposit is a free data retrieval call binding the contract method 0x3a966bbe.
//
// Solidity: function chargeDeposit() view returns(address)
func (_Wonredeem *WonredeemCallerSession) ChargeDeposit() (common.Address, error) {
	return _Wonredeem.Contract.ChargeDeposit(&_Wonredeem.CallOpts)
}

// DailyLimitUsdc is a free data retrieval call binding the contract method 0x3e996c01.
//
// Solidity: function dailyLimitUsdc() view returns(uint256)
func (_Wonredeem *WonredeemCaller) DailyLimitUsdc(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "dailyLimitUsdc")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// DailyLimitUsdc is a free data retrieval call binding the contract method 0x3e996c01.
//
// Solidity: function dailyLimitUsdc() view returns(uint256)
func (_Wonredeem *WonredeemSession) DailyLimitUsdc() (*big.Int, error) {
	return _Wonredeem.Contract.DailyLimitUsdc(&_Wonredeem.CallOpts)
}

// DailyLimitUsdc is a free data retrieval call binding the contract method 0x3e996c01.
//
// Solidity: function dailyLimitUsdc() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) DailyLimitUsdc() (*big.Int, error) {
	return _Wonredeem.Contract.DailyLimitUsdc(&_Wonredeem.CallOpts)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemCaller) DomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "domainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemSession) DomainSeparator() ([32]byte, error) {
	return _Wonredeem.Contract.DomainSeparator(&_Wonredeem.CallOpts)
}

// DomainSeparator is a free data retrieval call binding the contract method 0xf698da25.
//
// Solidity: function domainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) DomainSeparator() ([32]byte, error) {
	return _Wonredeem.Contract.DomainSeparator(&_Wonredeem.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonredeem *WonredeemCaller) EmergencyExitStatus(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "emergencyExitStatus")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonredeem *WonredeemSession) EmergencyExitStatus() (uint8, error) {
	return _Wonredeem.Contract.EmergencyExitStatus(&_Wonredeem.CallOpts)
}

// EmergencyExitStatus is a free data retrieval call binding the contract method 0x0896cdb5.
//
// Solidity: function emergencyExitStatus() view returns(uint8)
func (_Wonredeem *WonredeemCallerSession) EmergencyExitStatus() (uint8, error) {
	return _Wonredeem.Contract.EmergencyExitStatus(&_Wonredeem.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonredeem *WonredeemCaller) ExitProposedAt(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "exitProposedAt")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonredeem *WonredeemSession) ExitProposedAt() (uint64, error) {
	return _Wonredeem.Contract.ExitProposedAt(&_Wonredeem.CallOpts)
}

// ExitProposedAt is a free data retrieval call binding the contract method 0x3dd3512a.
//
// Solidity: function exitProposedAt() view returns(uint64)
func (_Wonredeem *WonredeemCallerSession) ExitProposedAt() (uint64, error) {
	return _Wonredeem.Contract.ExitProposedAt(&_Wonredeem.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonredeem *WonredeemCaller) ExitRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "exitRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonredeem *WonredeemSession) ExitRound() (*big.Int, error) {
	return _Wonredeem.Contract.ExitRound(&_Wonredeem.CallOpts)
}

// ExitRound is a free data retrieval call binding the contract method 0xb58ed2d4.
//
// Solidity: function exitRound() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) ExitRound() (*big.Int, error) {
	return _Wonredeem.Contract.ExitRound(&_Wonredeem.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonredeem *WonredeemCaller) Generation(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "generation")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonredeem *WonredeemSession) Generation() (*big.Int, error) {
	return _Wonredeem.Contract.Generation(&_Wonredeem.CallOpts)
}

// Generation is a free data retrieval call binding the contract method 0x17219522.
//
// Solidity: function generation() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) Generation() (*big.Int, error) {
	return _Wonredeem.Contract.Generation(&_Wonredeem.CallOpts)
}

// Limits is a free data retrieval call binding the contract method 0x860aefcf.
//
// Solidity: function limits() view returns(uint256 perTxMaxUsdc, uint256 accountDailyUsdc, uint256 totalDailyUsdc)
func (_Wonredeem *WonredeemCaller) Limits(opts *bind.CallOpts) (struct {
	PerTxMaxUsdc     *big.Int
	AccountDailyUsdc *big.Int
	TotalDailyUsdc   *big.Int
}, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "limits")

	outstruct := new(struct {
		PerTxMaxUsdc     *big.Int
		AccountDailyUsdc *big.Int
		TotalDailyUsdc   *big.Int
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.PerTxMaxUsdc = *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)
	outstruct.AccountDailyUsdc = *abi.ConvertType(out[1], new(*big.Int)).(**big.Int)
	outstruct.TotalDailyUsdc = *abi.ConvertType(out[2], new(*big.Int)).(**big.Int)

	return *outstruct, err

}

// Limits is a free data retrieval call binding the contract method 0x860aefcf.
//
// Solidity: function limits() view returns(uint256 perTxMaxUsdc, uint256 accountDailyUsdc, uint256 totalDailyUsdc)
func (_Wonredeem *WonredeemSession) Limits() (struct {
	PerTxMaxUsdc     *big.Int
	AccountDailyUsdc *big.Int
	TotalDailyUsdc   *big.Int
}, error) {
	return _Wonredeem.Contract.Limits(&_Wonredeem.CallOpts)
}

// Limits is a free data retrieval call binding the contract method 0x860aefcf.
//
// Solidity: function limits() view returns(uint256 perTxMaxUsdc, uint256 accountDailyUsdc, uint256 totalDailyUsdc)
func (_Wonredeem *WonredeemCallerSession) Limits() (struct {
	PerTxMaxUsdc     *big.Int
	AccountDailyUsdc *big.Int
	TotalDailyUsdc   *big.Int
}, error) {
	return _Wonredeem.Contract.Limits(&_Wonredeem.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonredeem *WonredeemCaller) MaxRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "maxRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonredeem *WonredeemSession) MaxRate() (*big.Int, error) {
	return _Wonredeem.Contract.MaxRate(&_Wonredeem.CallOpts)
}

// MaxRate is a free data retrieval call binding the contract method 0xece1d6e5.
//
// Solidity: function maxRate() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) MaxRate() (*big.Int, error) {
	return _Wonredeem.Contract.MaxRate(&_Wonredeem.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonredeem *WonredeemCaller) MinRate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "minRate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonredeem *WonredeemSession) MinRate() (*big.Int, error) {
	return _Wonredeem.Contract.MinRate(&_Wonredeem.CallOpts)
}

// MinRate is a free data retrieval call binding the contract method 0x0cb60443.
//
// Solidity: function minRate() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) MinRate() (*big.Int, error) {
	return _Wonredeem.Contract.MinRate(&_Wonredeem.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonredeem *WonredeemCaller) PauseRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "pauseRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonredeem *WonredeemSession) PauseRound() (*big.Int, error) {
	return _Wonredeem.Contract.PauseRound(&_Wonredeem.CallOpts)
}

// PauseRound is a free data retrieval call binding the contract method 0x156f58af.
//
// Solidity: function pauseRound() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) PauseRound() (*big.Int, error) {
	return _Wonredeem.Contract.PauseRound(&_Wonredeem.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonredeem *WonredeemCaller) Pauser(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "pauser")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonredeem *WonredeemSession) Pauser() (common.Address, error) {
	return _Wonredeem.Contract.Pauser(&_Wonredeem.CallOpts)
}

// Pauser is a free data retrieval call binding the contract method 0x9fd0506d.
//
// Solidity: function pauser() view returns(address)
func (_Wonredeem *WonredeemCallerSession) Pauser() (common.Address, error) {
	return _Wonredeem.Contract.Pauser(&_Wonredeem.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonredeem *WonredeemCaller) PauserRound(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "pauserRound")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonredeem *WonredeemSession) PauserRound() (*big.Int, error) {
	return _Wonredeem.Contract.PauserRound(&_Wonredeem.CallOpts)
}

// PauserRound is a free data retrieval call binding the contract method 0x27c942ce.
//
// Solidity: function pauserRound() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) PauserRound() (*big.Int, error) {
	return _Wonredeem.Contract.PauserRound(&_Wonredeem.CallOpts)
}

// PerTxMaxUsdc is a free data retrieval call binding the contract method 0x0f7ce2ff.
//
// Solidity: function perTxMaxUsdc() view returns(uint256)
func (_Wonredeem *WonredeemCaller) PerTxMaxUsdc(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "perTxMaxUsdc")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// PerTxMaxUsdc is a free data retrieval call binding the contract method 0x0f7ce2ff.
//
// Solidity: function perTxMaxUsdc() view returns(uint256)
func (_Wonredeem *WonredeemSession) PerTxMaxUsdc() (*big.Int, error) {
	return _Wonredeem.Contract.PerTxMaxUsdc(&_Wonredeem.CallOpts)
}

// PerTxMaxUsdc is a free data retrieval call binding the contract method 0x0f7ce2ff.
//
// Solidity: function perTxMaxUsdc() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) PerTxMaxUsdc() (*big.Int, error) {
	return _Wonredeem.Contract.PerTxMaxUsdc(&_Wonredeem.CallOpts)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonredeem *WonredeemCaller) ProposalRound(opts *bind.CallOpts, kind [32]byte, arguments []byte) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "proposalRound", kind, arguments)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonredeem *WonredeemSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Wonredeem.Contract.ProposalRound(&_Wonredeem.CallOpts, kind, arguments)
}

// ProposalRound is a free data retrieval call binding the contract method 0xca7eda50.
//
// Solidity: function proposalRound(bytes32 kind, bytes arguments) view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) ProposalRound(kind [32]byte, arguments []byte) (*big.Int, error) {
	return _Wonredeem.Contract.ProposalRound(&_Wonredeem.CallOpts, kind, arguments)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonredeem *WonredeemCaller) ProposalStatus(opts *bind.CallOpts, action [32]byte) (uint8, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "proposalStatus", action)

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonredeem *WonredeemSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Wonredeem.Contract.ProposalStatus(&_Wonredeem.CallOpts, action)
}

// ProposalStatus is a free data retrieval call binding the contract method 0x79a1c1f6.
//
// Solidity: function proposalStatus(bytes32 action) view returns(uint8)
func (_Wonredeem *WonredeemCallerSession) ProposalStatus(action [32]byte) (uint8, error) {
	return _Wonredeem.Contract.ProposalStatus(&_Wonredeem.CallOpts, action)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Wonredeem *WonredeemCaller) Proposals(opts *bind.CallOpts, arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "proposals", arg0)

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
func (_Wonredeem *WonredeemSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Wonredeem.Contract.Proposals(&_Wonredeem.CallOpts, arg0)
}

// Proposals is a free data retrieval call binding the contract method 0x32ed5b12.
//
// Solidity: function proposals(bytes32 ) view returns(uint64 proposedAt, uint8 state, uint8 replaces, uint256 round)
func (_Wonredeem *WonredeemCallerSession) Proposals(arg0 [32]byte) (struct {
	ProposedAt uint64
	State      uint8
	Replaces   uint8
	Round      *big.Int
}, error) {
	return _Wonredeem.Contract.Proposals(&_Wonredeem.CallOpts, arg0)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonredeem *WonredeemCaller) Quoter(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "quoter")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonredeem *WonredeemSession) Quoter() (common.Address, error) {
	return _Wonredeem.Contract.Quoter(&_Wonredeem.CallOpts)
}

// Quoter is a free data retrieval call binding the contract method 0xc6bbd5a7.
//
// Solidity: function quoter() view returns(address)
func (_Wonredeem *WonredeemCallerSession) Quoter() (common.Address, error) {
	return _Wonredeem.Contract.Quoter(&_Wonredeem.CallOpts)
}

// RedeemDomainSeparator is a free data retrieval call binding the contract method 0x42a5b464.
//
// Solidity: function redeemDomainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemCaller) RedeemDomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "redeemDomainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// RedeemDomainSeparator is a free data retrieval call binding the contract method 0x42a5b464.
//
// Solidity: function redeemDomainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemSession) RedeemDomainSeparator() ([32]byte, error) {
	return _Wonredeem.Contract.RedeemDomainSeparator(&_Wonredeem.CallOpts)
}

// RedeemDomainSeparator is a free data retrieval call binding the contract method 0x42a5b464.
//
// Solidity: function redeemDomainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) RedeemDomainSeparator() ([32]byte, error) {
	return _Wonredeem.Contract.RedeemDomainSeparator(&_Wonredeem.CallOpts)
}

// RedeemIdOf is a free data retrieval call binding the contract method 0x64aaeac2.
//
// Solidity: function redeemIdOf((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote) view returns(bytes32)
func (_Wonredeem *WonredeemCaller) RedeemIdOf(opts *bind.CallOpts, quote RedeemTypesRedeemOrderQuote) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "redeemIdOf", quote)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// RedeemIdOf is a free data retrieval call binding the contract method 0x64aaeac2.
//
// Solidity: function redeemIdOf((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote) view returns(bytes32)
func (_Wonredeem *WonredeemSession) RedeemIdOf(quote RedeemTypesRedeemOrderQuote) ([32]byte, error) {
	return _Wonredeem.Contract.RedeemIdOf(&_Wonredeem.CallOpts, quote)
}

// RedeemIdOf is a free data retrieval call binding the contract method 0x64aaeac2.
//
// Solidity: function redeemIdOf((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote) view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) RedeemIdOf(quote RedeemTypesRedeemOrderQuote) ([32]byte, error) {
	return _Wonredeem.Contract.RedeemIdOf(&_Wonredeem.CallOpts, quote)
}

// RedeemOf is a free data retrieval call binding the contract method 0x0e056472.
//
// Solidity: function redeemOf(bytes32 redeemId) view returns((bytes32,address,address,uint256,uint256,uint256,uint64,uint64,bytes32))
func (_Wonredeem *WonredeemCaller) RedeemOf(opts *bind.CallOpts, redeemId [32]byte) (WonRedeemRedeemRecord, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "redeemOf", redeemId)

	if err != nil {
		return *new(WonRedeemRedeemRecord), err
	}

	out0 := *abi.ConvertType(out[0], new(WonRedeemRedeemRecord)).(*WonRedeemRedeemRecord)

	return out0, err

}

// RedeemOf is a free data retrieval call binding the contract method 0x0e056472.
//
// Solidity: function redeemOf(bytes32 redeemId) view returns((bytes32,address,address,uint256,uint256,uint256,uint64,uint64,bytes32))
func (_Wonredeem *WonredeemSession) RedeemOf(redeemId [32]byte) (WonRedeemRedeemRecord, error) {
	return _Wonredeem.Contract.RedeemOf(&_Wonredeem.CallOpts, redeemId)
}

// RedeemOf is a free data retrieval call binding the contract method 0x0e056472.
//
// Solidity: function redeemOf(bytes32 redeemId) view returns((bytes32,address,address,uint256,uint256,uint256,uint64,uint64,bytes32))
func (_Wonredeem *WonredeemCallerSession) RedeemOf(redeemId [32]byte) (WonRedeemRedeemRecord, error) {
	return _Wonredeem.Contract.RedeemOf(&_Wonredeem.CallOpts, redeemId)
}

// Redeemed is a free data retrieval call binding the contract method 0x3d8b9e07.
//
// Solidity: function redeemed(bytes32 ) view returns(bool)
func (_Wonredeem *WonredeemCaller) Redeemed(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "redeemed", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// Redeemed is a free data retrieval call binding the contract method 0x3d8b9e07.
//
// Solidity: function redeemed(bytes32 ) view returns(bool)
func (_Wonredeem *WonredeemSession) Redeemed(arg0 [32]byte) (bool, error) {
	return _Wonredeem.Contract.Redeemed(&_Wonredeem.CallOpts, arg0)
}

// Redeemed is a free data retrieval call binding the contract method 0x3d8b9e07.
//
// Solidity: function redeemed(bytes32 ) view returns(bool)
func (_Wonredeem *WonredeemCallerSession) Redeemed(arg0 [32]byte) (bool, error) {
	return _Wonredeem.Contract.Redeemed(&_Wonredeem.CallOpts, arg0)
}

// RedeemsPaused is a free data retrieval call binding the contract method 0x95d97cbd.
//
// Solidity: function redeemsPaused() view returns(bool)
func (_Wonredeem *WonredeemCaller) RedeemsPaused(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "redeemsPaused")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// RedeemsPaused is a free data retrieval call binding the contract method 0x95d97cbd.
//
// Solidity: function redeemsPaused() view returns(bool)
func (_Wonredeem *WonredeemSession) RedeemsPaused() (bool, error) {
	return _Wonredeem.Contract.RedeemsPaused(&_Wonredeem.CallOpts)
}

// RedeemsPaused is a free data retrieval call binding the contract method 0x95d97cbd.
//
// Solidity: function redeemsPaused() view returns(bool)
func (_Wonredeem *WonredeemCallerSession) RedeemsPaused() (bool, error) {
	return _Wonredeem.Contract.RedeemsPaused(&_Wonredeem.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonredeem *WonredeemCaller) Relay(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "relay")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonredeem *WonredeemSession) Relay() (common.Address, error) {
	return _Wonredeem.Contract.Relay(&_Wonredeem.CallOpts)
}

// Relay is a free data retrieval call binding the contract method 0xb59589d1.
//
// Solidity: function relay() view returns(address)
func (_Wonredeem *WonredeemCallerSession) Relay() (common.Address, error) {
	return _Wonredeem.Contract.Relay(&_Wonredeem.CallOpts)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonredeem *WonredeemCaller) SeatAccepted(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "seatAccepted", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonredeem *WonredeemSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Wonredeem.Contract.SeatAccepted(&_Wonredeem.CallOpts, arg0)
}

// SeatAccepted is a free data retrieval call binding the contract method 0x0fa6feda.
//
// Solidity: function seatAccepted(bytes32 ) view returns(bool)
func (_Wonredeem *WonredeemCallerSession) SeatAccepted(arg0 [32]byte) (bool, error) {
	return _Wonredeem.Contract.SeatAccepted(&_Wonredeem.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonredeem *WonredeemCaller) Signers(opts *bind.CallOpts, arg0 *big.Int) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "signers", arg0)

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonredeem *WonredeemSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Wonredeem.Contract.Signers(&_Wonredeem.CallOpts, arg0)
}

// Signers is a free data retrieval call binding the contract method 0x2079fb9a.
//
// Solidity: function signers(uint256 ) view returns(address)
func (_Wonredeem *WonredeemCallerSession) Signers(arg0 *big.Int) (common.Address, error) {
	return _Wonredeem.Contract.Signers(&_Wonredeem.CallOpts, arg0)
}

// SourceChainId is a free data retrieval call binding the contract method 0x1544298e.
//
// Solidity: function sourceChainId() view returns(uint256)
func (_Wonredeem *WonredeemCaller) SourceChainId(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "sourceChainId")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// SourceChainId is a free data retrieval call binding the contract method 0x1544298e.
//
// Solidity: function sourceChainId() view returns(uint256)
func (_Wonredeem *WonredeemSession) SourceChainId() (*big.Int, error) {
	return _Wonredeem.Contract.SourceChainId(&_Wonredeem.CallOpts)
}

// SourceChainId is a free data retrieval call binding the contract method 0x1544298e.
//
// Solidity: function sourceChainId() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) SourceChainId() (*big.Int, error) {
	return _Wonredeem.Contract.SourceChainId(&_Wonredeem.CallOpts)
}

// SourceDomainSeparator is a free data retrieval call binding the contract method 0x5ad87a22.
//
// Solidity: function sourceDomainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemCaller) SourceDomainSeparator(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "sourceDomainSeparator")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// SourceDomainSeparator is a free data retrieval call binding the contract method 0x5ad87a22.
//
// Solidity: function sourceDomainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemSession) SourceDomainSeparator() ([32]byte, error) {
	return _Wonredeem.Contract.SourceDomainSeparator(&_Wonredeem.CallOpts)
}

// SourceDomainSeparator is a free data retrieval call binding the contract method 0x5ad87a22.
//
// Solidity: function sourceDomainSeparator() view returns(bytes32)
func (_Wonredeem *WonredeemCallerSession) SourceDomainSeparator() ([32]byte, error) {
	return _Wonredeem.Contract.SourceDomainSeparator(&_Wonredeem.CallOpts)
}

// SourceVault is a free data retrieval call binding the contract method 0xce970630.
//
// Solidity: function sourceVault() view returns(address)
func (_Wonredeem *WonredeemCaller) SourceVault(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "sourceVault")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// SourceVault is a free data retrieval call binding the contract method 0xce970630.
//
// Solidity: function sourceVault() view returns(address)
func (_Wonredeem *WonredeemSession) SourceVault() (common.Address, error) {
	return _Wonredeem.Contract.SourceVault(&_Wonredeem.CallOpts)
}

// SourceVault is a free data retrieval call binding the contract method 0xce970630.
//
// Solidity: function sourceVault() view returns(address)
func (_Wonredeem *WonredeemCallerSession) SourceVault() (common.Address, error) {
	return _Wonredeem.Contract.SourceVault(&_Wonredeem.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonredeem *WonredeemCaller) Treasury(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "treasury")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonredeem *WonredeemSession) Treasury() (common.Address, error) {
	return _Wonredeem.Contract.Treasury(&_Wonredeem.CallOpts)
}

// Treasury is a free data retrieval call binding the contract method 0x61d027b3.
//
// Solidity: function treasury() view returns(address)
func (_Wonredeem *WonredeemCallerSession) Treasury() (common.Address, error) {
	return _Wonredeem.Contract.Treasury(&_Wonredeem.CallOpts)
}

// UsedByBeneficiary is a free data retrieval call binding the contract method 0xc88abe7b.
//
// Solidity: function usedByBeneficiary(address beneficiary) view returns(uint256)
func (_Wonredeem *WonredeemCaller) UsedByBeneficiary(opts *bind.CallOpts, beneficiary common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "usedByBeneficiary", beneficiary)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedByBeneficiary is a free data retrieval call binding the contract method 0xc88abe7b.
//
// Solidity: function usedByBeneficiary(address beneficiary) view returns(uint256)
func (_Wonredeem *WonredeemSession) UsedByBeneficiary(beneficiary common.Address) (*big.Int, error) {
	return _Wonredeem.Contract.UsedByBeneficiary(&_Wonredeem.CallOpts, beneficiary)
}

// UsedByBeneficiary is a free data retrieval call binding the contract method 0xc88abe7b.
//
// Solidity: function usedByBeneficiary(address beneficiary) view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) UsedByBeneficiary(beneficiary common.Address) (*big.Int, error) {
	return _Wonredeem.Contract.UsedByBeneficiary(&_Wonredeem.CallOpts, beneficiary)
}

// UsedByBoard is a free data retrieval call binding the contract method 0xfa7328dc.
//
// Solidity: function usedByBoard(address board) view returns(uint256)
func (_Wonredeem *WonredeemCaller) UsedByBoard(opts *bind.CallOpts, board common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "usedByBoard", board)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedByBoard is a free data retrieval call binding the contract method 0xfa7328dc.
//
// Solidity: function usedByBoard(address board) view returns(uint256)
func (_Wonredeem *WonredeemSession) UsedByBoard(board common.Address) (*big.Int, error) {
	return _Wonredeem.Contract.UsedByBoard(&_Wonredeem.CallOpts, board)
}

// UsedByBoard is a free data retrieval call binding the contract method 0xfa7328dc.
//
// Solidity: function usedByBoard(address board) view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) UsedByBoard(board common.Address) (*big.Int, error) {
	return _Wonredeem.Contract.UsedByBoard(&_Wonredeem.CallOpts, board)
}

// UsedTotal is a free data retrieval call binding the contract method 0x25294095.
//
// Solidity: function usedTotal() view returns(uint256)
func (_Wonredeem *WonredeemCaller) UsedTotal(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "usedTotal")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsedTotal is a free data retrieval call binding the contract method 0x25294095.
//
// Solidity: function usedTotal() view returns(uint256)
func (_Wonredeem *WonredeemSession) UsedTotal() (*big.Int, error) {
	return _Wonredeem.Contract.UsedTotal(&_Wonredeem.CallOpts)
}

// UsedTotal is a free data retrieval call binding the contract method 0x25294095.
//
// Solidity: function usedTotal() view returns(uint256)
func (_Wonredeem *WonredeemCallerSession) UsedTotal() (*big.Int, error) {
	return _Wonredeem.Contract.UsedTotal(&_Wonredeem.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonredeem *WonredeemCaller) Witness(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Wonredeem.contract.Call(opts, &out, "witness")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonredeem *WonredeemSession) Witness() (common.Address, error) {
	return _Wonredeem.Contract.Witness(&_Wonredeem.CallOpts)
}

// Witness is a free data retrieval call binding the contract method 0x39046e8b.
//
// Solidity: function witness() view returns(address)
func (_Wonredeem *WonredeemCallerSession) Witness() (common.Address, error) {
	return _Wonredeem.Contract.Witness(&_Wonredeem.CallOpts)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemTransactor) AcceptSeat(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "acceptSeat", index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.AcceptSeat(&_Wonredeem.TransactOpts, index, to, salt, until, signature)
}

// AcceptSeat is a paid mutator transaction binding the contract method 0x7a7464f6.
//
// Solidity: function acceptSeat(uint8 index, address to, bytes32 salt, uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemTransactorSession) AcceptSeat(index uint8, to common.Address, salt [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.AcceptSeat(&_Wonredeem.TransactOpts, index, to, salt, until, signature)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactor) CancelEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "cancelEmergencyExit", until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.CancelEmergencyExit(&_Wonredeem.TransactOpts, until, signatures)
}

// CancelEmergencyExit is a paid mutator transaction binding the contract method 0xf82367ae.
//
// Solidity: function cancelEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactorSession) CancelEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.CancelEmergencyExit(&_Wonredeem.TransactOpts, until, signatures)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemTransactor) CancelProposal(opts *bind.TransactOpts, action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "cancelProposal", action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.CancelProposal(&_Wonredeem.TransactOpts, action, until, signature)
}

// CancelProposal is a paid mutator transaction binding the contract method 0x81b36d34.
//
// Solidity: function cancelProposal(bytes32 action, uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemTransactorSession) CancelProposal(action [32]byte, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.CancelProposal(&_Wonredeem.TransactOpts, action, until, signature)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonredeem *WonredeemTransactor) DisableKey(opts *bind.TransactOpts, which uint8) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "disableKey", which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonredeem *WonredeemSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Wonredeem.Contract.DisableKey(&_Wonredeem.TransactOpts, which)
}

// DisableKey is a paid mutator transaction binding the contract method 0x65802adc.
//
// Solidity: function disableKey(uint8 which) returns()
func (_Wonredeem *WonredeemTransactorSession) DisableKey(which uint8) (*types.Transaction, error) {
	return _Wonredeem.Contract.DisableKey(&_Wonredeem.TransactOpts, which)
}

// LowerLimits is a paid mutator transaction binding the contract method 0xd13209ec.
//
// Solidity: function lowerLimits((uint256,uint256,uint256) next) returns()
func (_Wonredeem *WonredeemTransactor) LowerLimits(opts *bind.TransactOpts, next WonRedeemLimits) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "lowerLimits", next)
}

// LowerLimits is a paid mutator transaction binding the contract method 0xd13209ec.
//
// Solidity: function lowerLimits((uint256,uint256,uint256) next) returns()
func (_Wonredeem *WonredeemSession) LowerLimits(next WonRedeemLimits) (*types.Transaction, error) {
	return _Wonredeem.Contract.LowerLimits(&_Wonredeem.TransactOpts, next)
}

// LowerLimits is a paid mutator transaction binding the contract method 0xd13209ec.
//
// Solidity: function lowerLimits((uint256,uint256,uint256) next) returns()
func (_Wonredeem *WonredeemTransactorSession) LowerLimits(next WonRedeemLimits) (*types.Transaction, error) {
	return _Wonredeem.Contract.LowerLimits(&_Wonredeem.TransactOpts, next)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonredeem *WonredeemTransactor) NarrowRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "narrowRates", minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonredeem *WonredeemSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonredeem.Contract.NarrowRates(&_Wonredeem.TransactOpts, minRate_, maxRate_)
}

// NarrowRates is a paid mutator transaction binding the contract method 0xcec82d1e.
//
// Solidity: function narrowRates(uint256 minRate_, uint256 maxRate_) returns()
func (_Wonredeem *WonredeemTransactorSession) NarrowRates(minRate_ *big.Int, maxRate_ *big.Int) (*types.Transaction, error) {
	return _Wonredeem.Contract.NarrowRates(&_Wonredeem.TransactOpts, minRate_, maxRate_)
}

// PauseRedeems is a paid mutator transaction binding the contract method 0x36666810.
//
// Solidity: function pauseRedeems() returns()
func (_Wonredeem *WonredeemTransactor) PauseRedeems(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "pauseRedeems")
}

// PauseRedeems is a paid mutator transaction binding the contract method 0x36666810.
//
// Solidity: function pauseRedeems() returns()
func (_Wonredeem *WonredeemSession) PauseRedeems() (*types.Transaction, error) {
	return _Wonredeem.Contract.PauseRedeems(&_Wonredeem.TransactOpts)
}

// PauseRedeems is a paid mutator transaction binding the contract method 0x36666810.
//
// Solidity: function pauseRedeems() returns()
func (_Wonredeem *WonredeemTransactorSession) PauseRedeems() (*types.Transaction, error) {
	return _Wonredeem.Contract.PauseRedeems(&_Wonredeem.TransactOpts)
}

// PauseRedeemsBySigners is a paid mutator transaction binding the contract method 0x2561ba6d.
//
// Solidity: function pauseRedeemsBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactor) PauseRedeemsBySigners(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "pauseRedeemsBySigners", until, signatures)
}

// PauseRedeemsBySigners is a paid mutator transaction binding the contract method 0x2561ba6d.
//
// Solidity: function pauseRedeemsBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemSession) PauseRedeemsBySigners(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.PauseRedeemsBySigners(&_Wonredeem.TransactOpts, until, signatures)
}

// PauseRedeemsBySigners is a paid mutator transaction binding the contract method 0x2561ba6d.
//
// Solidity: function pauseRedeemsBySigners(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactorSession) PauseRedeemsBySigners(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.PauseRedeemsBySigners(&_Wonredeem.TransactOpts, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonredeem *WonredeemTransactor) Propose(opts *bind.TransactOpts, kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "propose", kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonredeem *WonredeemSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.Propose(&_Wonredeem.TransactOpts, kind, arguments, salt, until, signatures)
}

// Propose is a paid mutator transaction binding the contract method 0x821f41f4.
//
// Solidity: function propose(bytes32 kind, bytes arguments, bytes32 salt, uint256 until, bytes[2] signatures) returns(bytes32 action)
func (_Wonredeem *WonredeemTransactorSession) Propose(kind [32]byte, arguments []byte, salt [32]byte, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.Propose(&_Wonredeem.TransactOpts, kind, arguments, salt, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactor) ProposeEmergencyExit(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "proposeEmergencyExit", until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.ProposeEmergencyExit(&_Wonredeem.TransactOpts, until, signatures)
}

// ProposeEmergencyExit is a paid mutator transaction binding the contract method 0xbeff639c.
//
// Solidity: function proposeEmergencyExit(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactorSession) ProposeEmergencyExit(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.ProposeEmergencyExit(&_Wonredeem.TransactOpts, until, signatures)
}

// RaiseLimits is a paid mutator transaction binding the contract method 0x3886e694.
//
// Solidity: function raiseLimits((uint256,uint256,uint256) next, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactor) RaiseLimits(opts *bind.TransactOpts, next WonRedeemLimits, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "raiseLimits", next, salt)
}

// RaiseLimits is a paid mutator transaction binding the contract method 0x3886e694.
//
// Solidity: function raiseLimits((uint256,uint256,uint256) next, bytes32 salt) returns()
func (_Wonredeem *WonredeemSession) RaiseLimits(next WonRedeemLimits, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.RaiseLimits(&_Wonredeem.TransactOpts, next, salt)
}

// RaiseLimits is a paid mutator transaction binding the contract method 0x3886e694.
//
// Solidity: function raiseLimits((uint256,uint256,uint256) next, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactorSession) RaiseLimits(next WonRedeemLimits, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.RaiseLimits(&_Wonredeem.TransactOpts, next, salt)
}

// Redeem is a paid mutator transaction binding the contract method 0xfafbda76.
//
// Solidity: function redeem((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, (bytes32,uint256,address,bytes32,uint64,uint64) att, bytes witnessSig) returns(bytes32 redeemId)
func (_Wonredeem *WonredeemTransactor) Redeem(opts *bind.TransactOpts, quote RedeemTypesRedeemOrderQuote, quoterSig []byte, att RedeemTypesWitnessAttestation, witnessSig []byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "redeem", quote, quoterSig, att, witnessSig)
}

// Redeem is a paid mutator transaction binding the contract method 0xfafbda76.
//
// Solidity: function redeem((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, (bytes32,uint256,address,bytes32,uint64,uint64) att, bytes witnessSig) returns(bytes32 redeemId)
func (_Wonredeem *WonredeemSession) Redeem(quote RedeemTypesRedeemOrderQuote, quoterSig []byte, att RedeemTypesWitnessAttestation, witnessSig []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.Redeem(&_Wonredeem.TransactOpts, quote, quoterSig, att, witnessSig)
}

// Redeem is a paid mutator transaction binding the contract method 0xfafbda76.
//
// Solidity: function redeem((bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, (bytes32,uint256,address,bytes32,uint64,uint64) att, bytes witnessSig) returns(bytes32 redeemId)
func (_Wonredeem *WonredeemTransactorSession) Redeem(quote RedeemTypesRedeemOrderQuote, quoterSig []byte, att RedeemTypesWitnessAttestation, witnessSig []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.Redeem(&_Wonredeem.TransactOpts, quote, quoterSig, att, witnessSig)
}

// RedeemFromMultipleDeposits is a paid mutator transaction binding the contract method 0xfc4b9324.
//
// Solidity: function redeemFromMultipleDeposits(bytes32[] depositIds, uint256[] amounts, (bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, (bytes32,uint256,address,bytes32,uint64,uint64) att, bytes witnessSig) returns(bytes32 redeemId)
func (_Wonredeem *WonredeemTransactor) RedeemFromMultipleDeposits(opts *bind.TransactOpts, depositIds [][32]byte, amounts []*big.Int, quote RedeemTypesRedeemOrderQuote, quoterSig []byte, att RedeemTypesWitnessAttestation, witnessSig []byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "redeemFromMultipleDeposits", depositIds, amounts, quote, quoterSig, att, witnessSig)
}

// RedeemFromMultipleDeposits is a paid mutator transaction binding the contract method 0xfc4b9324.
//
// Solidity: function redeemFromMultipleDeposits(bytes32[] depositIds, uint256[] amounts, (bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, (bytes32,uint256,address,bytes32,uint64,uint64) att, bytes witnessSig) returns(bytes32 redeemId)
func (_Wonredeem *WonredeemSession) RedeemFromMultipleDeposits(depositIds [][32]byte, amounts []*big.Int, quote RedeemTypesRedeemOrderQuote, quoterSig []byte, att RedeemTypesWitnessAttestation, witnessSig []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.RedeemFromMultipleDeposits(&_Wonredeem.TransactOpts, depositIds, amounts, quote, quoterSig, att, witnessSig)
}

// RedeemFromMultipleDeposits is a paid mutator transaction binding the contract method 0xfc4b9324.
//
// Solidity: function redeemFromMultipleDeposits(bytes32[] depositIds, uint256[] amounts, (bytes32,address,address,uint256,uint256,uint256,uint64,bytes32) quote, bytes quoterSig, (bytes32,uint256,address,bytes32,uint64,uint64) att, bytes witnessSig) returns(bytes32 redeemId)
func (_Wonredeem *WonredeemTransactorSession) RedeemFromMultipleDeposits(depositIds [][32]byte, amounts []*big.Int, quote RedeemTypesRedeemOrderQuote, quoterSig []byte, att RedeemTypesWitnessAttestation, witnessSig []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.RedeemFromMultipleDeposits(&_Wonredeem.TransactOpts, depositIds, amounts, quote, quoterSig, att, witnessSig)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactor) SetKey(opts *bind.TransactOpts, which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "setKey", which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonredeem *WonredeemSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.SetKey(&_Wonredeem.TransactOpts, which, to, salt)
}

// SetKey is a paid mutator transaction binding the contract method 0x319747d9.
//
// Solidity: function setKey(uint8 which, address to, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactorSession) SetKey(which uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.SetKey(&_Wonredeem.TransactOpts, which, to, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactor) SetRates(opts *bind.TransactOpts, minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "setRates", minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonredeem *WonredeemSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.SetRates(&_Wonredeem.TransactOpts, minRate_, maxRate_, salt)
}

// SetRates is a paid mutator transaction binding the contract method 0xfabe5066.
//
// Solidity: function setRates(uint256 minRate_, uint256 maxRate_, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactorSession) SetRates(minRate_ *big.Int, maxRate_ *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.SetRates(&_Wonredeem.TransactOpts, minRate_, maxRate_, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactor) SetSigner(opts *bind.TransactOpts, index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "setSigner", index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonredeem *WonredeemSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.SetSigner(&_Wonredeem.TransactOpts, index, to, salt)
}

// SetSigner is a paid mutator transaction binding the contract method 0xddfa61d0.
//
// Solidity: function setSigner(uint8 index, address to, bytes32 salt) returns()
func (_Wonredeem *WonredeemTransactorSession) SetSigner(index uint8, to common.Address, salt [32]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.SetSigner(&_Wonredeem.TransactOpts, index, to, salt)
}

// UnpauseRedeems is a paid mutator transaction binding the contract method 0x1fe82005.
//
// Solidity: function unpauseRedeems(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactor) UnpauseRedeems(opts *bind.TransactOpts, until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "unpauseRedeems", until, signatures)
}

// UnpauseRedeems is a paid mutator transaction binding the contract method 0x1fe82005.
//
// Solidity: function unpauseRedeems(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemSession) UnpauseRedeems(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.UnpauseRedeems(&_Wonredeem.TransactOpts, until, signatures)
}

// UnpauseRedeems is a paid mutator transaction binding the contract method 0x1fe82005.
//
// Solidity: function unpauseRedeems(uint256 until, bytes[2] signatures) returns()
func (_Wonredeem *WonredeemTransactorSession) UnpauseRedeems(until *big.Int, signatures [2][]byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.UnpauseRedeems(&_Wonredeem.TransactOpts, until, signatures)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemTransactor) VoidPauserReplacements(opts *bind.TransactOpts, until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.contract.Transact(opts, "voidPauserReplacements", until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.VoidPauserReplacements(&_Wonredeem.TransactOpts, until, signature)
}

// VoidPauserReplacements is a paid mutator transaction binding the contract method 0x117b57f1.
//
// Solidity: function voidPauserReplacements(uint256 until, bytes signature) returns()
func (_Wonredeem *WonredeemTransactorSession) VoidPauserReplacements(until *big.Int, signature []byte) (*types.Transaction, error) {
	return _Wonredeem.Contract.VoidPauserReplacements(&_Wonredeem.TransactOpts, until, signature)
}

// WonredeemChangeAppliedIterator is returned from FilterChangeApplied and is used to iterate over the raw logs and unpacked data for ChangeApplied events raised by the Wonredeem contract.
type WonredeemChangeAppliedIterator struct {
	Event *WonredeemChangeApplied // Event containing the contract specifics and raw log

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
func (it *WonredeemChangeAppliedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemChangeApplied)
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
		it.Event = new(WonredeemChangeApplied)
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
func (it *WonredeemChangeAppliedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemChangeAppliedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemChangeApplied represents a ChangeApplied event raised by the Wonredeem contract.
type WonredeemChangeApplied struct {
	Action [32]byte
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeApplied is a free log retrieval operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Wonredeem *WonredeemFilterer) FilterChangeApplied(opts *bind.FilterOpts, action [][32]byte) (*WonredeemChangeAppliedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemChangeAppliedIterator{contract: _Wonredeem.contract, event: "ChangeApplied", logs: logs, sub: sub}, nil
}

// WatchChangeApplied is a free log subscription operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed action)
func (_Wonredeem *WonredeemFilterer) WatchChangeApplied(opts *bind.WatchOpts, sink chan<- *WonredeemChangeApplied, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "ChangeApplied", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemChangeApplied)
				if err := _Wonredeem.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseChangeApplied(log types.Log) (*WonredeemChangeApplied, error) {
	event := new(WonredeemChangeApplied)
	if err := _Wonredeem.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemChangeCancelledIterator is returned from FilterChangeCancelled and is used to iterate over the raw logs and unpacked data for ChangeCancelled events raised by the Wonredeem contract.
type WonredeemChangeCancelledIterator struct {
	Event *WonredeemChangeCancelled // Event containing the contract specifics and raw log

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
func (it *WonredeemChangeCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemChangeCancelled)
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
		it.Event = new(WonredeemChangeCancelled)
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
func (it *WonredeemChangeCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemChangeCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemChangeCancelled represents a ChangeCancelled event raised by the Wonredeem contract.
type WonredeemChangeCancelled struct {
	Action [32]byte
	By     uint8
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterChangeCancelled is a free log retrieval operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Wonredeem *WonredeemFilterer) FilterChangeCancelled(opts *bind.FilterOpts, action [][32]byte) (*WonredeemChangeCancelledIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemChangeCancelledIterator{contract: _Wonredeem.contract, event: "ChangeCancelled", logs: logs, sub: sub}, nil
}

// WatchChangeCancelled is a free log subscription operation binding the contract event 0x6db3dd906262c40690c75084c96ebeeebe269abecfe49bcd97722c2ac66e4cf0.
//
// Solidity: event ChangeCancelled(bytes32 indexed action, uint8 by)
func (_Wonredeem *WonredeemFilterer) WatchChangeCancelled(opts *bind.WatchOpts, sink chan<- *WonredeemChangeCancelled, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "ChangeCancelled", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemChangeCancelled)
				if err := _Wonredeem.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseChangeCancelled(log types.Log) (*WonredeemChangeCancelled, error) {
	event := new(WonredeemChangeCancelled)
	if err := _Wonredeem.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemChangeProposedIterator is returned from FilterChangeProposed and is used to iterate over the raw logs and unpacked data for ChangeProposed events raised by the Wonredeem contract.
type WonredeemChangeProposedIterator struct {
	Event *WonredeemChangeProposed // Event containing the contract specifics and raw log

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
func (it *WonredeemChangeProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemChangeProposed)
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
		it.Event = new(WonredeemChangeProposed)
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
func (it *WonredeemChangeProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemChangeProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemChangeProposed represents a ChangeProposed event raised by the Wonredeem contract.
type WonredeemChangeProposed struct {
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
func (_Wonredeem *WonredeemFilterer) FilterChangeProposed(opts *bind.FilterOpts, action [][32]byte, kind [][32]byte) (*WonredeemChangeProposedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemChangeProposedIterator{contract: _Wonredeem.contract, event: "ChangeProposed", logs: logs, sub: sub}, nil
}

// WatchChangeProposed is a free log subscription operation binding the contract event 0xc4bd86b935a32e76c0ad31585e16e47a0fecccd70846cfde7e3ca01da785dbe8.
//
// Solidity: event ChangeProposed(bytes32 indexed action, bytes32 indexed kind, bytes arguments, bytes32 salt, uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonredeem *WonredeemFilterer) WatchChangeProposed(opts *bind.WatchOpts, sink chan<- *WonredeemChangeProposed, action [][32]byte, kind [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "ChangeProposed", actionRule, kindRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemChangeProposed)
				if err := _Wonredeem.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseChangeProposed(log types.Log) (*WonredeemChangeProposed, error) {
	event := new(WonredeemChangeProposed)
	if err := _Wonredeem.contract.UnpackLog(event, "ChangeProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemEmergencyExitCancelledIterator is returned from FilterEmergencyExitCancelled and is used to iterate over the raw logs and unpacked data for EmergencyExitCancelled events raised by the Wonredeem contract.
type WonredeemEmergencyExitCancelledIterator struct {
	Event *WonredeemEmergencyExitCancelled // Event containing the contract specifics and raw log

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
func (it *WonredeemEmergencyExitCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemEmergencyExitCancelled)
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
		it.Event = new(WonredeemEmergencyExitCancelled)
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
func (it *WonredeemEmergencyExitCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemEmergencyExitCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemEmergencyExitCancelled represents a EmergencyExitCancelled event raised by the Wonredeem contract.
type WonredeemEmergencyExitCancelled struct {
	Round *big.Int
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitCancelled is a free log retrieval operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Wonredeem *WonredeemFilterer) FilterEmergencyExitCancelled(opts *bind.FilterOpts) (*WonredeemEmergencyExitCancelledIterator, error) {

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return &WonredeemEmergencyExitCancelledIterator{contract: _Wonredeem.contract, event: "EmergencyExitCancelled", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitCancelled is a free log subscription operation binding the contract event 0xab4c6914bd246bff3df398918dcc99dcf33f25e00fc54e0e89d0436e90c1329d.
//
// Solidity: event EmergencyExitCancelled(uint256 round)
func (_Wonredeem *WonredeemFilterer) WatchEmergencyExitCancelled(opts *bind.WatchOpts, sink chan<- *WonredeemEmergencyExitCancelled) (event.Subscription, error) {

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "EmergencyExitCancelled")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemEmergencyExitCancelled)
				if err := _Wonredeem.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseEmergencyExitCancelled(log types.Log) (*WonredeemEmergencyExitCancelled, error) {
	event := new(WonredeemEmergencyExitCancelled)
	if err := _Wonredeem.contract.UnpackLog(event, "EmergencyExitCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemEmergencyExitProposedIterator is returned from FilterEmergencyExitProposed and is used to iterate over the raw logs and unpacked data for EmergencyExitProposed events raised by the Wonredeem contract.
type WonredeemEmergencyExitProposedIterator struct {
	Event *WonredeemEmergencyExitProposed // Event containing the contract specifics and raw log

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
func (it *WonredeemEmergencyExitProposedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemEmergencyExitProposed)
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
		it.Event = new(WonredeemEmergencyExitProposed)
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
func (it *WonredeemEmergencyExitProposedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemEmergencyExitProposedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemEmergencyExitProposed represents a EmergencyExitProposed event raised by the Wonredeem contract.
type WonredeemEmergencyExitProposed struct {
	Round    *big.Int
	ReadyAt  uint64
	LapsesAt uint64
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitProposed is a free log retrieval operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonredeem *WonredeemFilterer) FilterEmergencyExitProposed(opts *bind.FilterOpts) (*WonredeemEmergencyExitProposedIterator, error) {

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return &WonredeemEmergencyExitProposedIterator{contract: _Wonredeem.contract, event: "EmergencyExitProposed", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitProposed is a free log subscription operation binding the contract event 0x91587c73d04a623a54391d37dacdfe957bdd64d7a76d845abb4dd1cd5cb4c3ab.
//
// Solidity: event EmergencyExitProposed(uint256 round, uint64 readyAt, uint64 lapsesAt)
func (_Wonredeem *WonredeemFilterer) WatchEmergencyExitProposed(opts *bind.WatchOpts, sink chan<- *WonredeemEmergencyExitProposed) (event.Subscription, error) {

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "EmergencyExitProposed")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemEmergencyExitProposed)
				if err := _Wonredeem.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseEmergencyExitProposed(log types.Log) (*WonredeemEmergencyExitProposed, error) {
	event := new(WonredeemEmergencyExitProposed)
	if err := _Wonredeem.contract.UnpackLog(event, "EmergencyExitProposed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemEmergencyExitTakenIterator is returned from FilterEmergencyExitTaken and is used to iterate over the raw logs and unpacked data for EmergencyExitTaken events raised by the Wonredeem contract.
type WonredeemEmergencyExitTakenIterator struct {
	Event *WonredeemEmergencyExitTaken // Event containing the contract specifics and raw log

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
func (it *WonredeemEmergencyExitTakenIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemEmergencyExitTaken)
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
		it.Event = new(WonredeemEmergencyExitTaken)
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
func (it *WonredeemEmergencyExitTakenIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemEmergencyExitTakenIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemEmergencyExitTaken represents a EmergencyExitTaken event raised by the Wonredeem contract.
type WonredeemEmergencyExitTaken struct {
	Id       [32]byte
	Treasury common.Address
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterEmergencyExitTaken is a free log retrieval operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Wonredeem *WonredeemFilterer) FilterEmergencyExitTaken(opts *bind.FilterOpts, id [][32]byte, treasury []common.Address) (*WonredeemEmergencyExitTakenIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemEmergencyExitTakenIterator{contract: _Wonredeem.contract, event: "EmergencyExitTaken", logs: logs, sub: sub}, nil
}

// WatchEmergencyExitTaken is a free log subscription operation binding the contract event 0xedb702befcc8d0e0adfe624431dd23164864917185af2842187f472aaef08a31.
//
// Solidity: event EmergencyExitTaken(bytes32 indexed id, address indexed treasury, uint256 amount)
func (_Wonredeem *WonredeemFilterer) WatchEmergencyExitTaken(opts *bind.WatchOpts, sink chan<- *WonredeemEmergencyExitTaken, id [][32]byte, treasury []common.Address) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var treasuryRule []interface{}
	for _, treasuryItem := range treasury {
		treasuryRule = append(treasuryRule, treasuryItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "EmergencyExitTaken", idRule, treasuryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemEmergencyExitTaken)
				if err := _Wonredeem.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseEmergencyExitTaken(log types.Log) (*WonredeemEmergencyExitTaken, error) {
	event := new(WonredeemEmergencyExitTaken)
	if err := _Wonredeem.contract.UnpackLog(event, "EmergencyExitTaken", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemKeyChangedIterator is returned from FilterKeyChanged and is used to iterate over the raw logs and unpacked data for KeyChanged events raised by the Wonredeem contract.
type WonredeemKeyChangedIterator struct {
	Event *WonredeemKeyChanged // Event containing the contract specifics and raw log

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
func (it *WonredeemKeyChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemKeyChanged)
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
		it.Event = new(WonredeemKeyChanged)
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
func (it *WonredeemKeyChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemKeyChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemKeyChanged represents a KeyChanged event raised by the Wonredeem contract.
type WonredeemKeyChanged struct {
	Which   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterKeyChanged is a free log retrieval operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Wonredeem *WonredeemFilterer) FilterKeyChanged(opts *bind.FilterOpts, which []uint8) (*WonredeemKeyChangedIterator, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemKeyChangedIterator{contract: _Wonredeem.contract, event: "KeyChanged", logs: logs, sub: sub}, nil
}

// WatchKeyChanged is a free log subscription operation binding the contract event 0xa7e2f00711a69b11339f8fb663fc24426567c49919b7d99eaaea4837f8ee3eac.
//
// Solidity: event KeyChanged(uint8 indexed which, address account)
func (_Wonredeem *WonredeemFilterer) WatchKeyChanged(opts *bind.WatchOpts, sink chan<- *WonredeemKeyChanged, which []uint8) (event.Subscription, error) {

	var whichRule []interface{}
	for _, whichItem := range which {
		whichRule = append(whichRule, whichItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "KeyChanged", whichRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemKeyChanged)
				if err := _Wonredeem.contract.UnpackLog(event, "KeyChanged", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseKeyChanged(log types.Log) (*WonredeemKeyChanged, error) {
	event := new(WonredeemKeyChanged)
	if err := _Wonredeem.contract.UnpackLog(event, "KeyChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemLimitsChangedIterator is returned from FilterLimitsChanged and is used to iterate over the raw logs and unpacked data for LimitsChanged events raised by the Wonredeem contract.
type WonredeemLimitsChangedIterator struct {
	Event *WonredeemLimitsChanged // Event containing the contract specifics and raw log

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
func (it *WonredeemLimitsChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemLimitsChanged)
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
		it.Event = new(WonredeemLimitsChanged)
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
func (it *WonredeemLimitsChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemLimitsChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemLimitsChanged represents a LimitsChanged event raised by the Wonredeem contract.
type WonredeemLimitsChanged struct {
	Limits WonRedeemLimits
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterLimitsChanged is a free log retrieval operation binding the contract event 0x013e986c804b85a076d383794cf288ddb4cb622d8c4a2bae1d760ee06a66beb6.
//
// Solidity: event LimitsChanged((uint256,uint256,uint256) limits)
func (_Wonredeem *WonredeemFilterer) FilterLimitsChanged(opts *bind.FilterOpts) (*WonredeemLimitsChangedIterator, error) {

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "LimitsChanged")
	if err != nil {
		return nil, err
	}
	return &WonredeemLimitsChangedIterator{contract: _Wonredeem.contract, event: "LimitsChanged", logs: logs, sub: sub}, nil
}

// WatchLimitsChanged is a free log subscription operation binding the contract event 0x013e986c804b85a076d383794cf288ddb4cb622d8c4a2bae1d760ee06a66beb6.
//
// Solidity: event LimitsChanged((uint256,uint256,uint256) limits)
func (_Wonredeem *WonredeemFilterer) WatchLimitsChanged(opts *bind.WatchOpts, sink chan<- *WonredeemLimitsChanged) (event.Subscription, error) {

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "LimitsChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemLimitsChanged)
				if err := _Wonredeem.contract.UnpackLog(event, "LimitsChanged", log); err != nil {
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

// ParseLimitsChanged is a log parse operation binding the contract event 0x013e986c804b85a076d383794cf288ddb4cb622d8c4a2bae1d760ee06a66beb6.
//
// Solidity: event LimitsChanged((uint256,uint256,uint256) limits)
func (_Wonredeem *WonredeemFilterer) ParseLimitsChanged(log types.Log) (*WonredeemLimitsChanged, error) {
	event := new(WonredeemLimitsChanged)
	if err := _Wonredeem.contract.UnpackLog(event, "LimitsChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemPauserReplacementsVoidedIterator is returned from FilterPauserReplacementsVoided and is used to iterate over the raw logs and unpacked data for PauserReplacementsVoided events raised by the Wonredeem contract.
type WonredeemPauserReplacementsVoidedIterator struct {
	Event *WonredeemPauserReplacementsVoided // Event containing the contract specifics and raw log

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
func (it *WonredeemPauserReplacementsVoidedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemPauserReplacementsVoided)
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
		it.Event = new(WonredeemPauserReplacementsVoided)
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
func (it *WonredeemPauserReplacementsVoidedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemPauserReplacementsVoidedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemPauserReplacementsVoided represents a PauserReplacementsVoided event raised by the Wonredeem contract.
type WonredeemPauserReplacementsVoided struct {
	Round *big.Int
	By    uint8
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterPauserReplacementsVoided is a free log retrieval operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Wonredeem *WonredeemFilterer) FilterPauserReplacementsVoided(opts *bind.FilterOpts) (*WonredeemPauserReplacementsVoidedIterator, error) {

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return &WonredeemPauserReplacementsVoidedIterator{contract: _Wonredeem.contract, event: "PauserReplacementsVoided", logs: logs, sub: sub}, nil
}

// WatchPauserReplacementsVoided is a free log subscription operation binding the contract event 0x54b60e253638325757e11a37766818659ad1b25a797c4c812a65d837ba7ba835.
//
// Solidity: event PauserReplacementsVoided(uint256 round, uint8 by)
func (_Wonredeem *WonredeemFilterer) WatchPauserReplacementsVoided(opts *bind.WatchOpts, sink chan<- *WonredeemPauserReplacementsVoided) (event.Subscription, error) {

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "PauserReplacementsVoided")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemPauserReplacementsVoided)
				if err := _Wonredeem.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParsePauserReplacementsVoided(log types.Log) (*WonredeemPauserReplacementsVoided, error) {
	event := new(WonredeemPauserReplacementsVoided)
	if err := _Wonredeem.contract.UnpackLog(event, "PauserReplacementsVoided", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemRatesChangedIterator is returned from FilterRatesChanged and is used to iterate over the raw logs and unpacked data for RatesChanged events raised by the Wonredeem contract.
type WonredeemRatesChangedIterator struct {
	Event *WonredeemRatesChanged // Event containing the contract specifics and raw log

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
func (it *WonredeemRatesChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemRatesChanged)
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
		it.Event = new(WonredeemRatesChanged)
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
func (it *WonredeemRatesChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemRatesChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemRatesChanged represents a RatesChanged event raised by the Wonredeem contract.
type WonredeemRatesChanged struct {
	MinRate *big.Int
	MaxRate *big.Int
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterRatesChanged is a free log retrieval operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Wonredeem *WonredeemFilterer) FilterRatesChanged(opts *bind.FilterOpts) (*WonredeemRatesChangedIterator, error) {

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return &WonredeemRatesChangedIterator{contract: _Wonredeem.contract, event: "RatesChanged", logs: logs, sub: sub}, nil
}

// WatchRatesChanged is a free log subscription operation binding the contract event 0x866c85e858231ddea197da6aeb0c9d01f074dac4b735db1f8afeee3532156bfd.
//
// Solidity: event RatesChanged(uint256 minRate, uint256 maxRate)
func (_Wonredeem *WonredeemFilterer) WatchRatesChanged(opts *bind.WatchOpts, sink chan<- *WonredeemRatesChanged) (event.Subscription, error) {

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "RatesChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemRatesChanged)
				if err := _Wonredeem.contract.UnpackLog(event, "RatesChanged", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseRatesChanged(log types.Log) (*WonredeemRatesChanged, error) {
	event := new(WonredeemRatesChanged)
	if err := _Wonredeem.contract.UnpackLog(event, "RatesChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemRedeemSplitSpentIterator is returned from FilterRedeemSplitSpent and is used to iterate over the raw logs and unpacked data for RedeemSplitSpent events raised by the Wonredeem contract.
type WonredeemRedeemSplitSpentIterator struct {
	Event *WonredeemRedeemSplitSpent // Event containing the contract specifics and raw log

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
func (it *WonredeemRedeemSplitSpentIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemRedeemSplitSpent)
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
		it.Event = new(WonredeemRedeemSplitSpent)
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
func (it *WonredeemRedeemSplitSpentIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemRedeemSplitSpentIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemRedeemSplitSpent represents a RedeemSplitSpent event raised by the Wonredeem contract.
type WonredeemRedeemSplitSpent struct {
	RedeemId    [32]byte
	DepositId   [32]byte
	Beneficiary common.Address
	UsdcAmount  *big.Int
	Raw         types.Log // Blockchain specific contextual infos
}

// FilterRedeemSplitSpent is a free log retrieval operation binding the contract event 0xb52d5b3ba718cb156b7f2170c62936d2974c8283015b86f666c6dc6a423bb04b.
//
// Solidity: event RedeemSplitSpent(bytes32 indexed redeemId, bytes32 indexed depositId, address indexed beneficiary, uint256 usdcAmount)
func (_Wonredeem *WonredeemFilterer) FilterRedeemSplitSpent(opts *bind.FilterOpts, redeemId [][32]byte, depositId [][32]byte, beneficiary []common.Address) (*WonredeemRedeemSplitSpentIterator, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var depositIdRule []interface{}
	for _, depositIdItem := range depositId {
		depositIdRule = append(depositIdRule, depositIdItem)
	}
	var beneficiaryRule []interface{}
	for _, beneficiaryItem := range beneficiary {
		beneficiaryRule = append(beneficiaryRule, beneficiaryItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "RedeemSplitSpent", redeemIdRule, depositIdRule, beneficiaryRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemRedeemSplitSpentIterator{contract: _Wonredeem.contract, event: "RedeemSplitSpent", logs: logs, sub: sub}, nil
}

// WatchRedeemSplitSpent is a free log subscription operation binding the contract event 0xb52d5b3ba718cb156b7f2170c62936d2974c8283015b86f666c6dc6a423bb04b.
//
// Solidity: event RedeemSplitSpent(bytes32 indexed redeemId, bytes32 indexed depositId, address indexed beneficiary, uint256 usdcAmount)
func (_Wonredeem *WonredeemFilterer) WatchRedeemSplitSpent(opts *bind.WatchOpts, sink chan<- *WonredeemRedeemSplitSpent, redeemId [][32]byte, depositId [][32]byte, beneficiary []common.Address) (event.Subscription, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var depositIdRule []interface{}
	for _, depositIdItem := range depositId {
		depositIdRule = append(depositIdRule, depositIdItem)
	}
	var beneficiaryRule []interface{}
	for _, beneficiaryItem := range beneficiary {
		beneficiaryRule = append(beneficiaryRule, beneficiaryItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "RedeemSplitSpent", redeemIdRule, depositIdRule, beneficiaryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemRedeemSplitSpent)
				if err := _Wonredeem.contract.UnpackLog(event, "RedeemSplitSpent", log); err != nil {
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

// ParseRedeemSplitSpent is a log parse operation binding the contract event 0xb52d5b3ba718cb156b7f2170c62936d2974c8283015b86f666c6dc6a423bb04b.
//
// Solidity: event RedeemSplitSpent(bytes32 indexed redeemId, bytes32 indexed depositId, address indexed beneficiary, uint256 usdcAmount)
func (_Wonredeem *WonredeemFilterer) ParseRedeemSplitSpent(log types.Log) (*WonredeemRedeemSplitSpent, error) {
	event := new(WonredeemRedeemSplitSpent)
	if err := _Wonredeem.contract.UnpackLog(event, "RedeemSplitSpent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemRedeemedIterator is returned from FilterRedeemed and is used to iterate over the raw logs and unpacked data for Redeemed events raised by the Wonredeem contract.
type WonredeemRedeemedIterator struct {
	Event *WonredeemRedeemed // Event containing the contract specifics and raw log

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
func (it *WonredeemRedeemedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemRedeemed)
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
		it.Event = new(WonredeemRedeemed)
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
func (it *WonredeemRedeemedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemRedeemedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemRedeemed represents a Redeemed event raised by the Wonredeem contract.
type WonredeemRedeemed struct {
	RedeemId        [32]byte
	OriginDepositId [32]byte
	Beneficiary     common.Address
	WonAmount       *big.Int
	UsdcAmount      *big.Int
	SourceBlockHash [32]byte
	Raw             types.Log // Blockchain specific contextual infos
}

// FilterRedeemed is a free log retrieval operation binding the contract event 0xd5a446ebaa3a7090a74c070d64c2acdb853860713ab735e030f6737924475503.
//
// Solidity: event Redeemed(bytes32 indexed redeemId, bytes32 indexed originDepositId, address indexed beneficiary, uint256 wonAmount, uint256 usdcAmount, bytes32 sourceBlockHash)
func (_Wonredeem *WonredeemFilterer) FilterRedeemed(opts *bind.FilterOpts, redeemId [][32]byte, originDepositId [][32]byte, beneficiary []common.Address) (*WonredeemRedeemedIterator, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var originDepositIdRule []interface{}
	for _, originDepositIdItem := range originDepositId {
		originDepositIdRule = append(originDepositIdRule, originDepositIdItem)
	}
	var beneficiaryRule []interface{}
	for _, beneficiaryItem := range beneficiary {
		beneficiaryRule = append(beneficiaryRule, beneficiaryItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "Redeemed", redeemIdRule, originDepositIdRule, beneficiaryRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemRedeemedIterator{contract: _Wonredeem.contract, event: "Redeemed", logs: logs, sub: sub}, nil
}

// WatchRedeemed is a free log subscription operation binding the contract event 0xd5a446ebaa3a7090a74c070d64c2acdb853860713ab735e030f6737924475503.
//
// Solidity: event Redeemed(bytes32 indexed redeemId, bytes32 indexed originDepositId, address indexed beneficiary, uint256 wonAmount, uint256 usdcAmount, bytes32 sourceBlockHash)
func (_Wonredeem *WonredeemFilterer) WatchRedeemed(opts *bind.WatchOpts, sink chan<- *WonredeemRedeemed, redeemId [][32]byte, originDepositId [][32]byte, beneficiary []common.Address) (event.Subscription, error) {

	var redeemIdRule []interface{}
	for _, redeemIdItem := range redeemId {
		redeemIdRule = append(redeemIdRule, redeemIdItem)
	}
	var originDepositIdRule []interface{}
	for _, originDepositIdItem := range originDepositId {
		originDepositIdRule = append(originDepositIdRule, originDepositIdItem)
	}
	var beneficiaryRule []interface{}
	for _, beneficiaryItem := range beneficiary {
		beneficiaryRule = append(beneficiaryRule, beneficiaryItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "Redeemed", redeemIdRule, originDepositIdRule, beneficiaryRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemRedeemed)
				if err := _Wonredeem.contract.UnpackLog(event, "Redeemed", log); err != nil {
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

// ParseRedeemed is a log parse operation binding the contract event 0xd5a446ebaa3a7090a74c070d64c2acdb853860713ab735e030f6737924475503.
//
// Solidity: event Redeemed(bytes32 indexed redeemId, bytes32 indexed originDepositId, address indexed beneficiary, uint256 wonAmount, uint256 usdcAmount, bytes32 sourceBlockHash)
func (_Wonredeem *WonredeemFilterer) ParseRedeemed(log types.Log) (*WonredeemRedeemed, error) {
	event := new(WonredeemRedeemed)
	if err := _Wonredeem.contract.UnpackLog(event, "Redeemed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemRedeemsPausedSetIterator is returned from FilterRedeemsPausedSet and is used to iterate over the raw logs and unpacked data for RedeemsPausedSet events raised by the Wonredeem contract.
type WonredeemRedeemsPausedSetIterator struct {
	Event *WonredeemRedeemsPausedSet // Event containing the contract specifics and raw log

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
func (it *WonredeemRedeemsPausedSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemRedeemsPausedSet)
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
		it.Event = new(WonredeemRedeemsPausedSet)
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
func (it *WonredeemRedeemsPausedSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemRedeemsPausedSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemRedeemsPausedSet represents a RedeemsPausedSet event raised by the Wonredeem contract.
type WonredeemRedeemsPausedSet struct {
	Paused bool
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterRedeemsPausedSet is a free log retrieval operation binding the contract event 0x7975326b8fc250367754dce5c3cc024bf4608bca35586967ebfb7a040fc9464a.
//
// Solidity: event RedeemsPausedSet(bool paused)
func (_Wonredeem *WonredeemFilterer) FilterRedeemsPausedSet(opts *bind.FilterOpts) (*WonredeemRedeemsPausedSetIterator, error) {

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "RedeemsPausedSet")
	if err != nil {
		return nil, err
	}
	return &WonredeemRedeemsPausedSetIterator{contract: _Wonredeem.contract, event: "RedeemsPausedSet", logs: logs, sub: sub}, nil
}

// WatchRedeemsPausedSet is a free log subscription operation binding the contract event 0x7975326b8fc250367754dce5c3cc024bf4608bca35586967ebfb7a040fc9464a.
//
// Solidity: event RedeemsPausedSet(bool paused)
func (_Wonredeem *WonredeemFilterer) WatchRedeemsPausedSet(opts *bind.WatchOpts, sink chan<- *WonredeemRedeemsPausedSet) (event.Subscription, error) {

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "RedeemsPausedSet")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemRedeemsPausedSet)
				if err := _Wonredeem.contract.UnpackLog(event, "RedeemsPausedSet", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseRedeemsPausedSet(log types.Log) (*WonredeemRedeemsPausedSet, error) {
	event := new(WonredeemRedeemsPausedSet)
	if err := _Wonredeem.contract.UnpackLog(event, "RedeemsPausedSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemSeatAcceptedIterator is returned from FilterSeatAccepted and is used to iterate over the raw logs and unpacked data for SeatAccepted events raised by the Wonredeem contract.
type WonredeemSeatAcceptedIterator struct {
	Event *WonredeemSeatAccepted // Event containing the contract specifics and raw log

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
func (it *WonredeemSeatAcceptedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemSeatAccepted)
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
		it.Event = new(WonredeemSeatAccepted)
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
func (it *WonredeemSeatAcceptedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemSeatAcceptedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemSeatAccepted represents a SeatAccepted event raised by the Wonredeem contract.
type WonredeemSeatAccepted struct {
	Action  [32]byte
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSeatAccepted is a free log retrieval operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Wonredeem *WonredeemFilterer) FilterSeatAccepted(opts *bind.FilterOpts, action [][32]byte) (*WonredeemSeatAcceptedIterator, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemSeatAcceptedIterator{contract: _Wonredeem.contract, event: "SeatAccepted", logs: logs, sub: sub}, nil
}

// WatchSeatAccepted is a free log subscription operation binding the contract event 0xe90b5ab2cc04de85967efd820c4c1188cf3dc0105a5012db76158c4e7c3e6635.
//
// Solidity: event SeatAccepted(bytes32 indexed action, address account)
func (_Wonredeem *WonredeemFilterer) WatchSeatAccepted(opts *bind.WatchOpts, sink chan<- *WonredeemSeatAccepted, action [][32]byte) (event.Subscription, error) {

	var actionRule []interface{}
	for _, actionItem := range action {
		actionRule = append(actionRule, actionItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "SeatAccepted", actionRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemSeatAccepted)
				if err := _Wonredeem.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseSeatAccepted(log types.Log) (*WonredeemSeatAccepted, error) {
	event := new(WonredeemSeatAccepted)
	if err := _Wonredeem.contract.UnpackLog(event, "SeatAccepted", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// WonredeemSignerChangedIterator is returned from FilterSignerChanged and is used to iterate over the raw logs and unpacked data for SignerChanged events raised by the Wonredeem contract.
type WonredeemSignerChangedIterator struct {
	Event *WonredeemSignerChanged // Event containing the contract specifics and raw log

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
func (it *WonredeemSignerChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(WonredeemSignerChanged)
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
		it.Event = new(WonredeemSignerChanged)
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
func (it *WonredeemSignerChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *WonredeemSignerChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// WonredeemSignerChanged represents a SignerChanged event raised by the Wonredeem contract.
type WonredeemSignerChanged struct {
	Index   uint8
	Account common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterSignerChanged is a free log retrieval operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Wonredeem *WonredeemFilterer) FilterSignerChanged(opts *bind.FilterOpts, index []uint8) (*WonredeemSignerChangedIterator, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Wonredeem.contract.FilterLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return &WonredeemSignerChangedIterator{contract: _Wonredeem.contract, event: "SignerChanged", logs: logs, sub: sub}, nil
}

// WatchSignerChanged is a free log subscription operation binding the contract event 0xcea862e1eb74cecf32d001aa40c50d1c6ae56f9834279c2f30a389b998be6a48.
//
// Solidity: event SignerChanged(uint8 indexed index, address account)
func (_Wonredeem *WonredeemFilterer) WatchSignerChanged(opts *bind.WatchOpts, sink chan<- *WonredeemSignerChanged, index []uint8) (event.Subscription, error) {

	var indexRule []interface{}
	for _, indexItem := range index {
		indexRule = append(indexRule, indexItem)
	}

	logs, sub, err := _Wonredeem.contract.WatchLogs(opts, "SignerChanged", indexRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(WonredeemSignerChanged)
				if err := _Wonredeem.contract.UnpackLog(event, "SignerChanged", log); err != nil {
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
func (_Wonredeem *WonredeemFilterer) ParseSignerChanged(log types.Log) (*WonredeemSignerChanged, error) {
	event := new(WonredeemSignerChanged)
	if err := _Wonredeem.contract.UnpackLog(event, "SignerChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
