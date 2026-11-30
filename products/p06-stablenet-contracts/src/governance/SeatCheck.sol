// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

/// @title Records that a wallet contract has sent a transaction.
/// @notice Before a governor, owner or arbiter seat is handed to a wallet contract, that wallet sends `confirm()`
/// here once. The deployment scripts refuse a seat that has not, so a seat given to a contract that can never send a
/// transaction (a mistyped address with code, a token, a contract without a way to call out) is caught before the
/// system is deployed.
///
/// It does not check how the wallet decides: a wallet with one signer confirms as well as one with a quorum of
/// several. It works with any wallet that can send a call, and depends on no wallet's code.
contract SeatCheck {
    /// The block in which each wallet confirmed; zero for one that never did.
    mapping(address seat => uint256 blockNumber) public confirmedAt;

    event Confirmed(address indexed seat, uint256 blockNumber);

    /// A key needs no confirmation, and a contract still being created cannot answer for itself later.
    error NotAWalletContract();

    function confirm() external {
        if (msg.sender.code.length == 0) revert NotAWalletContract();
        confirmedAt[msg.sender] = block.number;
        emit Confirmed(msg.sender, block.number);
    }

    function confirmed(address seat) external view returns (bool) {
        return confirmedAt[seat] != 0;
    }
}
