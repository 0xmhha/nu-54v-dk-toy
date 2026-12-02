// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package fixedrateprovider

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

// FixedrateproviderMetaData contains all meta data concerning the Fixedrateprovider contract.
var FixedrateproviderMetaData = &bind.MetaData{
	ABI: "[{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"rate_\",\"type\":\"uint256\"},{\"internalType\":\"string\",\"name\":\"name_\",\"type\":\"string\"}],\"stateMutability\":\"nonpayable\",\"type\":\"constructor\"},{\"inputs\":[],\"name\":\"latestRate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"},{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"},{\"internalType\":\"string\",\"name\":\"\",\"type\":\"string\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"name\",\"outputs\":[{\"internalType\":\"string\",\"name\":\"\",\"type\":\"string\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"rate\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"setAt\",\"outputs\":[{\"internalType\":\"uint64\",\"name\":\"\",\"type\":\"uint64\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"wonAmount\",\"type\":\"uint256\"}],\"name\":\"usdcFor\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[{\"internalType\":\"uint256\",\"name\":\"usdcAmount\",\"type\":\"uint256\"}],\"name\":\"wonFor\",\"outputs\":[{\"internalType\":\"uint256\",\"name\":\"\",\"type\":\"uint256\"}],\"stateMutability\":\"view\",\"type\":\"function\"},{\"inputs\":[],\"name\":\"InvalidRate\",\"type\":\"error\"}]",
}

// FixedrateproviderABI is the input ABI used to generate the binding from.
// Deprecated: Use FixedrateproviderMetaData.ABI instead.
var FixedrateproviderABI = FixedrateproviderMetaData.ABI

// Fixedrateprovider is an auto generated Go binding around an Ethereum contract.
type Fixedrateprovider struct {
	FixedrateproviderCaller     // Read-only binding to the contract
	FixedrateproviderTransactor // Write-only binding to the contract
	FixedrateproviderFilterer   // Log filterer for contract events
}

// FixedrateproviderCaller is an auto generated read-only Go binding around an Ethereum contract.
type FixedrateproviderCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// FixedrateproviderTransactor is an auto generated write-only Go binding around an Ethereum contract.
type FixedrateproviderTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// FixedrateproviderFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type FixedrateproviderFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// FixedrateproviderSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type FixedrateproviderSession struct {
	Contract     *Fixedrateprovider // Generic contract binding to set the session for
	CallOpts     bind.CallOpts      // Call options to use throughout this session
	TransactOpts bind.TransactOpts  // Transaction auth options to use throughout this session
}

// FixedrateproviderCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type FixedrateproviderCallerSession struct {
	Contract *FixedrateproviderCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts            // Call options to use throughout this session
}

// FixedrateproviderTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type FixedrateproviderTransactorSession struct {
	Contract     *FixedrateproviderTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts            // Transaction auth options to use throughout this session
}

// FixedrateproviderRaw is an auto generated low-level Go binding around an Ethereum contract.
type FixedrateproviderRaw struct {
	Contract *Fixedrateprovider // Generic contract binding to access the raw methods on
}

// FixedrateproviderCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type FixedrateproviderCallerRaw struct {
	Contract *FixedrateproviderCaller // Generic read-only contract binding to access the raw methods on
}

// FixedrateproviderTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type FixedrateproviderTransactorRaw struct {
	Contract *FixedrateproviderTransactor // Generic write-only contract binding to access the raw methods on
}

