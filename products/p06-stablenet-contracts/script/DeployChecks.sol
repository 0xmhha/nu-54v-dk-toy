// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Script} from "forge-std/Script.sol";
import {SeatCheck} from "../src/governance/SeatCheck.sol";

/// Input checks the deployment scripts share. Reading the roles back after deployment only proves that the chain holds
/// the inputs; these refuse inputs that are wrong before anything is sent.
abstract contract DeployChecks is Script {
    /// The contracts of the system that are already deployed, given by address. Their seats are read from the chain,
    /// not typed: each new seat is compared with them, so one address cannot hold a seat in two contracts.
    struct System {
        address[] tokens; // NU54_SYSTEM_TOKENS: the test tokens (tUSDC, tUSDT, tKRWC, TestKRW3009), for their owners
        address settlement; // NU54_SYSTEM_SETTLEMENT: the SettlementV2, for its governor
        address[] escrows; // NU54_SYSTEM_ESCROWS: OrderEscrows, for their governor, arbiter and token owner
        address sponsor; // NU54_SYSTEM_SPONSOR: a GasSponsor, for its owner
        address[] relays; // NU54_SYSTEM_RELAYS: that sponsor's relays, each checked with `relays(relay)`
    }

    /// One seat: who holds it, what it is, and the contract it belongs to (`THIS_RUN` for the run's own seats).
    struct Seat {
        address account;
        string role;
        address source;
    }

    address internal constant THIS_RUN = address(type(uint160).max);
    string internal constant DEPLOYER = "deployer";
    string internal constant ESCROW_GOVERNOR = "escrow governor";
    string internal constant ESCROW_ARBITER = "escrow arbiter";
    string internal constant TOKEN_OWNER = "token owner";
    string internal constant CONTRACT = "a contract of the system";

    function _systemFromEnv() internal view returns (System memory system) {
        system.tokens = vm.envOr("NU54_SYSTEM_TOKENS", ",", new address[](0));
        system.settlement = vm.envOr("NU54_SYSTEM_SETTLEMENT", address(0));
        system.escrows = vm.envOr("NU54_SYSTEM_ESCROWS", ",", new address[](0));
        system.sponsor = vm.envOr("NU54_SYSTEM_SPONSOR", address(0));
        system.relays = vm.envOr("NU54_SYSTEM_RELAYS", ",", new address[](0));
    }

    /// The contracts deployed in the steps before this one must be given. Only a local or test run
    /// (`NU54_ALLOW_KEY_SEATS=true`) may leave them out.
    function _requireSystem(System memory system, bool allowKey, bool settlementDeployed) internal pure {
        if (allowKey) return;
        require(system.tokens.length != 0, "NU54_SYSTEM_TOKENS missing: give the deployed test tokens");
        require(
            !settlementDeployed || system.settlement != address(0),
            "NU54_SYSTEM_SETTLEMENT missing: give the deployed SettlementV2"
        );
    }

    /// Reads every seat of the deployed system from the chain.
    function _systemSeats(System memory system) internal view returns (Seat[] memory seats) {
        seats = new Seat[](2 * system.tokens.length + 2 + 5 * system.escrows.length + 2 + system.relays.length);
        uint256 n;
        for (uint256 i; i < system.tokens.length; i++) {
            address token = system.tokens[i];
            require(token.code.length != 0, "a system token has no code");
            address owner = _ownerOf(token);
            require(owner != address(0), "a system token has no owner");
            seats[n++] = Seat(owner, TOKEN_OWNER, token);
            seats[n++] = Seat(token, CONTRACT, token);
        }
        if (system.settlement != address(0)) {
            address settlement = system.settlement;
            require(
                _answers(settlement, abi.encodeWithSignature("governor()"))
                    && _answers(settlement, abi.encodeWithSignature("directEnabled()")),
                "NU54_SYSTEM_SETTLEMENT is not a SettlementV2"
            );
            seats[n++] = Seat(_addressOf(settlement, "governor()"), "SettlementV2 governor", settlement);
            seats[n++] = Seat(settlement, CONTRACT, settlement);
        }
        for (uint256 i; i < system.escrows.length; i++) {
            address escrow = system.escrows[i];
            require(_isOrderEscrow(escrow), "a system escrow is not an OrderEscrow");
            address asset = _addressOf(escrow, "asset()");
            seats[n++] = Seat(_addressOf(escrow, "governor()"), ESCROW_GOVERNOR, escrow);
            seats[n++] = Seat(_addressOf(escrow, "arbiter()"), ESCROW_ARBITER, escrow);
            seats[n++] = Seat(_ownerOf(asset), TOKEN_OWNER, asset);
            seats[n++] = Seat(asset, CONTRACT, asset);
            seats[n++] = Seat(escrow, CONTRACT, escrow);
        }
        if (system.sponsor != address(0)) {
            address sponsor = system.sponsor;
            require(
                _answers(sponsor, abi.encodeWithSignature("owner()"))
                    && _answers(sponsor, abi.encodeWithSignature("setupOpen()")),
                "NU54_SYSTEM_SPONSOR is not a GasSponsor"
            );
            seats[n++] = Seat(_addressOf(sponsor, "owner()"), "sponsor owner", sponsor);
            seats[n++] = Seat(sponsor, CONTRACT, sponsor);
        }
        for (uint256 i; i < system.relays.length; i++) {
            require(system.sponsor != address(0), "NU54_SYSTEM_RELAYS needs NU54_SYSTEM_SPONSOR");
            address relay = system.relays[i];
            require(
                uint256(_word(system.sponsor, abi.encodeWithSignature("relays(address)", relay))) == 1,
                "a system relay is not a relay of NU54_SYSTEM_SPONSOR"
            );
            seats[n++] = Seat(relay, "sponsor relay", system.sponsor);
        }
    }

    /// Refuses a seat of this run that another seat of this run or of the deployed system also holds. The design
    /// allows one overlap: the escrows of one operator share their governor and their arbiter. A local or test run
    /// (`NU54_ALLOW_KEY_SEATS=true`) may also broadcast with a key that holds a seat of another contract.
    function _refuseShared(Seat[] memory fresh, Seat[] memory existing, bool allowKey) internal pure {
        for (uint256 i; i < fresh.length; i++) {
            if (fresh[i].account == address(0)) continue;
            for (uint256 j; j < i; j++) {
                _refuseOne(fresh[i], fresh[j]);
            }
            if (allowKey && _same(fresh[i].role, DEPLOYER)) continue;
            for (uint256 j; j < existing.length; j++) {
                _refuseOne(fresh[i], existing[j]);
            }
        }
    }

    function _refuseOne(Seat memory a, Seat memory b) private pure {
        if (a.account != b.account || !_same(a.role, b.role)) {
            require(a.account != b.account, string.concat("one address holds two seats: ", a.role, " and ", b.role));
            return;
        }
        // The same role: the same seat read twice, or the escrows of one operator.
        require(
            a.source == b.source || _same(a.role, ESCROW_GOVERNOR) || _same(a.role, ESCROW_ARBITER),
            string.concat("one address holds two seats: ", a.role, " of two contracts")
        );
    }

    function _same(string memory a, string memory b) internal pure returns (bool) {
        return keccak256(bytes(a)) == keccak256(bytes(b));
    }

    /// Only an OrderEscrow answers this view with its order lock type.
    function _isOrderEscrow(address target) internal view returns (bool) {
        return _word(target, abi.encodeWithSignature("LOCK_TYPEHASH()"))
            == keccak256("OrderLock(bytes32 quoteDigest,address confirmer)");
    }

    function _addressOf(address target, string memory view_) internal view returns (address) {
        return address(uint160(uint256(_word(target, abi.encodeWithSignature(view_)))));
    }

    /// A governor, owner or arbiter seat is a wallet contract that has been seen sending a transaction: it sent
    /// `confirm()` to the SeatCheck at `seatCheck` (`NU54_SEAT_CHECK`) before this run. That proves the wallet can act,
    /// not how many signers it needs: a wallet with one signer passes too. A key is accepted, and no confirmation is
    /// asked for, only when the run says so (`NU54_ALLOW_KEY_SEATS=true`, for local and test runs).
    function _seat(address account, bool allowKey, address seatCheck, string memory name) internal view {
        require(account != address(0), string.concat(name, " missing"));
        if (allowKey) return;
        require(account.code.length != 0, string.concat(name, " has no code: give the multisig address"));
        _isSeatCheck(seatCheck);
        require(
            SeatCheck(seatCheck).confirmed(account),
            string.concat(name, " has not confirmed: send confirm() to the SeatCheck from that wallet")
        );
    }

    /// The SeatCheck is the contract of this repository, compared by its code, so a look-alike that confirms every
    /// address is refused.
    function _isSeatCheck(address seatCheck) internal view {
        require(
            seatCheck.code.length != 0 && keccak256(seatCheck.code) == keccak256(type(SeatCheck).runtimeCode),
            "NU54_SEAT_CHECK is not a SeatCheck"
        );
    }

    /// Whether `target` answers the view `call` with one 32-byte word.
    function _answers(address target, bytes memory call) internal view returns (bool) {
        if (target.code.length == 0) return false;
        (bool ok, bytes memory answer) = target.staticcall(call);
        return ok && answer.length == 32;
    }

    function _word(address target, bytes memory call) internal view returns (bytes32 word) {
        (bool ok, bytes memory answer) = target.staticcall(call);
        if (ok && answer.length == 32) word = abi.decode(answer, (bytes32));
    }

    /// The owner a test token reports, or zero when it has none.
    function _ownerOf(address token) internal view returns (address) {
        return address(uint160(uint256(_word(token, abi.encodeWithSignature("owner()")))));
    }

    function _contains(address[] memory list, address item) internal pure returns (bool) {
        for (uint256 i; i < list.length; i++) {
            if (list[i] == item) return true;
        }
        return false;
    }

    function _append(address[] memory list, address item) internal pure returns (address[] memory longer) {
        longer = new address[](list.length + 1);
        for (uint256 i; i < list.length; i++) {
            longer[i] = list[i];
        }
        longer[list.length] = item;
    }
}
