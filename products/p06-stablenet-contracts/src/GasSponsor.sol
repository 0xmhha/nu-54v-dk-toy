// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {DelayedChanges} from "./governance/DelayedChanges.sol";

/// @title Runs an action a user signed, with the gas paid by the store.
/// @notice The store's relay sends its transaction here. The user needs no gas and never signs a transaction
/// that anyone could hold back for later: what a user signs always ends at a time of its own.
///
/// Two kinds of action, each named by contract and method in a list the owner keeps:
/// - SIGNED: the target checks the user's signature inside its own call, such as `OrderEscrow.lock` or
///   `transferWithAuthorization`. This contract only passes it on.
/// - USER: the user signs the exact call here (EIP-712). It runs with the user's address after the calldata
///   (ERC-2771), so the target must be written to trust this contract as a forwarder.
///
/// This contract holds no money and takes no approval. A target never sees the user as the caller, so a method
/// that acts for its caller, such as `transfer` or `approve` of a token, must not be listed as either kind.
///
/// Right after deployment the owner sets the lists at once. That setup ends when the owner calls `endSetup` or when
/// the first sponsored call succeeds, and never opens again. From then on adding a relay or listing an action is
/// scheduled first and takes effect a day later (`CHANGE_DELAY`), within three days; removing one is immediate.
contract GasSponsor {
    using DelayedChanges for DelayedChanges.Book;

    enum Kind {
        NONE,
        SIGNED,
        USER
    }

    struct Request {
        address user;
        address target;
        bytes data;
        uint256 gas; // the least the action gets, so a relay cannot make it fail by starving it
        uint64 validBefore;
        bytes32 nonce; // any unused value; requests of one user do not wait for each other
    }

    bytes32 public constant REQUEST_TYPEHASH =
        keccak256("SponsoredCall(address user,address target,bytes data,uint256 gas,uint64 validBefore,bytes32 nonce)");
    bytes32 private constant DOMAIN_TYPEHASH =
        keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)");
    uint256 private constant HALF_ORDER = 0x7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0;
    /// @notice A user's request cannot be kept for longer than this.
    uint64 public constant MAX_LIFE = 10 minutes;

    uint64 public constant CHANGE_DELAY = DelayedChanges.DELAY;
    uint64 public constant CHANGE_WINDOW = DelayedChanges.WINDOW;
    bytes32 public constant SET_RELAY = keccak256("setRelay");
    bytes32 public constant SET_ACTIONS = keccak256("setActions");
    bytes32 public constant SET_OWNER = keccak256("setOwner");

    bool private entered;
    /// @notice True from deployment until the setup ends; then every widening waits a day.
    bool public setupOpen;
    mapping(address => bool) public relays;
    mapping(address => mapping(bytes4 => Kind)) public actions;
    mapping(address => mapping(bytes32 => bool)) public used;
    address public owner;
    address public pendingOwner;
    DelayedChanges.Book private changes;

    event RelaySet(address indexed relay, bool allowed);
    event ActionSet(address indexed target, bytes4 indexed selector, Kind kind);
    /// @notice `arguments` are the arguments of the applying function, ABI-encoded. `subject` is always zero.
    event ChangeScheduled(
        bytes32 indexed changeId,
        bytes32 indexed kind,
        bytes32 indexed subject,
        bytes arguments,
        uint64 readyAt,
        uint64 lapsesAt
    );
    event ChangeCancelled(bytes32 indexed changeId, address by);
    event ChangeApplied(bytes32 indexed changeId);
    event OwnerNominated(address indexed next, bytes32 changeId);
    event OwnerChanged(address indexed previous, address indexed next);
    event SetupEnded();
    /// @notice `user` is zero for a SIGNED action, whose target names the user itself.
    event Sponsored(
        address indexed relay, address indexed target, bytes4 indexed selector, address user, bytes32 nonce
    );

    error NotOwner();
    error NotRelay();
    error InvalidParameters();
    error ActionNotAllowed();
    error RequestExpired();
    error RequestTooLong();
    error RequestUsed();
    error InvalidSignature();
    error NotEnoughGas();
    error Reentered();

    constructor(address owner_) {
        if (owner_ == address(0)) revert InvalidParameters();
        owner = owner_;
        setupOpen = true;
        emit OwnerChanged(address(0), owner_);
    }

    modifier onlyOwner() {
        if (msg.sender != owner) revert NotOwner();
        _;
    }

    modifier relayed() {
        if (!relays[msg.sender]) revert NotRelay();
        if (entered) revert Reentered();
        entered = true;
        _;
        entered = false;
    }

    /// @notice Removes a relay at once; adds one at once during setup, otherwise only as scheduled a day earlier.
    function setRelay(address relay, bool allowed) external onlyOwner {
        if (relay == address(0)) revert InvalidParameters();
        if (allowed && !setupOpen) _apply(SET_RELAY, abi.encode(relay));
        relays[relay] = allowed;
        emit RelaySet(relay, allowed);
    }

    /// @notice Unlists at once (`Kind.NONE`); lists at once during setup, otherwise only as scheduled a day earlier.
    function setActions(address target, bytes4[] calldata selectors, Kind kind) external onlyOwner {
        if (target == address(this) || (kind != Kind.NONE && target.code.length == 0)) revert InvalidParameters();
        if (kind != Kind.NONE && !setupOpen) _apply(SET_ACTIONS, abi.encode(target, selectors, kind));
        for (uint256 i; i < selectors.length; i++) {
            actions[target][selectors[i]] = kind;
            emit ActionSet(target, selectors[i], kind);
        }
    }

    function scheduleRelay(address relay) external onlyOwner returns (bytes32 changeId) {
        if (relay == address(0)) revert InvalidParameters();
        return _schedule(SET_RELAY, abi.encode(relay), DelayedChanges.DELAY);
    }

    function scheduleActions(address target, bytes4[] calldata selectors, Kind kind)
        external
        onlyOwner
        returns (bytes32 changeId)
    {
        if (target == address(this) || kind == Kind.NONE || target.code.length == 0) {
            revert InvalidParameters();
        }
        return _schedule(SET_ACTIONS, abi.encode(target, selectors, kind), DelayedChanges.DELAY);
    }

    /// @notice Ends the setup for good. The first sponsored call that succeeds ends it as well.
    function endSetup() external onlyOwner {
        if (!setupOpen) revert InvalidParameters();
        _endSetup();
    }

    /// @notice Names the next owner, who takes the seat itself by `acceptOwnership`: from `CHANGE_DELAY` later,
    /// or at once while the setup is open. A new nomination replaces one that waits.
    function nominateOwner(address next) external onlyOwner returns (bytes32 changeId) {
        if (next == address(0) || next == owner) revert InvalidParameters();
        address previous = pendingOwner;
        if (previous != address(0)) changes.drop(_ownerKey(previous));
        pendingOwner = next;
        changeId = _schedule(SET_OWNER, abi.encode(next), setupOpen ? 0 : DelayedChanges.DELAY);
        emit OwnerNominated(next, changeId);
    }

    function acceptOwnership() external {
        address next = pendingOwner;
        if (next == address(0) || msg.sender != next) revert NotOwner();
        emit ChangeApplied(changes.consume(_ownerKey(next)));
        emit OwnerChanged(owner, next);
        owner = next;
        pendingOwner = address(0);
    }

    function cancelChange(bytes32 changeId) external onlyOwner {
        (bytes32 key,) = changes.cancel(changeId);
        address nominee = pendingOwner;
        if (nominee != address(0) && key == _ownerKey(nominee)) pendingOwner = address(0);
        emit ChangeCancelled(changeId, msg.sender);
    }

    /// @notice The id and ready time of the waiting change of this kind and these ABI-encoded arguments; zeros if
    /// none waits.
    function pendingChange(bytes32 kind, bytes calldata arguments)
        external
        view
        returns (bytes32 changeId, uint64 readyAt)
    {
        return changes.status(DelayedChanges.keyOf(kind, arguments));
    }

    function DOMAIN_SEPARATOR() public view returns (bytes32) {
        return keccak256(
            abi.encode(DOMAIN_TYPEHASH, keccak256("NU54GasSponsor"), keccak256("1"), block.chainid, address(this))
        );
    }

    function requestDigest(Request calldata request) public view returns (bytes32) {
        bytes32 body = keccak256(
            abi.encode(
                REQUEST_TYPEHASH,
                request.user,
                request.target,
                keccak256(request.data),
                request.gas,
                request.validBefore,
                request.nonce
            )
        );
        return keccak256(abi.encodePacked(hex"1901", DOMAIN_SEPARATOR(), body));
    }

    /// @notice Passes on a call whose target checks the user's signature itself.
    function sponsor(address target, bytes calldata data) external relayed returns (bytes memory) {
        bytes4 selector = _selector(data);
        if (actions[target][selector] != Kind.SIGNED) revert ActionNotAllowed();
        if (setupOpen) _endSetup();
        emit Sponsored(msg.sender, target, selector, address(0), bytes32(0));
        return _call(target, data);
    }

    /// @notice Checks the user's request and runs it for that user, once.
    function execute(Request calldata request, bytes calldata signature) external relayed returns (bytes memory) {
        bytes4 selector = _selector(request.data);
        if (actions[request.target][selector] != Kind.USER) revert ActionNotAllowed();
        if (block.timestamp >= request.validBefore) revert RequestExpired();
        if (request.validBefore > block.timestamp + MAX_LIFE) revert RequestTooLong();
        if (used[request.user][request.nonce]) revert RequestUsed();
        if (_signer(requestDigest(request), signature) != request.user) revert InvalidSignature();
        used[request.user][request.nonce] = true;
        if (setupOpen) _endSetup();
        // A call passes on at most 63/64 of the gas.
        if (gasleft() < request.gas + request.gas / 63 + 10_000) revert NotEnoughGas();
        emit Sponsored(msg.sender, request.target, selector, request.user, request.nonce);
        return _call(request.target, abi.encodePacked(request.data, request.user));
    }

    function _endSetup() private {
        setupOpen = false;
        emit SetupEnded();
    }

    function _schedule(bytes32 kind, bytes memory arguments, uint64 delay) private returns (bytes32 changeId) {
        uint64 readyAt;
        uint64 lapsesAt;
        (changeId, readyAt, lapsesAt) = changes.schedule(DelayedChanges.keyOf(kind, arguments), 0, delay);
        emit ChangeScheduled(changeId, kind, 0, arguments, readyAt, lapsesAt);
    }

    function _apply(bytes32 kind, bytes memory arguments) private {
        emit ChangeApplied(changes.consume(DelayedChanges.keyOf(kind, arguments)));
    }

    function _ownerKey(address next) private pure returns (bytes32) {
        return DelayedChanges.keyOf(SET_OWNER, abi.encode(next));
    }

    function _selector(bytes calldata data) private pure returns (bytes4) {
        if (data.length < 4) revert ActionNotAllowed();
        return bytes4(data[:4]);
    }

    /// @dev The target's own refusal comes back unchanged, so a relay sees why.
    function _call(address target, bytes memory data) private returns (bytes memory) {
        (bool ok, bytes memory answer) = target.call(data);
        if (!ok) {
            assembly ("memory-safe") {
                revert(add(answer, 32), mload(answer))
            }
        }
        return answer;
    }

    function _signer(bytes32 digest, bytes calldata signature) private pure returns (address signer) {
        if (signature.length != 65) revert InvalidSignature();
        bytes32 r = bytes32(signature[:32]);
        bytes32 s = bytes32(signature[32:64]);
        uint8 v = uint8(signature[64]);
        if ((v != 27 && v != 28) || uint256(s) > HALF_ORDER) revert InvalidSignature();
        signer = ecrecover(digest, v, r, s);
        if (signer == address(0)) revert InvalidSignature();
    }
}