// NewFixedrateprovider creates a new instance of Fixedrateprovider, bound to a specific deployed contract.
func NewFixedrateprovider(address common.Address, backend bind.ContractBackend) (*Fixedrateprovider, error) {
	contract, err := bindFixedrateprovider(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Fixedrateprovider{FixedrateproviderCaller: FixedrateproviderCaller{contract: contract}, FixedrateproviderTransactor: FixedrateproviderTransactor{contract: contract}, FixedrateproviderFilterer: FixedrateproviderFilterer{contract: contract}}, nil
}

// NewFixedrateproviderCaller creates a new read-only instance of Fixedrateprovider, bound to a specific deployed contract.
func NewFixedrateproviderCaller(address common.Address, caller bind.ContractCaller) (*FixedrateproviderCaller, error) {
	contract, err := bindFixedrateprovider(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &FixedrateproviderCaller{contract: contract}, nil
}

// NewFixedrateproviderTransactor creates a new write-only instance of Fixedrateprovider, bound to a specific deployed contract.
func NewFixedrateproviderTransactor(address common.Address, transactor bind.ContractTransactor) (*FixedrateproviderTransactor, error) {
	contract, err := bindFixedrateprovider(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &FixedrateproviderTransactor{contract: contract}, nil
}

// NewFixedrateproviderFilterer creates a new log filterer instance of Fixedrateprovider, bound to a specific deployed contract.
func NewFixedrateproviderFilterer(address common.Address, filterer bind.ContractFilterer) (*FixedrateproviderFilterer, error) {
	contract, err := bindFixedrateprovider(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &FixedrateproviderFilterer{contract: contract}, nil
}

// bindFixedrateprovider binds a generic wrapper to an already deployed contract.
func bindFixedrateprovider(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := FixedrateproviderMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Fixedrateprovider *FixedrateproviderRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Fixedrateprovider.Contract.FixedrateproviderCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Fixedrateprovider *FixedrateproviderRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Fixedrateprovider.Contract.FixedrateproviderTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Fixedrateprovider *FixedrateproviderRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Fixedrateprovider.Contract.FixedrateproviderTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Fixedrateprovider *FixedrateproviderCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Fixedrateprovider.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Fixedrateprovider *FixedrateproviderTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Fixedrateprovider.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Fixedrateprovider *FixedrateproviderTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Fixedrateprovider.Contract.contract.Transact(opts, method, params...)
}

// LatestRate is a free data retrieval call binding the contract method 0x9ef4ca08.
//
// Solidity: function latestRate() view returns(uint256, uint64, string)
func (_Fixedrateprovider *FixedrateproviderCaller) LatestRate(opts *bind.CallOpts) (*big.Int, uint64, string, error) {
	var out []interface{}
	err := _Fixedrateprovider.contract.Call(opts, &out, "latestRate")

	if err != nil {
		return *new(*big.Int), *new(uint64), *new(string), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)
	out1 := *abi.ConvertType(out[1], new(uint64)).(*uint64)
	out2 := *abi.ConvertType(out[2], new(string)).(*string)

	return out0, out1, out2, err

}

// LatestRate is a free data retrieval call binding the contract method 0x9ef4ca08.
//
// Solidity: function latestRate() view returns(uint256, uint64, string)
func (_Fixedrateprovider *FixedrateproviderSession) LatestRate() (*big.Int, uint64, string, error) {
	return _Fixedrateprovider.Contract.LatestRate(&_Fixedrateprovider.CallOpts)
}

// LatestRate is a free data retrieval call binding the contract method 0x9ef4ca08.
//
// Solidity: function latestRate() view returns(uint256, uint64, string)
func (_Fixedrateprovider *FixedrateproviderCallerSession) LatestRate() (*big.Int, uint64, string, error) {
	return _Fixedrateprovider.Contract.LatestRate(&_Fixedrateprovider.CallOpts)
}

// Name is a free data retrieval call binding the contract method 0x06fdde03.
//
// Solidity: function name() view returns(string)
func (_Fixedrateprovider *FixedrateproviderCaller) Name(opts *bind.CallOpts) (string, error) {
	var out []interface{}
	err := _Fixedrateprovider.contract.Call(opts, &out, "name")

	if err != nil {
		return *new(string), err
	}

	out0 := *abi.ConvertType(out[0], new(string)).(*string)

	return out0, err

}

// Name is a free data retrieval call binding the contract method 0x06fdde03.
//
// Solidity: function name() view returns(string)
func (_Fixedrateprovider *FixedrateproviderSession) Name() (string, error) {
	return _Fixedrateprovider.Contract.Name(&_Fixedrateprovider.CallOpts)
}

// Name is a free data retrieval call binding the contract method 0x06fdde03.
//
// Solidity: function name() view returns(string)
func (_Fixedrateprovider *FixedrateproviderCallerSession) Name() (string, error) {
	return _Fixedrateprovider.Contract.Name(&_Fixedrateprovider.CallOpts)
}

// Rate is a free data retrieval call binding the contract method 0x2c4e722e.
//
// Solidity: function rate() view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderCaller) Rate(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _Fixedrateprovider.contract.Call(opts, &out, "rate")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// Rate is a free data retrieval call binding the contract method 0x2c4e722e.
//
// Solidity: function rate() view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderSession) Rate() (*big.Int, error) {
	return _Fixedrateprovider.Contract.Rate(&_Fixedrateprovider.CallOpts)
}

// Rate is a free data retrieval call binding the contract method 0x2c4e722e.
//
// Solidity: function rate() view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderCallerSession) Rate() (*big.Int, error) {
	return _Fixedrateprovider.Contract.Rate(&_Fixedrateprovider.CallOpts)
}

// SetAt is a free data retrieval call binding the contract method 0x5248eb53.
//
// Solidity: function setAt() view returns(uint64)
func (_Fixedrateprovider *FixedrateproviderCaller) SetAt(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Fixedrateprovider.contract.Call(opts, &out, "setAt")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// SetAt is a free data retrieval call binding the contract method 0x5248eb53.
//
// Solidity: function setAt() view returns(uint64)
func (_Fixedrateprovider *FixedrateproviderSession) SetAt() (uint64, error) {
	return _Fixedrateprovider.Contract.SetAt(&_Fixedrateprovider.CallOpts)
}

// SetAt is a free data retrieval call binding the contract method 0x5248eb53.
//
// Solidity: function setAt() view returns(uint64)
func (_Fixedrateprovider *FixedrateproviderCallerSession) SetAt() (uint64, error) {
	return _Fixedrateprovider.Contract.SetAt(&_Fixedrateprovider.CallOpts)
}

// UsdcFor is a free data retrieval call binding the contract method 0xee8b97b8.
//
// Solidity: function usdcFor(uint256 wonAmount) view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderCaller) UsdcFor(opts *bind.CallOpts, wonAmount *big.Int) (*big.Int, error) {
	var out []interface{}
	err := _Fixedrateprovider.contract.Call(opts, &out, "usdcFor", wonAmount)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// UsdcFor is a free data retrieval call binding the contract method 0xee8b97b8.
//
// Solidity: function usdcFor(uint256 wonAmount) view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderSession) UsdcFor(wonAmount *big.Int) (*big.Int, error) {
	return _Fixedrateprovider.Contract.UsdcFor(&_Fixedrateprovider.CallOpts, wonAmount)
}

// UsdcFor is a free data retrieval call binding the contract method 0xee8b97b8.
//
// Solidity: function usdcFor(uint256 wonAmount) view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderCallerSession) UsdcFor(wonAmount *big.Int) (*big.Int, error) {
	return _Fixedrateprovider.Contract.UsdcFor(&_Fixedrateprovider.CallOpts, wonAmount)
}

// WonFor is a free data retrieval call binding the contract method 0x1e8683fa.
//
// Solidity: function wonFor(uint256 usdcAmount) view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderCaller) WonFor(opts *bind.CallOpts, usdcAmount *big.Int) (*big.Int, error) {
	var out []interface{}
	err := _Fixedrateprovider.contract.Call(opts, &out, "wonFor", usdcAmount)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// WonFor is a free data retrieval call binding the contract method 0x1e8683fa.
//
// Solidity: function wonFor(uint256 usdcAmount) view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderSession) WonFor(usdcAmount *big.Int) (*big.Int, error) {
	return _Fixedrateprovider.Contract.WonFor(&_Fixedrateprovider.CallOpts, usdcAmount)
}

// WonFor is a free data retrieval call binding the contract method 0x1e8683fa.
//
// Solidity: function wonFor(uint256 usdcAmount) view returns(uint256)
func (_Fixedrateprovider *FixedrateproviderCallerSession) WonFor(usdcAmount *big.Int) (*big.Int, error) {
	return _Fixedrateprovider.Contract.WonFor(&_Fixedrateprovider.CallOpts, usdcAmount)
}
