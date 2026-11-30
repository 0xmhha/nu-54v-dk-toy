// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {console2} from "forge-std/Script.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";
import {TestKRW3009} from "../src/test-token/TestKRW3009.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";
import {DeployChecks} from "./DeployChecks.sol";

/// Deploys the order escrows on the StableNet test network: one for the dollar test token and, when
/// NU54_KRW_OWNER is set, a new TestKRW3009 and one escrow for it. Then reads every role back.
///   NU54_ESCROW_DEPLOYER   the broadcasting account (keystore nu54-deploy-stablenet); holds no role afterwards
///   NU54_ESCROW_GOVERNOR   the governor seat: a multisig address
///   NU54_ESCROW_ARBITER    the arbiter seat: a multisig address other than the governor
///   NU54_ESCROW_USDC       the deployed TestUSDC3009: the asset of NU54_SYSTEM_SETTLEMENT
///   NU54_USDC_OWNER        the owner the token must report; the run also trusts the escrow as a sender with it (needs
///                          that keystore). Only a local or test run may leave it out (then no trust is set)
///   NU54_KRW_OWNER         optional: the owner of a new TestKRW3009 (its own seat, not shared with another token)
///   NU54_MERCHANT_ID, NU54_MERCHANT_SIGNER, NU54_MERCHANT_BENEFICIARY, NU54_MERCHANT_CONFIRM_WINDOW,
///   NU54_MERCHANT_DELIVERY_WINDOW
///                          optional: registers one new merchant on each escrow, sent by the governor. Only
///                          possible while the governor is a key this run can sign with; for a multisig
///                          leave it out and send `configureMerchant` from the multisig.
///   NU54_SEAT_CHECK        the SeatCheck (script/DeploySeatCheck.s.sol) the governor and the arbiter multisigs
///                          each sent `confirm()` to
///   NU54_SYSTEM_TOKENS, NU54_SYSTEM_SETTLEMENT
///                          the test tokens and the SettlementV2 deployed before; NU54_SYSTEM_ESCROWS,
///                          NU54_SYSTEM_SPONSOR and NU54_SYSTEM_RELAYS (DeployChecks) when those exist already
///   NU54_ALLOW_KEY_SEATS   optional, local and test runs only: accept keys as the governor and the arbiter, ask no
///                          confirmation, and allow the deployed contracts to be left out
/// The dollar token must take signed receipts (`receiveWithAuthorization`), and no address holds two seats: governor,
/// arbiter, the deployer and the two token owners are five different accounts, and none of them holds a seat of
/// another contract of the system. Only the escrows of one operator share their governor and their arbiter.
contract DeployOrderEscrow is DeployChecks {
    struct Merchant {
        bytes32 id;
        address signer;
        address beneficiary;
        uint32 confirmWindow;
        uint32 deliveryWindow;
    }

    struct Inputs {
        address deployer;
        address governor;
        address arbiter;
        address usdc;
        address usdcOwner; // zero: do not trust the escrow in the token
        address krwOwner; // zero: no won token and escrow
        Merchant merchant; // id zero: no merchant
        bool allowKeySeats;
        address seatCheck;
        System system;
    }

    struct Deployed {
        OrderEscrow usd;
        TestKRW3009 krw;
        OrderEscrow won;
    }

    function run() external returns (Deployed memory) {
        Merchant memory merchant;
        merchant.id = vm.envOr("NU54_MERCHANT_ID", bytes32(0));
        if (merchant.id != 0) {
            merchant.signer = vm.envAddress("NU54_MERCHANT_SIGNER");
            merchant.beneficiary = vm.envAddress("NU54_MERCHANT_BENEFICIARY");
            merchant.confirmWindow = uint32(vm.envUint("NU54_MERCHANT_CONFIRM_WINDOW"));
            merchant.deliveryWindow = uint32(vm.envUint("NU54_MERCHANT_DELIVERY_WINDOW"));
        }
        return deploy(
            Inputs({
                deployer: vm.envAddress("NU54_ESCROW_DEPLOYER"),
                governor: vm.envAddress("NU54_ESCROW_GOVERNOR"),
                arbiter: vm.envAddress("NU54_ESCROW_ARBITER"),
                usdc: vm.envAddress("NU54_ESCROW_USDC"),
                usdcOwner: vm.envOr("NU54_USDC_OWNER", address(0)),
                krwOwner: vm.envOr("NU54_KRW_OWNER", address(0)),
                merchant: merchant,
                allowKeySeats: vm.envOr("NU54_ALLOW_KEY_SEATS", false),
                seatCheck: vm.envOr("NU54_SEAT_CHECK", address(0)),
                system: _systemFromEnv()
            })
        );
    }

    function deploy(Inputs memory input) public returns (Deployed memory out) {
        require(block.chainid == 8283, "not the StableNet test network");
        address deployer = input.deployer;
        require(deployer != address(0) && input.governor != address(0) && input.arbiter != address(0), "role missing");
        require(input.governor != deployer && input.arbiter != deployer, "a seat is the deployer");
        require(input.arbiter != input.governor, "roles overlap");
        require(
            input.krwOwner == address(0) || (input.krwOwner != deployer && input.krwOwner != input.usdcOwner),
            "token owners overlap"
        );
        require(input.usdc.code.length != 0, "the dollar token has no code");
        _seat(input.governor, input.allowKeySeats, input.seatCheck, "governor");
        _seat(input.arbiter, input.allowKeySeats, input.seatCheck, "arbiter");
        // The escrow pulls each order with the wallet's signed receipt.
        require(
            _answers(input.usdc, abi.encodeWithSignature("RECEIVE_WITH_AUTHORIZATION_TYPEHASH()"))
                && _answers(input.usdc, abi.encodeWithSignature("DOMAIN_SEPARATOR()")),
            "the dollar token does not take signed receipts"
        );
        // The dollar token is the system's tUSDC: owned by the owner this operator gave, and the asset of the
        // SettlementV2 deployed before. A token of the same code deployed by anyone else is refused.
        require(
            input.allowKeySeats || input.usdcOwner != address(0), "NU54_USDC_OWNER missing: the dollar token's owner"
        );
        require(
            input.usdcOwner == address(0) || _ownerOf(input.usdc) == input.usdcOwner, "not the dollar token's owner"
        );
        require(
            input.system.settlement == address(0) || _addressOf(input.system.settlement, "asset()") == input.usdc,
            "the dollar token is not the asset of NU54_SYSTEM_SETTLEMENT"
        );
        // The new seats against each other and against every seat of the system deployed so far, read from the chain.
        // The two escrows of this run, and the escrows of this operator deployed before, share governor and arbiter.
        _requireSystem(input.system, input.allowKeySeats, true);
        Seat[] memory fresh = new Seat[](4);
        fresh[0] = Seat(input.governor, ESCROW_GOVERNOR, THIS_RUN);
        fresh[1] = Seat(input.arbiter, ESCROW_ARBITER, THIS_RUN);
        fresh[2] = Seat(input.krwOwner, TOKEN_OWNER, THIS_RUN);
        fresh[3] = Seat(deployer, DEPLOYER, THIS_RUN);
        input.system.tokens = _append(input.system.tokens, input.usdc);
        _refuseShared(fresh, _systemSeats(input.system), input.allowKeySeats);

        vm.startBroadcast(deployer);
        out.usd = new OrderEscrow(input.usdc, input.governor, input.arbiter);
        if (input.krwOwner != address(0)) {
            out.krw = new TestKRW3009(input.krwOwner);
            out.won = new OrderEscrow(address(out.krw), input.governor, input.arbiter);
        }
        vm.stopBroadcast();

        // The dollar token holds transfers to accounts in refusal mode; the escrow's payouts and refunds skip
        // that hold. The won token has no refusal mode.
        if (input.usdcOwner != address(0)) {
            TestUSDC3009 usdc = TestUSDC3009(input.usdc);
            vm.broadcast(input.usdcOwner);
            usdc.setTrustedSender(address(out.usd), true);
            require(usdc.trustedSender(address(out.usd)), "escrow not trusted");
        }
        if (input.merchant.id != 0) {
            _configure(out.usd, input);
            if (address(out.won) != address(0)) _configure(out.won, input);
        }

        _readBack(out.usd, input.usdc, input);
        console2.log("OrderEscrow (tUSDC)", address(out.usd));
        if (address(out.won) != address(0)) {
            require(out.krw.owner() == input.krwOwner, "won token owner differs");
            _readBack(out.won, address(out.krw), input);
            console2.log("TestKRW3009", address(out.krw));
            console2.log("OrderEscrow (tKRW)", address(out.won));
        }
    }

    function _configure(OrderEscrow escrow, Inputs memory input) private {
        Merchant memory m = input.merchant;
        vm.broadcast(input.governor);
        escrow.configureMerchant(m.id, m.signer, m.beneficiary, m.confirmWindow, m.deliveryWindow);
        (address signer, address beneficiary,,,,, bool active) = escrow.merchants(m.id);
        require(signer == m.signer && beneficiary == m.beneficiary && active, "merchant differs");
    }

    function _readBack(OrderEscrow escrow, address asset, Inputs memory input) private view {
        require(escrow.governor() == input.governor, "governor differs");
        require(escrow.pendingGovernor() == address(0), "a governor is nominated");
        require(escrow.arbiter() == input.arbiter, "arbiter differs");
        require(escrow.asset() == asset, "asset differs");
    }
}
