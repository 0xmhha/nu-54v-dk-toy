// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Script, console2} from "forge-std/Script.sol";
import {SeatCheck} from "../src/governance/SeatCheck.sol";

/// Deploys the SeatCheck on the StableNet test network, before any contract with a governor, owner or arbiter seat.
/// Every wallet that will hold such a seat then sends `confirm()` to it once, from the wallet itself (a multisig
/// proposes and executes that call like any other). The deployment scripts take its address as NU54_SEAT_CHECK and
/// refuse a seat that has not confirmed. A confirmation shows that the wallet can send a transaction; it does not
/// show how many signers the wallet needs.
///   script/testnet-forge.sh script/DeploySeatCheck.s.sol deploy-stablenet
contract DeploySeatCheck is Script {
    function run() external returns (SeatCheck seatCheck) {
        require(block.chainid == 8283, "not the StableNet test network");
        vm.broadcast();
        seatCheck = new SeatCheck();
        console2.log("SeatCheck", address(seatCheck));
        console2.log("each seat's wallet sends to it this call data (confirm()):");
        console2.logBytes(abi.encodeCall(SeatCheck.confirm, ()));
    }
}
