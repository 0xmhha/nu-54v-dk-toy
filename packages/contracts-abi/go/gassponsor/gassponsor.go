// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package gassponsor

import (
	"errors"
	"math/big"
	"strings"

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
)

// GasSponsorRequest is an auto generated low-level Go binding around an user-defined struct.
type GasSponsorRequest struct {
	User        common.Address
	Target      common.Address
	Data        []byte
	Gas         *big.Int
	ValidBefore uint64
	Nonce       [32]byte
}

// GassponsorMetaData contains all meta data concerning the Gassponsor contract.
var GassponsorMetaData = &bind.MetaData{
	ABI: "[{\"inputs\":[{\"internalType\":\"address\",\"name\":\"owner_\",\"type\":\"address\"}],\"stateMutability\":\"nonpayable\",\"type\":\"constructor\"},{\"inputs\":[],\"name\":\"CHANGE_DELAY\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"CHANGE_WINDOW\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"DOMAIN_SEPARATOR\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"MAX_LIFE\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"REQUEST_TYPEHASH\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"SET_ACTIONS\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"SET_OWNER\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"SET_RELAY\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"acceptOwnership\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"},{\"internalType\":\"bytes4\",\"name\":\"\",\"type\":\"bytes4\"}],\"name\":\"actions\",\"outputs\":[{\"internalType\":\"enumGasSponsor.Kind\",\"name\":\"\",\"type\":\"uint8\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"}],\"name\":\"cancelChange\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"endSetup\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"user\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"internalType\":\"bytes\",\"name\":\"data\",\"type\":\"bytes\"},{\"internalType\":\"uint256\",\"name\":\"gas\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"validBefore\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"nonce\",\"type\":\"bytes32\"}],\"internalType\":\"structGasSponsor.Request\",\"name\":\"request\",\"type\":\"tuple\"},{\"internalType\":\"bytes\",\"name\":\"signature\",\"type\":\"bytes\"}],\"name\":\"execute\",\"outputs\":[{\"internalType\":\"bytes\",\"name\":\"\",\"type\":\"bytes\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"next\",\"type\":\"address\"}],\"name\":\"nominateOwner\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"owner\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"}],\"name\":\"pendingChange\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"},{\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"pendingOwner\",\"outputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"}],\"name\":\"relays\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"components\":[{\"internalType\":\"address\",\"name\":\"user\",\"type\":\"address\"},{\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"internalType\":\"bytes\",\"name\":\"data\",\"type\":\"bytes\"},{\"internalType\":\"uint256\",\"name\":\"gas\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"validBefore\",\"type\":\"uint64\"},{\"internalType\":\"bytes32\",\"name\":\"nonce\",\"type\":\"bytes32\"}],\"internalType\":\"structGasSponsor.Request\",\"name\":\"request\",\"type\":\"tuple\"}],\"name\":\"requestDigest\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"internalType\":\"bytes4[]\",\"name\":\"selectors\",\"type\":\"bytes4[]\"},{\"internalType\":\"enumGasSponsor.Kind\",\"name\":\"kind\",\"type\":\"uint8\"}],\"name\":\"scheduleActions\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"}],\"name\":\"scheduleRelay\",\"outputs\":[{\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"internalType\":\"bytes4[]\",\"name\":\"selectors\",\"type\":\"bytes4[]\"},{\"internalType\":\"enumGasSponsor.Kind\",\"name\":\"kind\",\"type\":\"uint8\"}],\"name\":\"setActions\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"internalType\":\"bool\",\"name\":\"allowed\",\"type\":\"bool\"}],\"name\":\"setRelay\",\"outputs\":[],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"setupOpen\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"internalType\":\"bytes\",\"name\":\"data\",\"type\":\"bytes\"}],\"name\":\"sponsor\",\"outputs\":[{\"internalType\":\"bytes\",\"name\":\"\",\"type\":\"bytes\"}],\"stateMutability\":\"nonpayable\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"address\",\"name\":\"\",\"type\":\"address\"},{\"internalType\":\"bytes32\",\"name\":\"\",\"type\":\"bytes32\"}],\"name\":\"used\",\"outputs\":[{\"internalType\":\"bool\",\"name\":\"\",\"type\":\"bool\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"bytes4\",\"name\":\"selector\",\"type\":\"bytes4\"},{\"indexed\":false,\"internalType\":\"enumGasSponsor.Kind\",\"name\":\"kind\",\"type\":\"uint8\"}],\"name\":\"ActionSet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"}],\"name\":\"ChangeApplied\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"by\",\"type\":\"address\"}],\"name\":\"ChangeCancelled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"kind\",\"type\":\"bytes32\"},{\"indexed\":true,\"internalType\":\"bytes32\",\"name\":\"subject\",\"type\":\"bytes32\"},{\"indexed\":false,\"internalType\":\"bytes\",\"name\":\"arguments\",\"type\":\"bytes\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"readyAt\",\"type\":\"uint64\"},{\"indexed\":false,\"internalType\":\"uint64\",\"name\":\"lapsesAt\",\"type\":\"uint64\"}],\"name\":\"ChangeScheduled\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"previous\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"next\",\"type\":\"address\"}],\"name\":\"OwnerChanged\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"next\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"changeId\",\"type\":\"bytes32\"}],\"name\":\"OwnerNominated\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"bool\",\"name\":\"allowed\",\"type\":\"bool\"}],\"name\":\"RelaySet\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[],\"name\":\"SetupEnded\",\"type\":\"event\"},{\"anonymous\":false,\"inputs\":[{\"indexed\":true,\"internalType\":\"address\",\"name\":\"relay\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"address\",\"name\":\"target\",\"type\":\"address\"},{\"indexed\":true,\"internalType\":\"bytes4\",\"name\":\"selector\",\"type\":\"bytes4\"},{\"indexed\":false,\"internalType\":\"address\",\"name\":\"user\",\"type\":\"address\"},{\"indexed\":false,\"internalType\":\"bytes32\",\"name\":\"nonce\",\"type\":\"bytes32\"}],\"name\":\"Sponsored\",\"type\":\"event\"},{\"inputs\":[],\"name\":\"ActionNotAllowed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"ChangeLapsed\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"ChangeNotReady\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"ChangeNotScheduled\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"ChangeWaiting\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidParameters\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"InvalidSignature\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"NotEnoughGas\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"NotOwner\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"NotRelay\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"Reentered\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"RequestExpired\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"RequestTooLong\",\"type\":\"error\"},{\"inputs\":[],\"name\":\"RequestUsed\",\"type\":\"error\"}]",
}

// GassponsorABI is the input ABI used to generate the binding from.
// Deprecated: Use GassponsorMetaData.ABI instead.
var GassponsorABI = GassponsorMetaData.ABI

// Gassponsor is an auto generated Go binding around an Ethereum contract.
type Gassponsor struct {
	GassponsorCaller     // Read-only binding to the contract
	GassponsorTransactor // Write-only binding to the contract
	GassponsorFilterer   // Log filterer for contract events
}

// GassponsorCaller is an auto generated read-only Go binding around an Ethereum contract.
type GassponsorCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// GassponsorTransactor is an auto generated write-only Go binding around an Ethereum contract.
type GassponsorTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// GassponsorFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type GassponsorFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// GassponsorSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type GassponsorSession struct {
	Contract     *Gassponsor       // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// GassponsorCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type GassponsorCallerSession struct {
	Contract *GassponsorCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts     // Call options to use throughout this session
}

// GassponsorTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type GassponsorTransactorSession struct {
	Contract     *GassponsorTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts     // Transaction auth options to use throughout this session
}

// GassponsorRaw is an auto generated low-level Go binding around an Ethereum contract.
type GassponsorRaw struct {
	Contract *Gassponsor // Generic contract binding to access the raw methods on
}

// GassponsorCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type GassponsorCallerRaw struct {
	Contract *GassponsorCaller // Generic read-only contract binding to access the raw methods on
}

// GassponsorTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type GassponsorTransactorRaw struct {
	Contract *GassponsorTransactor // Generic write-only contract binding to access the raw methods on
}

// NewGassponsor creates a new instance of Gassponsor, bound to a specific deployed contract.
func NewGassponsor(address common.Address, backend bind.ContractBackend) (*Gassponsor, error) {
	contract, err := bindGassponsor(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Gassponsor{GassponsorCaller: GassponsorCaller{contract: contract}, GassponsorTransactor: GassponsorTransactor{contract: contract}, GassponsorFilterer: GassponsorFilterer{contract: contract}}, nil
}

// NewGassponsorCaller creates a new read-only instance of Gassponsor, bound to a specific deployed contract.
func NewGassponsorCaller(address common.Address, caller bind.ContractCaller) (*GassponsorCaller, error) {
	contract, err := bindGassponsor(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &GassponsorCaller{contract: contract}, nil
}

// NewGassponsorTransactor creates a new write-only instance of Gassponsor, bound to a specific deployed contract.
func NewGassponsorTransactor(address common.Address, transactor bind.ContractTransactor) (*GassponsorTransactor, error) {
	contract, err := bindGassponsor(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &GassponsorTransactor{contract: contract}, nil
}

// NewGassponsorFilterer creates a new log filterer instance of Gassponsor, bound to a specific deployed contract.
func NewGassponsorFilterer(address common.Address, filterer bind.ContractFilterer) (*GassponsorFilterer, error) {
	contract, err := bindGassponsor(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &GassponsorFilterer{contract: contract}, nil
}

// bindGassponsor binds a generic wrapper to an already deployed contract.
func bindGassponsor(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := GassponsorMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Gassponsor *GassponsorRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Gassponsor.Contract.GassponsorCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Gassponsor *GassponsorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Gassponsor.Contract.GassponsorTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Gassponsor *GassponsorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Gassponsor.Contract.GassponsorTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Gassponsor *GassponsorCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Gassponsor.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Gassponsor *GassponsorTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Gassponsor.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Gassponsor *GassponsorTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Gassponsor.Contract.contract.Transact(opts, method, params...)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Gassponsor *GassponsorCaller) CHANGEDELAY(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "CHANGE_DELAY")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Gassponsor *GassponsorSession) CHANGEDELAY() (uint64, error) {
	return _Gassponsor.Contract.CHANGEDELAY(&_Gassponsor.CallOpts)
}

// CHANGEDELAY is a free data retrieval call binding the contract method 0x65b1342c.
//
// Solidity: function CHANGE_DELAY() view returns(uint64)
func (_Gassponsor *GassponsorCallerSession) CHANGEDELAY() (uint64, error) {
	return _Gassponsor.Contract.CHANGEDELAY(&_Gassponsor.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Gassponsor *GassponsorCaller) CHANGEWINDOW(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "CHANGE_WINDOW")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Gassponsor *GassponsorSession) CHANGEWINDOW() (uint64, error) {
	return _Gassponsor.Contract.CHANGEWINDOW(&_Gassponsor.CallOpts)
}

// CHANGEWINDOW is a free data retrieval call binding the contract method 0x6229897d.
//
// Solidity: function CHANGE_WINDOW() view returns(uint64)
func (_Gassponsor *GassponsorCallerSession) CHANGEWINDOW() (uint64, error) {
	return _Gassponsor.Contract.CHANGEWINDOW(&_Gassponsor.CallOpts)
}

// DOMAINSEPARATOR is a free data retrieval call binding the contract method 0x3644e515.
//
// Solidity: function DOMAIN_SEPARATOR() view returns(bytes32)
func (_Gassponsor *GassponsorCaller) DOMAINSEPARATOR(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "DOMAIN_SEPARATOR")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// DOMAINSEPARATOR is a free data retrieval call binding the contract method 0x3644e515.
//
// Solidity: function DOMAIN_SEPARATOR() view returns(bytes32)
func (_Gassponsor *GassponsorSession) DOMAINSEPARATOR() ([32]byte, error) {
	return _Gassponsor.Contract.DOMAINSEPARATOR(&_Gassponsor.CallOpts)
}

// DOMAINSEPARATOR is a free data retrieval call binding the contract method 0x3644e515.
//
// Solidity: function DOMAIN_SEPARATOR() view returns(bytes32)
func (_Gassponsor *GassponsorCallerSession) DOMAINSEPARATOR() ([32]byte, error) {
	return _Gassponsor.Contract.DOMAINSEPARATOR(&_Gassponsor.CallOpts)
}

// MAXLIFE is a free data retrieval call binding the contract method 0x6fa9d0d0.
//
// Solidity: function MAX_LIFE() view returns(uint64)
func (_Gassponsor *GassponsorCaller) MAXLIFE(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "MAX_LIFE")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// MAXLIFE is a free data retrieval call binding the contract method 0x6fa9d0d0.
//
// Solidity: function MAX_LIFE() view returns(uint64)
func (_Gassponsor *GassponsorSession) MAXLIFE() (uint64, error) {
	return _Gassponsor.Contract.MAXLIFE(&_Gassponsor.CallOpts)
}

// MAXLIFE is a free data retrieval call binding the contract method 0x6fa9d0d0.
//
// Solidity: function MAX_LIFE() view returns(uint64)
func (_Gassponsor *GassponsorCallerSession) MAXLIFE() (uint64, error) {
	return _Gassponsor.Contract.MAXLIFE(&_Gassponsor.CallOpts)
}

// REQUESTTYPEHASH is a free data retrieval call binding the contract method 0x9e39b73e.
//
// Solidity: function REQUEST_TYPEHASH() view returns(bytes32)
func (_Gassponsor *GassponsorCaller) REQUESTTYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "REQUEST_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// REQUESTTYPEHASH is a free data retrieval call binding the contract method 0x9e39b73e.
//
// Solidity: function REQUEST_TYPEHASH() view returns(bytes32)
func (_Gassponsor *GassponsorSession) REQUESTTYPEHASH() ([32]byte, error) {
	return _Gassponsor.Contract.REQUESTTYPEHASH(&_Gassponsor.CallOpts)
}

// REQUESTTYPEHASH is a free data retrieval call binding the contract method 0x9e39b73e.
//
// Solidity: function REQUEST_TYPEHASH() view returns(bytes32)
func (_Gassponsor *GassponsorCallerSession) REQUESTTYPEHASH() ([32]byte, error) {
	return _Gassponsor.Contract.REQUESTTYPEHASH(&_Gassponsor.CallOpts)
}

// SETACTIONS is a free data retrieval call binding the contract method 0xdec0f02d.
//
// Solidity: function SET_ACTIONS() view returns(bytes32)
func (_Gassponsor *GassponsorCaller) SETACTIONS(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "SET_ACTIONS")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// SETACTIONS is a free data retrieval call binding the contract method 0xdec0f02d.
//
// Solidity: function SET_ACTIONS() view returns(bytes32)
func (_Gassponsor *GassponsorSession) SETACTIONS() ([32]byte, error) {
	return _Gassponsor.Contract.SETACTIONS(&_Gassponsor.CallOpts)
}

// SETACTIONS is a free data retrieval call binding the contract method 0xdec0f02d.
//
// Solidity: function SET_ACTIONS() view returns(bytes32)
func (_Gassponsor *GassponsorCallerSession) SETACTIONS() ([32]byte, error) {
	return _Gassponsor.Contract.SETACTIONS(&_Gassponsor.CallOpts)
}

// SETOWNER is a free data retrieval call binding the contract method 0x1bf52e2e.
//
// Solidity: function SET_OWNER() view returns(bytes32)
func (_Gassponsor *GassponsorCaller) SETOWNER(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "SET_OWNER")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// SETOWNER is a free data retrieval call binding the contract method 0x1bf52e2e.
//
// Solidity: function SET_OWNER() view returns(bytes32)
func (_Gassponsor *GassponsorSession) SETOWNER() ([32]byte, error) {
	return _Gassponsor.Contract.SETOWNER(&_Gassponsor.CallOpts)
}

// SETOWNER is a free data retrieval call binding the contract method 0x1bf52e2e.
//
// Solidity: function SET_OWNER() view returns(bytes32)
func (_Gassponsor *GassponsorCallerSession) SETOWNER() ([32]byte, error) {
	return _Gassponsor.Contract.SETOWNER(&_Gassponsor.CallOpts)
}

// SETRELAY is a free data retrieval call binding the contract method 0x00410f88.
//
// Solidity: function SET_RELAY() view returns(bytes32)
func (_Gassponsor *GassponsorCaller) SETRELAY(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "SET_RELAY")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// SETRELAY is a free data retrieval call binding the contract method 0x00410f88.
//
// Solidity: function SET_RELAY() view returns(bytes32)
func (_Gassponsor *GassponsorSession) SETRELAY() ([32]byte, error) {
	return _Gassponsor.Contract.SETRELAY(&_Gassponsor.CallOpts)
}

// SETRELAY is a free data retrieval call binding the contract method 0x00410f88.
//
// Solidity: function SET_RELAY() view returns(bytes32)
func (_Gassponsor *GassponsorCallerSession) SETRELAY() ([32]byte, error) {
	return _Gassponsor.Contract.SETRELAY(&_Gassponsor.CallOpts)
}

// Actions is a free data retrieval call binding the contract method 0xc7619cec.
//
// Solidity: function actions(address , bytes4 ) view returns(uint8)
func (_Gassponsor *GassponsorCaller) Actions(opts *bind.CallOpts, arg0 common.Address, arg1 [4]byte) (uint8, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "actions", arg0, arg1)

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// Actions is a free data retrieval call binding the contract method 0xc7619cec.
//
// Solidity: function actions(address , bytes4 ) view returns(uint8)
func (_Gassponsor *GassponsorSession) Actions(arg0 common.Address, arg1 [4]byte) (uint8, error) {
	return _Gassponsor.Contract.Actions(&_Gassponsor.CallOpts, arg0, arg1)
}

// Actions is a free data retrieval call binding the contract method 0xc7619cec.
//
// Solidity: function actions(address , bytes4 ) view returns(uint8)
func (_Gassponsor *GassponsorCallerSession) Actions(arg0 common.Address, arg1 [4]byte) (uint8, error) {
	return _Gassponsor.Contract.Actions(&_Gassponsor.CallOpts, arg0, arg1)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Gassponsor *GassponsorCaller) Owner(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "owner")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Gassponsor *GassponsorSession) Owner() (common.Address, error) {
	return _Gassponsor.Contract.Owner(&_Gassponsor.CallOpts)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Gassponsor *GassponsorCallerSession) Owner() (common.Address, error) {
	return _Gassponsor.Contract.Owner(&_Gassponsor.CallOpts)
}

// PendingChange is a free data retrieval call binding the contract method 0x951046e0.
//
// Solidity: function pendingChange(bytes32 kind, bytes arguments) view returns(bytes32 changeId, uint64 readyAt)
func (_Gassponsor *GassponsorCaller) PendingChange(opts *bind.CallOpts, kind [32]byte, arguments []byte) (struct {
	ChangeId [32]byte
	ReadyAt  uint64
}, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "pendingChange", kind, arguments)

	outstruct := new(struct {
		ChangeId [32]byte
		ReadyAt  uint64
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.ChangeId = *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)
	outstruct.ReadyAt = *abi.ConvertType(out[1], new(uint64)).(*uint64)

	return *outstruct, err

}

// PendingChange is a free data retrieval call binding the contract method 0x951046e0.
//
// Solidity: function pendingChange(bytes32 kind, bytes arguments) view returns(bytes32 changeId, uint64 readyAt)
func (_Gassponsor *GassponsorSession) PendingChange(kind [32]byte, arguments []byte) (struct {
	ChangeId [32]byte
	ReadyAt  uint64
}, error) {
	return _Gassponsor.Contract.PendingChange(&_Gassponsor.CallOpts, kind, arguments)
}

// PendingChange is a free data retrieval call binding the contract method 0x951046e0.
//
// Solidity: function pendingChange(bytes32 kind, bytes arguments) view returns(bytes32 changeId, uint64 readyAt)
func (_Gassponsor *GassponsorCallerSession) PendingChange(kind [32]byte, arguments []byte) (struct {
	ChangeId [32]byte
	ReadyAt  uint64
}, error) {
	return _Gassponsor.Contract.PendingChange(&_Gassponsor.CallOpts, kind, arguments)
}

// PendingOwner is a free data retrieval call binding the contract method 0xe30c3978.
//
// Solidity: function pendingOwner() view returns(address)
func (_Gassponsor *GassponsorCaller) PendingOwner(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "pendingOwner")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// PendingOwner is a free data retrieval call binding the contract method 0xe30c3978.
//
// Solidity: function pendingOwner() view returns(address)
func (_Gassponsor *GassponsorSession) PendingOwner() (common.Address, error) {
	return _Gassponsor.Contract.PendingOwner(&_Gassponsor.CallOpts)
}

// PendingOwner is a free data retrieval call binding the contract method 0xe30c3978.
//
// Solidity: function pendingOwner() view returns(address)
func (_Gassponsor *GassponsorCallerSession) PendingOwner() (common.Address, error) {
	return _Gassponsor.Contract.PendingOwner(&_Gassponsor.CallOpts)
}

// Relays is a free data retrieval call binding the contract method 0xcb8d406f.
//
// Solidity: function relays(address ) view returns(bool)
func (_Gassponsor *GassponsorCaller) Relays(opts *bind.CallOpts, arg0 common.Address) (bool, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "relays", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// Relays is a free data retrieval call binding the contract method 0xcb8d406f.
//
// Solidity: function relays(address ) view returns(bool)
func (_Gassponsor *GassponsorSession) Relays(arg0 common.Address) (bool, error) {
	return _Gassponsor.Contract.Relays(&_Gassponsor.CallOpts, arg0)
}

// Relays is a free data retrieval call binding the contract method 0xcb8d406f.
//
// Solidity: function relays(address ) view returns(bool)
func (_Gassponsor *GassponsorCallerSession) Relays(arg0 common.Address) (bool, error) {
	return _Gassponsor.Contract.Relays(&_Gassponsor.CallOpts, arg0)
}

// RequestDigest is a free data retrieval call binding the contract method 0x6602c23c.
//
// Solidity: function requestDigest((address,address,bytes,uint256,uint64,bytes32) request) view returns(bytes32)
func (_Gassponsor *GassponsorCaller) RequestDigest(opts *bind.CallOpts, request GasSponsorRequest) ([32]byte, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "requestDigest", request)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// RequestDigest is a free data retrieval call binding the contract method 0x6602c23c.
//
// Solidity: function requestDigest((address,address,bytes,uint256,uint64,bytes32) request) view returns(bytes32)
func (_Gassponsor *GassponsorSession) RequestDigest(request GasSponsorRequest) ([32]byte, error) {
	return _Gassponsor.Contract.RequestDigest(&_Gassponsor.CallOpts, request)
}

// RequestDigest is a free data retrieval call binding the contract method 0x6602c23c.
//
// Solidity: function requestDigest((address,address,bytes,uint256,uint64,bytes32) request) view returns(bytes32)
func (_Gassponsor *GassponsorCallerSession) RequestDigest(request GasSponsorRequest) ([32]byte, error) {
	return _Gassponsor.Contract.RequestDigest(&_Gassponsor.CallOpts, request)
}

// SetupOpen is a free data retrieval call binding the contract method 0xf1c841fd.
//
// Solidity: function setupOpen() view returns(bool)
func (_Gassponsor *GassponsorCaller) SetupOpen(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "setupOpen")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// SetupOpen is a free data retrieval call binding the contract method 0xf1c841fd.
//
// Solidity: function setupOpen() view returns(bool)
func (_Gassponsor *GassponsorSession) SetupOpen() (bool, error) {
	return _Gassponsor.Contract.SetupOpen(&_Gassponsor.CallOpts)
}

// SetupOpen is a free data retrieval call binding the contract method 0xf1c841fd.
//
// Solidity: function setupOpen() view returns(bool)
func (_Gassponsor *GassponsorCallerSession) SetupOpen() (bool, error) {
	return _Gassponsor.Contract.SetupOpen(&_Gassponsor.CallOpts)
}

// Used is a free data retrieval call binding the contract method 0x41a1c110.
//
// Solidity: function used(address , bytes32 ) view returns(bool)
func (_Gassponsor *GassponsorCaller) Used(opts *bind.CallOpts, arg0 common.Address, arg1 [32]byte) (bool, error) {
	var out []interface{}
	err := _Gassponsor.contract.Call(opts, &out, "used", arg0, arg1)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// Used is a free data retrieval call binding the contract method 0x41a1c110.
//
// Solidity: function used(address , bytes32 ) view returns(bool)
func (_Gassponsor *GassponsorSession) Used(arg0 common.Address, arg1 [32]byte) (bool, error) {
	return _Gassponsor.Contract.Used(&_Gassponsor.CallOpts, arg0, arg1)
}

// Used is a free data retrieval call binding the contract method 0x41a1c110.
//
// Solidity: function used(address , bytes32 ) view returns(bool)
func (_Gassponsor *GassponsorCallerSession) Used(arg0 common.Address, arg1 [32]byte) (bool, error) {
	return _Gassponsor.Contract.Used(&_Gassponsor.CallOpts, arg0, arg1)
}

// AcceptOwnership is a paid mutator transaction binding the contract method 0x79ba5097.
//
// Solidity: function acceptOwnership() returns()
func (_Gassponsor *GassponsorTransactor) AcceptOwnership(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "acceptOwnership")
}

// AcceptOwnership is a paid mutator transaction binding the contract method 0x79ba5097.
//
// Solidity: function acceptOwnership() returns()
func (_Gassponsor *GassponsorSession) AcceptOwnership() (*types.Transaction, error) {
	return _Gassponsor.Contract.AcceptOwnership(&_Gassponsor.TransactOpts)
}

// AcceptOwnership is a paid mutator transaction binding the contract method 0x79ba5097.
//
// Solidity: function acceptOwnership() returns()
func (_Gassponsor *GassponsorTransactorSession) AcceptOwnership() (*types.Transaction, error) {
	return _Gassponsor.Contract.AcceptOwnership(&_Gassponsor.TransactOpts)
}

// CancelChange is a paid mutator transaction binding the contract method 0x5449b798.
//
// Solidity: function cancelChange(bytes32 changeId) returns()
func (_Gassponsor *GassponsorTransactor) CancelChange(opts *bind.TransactOpts, changeId [32]byte) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "cancelChange", changeId)
}

// CancelChange is a paid mutator transaction binding the contract method 0x5449b798.
//
// Solidity: function cancelChange(bytes32 changeId) returns()
func (_Gassponsor *GassponsorSession) CancelChange(changeId [32]byte) (*types.Transaction, error) {
	return _Gassponsor.Contract.CancelChange(&_Gassponsor.TransactOpts, changeId)
}

// CancelChange is a paid mutator transaction binding the contract method 0x5449b798.
//
// Solidity: function cancelChange(bytes32 changeId) returns()
func (_Gassponsor *GassponsorTransactorSession) CancelChange(changeId [32]byte) (*types.Transaction, error) {
	return _Gassponsor.Contract.CancelChange(&_Gassponsor.TransactOpts, changeId)
}

// EndSetup is a paid mutator transaction binding the contract method 0x6e98b0ff.
//
// Solidity: function endSetup() returns()
func (_Gassponsor *GassponsorTransactor) EndSetup(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "endSetup")
}

