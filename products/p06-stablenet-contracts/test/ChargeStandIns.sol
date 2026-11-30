// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

/// @notice TEST STAND-IN. A 6-decimal dollar with a block list, the way Circle's USDC refuses to credit a blocked
/// account. Its signed transfer checks no signature: only how the money moves matters here. Never deployed
/// outside a test or a local chain.
contract BlockListDollar {
    enum Refusal {
        Reverts, // the way Circle's USDC refuses
        ReturnsFalse, // answers false and moves nothing
        BurnsGas // uses up all the gas it is given
    }

    bytes32 public constant RECEIVE_WITH_AUTHORIZATION_TYPEHASH = keccak256(
        "ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
    );
    uint8 public constant decimals = 6;
    Refusal public refusal;
    mapping(address => uint256) public balanceOf;
    mapping(address => bool) public isBlacklisted;

    function mint(address to, uint256 amount) external {
        balanceOf[to] += amount;
    }

    function setBlacklisted(address account, bool blocked) external {
        isBlacklisted[account] = blocked;
    }

    function setRefusal(Refusal refusal_) external {
        refusal = refusal_;
    }

    function transfer(address to, uint256 amount) external returns (bool) {
        if (isBlacklisted[msg.sender] || isBlacklisted[to]) {
            if (refusal == Refusal.ReturnsFalse) return false;
            if (refusal == Refusal.BurnsGas) {
                while (true) {}
            }
            revert("Blacklistable: account is blacklisted");
        }
        _move(msg.sender, to, amount);
        return true;
    }

    function receiveWithAuthorization(
        address from,
        address to,
        uint256 value,
        uint256,
        uint256,
        bytes32,
        uint8,
        bytes32,
        bytes32
    ) external {
        require(msg.sender == to, "caller must be the payee");
        _move(from, to, value);
    }

    function _move(address from, address to, uint256 amount) private {
        balanceOf[from] -= amount;
        balanceOf[to] += amount;
    }
}

/// @notice TEST STAND-IN. A 6-decimal dollar that shows and moves the same balances at a second address, as a
/// token with two entry points does. Its signed transfer checks no signature. Never deployed outside a test or
/// a local chain.
contract TwoDoorDollar {
    bytes32 public constant RECEIVE_WITH_AUTHORIZATION_TYPEHASH = keccak256(
        "ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
    );
    uint8 public constant decimals = 6;
    address public immutable second;
    mapping(address => uint256) public balanceOf;

    constructor() {
        second = address(new SecondDoor(this));
    }

    function mint(address to, uint256 amount) external {
        balanceOf[to] += amount;
    }

    function transfer(address to, uint256 amount) external returns (bool) {
        _move(msg.sender, to, amount);
        return true;
    }

    function receiveWithAuthorization(
        address from,
        address to,
        uint256 value,
        uint256,
        uint256,
        bytes32,
        uint8,
        bytes32,
        bytes32
    ) external {
        require(msg.sender == to, "caller must be the payee");
        _move(from, to, value);
    }

    function moveFor(address from, address to, uint256 amount) external {
        require(msg.sender == second, "not the second door");
        _move(from, to, amount);
    }

    function _move(address from, address to, uint256 amount) private {
        balanceOf[from] -= amount;
        balanceOf[to] += amount;
    }
}

/// @notice The second address of `TwoDoorDollar`.
contract SecondDoor {
    TwoDoorDollar internal immutable first;

    constructor(TwoDoorDollar first_) {
        first = first_;
    }

    function balanceOf(address account) external view returns (uint256) {
        return first.balanceOf(account);
    }

    function transfer(address to, uint256 amount) external returns (bool) {
        first.moveFor(msg.sender, to, amount);
        return true;
    }
}

/// @notice TEST STAND-IN for the later re-exchange contract: it only forwards, and it can be removed in the
/// transaction that created it (EIP-6780).
contract RemovableSpender {
    function remove() external {
        selfdestruct(payable(msg.sender));
    }

    function spend(address deposit, bytes32 id, uint256 amount, address to) external {
        (bool ok, bytes memory answer) =
            deposit.call(abi.encodeWithSignature("spend(bytes32,uint256,address)", id, amount, to));
        if (!ok) {
            assembly ("memory-safe") {
                revert(add(answer, 32), mload(answer))
            }
        }
    }
}

/// @notice Other code that ends up at the spender's address.
contract OtherSpender {
    function spend(address deposit, bytes32 id, uint256 amount, address to) external {
        (bool ok, bytes memory answer) =
            deposit.call(abi.encodeWithSignature("spend(bytes32,uint256,address)", id, amount, to));
        if (!ok) {
            assembly ("memory-safe") {
                revert(add(answer, 32), mload(answer))
            }
        }
    }
}

/// @notice One creation code that becomes whatever runtime code its factory holds, so CREATE2 puts different
/// code at one address over time.
contract Chameleon {
    constructor() {
        bytes memory code = ChameleonFactory(msg.sender).next();
        assembly ("memory-safe") {
            return(add(code, 32), mload(code))
        }
    }
}

/// @notice TEST STAND-IN. Places, proposes, applies and removes a spender in single transactions, as the audit
/// did.
contract ChameleonFactory {
    bytes public next;

    function place(bytes memory runtime) public returns (address placed) {
        next = runtime;
        bytes memory creation = type(Chameleon).creationCode;
        assembly ("memory-safe") {
            placed := create2(0, add(creation, 32), mload(creation), 0)
        }
        require(placed != address(0), "not placed");
    }

    function seat() public view returns (address) {
        bytes32 hash = keccak256(
            abi.encodePacked(bytes1(0xff), address(this), bytes32(0), keccak256(type(Chameleon).creationCode))
        );
        return address(uint160(uint256(hash)));
    }

    /// One transaction: the code appears, the proposal is taken, the code is gone.
    function proposeInOneTransaction(address deposit, bytes32 salt, uint256 until, bytes[2] calldata signatures)
        external
    {
        address placed = place(type(RemovableSpender).runtimeCode);
        (bool ok, bytes memory answer) = deposit.call(
            abi.encodeWithSignature(
                "propose(bytes32,bytes,bytes32,uint256,bytes[2])",
                keccak256("setSpender"),
                abi.encode(placed, placed.codehash),
                salt,
                until,
                signatures
            )
        );
        _check(ok, answer);
        RemovableSpender(placed).remove();
    }

    /// One transaction, a day later: the same code appears, the change is applied, the code is gone.
    function applyInOneTransaction(address deposit, bytes32 salt) external {
        address placed = place(type(RemovableSpender).runtimeCode);
        (bool ok, bytes memory answer) =
            deposit.call(abi.encodeWithSignature("setSpender(address,bytes32,bytes32)", placed, placed.codehash, salt));
        _check(ok, answer);
        RemovableSpender(placed).remove();
    }

    /// Any later transaction: other code at the seat tries to spend.
    function spendWithOtherCode(address deposit, bytes32 id, uint256 amount, address to) external {
        address placed = place(type(OtherSpender).runtimeCode);
        OtherSpender(placed).spend(deposit, id, amount, to);
    }

    /// Any later transaction: the reviewed code is placed again and spends.
    function spendWithTheReviewedCode(address deposit, bytes32 id, uint256 amount, address to) external {
        address placed = place(type(RemovableSpender).runtimeCode);
        RemovableSpender(placed).spend(deposit, id, amount, to);
    }

    function _check(bool ok, bytes memory answer) private pure {
        if (!ok) {
            assembly ("memory-safe") {
                revert(add(answer, 32), mload(answer))
            }
        }
    }
}
