// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";

/// @notice The store's signatures for each order state it acts in. The Go and TypeScript libraries check the same
/// file; `order-actions.vectors` keeps the Locked ones under their earlier names.
contract OrderStoreActionVectorTest is Test {
    address internal constant TOKEN = address(0x1001);
    address internal constant ESCROW = address(0x1002);

    function testStoreActionVectorsMatchTheContract() public {
        vm.chainId(8283);
        vm.warp(1_800_000_000);
        deployCodeTo("TestUSDC3009.sol:TestUSDC3009", abi.encode(address(this)), TOKEN);
        deployCodeTo("OrderEscrow.sol:OrderEscrow", abi.encode(TOKEN, address(this), address(this)), ESCROW);
        OrderEscrow escrow = OrderEscrow(ESCROW);
        bytes32 merchantId = bytes32(uint256(7));
        bytes32 orderId = bytes32(uint256(5));
        bytes32 delivered = escrow.DELIVERY_TYPEHASH();
        bytes32 cancel = escrow.CANCEL_TYPEHASH();
        assertEq(
            vm.readFile("../../packages/protocol/v2/testdata/order-store-actions.vectors"),
            string.concat(
                line("delivered-1", escrow.storeActionDigest(delivered, merchantId, orderId, OrderEscrow.State.Locked)),
                line("cancel-1", escrow.storeActionDigest(cancel, merchantId, orderId, OrderEscrow.State.Locked)),
                line("cancel-2", escrow.storeActionDigest(cancel, merchantId, orderId, OrderEscrow.State.Delivered)),
                line("cancel-3", escrow.storeActionDigest(cancel, merchantId, orderId, OrderEscrow.State.Disputed))
            ),
            "regenerate the vector"
        );
    }

    function line(string memory name, bytes32 value) private pure returns (string memory) {
        return string.concat(name, "=", vm.toString(value), "\n");
    }
}