// EndSetup is a paid mutator transaction binding the contract method 0x6e98b0ff.
//
// Solidity: function endSetup() returns()
func (_Gassponsor *GassponsorSession) EndSetup() (*types.Transaction, error) {
	return _Gassponsor.Contract.EndSetup(&_Gassponsor.TransactOpts)
}

// EndSetup is a paid mutator transaction binding the contract method 0x6e98b0ff.
//
// Solidity: function endSetup() returns()
func (_Gassponsor *GassponsorTransactorSession) EndSetup() (*types.Transaction, error) {
	return _Gassponsor.Contract.EndSetup(&_Gassponsor.TransactOpts)
}

// Execute is a paid mutator transaction binding the contract method 0xf830b447.
//
// Solidity: function execute((address,address,bytes,uint256,uint64,bytes32) request, bytes signature) returns(bytes)
func (_Gassponsor *GassponsorTransactor) Execute(opts *bind.TransactOpts, request GasSponsorRequest, signature []byte) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "execute", request, signature)
}

// Execute is a paid mutator transaction binding the contract method 0xf830b447.
//
// Solidity: function execute((address,address,bytes,uint256,uint64,bytes32) request, bytes signature) returns(bytes)
func (_Gassponsor *GassponsorSession) Execute(request GasSponsorRequest, signature []byte) (*types.Transaction, error) {
	return _Gassponsor.Contract.Execute(&_Gassponsor.TransactOpts, request, signature)
}

