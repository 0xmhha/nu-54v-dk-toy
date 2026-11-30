// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Script} from "forge-std/Script.sol";
import {SeatCheck} from "../src/governance/SeatCheck.sol";

/// Input checks the deployment scripts share. Reading the roles back after deployment only proves that the chain holds
/// the inputs; these refuse inputs that are wrong before anything is sent.
abstract contract DeployChecks is Script {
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

    /// Refuses one address in two seats.
    function _distinct(address[] memory seats) internal pure {
        for (uint256 i; i < seats.length; i++) {
            for (uint256 j; j < i; j++) {
                require(seats[i] == address(0) || seats[i] != seats[j], "one address holds two seats");
            }
        }
    }
}
