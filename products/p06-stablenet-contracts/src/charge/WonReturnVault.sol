// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {ChargeGovernance} from "./ChargeGovernance.sol";
import {RedeemTypes} from "./RedeemTypes.sol";

interface IEIP3009Won {
    function transferWithAuthorization(
        address from,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external;

    function receiveWithAuthorization(
        address from,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external;
}

/// @title Locks returned KRWC on StableNet (8283) for reverse swap back to Sepolia USDC.
/// @notice Accepts unused KRWC (`TestKRW3009`, `TestToken3009`, or `WKRC`) from a traveller's board
/// via EIP-3009 `transferWithAuthorization`, `receiveWithAuthorization`, or ERC-20 `transferFrom`.
/// Funds remain locked in this vault until either:
/// 1. The Sepolia USDC payout is confirmed by the witness (via relay) or 2-of-3 signers, sweeping
///    the KRWC to `reserveSink` (`WonPool` or `treasury`) and emitting `RedeemCompleted`, or
/// 2. The Sepolia redemption window and safety delay pass without payout, allowing 2-of-3 signers
///    to refund the locked KRWC back to `board` and emit `RedeemRefunded`.
contract WonReturnVault is ChargeGovernance {
    enum State {
        None,
        Locked,
        Completed,
        Refunded
    }

    struct Config {
        address asset;
        uint8 assetDecimals;
        address reserveSink; // WonPool or treasury receiving completed KRWC
        address treasury; // fixed emergency-exit / stray destination for ChargeGovernance
        uint256 chainId; // this chain (8283 on StableNet)
        uint256 minWon; // per redeem, in 0.01 won
        uint256 maxWon; // per redeem, in 0.01 won
        uint256 minRate; // 0.01 won per 1 whole USDC
        uint256 maxRate;
    }

    struct RedeemRecord {
        bytes32 originDepositId;
        address board;
        address beneficiary;
        uint256 wonAmount;
        uint256 assetAmount;
        uint256 usdcAmount;
        uint256 rate;
        uint64 quoteExpiry;
        uint64 initiatedAt;
        uint32 round;
        State state;
    }

    /// @notice A quote must expire within this horizon from initiation.
    uint64 public constant MAX_QUOTE_LIFE = 1 hours;
    /// @notice Matches `WonRedeem.REDEEM_WINDOW` on Sepolia.
    uint64 public constant REDEEM_WINDOW = 2 hours;
    /// @notice Extra safety buffer after `REDEEM_WINDOW` before 2-of-3 signers may refund.
    uint64 public constant SIGNED_REFUND_DELAY = 2 hours;

    bytes32 private constant UNPAUSE = keccak256("unpauseRedeems");
    bytes32 private constant PAUSE_BY_SIGNERS = keccak256("pauseRedeemsBySigners");
    bytes32 private constant COMPLETE_REDEEM = keccak256("completeRedeem");
    bytes32 private constant REFUND_REDEEM = keccak256("refundRedeem");
    bytes32 private constant RAISE_LIMIT = keccak256("raiseLimit");
    bytes32 private constant SET_RESERVE_SINK = keccak256("setReserveSink");
    bytes32 private constant RETURN_STRAY = keccak256("returnStray");

    address public immutable asset;
    uint8 public immutable assetDecimals;
    /// @notice One 0.01 won in the smallest units of `asset`.
    uint256 public immutable unitScale;
    uint256 public immutable chainId;
    uint256 public immutable minWon;
    uint256 public maxWon;
    address public reserveSink;
    /// @notice Asset units currently locked for pending (uncompleted, unrefunded) redeems.
    uint256 public totalLocked;
    bool public redeemsPaused;
    uint256 public pauseRound;

    mapping(bytes32 => bool) public initiated;
    mapping(bytes32 => RedeemRecord) private redeems;
    mapping(bytes32 => bool) public strayReturned;
    /// @notice Signer replacements whose new key signed for the seat, by `keccak256(abi.encode(action, round))`.
    mapping(bytes32 => bool) public seatAccepted;

    event RedeemInitiated(
        bytes32 indexed redeemId,
        bytes32 indexed originDepositId,
        address indexed board,
        address beneficiary,
        uint256 wonAmount,
        uint256 usdcAmount,
        uint256 rate,
        uint64 quoteExpiry
    );
    event RedeemCompleted(
        bytes32 indexed redeemId,
        address indexed reserveSink,
        uint256 wonAmount,
        uint256 assetAmount,
        bytes32 sepoliaBlockHash
    );
    event RedeemRefunded(bytes32 indexed redeemId, address indexed board, uint256 wonAmount, uint256 assetAmount);
    event RedeemsPausedSet(bool paused);
    event LimitChanged(uint256 maxWon);
    event ReserveSinkChanged(address indexed reserveSink);
    event StrayReturned(address indexed token, address indexed to, uint256 amount, bytes32 txHash, uint256 logIndex);

    error WrongChain();
    error RedeemsPaused();
    error AlreadyInitiated();
    error InvalidQuote();
    error InvalidAmount();
    error InvalidRate();
    error AlreadyReturned();
    error NothingStray();

    constructor(Keys memory keys, Config memory config)
        ChargeGovernance(keys, config.treasury, config.minRate, config.maxRate)
    {
        if (block.chainid != config.chainId) revert WrongChain();
        if (
            config.asset.code.length == 0 || config.assetDecimals < RedeemTypes.WON_DECIMALS
                || config.assetDecimals > 36 || config.reserveSink == address(0) || config.reserveSink == address(this)
                || config.reserveSink == config.asset || config.treasury == config.asset || config.minWon == 0
                || config.minWon > config.maxWon
        ) revert InvalidParameters();
        (bool ok, bytes memory answer) = config.asset.staticcall(abi.encodeWithSignature("decimals()"));
        if (!ok || answer.length != 32 || abi.decode(answer, (uint256)) != config.assetDecimals) {
            revert InvalidParameters();
        }
        asset = config.asset;
        assetDecimals = config.assetDecimals;
        unitScale = 10 ** (config.assetDecimals - RedeemTypes.WON_DECIMALS);
        chainId = config.chainId;
        minWon = config.minWon;
        maxWon = config.maxWon;
        reserveSink = config.reserveSink;
        emit ReserveSinkChanged(config.reserveSink);
        emit LimitChanged(config.maxWon);
    }

    // ---- digests & views ----

    /// @notice EIP-712 domain separator for reverse-swap quotes and witness completions on this vault.
    function redeemDomainSeparator() public view returns (bytes32) {
        return RedeemTypes.domain(block.chainid, address(this));
    }

    /// @notice Canonical `redeemId` of a reverse-swap quote: signed by `quoter` and mirrored on `WonRedeem`.
    function quoteDigest(RedeemTypes.RedeemOrderQuote calldata quote) public view returns (bytes32) {
        return RedeemTypes.quoteDigest(redeemDomainSeparator(), quote);
    }

    /// @notice Digest signed by `witness` to prove the Sepolia USDC payout settled and unlock treasury sweep.
    function completeDigest(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until) public view returns (bytes32) {
        return RedeemTypes.digest(
            redeemDomainSeparator(),
            keccak256(
                abi.encode(
                    RedeemTypes.REDEEM_COMPLETE_TYPEHASH, redeemId, sepoliaBlockHash, redeems[redeemId].round, until
                )
            )
        );
    }

    function redeemOf(bytes32 redeemId) external view returns (RedeemRecord memory) {
        return redeems[redeemId];
    }

    /// @notice Earliest timestamp when 2-of-3 signers may refund a locked redeem back to `board`; 0 if not locked.
    function refundOpensAt(bytes32 redeemId) public view returns (uint64) {
        RedeemRecord storage record = redeems[redeemId];
        if (record.state != State.Locked) return 0;
        return record.quoteExpiry + REDEEM_WINDOW + SIGNED_REFUND_DELAY;
    }

    // ---- initiation ----

    /// @notice Locks KRWC from `quote.board` using an EIP-3009 `transferWithAuthorization` signature
    /// (compatible with `TestKRW3009`, `TestToken3009` and NU-54V-DK `0x87` hardware return signing).
    function initiateRedeemWithAuthorization(
        RedeemTypes.RedeemOrderQuote calldata quote,
        bytes calldata quoterSig,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 authNonce,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external guarded returns (bytes32 redeemId) {
        uint256 assetAmount;
        (redeemId, assetAmount) = _accept(quote, quoterSig);
        uint256 beforeBalance = _balanceOf(asset, address(this));
        IEIP3009Won(asset)
            .transferWithAuthorization(
                quote.board, address(this), assetAmount, validAfter, validBefore, authNonce, v, r, s
            );
        if (_balanceOf(asset, address(this)) != beforeBalance + assetAmount) revert TokenBalanceMismatch();
    }

    /// @notice Locks KRWC from `quote.board` using an EIP-3009 `receiveWithAuthorization` signature
    /// (front-run resistant on tokens implementing EIP-3009 receive, such as `TestKRW3009`).
    function initiateRedeemWithReceiveAuthorization(
        RedeemTypes.RedeemOrderQuote calldata quote,
        bytes calldata quoterSig,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 authNonce,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external guarded returns (bytes32 redeemId) {
        uint256 assetAmount;
        (redeemId, assetAmount) = _accept(quote, quoterSig);
        uint256 beforeBalance = _balanceOf(asset, address(this));
        IEIP3009Won(asset)
            .receiveWithAuthorization(
                quote.board, address(this), assetAmount, validAfter, validBefore, authNonce, v, r, s
            );
        if (_balanceOf(asset, address(this)) != beforeBalance + assetAmount) revert TokenBalanceMismatch();
    }

    /// @notice Locks KRWC from `quote.board` via standard ERC-20 `transferFrom` (for approved wallets / `WKRC`).
    function initiateRedeem(RedeemTypes.RedeemOrderQuote calldata quote, bytes calldata quoterSig)
        external
        guarded
        returns (bytes32 redeemId)
    {
        uint256 assetAmount;
        (redeemId, assetAmount) = _accept(quote, quoterSig);
        uint256 beforeBalance = _balanceOf(asset, address(this));
        _pull(asset, quote.board, assetAmount);
        if (_balanceOf(asset, address(this)) != beforeBalance + assetAmount) revert TokenBalanceMismatch();
    }

    function _accept(RedeemTypes.RedeemOrderQuote calldata quote, bytes calldata quoterSig)
        private
        returns (bytes32 redeemId, uint256 assetAmount)
    {
        if (block.chainid != chainId) revert WrongChain();
        if (redeemsPaused) revert RedeemsPaused();
        redeemId = quoteDigest(quote);
        if (initiated[redeemId]) revert AlreadyInitiated();
        if (quoter == address(0) || RedeemTypes.recover(redeemId, quoterSig) != quoter) revert Unauthorized();
        if (
            quote.board == address(0) || quote.board == address(this) || quote.board == asset
                || quote.beneficiary == address(0)
        ) revert InvalidQuote();
        if (block.timestamp > quote.quoteExpiry || quote.quoteExpiry > block.timestamp + MAX_QUOTE_LIFE) {
            revert InvalidTime();
        }
        if (quote.rate < minRate || quote.rate > maxRate) revert InvalidRate();
        if (quote.wonAmount < minWon || quote.wonAmount > maxWon || quote.usdcAmount == 0) revert InvalidAmount();
        uint256 maxUsdc = RedeemTypes.usdcFor(quote.wonAmount, quote.rate);
        if (maxUsdc == 0 || quote.usdcAmount > maxUsdc) revert InvalidQuote();

        assetAmount = quote.wonAmount * unitScale;
        initiated[redeemId] = true;
        redeems[redeemId] = RedeemRecord({
            originDepositId: quote.originDepositId,
            board: quote.board,
            beneficiary: quote.beneficiary,
            wonAmount: quote.wonAmount,
            assetAmount: assetAmount,
            usdcAmount: quote.usdcAmount,
            rate: quote.rate,
            quoteExpiry: quote.quoteExpiry,
            initiatedAt: uint64(block.timestamp),
            round: 0,
            state: State.Locked
        });
        totalLocked += assetAmount;
        emit RedeemInitiated(
            redeemId,
            quote.originDepositId,
            quote.board,
            quote.beneficiary,
            quote.wonAmount,
            quote.usdcAmount,
            quote.rate,
            quote.quoteExpiry
        );
    }

    // ---- completion (treasury / reserve sink sweep) ----

    /// @notice Relay sweeps locked KRWC to `reserveSink` once the witness confirms the Sepolia USDC payout.
    function completeRedeem(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 until, bytes calldata witnessSignature)
        external
        guarded
    {
        if (block.chainid != chainId) revert WrongChain();
        if (relay == address(0) || msg.sender != relay) revert Unauthorized();
        if (sepoliaBlockHash == bytes32(0)) revert InvalidParameters();
        RedeemRecord storage record = redeems[redeemId];
        if (record.state != State.Locked) revert InvalidState();
        _checkFresh(until);
        if (
            witness == address(0)
                || RedeemTypes.recover(completeDigest(redeemId, sepoliaBlockHash, until), witnessSignature) != witness
        ) revert Unauthorized();
        _complete(redeemId, record, sepoliaBlockHash);
    }

    /// @notice Two of three signers sweep a completed redeem to `reserveSink`.
    function completeRedeemBySigners(
        bytes32 redeemId,
        bytes32 sepoliaBlockHash,
        uint256 until,
        bytes[2] calldata signatures
    ) external guarded {
        if (block.chainid != chainId) revert WrongChain();
        RedeemRecord storage record = redeems[redeemId];
        if (record.state != State.Locked) revert InvalidState();
        _checkTwo(COMPLETE_REDEEM, keccak256(abi.encode(redeemId, sepoliaBlockHash)), record.round, until, signatures);
        _complete(redeemId, record, sepoliaBlockHash);
    }

    function _complete(bytes32 redeemId, RedeemRecord storage record, bytes32 sepoliaBlockHash) private {
        uint256 assetAmount = record.assetAmount;
        uint256 wonAmount = record.wonAmount;
        address sink = reserveSink;
        record.state = State.Completed;
        record.round += 1;
        totalLocked -= assetAmount;
        emit RedeemCompleted(redeemId, sink, wonAmount, assetAmount, sepoliaBlockHash);
        _send(asset, sink, assetAmount);
    }

    // ---- timeout recovery / refund ----

    /// @notice Two of three signers refund locked KRWC back to `board` once the Sepolia leg has expired
    /// (`quoteExpiry + REDEEM_WINDOW + SIGNED_REFUND_DELAY`) and was not redeemed.
    function refundRedeemBySigners(
        bytes32 redeemId,
        bytes32 sepoliaBlockHash,
        uint256 until,
        bytes[2] calldata signatures
    ) external guarded {
        if (block.chainid != chainId) revert WrongChain();
        RedeemRecord storage record = redeems[redeemId];
        if (record.state != State.Locked) revert InvalidState();
        if (block.timestamp < uint256(record.quoteExpiry) + REDEEM_WINDOW + SIGNED_REFUND_DELAY) {
            revert InvalidTime();
        }
        _checkTwo(REFUND_REDEEM, keccak256(abi.encode(redeemId, sepoliaBlockHash)), record.round, until, signatures);
        uint256 assetAmount = record.assetAmount;
        uint256 wonAmount = record.wonAmount;
        address board = record.board;
        record.state = State.Refunded;
        record.round += 1;
        totalLocked -= assetAmount;
        emit RedeemRefunded(redeemId, board, wonAmount, assetAmount);
        _send(asset, board, assetAmount);
    }

    // ---- pause, limits, reserve sink & stray recovery ----

    function pauseRedeems() external onlyPauser {
        redeemsPaused = true;
        pauseRound += 1;
        emit RedeemsPausedSet(true);
    }

    function pauseRedeemsBySigners(uint256 until, bytes[2] calldata signatures) external {
        if (redeemsPaused) revert InvalidState();
        _checkTwo(PAUSE_BY_SIGNERS, bytes32(0), pauseRound, until, signatures);
        redeemsPaused = true;
        pauseRound += 1;
        emit RedeemsPausedSet(true);
    }

    function unpauseRedeems(uint256 until, bytes[2] calldata signatures) external {
        _checkTwo(UNPAUSE, bytes32(0), pauseRound, until, signatures);
        redeemsPaused = false;
        pauseRound += 1;
        emit RedeemsPausedSet(false);
    }

    function lowerLimit(uint256 maxWon_) external onlyPauser {
        if (maxWon_ > maxWon || maxWon_ < minWon) revert InvalidParameters();
        maxWon = maxWon_;
        emit LimitChanged(maxWon_);
    }

    function raiseLimit(uint256 maxWon_, bytes32 salt) external {
        _apply(RAISE_LIMIT, abi.encode(maxWon_), salt);
        if (maxWon_ < minWon) revert InvalidParameters();
        maxWon = maxWon_;
        emit LimitChanged(maxWon_);
    }

    function setReserveSink(address nextSink, bytes32 salt) external {
        _apply(SET_RESERVE_SINK, abi.encode(nextSink), salt);
        if (nextSink == address(0) || nextSink == address(this) || nextSink == asset) revert InvalidParameters();
        reserveSink = nextSink;
        emit ReserveSinkChanged(nextSink);
    }

    /// @notice Two signers recover tokens sent here by mistake; locked user KRWC can never be touched.
    function returnStray(
        address token,
        address to,
        uint256 amount,
        bytes32 txHash,
        uint256 logIndex,
        uint256 until,
        bytes[2] calldata signatures
    ) external guarded {
        bytes32 logKey = keccak256(abi.encode(txHash, logIndex));
        if (strayReturned[logKey]) revert AlreadyReturned();
        if (token.code.length == 0 || to == address(0) || to == address(this) || amount == 0) {
            revert InvalidParameters();
        }
        _checkTwo(RETURN_STRAY, keccak256(abi.encode(token, to, amount, txHash, logIndex)), 0, until, signatures);
        uint256 held = _balanceOf(asset, address(this));
        if (token == asset && held < totalLocked + amount) revert NothingStray();
        strayReturned[logKey] = true;
        emit StrayReturned(token, to, amount, txHash, logIndex);
        _send(token, to, amount);
        uint256 left = _balanceOf(asset, address(this));
        if (left < held && left < totalLocked) revert NothingStray();
    }

    /// @notice Open emergency exit sweeps only unlocked surplus above `totalLocked` to `treasury`.
    function emergencyExit() external guarded {
        _checkExitOpen();
        uint256 held = _balanceOf(asset, address(this));
        if (held <= totalLocked) revert InvalidParameters();
        uint256 surplus = held - totalLocked;
        emit EmergencyExitTaken(bytes32(0), treasury, surplus);
        _send(asset, treasury, surplus);
    }

    // ---- ChargeGovernance hooks & internals ----

    function _shape(bytes32 kind) internal pure override returns (uint256, uint256) {
        if (kind == RAISE_LIMIT) return (32, 0);
        if (kind == SET_RESERVE_SINK) return (32, 1);
        return super._shape(kind);
    }

    function _seatAccepted(bytes32 key) internal view override returns (bool) {
        return seatAccepted[key];
    }

    function _acceptSeat(bytes32 key) internal override {
        seatAccepted[key] = true;
    }

    function _pull(address token, address from, uint256 amount) private {
        (bool ok, bytes memory answer) =
            token.call(abi.encodeWithSignature("transferFrom(address,address,uint256)", from, address(this), amount));
        if (!ok) {
            if (answer.length == 0) revert TokenTransferFailed();
            assembly ("memory-safe") {
                revert(add(answer, 32), mload(answer))
            }
        }
        if (answer.length != 0 && (answer.length != 32 || abi.decode(answer, (uint256)) != 1)) {
            revert TokenTransferFailed();
        }
    }
}