// Execute is a paid mutator transaction binding the contract method 0xf830b447.
//
// Solidity: function execute((address,address,bytes,uint256,uint64,bytes32) request, bytes signature) returns(bytes)
func (_Gassponsor *GassponsorTransactorSession) Execute(request GasSponsorRequest, signature []byte) (*types.Transaction, error) {
	return _Gassponsor.Contract.Execute(&_Gassponsor.TransactOpts, request, signature)
}

// NominateOwner is a paid mutator transaction binding the contract method 0x5b94db27.
//
// Solidity: function nominateOwner(address next) returns(bytes32 changeId)
func (_Gassponsor *GassponsorTransactor) NominateOwner(opts *bind.TransactOpts, next common.Address) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "nominateOwner", next)
}

// NominateOwner is a paid mutator transaction binding the contract method 0x5b94db27.
//
// Solidity: function nominateOwner(address next) returns(bytes32 changeId)
func (_Gassponsor *GassponsorSession) NominateOwner(next common.Address) (*types.Transaction, error) {
	return _Gassponsor.Contract.NominateOwner(&_Gassponsor.TransactOpts, next)
}

// NominateOwner is a paid mutator transaction binding the contract method 0x5b94db27.
//
// Solidity: function nominateOwner(address next) returns(bytes32 changeId)
func (_Gassponsor *GassponsorTransactorSession) NominateOwner(next common.Address) (*types.Transaction, error) {
	return _Gassponsor.Contract.NominateOwner(&_Gassponsor.TransactOpts, next)
}

// ScheduleActions is a paid mutator transaction binding the contract method 0xddea3b26.
//
// Solidity: function scheduleActions(address target, bytes4[] selectors, uint8 kind) returns(bytes32 changeId)
func (_Gassponsor *GassponsorTransactor) ScheduleActions(opts *bind.TransactOpts, target common.Address, selectors [][4]byte, kind uint8) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "scheduleActions", target, selectors, kind)
}

// ScheduleActions is a paid mutator transaction binding the contract method 0xddea3b26.
//
// Solidity: function scheduleActions(address target, bytes4[] selectors, uint8 kind) returns(bytes32 changeId)
func (_Gassponsor *GassponsorSession) ScheduleActions(target common.Address, selectors [][4]byte, kind uint8) (*types.Transaction, error) {
	return _Gassponsor.Contract.ScheduleActions(&_Gassponsor.TransactOpts, target, selectors, kind)
}

// ScheduleActions is a paid mutator transaction binding the contract method 0xddea3b26.
//
// Solidity: function scheduleActions(address target, bytes4[] selectors, uint8 kind) returns(bytes32 changeId)
func (_Gassponsor *GassponsorTransactorSession) ScheduleActions(target common.Address, selectors [][4]byte, kind uint8) (*types.Transaction, error) {
	return _Gassponsor.Contract.ScheduleActions(&_Gassponsor.TransactOpts, target, selectors, kind)
}

// ScheduleRelay is a paid mutator transaction binding the contract method 0xe27ad7dc.
//
// Solidity: function scheduleRelay(address relay) returns(bytes32 changeId)
func (_Gassponsor *GassponsorTransactor) ScheduleRelay(opts *bind.TransactOpts, relay common.Address) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "scheduleRelay", relay)
}

// ScheduleRelay is a paid mutator transaction binding the contract method 0xe27ad7dc.
//
// Solidity: function scheduleRelay(address relay) returns(bytes32 changeId)
func (_Gassponsor *GassponsorSession) ScheduleRelay(relay common.Address) (*types.Transaction, error) {
	return _Gassponsor.Contract.ScheduleRelay(&_Gassponsor.TransactOpts, relay)
}

// ScheduleRelay is a paid mutator transaction binding the contract method 0xe27ad7dc.
//
// Solidity: function scheduleRelay(address relay) returns(bytes32 changeId)
func (_Gassponsor *GassponsorTransactorSession) ScheduleRelay(relay common.Address) (*types.Transaction, error) {
	return _Gassponsor.Contract.ScheduleRelay(&_Gassponsor.TransactOpts, relay)
}

// SetActions is a paid mutator transaction binding the contract method 0x9175dfb7.
//
// Solidity: function setActions(address target, bytes4[] selectors, uint8 kind) returns()
func (_Gassponsor *GassponsorTransactor) SetActions(opts *bind.TransactOpts, target common.Address, selectors [][4]byte, kind uint8) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "setActions", target, selectors, kind)
}

// SetActions is a paid mutator transaction binding the contract method 0x9175dfb7.
//
// Solidity: function setActions(address target, bytes4[] selectors, uint8 kind) returns()
func (_Gassponsor *GassponsorSession) SetActions(target common.Address, selectors [][4]byte, kind uint8) (*types.Transaction, error) {
	return _Gassponsor.Contract.SetActions(&_Gassponsor.TransactOpts, target, selectors, kind)
}

// SetActions is a paid mutator transaction binding the contract method 0x9175dfb7.
//
// Solidity: function setActions(address target, bytes4[] selectors, uint8 kind) returns()
func (_Gassponsor *GassponsorTransactorSession) SetActions(target common.Address, selectors [][4]byte, kind uint8) (*types.Transaction, error) {
	return _Gassponsor.Contract.SetActions(&_Gassponsor.TransactOpts, target, selectors, kind)
}

// SetRelay is a paid mutator transaction binding the contract method 0x4e82449d.
//
// Solidity: function setRelay(address relay, bool allowed) returns()
func (_Gassponsor *GassponsorTransactor) SetRelay(opts *bind.TransactOpts, relay common.Address, allowed bool) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "setRelay", relay, allowed)
}

// SetRelay is a paid mutator transaction binding the contract method 0x4e82449d.
//
// Solidity: function setRelay(address relay, bool allowed) returns()
func (_Gassponsor *GassponsorSession) SetRelay(relay common.Address, allowed bool) (*types.Transaction, error) {
	return _Gassponsor.Contract.SetRelay(&_Gassponsor.TransactOpts, relay, allowed)
}

// SetRelay is a paid mutator transaction binding the contract method 0x4e82449d.
//
// Solidity: function setRelay(address relay, bool allowed) returns()
func (_Gassponsor *GassponsorTransactorSession) SetRelay(relay common.Address, allowed bool) (*types.Transaction, error) {
	return _Gassponsor.Contract.SetRelay(&_Gassponsor.TransactOpts, relay, allowed)
}

// Sponsor is a paid mutator transaction binding the contract method 0xea1eb800.
//
// Solidity: function sponsor(address target, bytes data) returns(bytes)
func (_Gassponsor *GassponsorTransactor) Sponsor(opts *bind.TransactOpts, target common.Address, data []byte) (*types.Transaction, error) {
	return _Gassponsor.contract.Transact(opts, "sponsor", target, data)
}

// Sponsor is a paid mutator transaction binding the contract method 0xea1eb800.
//
// Solidity: function sponsor(address target, bytes data) returns(bytes)
func (_Gassponsor *GassponsorSession) Sponsor(target common.Address, data []byte) (*types.Transaction, error) {
	return _Gassponsor.Contract.Sponsor(&_Gassponsor.TransactOpts, target, data)
}

// Sponsor is a paid mutator transaction binding the contract method 0xea1eb800.
//
// Solidity: function sponsor(address target, bytes data) returns(bytes)
func (_Gassponsor *GassponsorTransactorSession) Sponsor(target common.Address, data []byte) (*types.Transaction, error) {
	return _Gassponsor.Contract.Sponsor(&_Gassponsor.TransactOpts, target, data)
}

// GassponsorActionSetIterator is returned from FilterActionSet and is used to iterate over the raw logs and unpacked data for ActionSet events raised by the Gassponsor contract.
type GassponsorActionSetIterator struct {
	Event *GassponsorActionSet // Event containing the contract specifics and raw log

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
func (it *GassponsorActionSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorActionSet)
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
		it.Event = new(GassponsorActionSet)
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
func (it *GassponsorActionSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorActionSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorActionSet represents a ActionSet event raised by the Gassponsor contract.
type GassponsorActionSet struct {
	Target   common.Address
	Selector [4]byte
	Kind     uint8
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterActionSet is a free log retrieval operation binding the contract event 0x218295e8180c2841862428ada645ff98055c98e0a8ecceefc2ee63f513d91b06.
//
// Solidity: event ActionSet(address indexed target, bytes4 indexed selector, uint8 kind)
func (_Gassponsor *GassponsorFilterer) FilterActionSet(opts *bind.FilterOpts, target []common.Address, selector [][4]byte) (*GassponsorActionSetIterator, error) {

	var targetRule []interface{}
	for _, targetItem := range target {
		targetRule = append(targetRule, targetItem)
	}
	var selectorRule []interface{}
	for _, selectorItem := range selector {
		selectorRule = append(selectorRule, selectorItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "ActionSet", targetRule, selectorRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorActionSetIterator{contract: _Gassponsor.contract, event: "ActionSet", logs: logs, sub: sub}, nil
}

// WatchActionSet is a free log subscription operation binding the contract event 0x218295e8180c2841862428ada645ff98055c98e0a8ecceefc2ee63f513d91b06.
//
// Solidity: event ActionSet(address indexed target, bytes4 indexed selector, uint8 kind)
func (_Gassponsor *GassponsorFilterer) WatchActionSet(opts *bind.WatchOpts, sink chan<- *GassponsorActionSet, target []common.Address, selector [][4]byte) (event.Subscription, error) {

	var targetRule []interface{}
	for _, targetItem := range target {
		targetRule = append(targetRule, targetItem)
	}
	var selectorRule []interface{}
	for _, selectorItem := range selector {
		selectorRule = append(selectorRule, selectorItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "ActionSet", targetRule, selectorRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorActionSet)
				if err := _Gassponsor.contract.UnpackLog(event, "ActionSet", log); err != nil {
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

// ParseActionSet is a log parse operation binding the contract event 0x218295e8180c2841862428ada645ff98055c98e0a8ecceefc2ee63f513d91b06.
//
// Solidity: event ActionSet(address indexed target, bytes4 indexed selector, uint8 kind)
func (_Gassponsor *GassponsorFilterer) ParseActionSet(log types.Log) (*GassponsorActionSet, error) {
	event := new(GassponsorActionSet)
	if err := _Gassponsor.contract.UnpackLog(event, "ActionSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorChangeAppliedIterator is returned from FilterChangeApplied and is used to iterate over the raw logs and unpacked data for ChangeApplied events raised by the Gassponsor contract.
type GassponsorChangeAppliedIterator struct {
	Event *GassponsorChangeApplied // Event containing the contract specifics and raw log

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
func (it *GassponsorChangeAppliedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorChangeApplied)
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
		it.Event = new(GassponsorChangeApplied)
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
func (it *GassponsorChangeAppliedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorChangeAppliedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorChangeApplied represents a ChangeApplied event raised by the Gassponsor contract.
type GassponsorChangeApplied struct {
	ChangeId [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterChangeApplied is a free log retrieval operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed changeId)
func (_Gassponsor *GassponsorFilterer) FilterChangeApplied(opts *bind.FilterOpts, changeId [][32]byte) (*GassponsorChangeAppliedIterator, error) {

	var changeIdRule []interface{}
	for _, changeIdItem := range changeId {
		changeIdRule = append(changeIdRule, changeIdItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "ChangeApplied", changeIdRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorChangeAppliedIterator{contract: _Gassponsor.contract, event: "ChangeApplied", logs: logs, sub: sub}, nil
}

// WatchChangeApplied is a free log subscription operation binding the contract event 0xa3eb3ec3a9359278acd49a2a4af36e0b76b8af87e06eeaec723514f31764cb85.
//
// Solidity: event ChangeApplied(bytes32 indexed changeId)
func (_Gassponsor *GassponsorFilterer) WatchChangeApplied(opts *bind.WatchOpts, sink chan<- *GassponsorChangeApplied, changeId [][32]byte) (event.Subscription, error) {

	var changeIdRule []interface{}
	for _, changeIdItem := range changeId {
		changeIdRule = append(changeIdRule, changeIdItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "ChangeApplied", changeIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorChangeApplied)
				if err := _Gassponsor.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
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
// Solidity: event ChangeApplied(bytes32 indexed changeId)
func (_Gassponsor *GassponsorFilterer) ParseChangeApplied(log types.Log) (*GassponsorChangeApplied, error) {
	event := new(GassponsorChangeApplied)
	if err := _Gassponsor.contract.UnpackLog(event, "ChangeApplied", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorChangeCancelledIterator is returned from FilterChangeCancelled and is used to iterate over the raw logs and unpacked data for ChangeCancelled events raised by the Gassponsor contract.
type GassponsorChangeCancelledIterator struct {
	Event *GassponsorChangeCancelled // Event containing the contract specifics and raw log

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
func (it *GassponsorChangeCancelledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorChangeCancelled)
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
		it.Event = new(GassponsorChangeCancelled)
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
func (it *GassponsorChangeCancelledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorChangeCancelledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorChangeCancelled represents a ChangeCancelled event raised by the Gassponsor contract.
type GassponsorChangeCancelled struct {
	ChangeId [32]byte
	By       common.Address
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterChangeCancelled is a free log retrieval operation binding the contract event 0x7a085c57876bc87bfd5039351f8ef885bd8e9d85c94c003685be4a64c308753f.
//
// Solidity: event ChangeCancelled(bytes32 indexed changeId, address by)
func (_Gassponsor *GassponsorFilterer) FilterChangeCancelled(opts *bind.FilterOpts, changeId [][32]byte) (*GassponsorChangeCancelledIterator, error) {

	var changeIdRule []interface{}
	for _, changeIdItem := range changeId {
		changeIdRule = append(changeIdRule, changeIdItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "ChangeCancelled", changeIdRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorChangeCancelledIterator{contract: _Gassponsor.contract, event: "ChangeCancelled", logs: logs, sub: sub}, nil
}

// WatchChangeCancelled is a free log subscription operation binding the contract event 0x7a085c57876bc87bfd5039351f8ef885bd8e9d85c94c003685be4a64c308753f.
//
// Solidity: event ChangeCancelled(bytes32 indexed changeId, address by)
func (_Gassponsor *GassponsorFilterer) WatchChangeCancelled(opts *bind.WatchOpts, sink chan<- *GassponsorChangeCancelled, changeId [][32]byte) (event.Subscription, error) {

	var changeIdRule []interface{}
	for _, changeIdItem := range changeId {
		changeIdRule = append(changeIdRule, changeIdItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "ChangeCancelled", changeIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorChangeCancelled)
				if err := _Gassponsor.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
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

// ParseChangeCancelled is a log parse operation binding the contract event 0x7a085c57876bc87bfd5039351f8ef885bd8e9d85c94c003685be4a64c308753f.
//
// Solidity: event ChangeCancelled(bytes32 indexed changeId, address by)
func (_Gassponsor *GassponsorFilterer) ParseChangeCancelled(log types.Log) (*GassponsorChangeCancelled, error) {
	event := new(GassponsorChangeCancelled)
	if err := _Gassponsor.contract.UnpackLog(event, "ChangeCancelled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorChangeScheduledIterator is returned from FilterChangeScheduled and is used to iterate over the raw logs and unpacked data for ChangeScheduled events raised by the Gassponsor contract.
type GassponsorChangeScheduledIterator struct {
	Event *GassponsorChangeScheduled // Event containing the contract specifics and raw log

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
func (it *GassponsorChangeScheduledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorChangeScheduled)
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
		it.Event = new(GassponsorChangeScheduled)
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
func (it *GassponsorChangeScheduledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorChangeScheduledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorChangeScheduled represents a ChangeScheduled event raised by the Gassponsor contract.
type GassponsorChangeScheduled struct {
	ChangeId  [32]byte
	Kind      [32]byte
	Subject   [32]byte
	Arguments []byte
	ReadyAt   uint64
	LapsesAt  uint64
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterChangeScheduled is a free log retrieval operation binding the contract event 0x90258ff8107a367fd07de366639e64b6aac6c1a9479c02e5974f15bead3060d1.
//
// Solidity: event ChangeScheduled(bytes32 indexed changeId, bytes32 indexed kind, bytes32 indexed subject, bytes arguments, uint64 readyAt, uint64 lapsesAt)
func (_Gassponsor *GassponsorFilterer) FilterChangeScheduled(opts *bind.FilterOpts, changeId [][32]byte, kind [][32]byte, subject [][32]byte) (*GassponsorChangeScheduledIterator, error) {

	var changeIdRule []interface{}
	for _, changeIdItem := range changeId {
		changeIdRule = append(changeIdRule, changeIdItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}
	var subjectRule []interface{}
	for _, subjectItem := range subject {
		subjectRule = append(subjectRule, subjectItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "ChangeScheduled", changeIdRule, kindRule, subjectRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorChangeScheduledIterator{contract: _Gassponsor.contract, event: "ChangeScheduled", logs: logs, sub: sub}, nil
}

// WatchChangeScheduled is a free log subscription operation binding the contract event 0x90258ff8107a367fd07de366639e64b6aac6c1a9479c02e5974f15bead3060d1.
//
// Solidity: event ChangeScheduled(bytes32 indexed changeId, bytes32 indexed kind, bytes32 indexed subject, bytes arguments, uint64 readyAt, uint64 lapsesAt)
func (_Gassponsor *GassponsorFilterer) WatchChangeScheduled(opts *bind.WatchOpts, sink chan<- *GassponsorChangeScheduled, changeId [][32]byte, kind [][32]byte, subject [][32]byte) (event.Subscription, error) {

	var changeIdRule []interface{}
	for _, changeIdItem := range changeId {
		changeIdRule = append(changeIdRule, changeIdItem)
	}
	var kindRule []interface{}
	for _, kindItem := range kind {
		kindRule = append(kindRule, kindItem)
	}
	var subjectRule []interface{}
	for _, subjectItem := range subject {
		subjectRule = append(subjectRule, subjectItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "ChangeScheduled", changeIdRule, kindRule, subjectRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorChangeScheduled)
				if err := _Gassponsor.contract.UnpackLog(event, "ChangeScheduled", log); err != nil {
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

// ParseChangeScheduled is a log parse operation binding the contract event 0x90258ff8107a367fd07de366639e64b6aac6c1a9479c02e5974f15bead3060d1.
//
// Solidity: event ChangeScheduled(bytes32 indexed changeId, bytes32 indexed kind, bytes32 indexed subject, bytes arguments, uint64 readyAt, uint64 lapsesAt)
func (_Gassponsor *GassponsorFilterer) ParseChangeScheduled(log types.Log) (*GassponsorChangeScheduled, error) {
	event := new(GassponsorChangeScheduled)
	if err := _Gassponsor.contract.UnpackLog(event, "ChangeScheduled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorOwnerChangedIterator is returned from FilterOwnerChanged and is used to iterate over the raw logs and unpacked data for OwnerChanged events raised by the Gassponsor contract.
type GassponsorOwnerChangedIterator struct {
	Event *GassponsorOwnerChanged // Event containing the contract specifics and raw log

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
func (it *GassponsorOwnerChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorOwnerChanged)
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
		it.Event = new(GassponsorOwnerChanged)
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
func (it *GassponsorOwnerChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorOwnerChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorOwnerChanged represents a OwnerChanged event raised by the Gassponsor contract.
type GassponsorOwnerChanged struct {
	Previous common.Address
	Next     common.Address
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterOwnerChanged is a free log retrieval operation binding the contract event 0xb532073b38c83145e3e5135377a08bf9aab55bc0fd7c1179cd4fb995d2a5159c.
//
// Solidity: event OwnerChanged(address indexed previous, address indexed next)
func (_Gassponsor *GassponsorFilterer) FilterOwnerChanged(opts *bind.FilterOpts, previous []common.Address, next []common.Address) (*GassponsorOwnerChangedIterator, error) {

	var previousRule []interface{}
	for _, previousItem := range previous {
		previousRule = append(previousRule, previousItem)
	}
	var nextRule []interface{}
	for _, nextItem := range next {
		nextRule = append(nextRule, nextItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "OwnerChanged", previousRule, nextRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorOwnerChangedIterator{contract: _Gassponsor.contract, event: "OwnerChanged", logs: logs, sub: sub}, nil
}

// WatchOwnerChanged is a free log subscription operation binding the contract event 0xb532073b38c83145e3e5135377a08bf9aab55bc0fd7c1179cd4fb995d2a5159c.
//
// Solidity: event OwnerChanged(address indexed previous, address indexed next)
func (_Gassponsor *GassponsorFilterer) WatchOwnerChanged(opts *bind.WatchOpts, sink chan<- *GassponsorOwnerChanged, previous []common.Address, next []common.Address) (event.Subscription, error) {

	var previousRule []interface{}
	for _, previousItem := range previous {
		previousRule = append(previousRule, previousItem)
	}
	var nextRule []interface{}
	for _, nextItem := range next {
		nextRule = append(nextRule, nextItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "OwnerChanged", previousRule, nextRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorOwnerChanged)
				if err := _Gassponsor.contract.UnpackLog(event, "OwnerChanged", log); err != nil {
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

// ParseOwnerChanged is a log parse operation binding the contract event 0xb532073b38c83145e3e5135377a08bf9aab55bc0fd7c1179cd4fb995d2a5159c.
//
// Solidity: event OwnerChanged(address indexed previous, address indexed next)
func (_Gassponsor *GassponsorFilterer) ParseOwnerChanged(log types.Log) (*GassponsorOwnerChanged, error) {
	event := new(GassponsorOwnerChanged)
	if err := _Gassponsor.contract.UnpackLog(event, "OwnerChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorOwnerNominatedIterator is returned from FilterOwnerNominated and is used to iterate over the raw logs and unpacked data for OwnerNominated events raised by the Gassponsor contract.
type GassponsorOwnerNominatedIterator struct {
	Event *GassponsorOwnerNominated // Event containing the contract specifics and raw log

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
func (it *GassponsorOwnerNominatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorOwnerNominated)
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
		it.Event = new(GassponsorOwnerNominated)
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
func (it *GassponsorOwnerNominatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorOwnerNominatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorOwnerNominated represents a OwnerNominated event raised by the Gassponsor contract.
type GassponsorOwnerNominated struct {
	Next     common.Address
	ChangeId [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterOwnerNominated is a free log retrieval operation binding the contract event 0xeb60cfdbc007da1b3002535a69ea29457497af3071d1cb970c9aaed501acdfbc.
//
// Solidity: event OwnerNominated(address indexed next, bytes32 changeId)
func (_Gassponsor *GassponsorFilterer) FilterOwnerNominated(opts *bind.FilterOpts, next []common.Address) (*GassponsorOwnerNominatedIterator, error) {

	var nextRule []interface{}
	for _, nextItem := range next {
		nextRule = append(nextRule, nextItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "OwnerNominated", nextRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorOwnerNominatedIterator{contract: _Gassponsor.contract, event: "OwnerNominated", logs: logs, sub: sub}, nil
}

// WatchOwnerNominated is a free log subscription operation binding the contract event 0xeb60cfdbc007da1b3002535a69ea29457497af3071d1cb970c9aaed501acdfbc.
//
// Solidity: event OwnerNominated(address indexed next, bytes32 changeId)
func (_Gassponsor *GassponsorFilterer) WatchOwnerNominated(opts *bind.WatchOpts, sink chan<- *GassponsorOwnerNominated, next []common.Address) (event.Subscription, error) {

	var nextRule []interface{}
	for _, nextItem := range next {
		nextRule = append(nextRule, nextItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "OwnerNominated", nextRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorOwnerNominated)
				if err := _Gassponsor.contract.UnpackLog(event, "OwnerNominated", log); err != nil {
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

// ParseOwnerNominated is a log parse operation binding the contract event 0xeb60cfdbc007da1b3002535a69ea29457497af3071d1cb970c9aaed501acdfbc.
//
// Solidity: event OwnerNominated(address indexed next, bytes32 changeId)
func (_Gassponsor *GassponsorFilterer) ParseOwnerNominated(log types.Log) (*GassponsorOwnerNominated, error) {
	event := new(GassponsorOwnerNominated)
	if err := _Gassponsor.contract.UnpackLog(event, "OwnerNominated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorRelaySetIterator is returned from FilterRelaySet and is used to iterate over the raw logs and unpacked data for RelaySet events raised by the Gassponsor contract.
type GassponsorRelaySetIterator struct {
	Event *GassponsorRelaySet // Event containing the contract specifics and raw log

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
func (it *GassponsorRelaySetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorRelaySet)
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
		it.Event = new(GassponsorRelaySet)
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
func (it *GassponsorRelaySetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorRelaySetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorRelaySet represents a RelaySet event raised by the Gassponsor contract.
type GassponsorRelaySet struct {
	Relay   common.Address
	Allowed bool
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterRelaySet is a free log retrieval operation binding the contract event 0xf1a9c06ecd6e47e4f5e6a4197adb647f1b139f771d37607de489ab3d30562315.
//
// Solidity: event RelaySet(address indexed relay, bool allowed)
func (_Gassponsor *GassponsorFilterer) FilterRelaySet(opts *bind.FilterOpts, relay []common.Address) (*GassponsorRelaySetIterator, error) {

	var relayRule []interface{}
	for _, relayItem := range relay {
		relayRule = append(relayRule, relayItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "RelaySet", relayRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorRelaySetIterator{contract: _Gassponsor.contract, event: "RelaySet", logs: logs, sub: sub}, nil
}

// WatchRelaySet is a free log subscription operation binding the contract event 0xf1a9c06ecd6e47e4f5e6a4197adb647f1b139f771d37607de489ab3d30562315.
//
// Solidity: event RelaySet(address indexed relay, bool allowed)
func (_Gassponsor *GassponsorFilterer) WatchRelaySet(opts *bind.WatchOpts, sink chan<- *GassponsorRelaySet, relay []common.Address) (event.Subscription, error) {

	var relayRule []interface{}
	for _, relayItem := range relay {
		relayRule = append(relayRule, relayItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "RelaySet", relayRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorRelaySet)
				if err := _Gassponsor.contract.UnpackLog(event, "RelaySet", log); err != nil {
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

// ParseRelaySet is a log parse operation binding the contract event 0xf1a9c06ecd6e47e4f5e6a4197adb647f1b139f771d37607de489ab3d30562315.
//
// Solidity: event RelaySet(address indexed relay, bool allowed)
func (_Gassponsor *GassponsorFilterer) ParseRelaySet(log types.Log) (*GassponsorRelaySet, error) {
	event := new(GassponsorRelaySet)
	if err := _Gassponsor.contract.UnpackLog(event, "RelaySet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorSetupEndedIterator is returned from FilterSetupEnded and is used to iterate over the raw logs and unpacked data for SetupEnded events raised by the Gassponsor contract.
type GassponsorSetupEndedIterator struct {
	Event *GassponsorSetupEnded // Event containing the contract specifics and raw log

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
func (it *GassponsorSetupEndedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorSetupEnded)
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
		it.Event = new(GassponsorSetupEnded)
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
func (it *GassponsorSetupEndedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorSetupEndedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorSetupEnded represents a SetupEnded event raised by the Gassponsor contract.
type GassponsorSetupEnded struct {
	Raw types.Log // Blockchain specific contextual infos
}

// FilterSetupEnded is a free log retrieval operation binding the contract event 0x4561e408b30894cd21d5f1fd3537df4eaeeb0d29d095b57e81b7813dba3b644f.
//
// Solidity: event SetupEnded()
func (_Gassponsor *GassponsorFilterer) FilterSetupEnded(opts *bind.FilterOpts) (*GassponsorSetupEndedIterator, error) {

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "SetupEnded")
	if err != nil {
		return nil, err
	}
	return &GassponsorSetupEndedIterator{contract: _Gassponsor.contract, event: "SetupEnded", logs: logs, sub: sub}, nil
}

// WatchSetupEnded is a free log subscription operation binding the contract event 0x4561e408b30894cd21d5f1fd3537df4eaeeb0d29d095b57e81b7813dba3b644f.
//
// Solidity: event SetupEnded()
func (_Gassponsor *GassponsorFilterer) WatchSetupEnded(opts *bind.WatchOpts, sink chan<- *GassponsorSetupEnded) (event.Subscription, error) {

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "SetupEnded")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorSetupEnded)
				if err := _Gassponsor.contract.UnpackLog(event, "SetupEnded", log); err != nil {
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

// ParseSetupEnded is a log parse operation binding the contract event 0x4561e408b30894cd21d5f1fd3537df4eaeeb0d29d095b57e81b7813dba3b644f.
//
// Solidity: event SetupEnded()
func (_Gassponsor *GassponsorFilterer) ParseSetupEnded(log types.Log) (*GassponsorSetupEnded, error) {
	event := new(GassponsorSetupEnded)
	if err := _Gassponsor.contract.UnpackLog(event, "SetupEnded", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// GassponsorSponsoredIterator is returned from FilterSponsored and is used to iterate over the raw logs and unpacked data for Sponsored events raised by the Gassponsor contract.
type GassponsorSponsoredIterator struct {
	Event *GassponsorSponsored // Event containing the contract specifics and raw log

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
func (it *GassponsorSponsoredIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(GassponsorSponsored)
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
		it.Event = new(GassponsorSponsored)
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
func (it *GassponsorSponsoredIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *GassponsorSponsoredIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// GassponsorSponsored represents a Sponsored event raised by the Gassponsor contract.
type GassponsorSponsored struct {
	Relay    common.Address
	Target   common.Address
	Selector [4]byte
	User     common.Address
	Nonce    [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterSponsored is a free log retrieval operation binding the contract event 0xb3bb70d0d151761d68d146070c47284f59b783d84372a9758a24f819a6cbcd56.
//
// Solidity: event Sponsored(address indexed relay, address indexed target, bytes4 indexed selector, address user, bytes32 nonce)
func (_Gassponsor *GassponsorFilterer) FilterSponsored(opts *bind.FilterOpts, relay []common.Address, target []common.Address, selector [][4]byte) (*GassponsorSponsoredIterator, error) {

	var relayRule []interface{}
	for _, relayItem := range relay {
		relayRule = append(relayRule, relayItem)
	}
	var targetRule []interface{}
	for _, targetItem := range target {
		targetRule = append(targetRule, targetItem)
	}
	var selectorRule []interface{}
	for _, selectorItem := range selector {
		selectorRule = append(selectorRule, selectorItem)
	}

	logs, sub, err := _Gassponsor.contract.FilterLogs(opts, "Sponsored", relayRule, targetRule, selectorRule)
	if err != nil {
		return nil, err
	}
	return &GassponsorSponsoredIterator{contract: _Gassponsor.contract, event: "Sponsored", logs: logs, sub: sub}, nil
}

// WatchSponsored is a free log subscription operation binding the contract event 0xb3bb70d0d151761d68d146070c47284f59b783d84372a9758a24f819a6cbcd56.
//
// Solidity: event Sponsored(address indexed relay, address indexed target, bytes4 indexed selector, address user, bytes32 nonce)
func (_Gassponsor *GassponsorFilterer) WatchSponsored(opts *bind.WatchOpts, sink chan<- *GassponsorSponsored, relay []common.Address, target []common.Address, selector [][4]byte) (event.Subscription, error) {

	var relayRule []interface{}
	for _, relayItem := range relay {
		relayRule = append(relayRule, relayItem)
	}
	var targetRule []interface{}
	for _, targetItem := range target {
		targetRule = append(targetRule, targetItem)
	}
	var selectorRule []interface{}
	for _, selectorItem := range selector {
		selectorRule = append(selectorRule, selectorItem)
	}

	logs, sub, err := _Gassponsor.contract.WatchLogs(opts, "Sponsored", relayRule, targetRule, selectorRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(GassponsorSponsored)
				if err := _Gassponsor.contract.UnpackLog(event, "Sponsored", log); err != nil {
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

// ParseSponsored is a log parse operation binding the contract event 0xb3bb70d0d151761d68d146070c47284f59b783d84372a9758a24f819a6cbcd56.
//
// Solidity: event Sponsored(address indexed relay, address indexed target, bytes4 indexed selector, address user, bytes32 nonce)
func (_Gassponsor *GassponsorFilterer) ParseSponsored(log types.Log) (*GassponsorSponsored, error) {
	event := new(GassponsorSponsored)
	if err := _Gassponsor.contract.UnpackLog(event, "Sponsored", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
