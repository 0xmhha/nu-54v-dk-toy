// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

/// @title Shared reverse-swap quote, witness attestation, rounding math and EIP-712 helpers.
/// @notice A traveller returns unused won on StableNet (`WonReturnVault`) and receives USDC on the
/// source chain (`WonRedeem` -> `ChargeDeposit.spend`). One quoter-signed `RedeemOrderQuote` binds
/// both chains under the StableNet `WonReturnVault` domain, while the witness attests finality of
/// the StableNet lock under the destination `WonRedeem` domain.
library RedeemTypes {
    /// @dev All members are static, so `abi.encode(REDEEM_QUOTE_TYPEHASH, quote)` matches EIP-712.
    struct RedeemOrderQuote {
        bytes32 originDepositId; // Sepolia ChargeDeposit id (or bytes32(0) for pooled redemption)
        address board; // NU-54V-DK StableNet address returning won
        address beneficiary; // Source-chain recipient address receiving USDC
        uint256 wonAmount; // in 0.01 won (matches ChargeTypes.Quote.wonAmount)
        uint256 usdcAmount; // in 1e-6 USDC
        uint256 rate; // quoted 0.01 won per 1 whole USDC
        uint64 quoteExpiry; // StableNet lock must land at or before this timestamp
        bytes32 salt; // unique quote salt
    }

    /// @dev All members are static, so `abi.encode(WITNESS_ATTESTATION_TYPEHASH, att)` matches EIP-712.
    struct WitnessAttestation {
        bytes32 redeemId;
        uint256 sourceChainId; // StableNet chain id (8283)
        address vaultContract; // WonReturnVault address on StableNet
        bytes32 sourceBlockHash; // finalized StableNet block hash containing RedeemInitiated
        uint64 sourceBlockNumber;
        uint64 validUntil;
    }

    /// @notice Won amounts count 0.01 won.
    uint8 internal constant WON_DECIMALS = 2;
    uint256 internal constant USDC_UNIT = 1e6;
    uint256 private constant HALF_ORDER = 0x7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0;

    bytes32 internal constant DOMAIN_TYPEHASH =
        keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)");
    bytes32 internal constant DOMAIN_NAME_HASH = keccak256("NU54 Redeem");
    bytes32 internal constant DOMAIN_VERSION_HASH = keccak256("1");

    bytes32 internal constant REDEEM_QUOTE_TYPEHASH = keccak256(
        "RedeemOrderQuote(bytes32 originDepositId,address board,address beneficiary,uint256 wonAmount,uint256 usdcAmount,uint256 rate,uint64 quoteExpiry,bytes32 salt)"
    );

    bytes32 internal constant WITNESS_ATTESTATION_TYPEHASH = keccak256(
        "WitnessAttestation(bytes32 redeemId,uint256 sourceChainId,address vaultContract,bytes32 sourceBlockHash,uint64 sourceBlockNumber,uint64 validUntil)"
    );

    bytes32 internal constant REDEEM_COMPLETE_TYPEHASH =
        keccak256("RedeemComplete(bytes32 redeemId,bytes32 sepoliaBlockHash,uint256 round,uint256 until)");

    error InvalidSignature();
    error InvalidRate();
    error MathOverflow();

    /// @notice Domain separator pinned to `"NU54 Redeem"` v1, a chain id and a verifying contract.
    function domain(uint256 chainId, address verifyingContract) internal pure returns (bytes32) {
        return keccak256(abi.encode(DOMAIN_TYPEHASH, DOMAIN_NAME_HASH, DOMAIN_VERSION_HASH, chainId, verifyingContract));
    }

    function digest(bytes32 separator, bytes32 structHash) internal pure returns (bytes32) {
        return keccak256(abi.encodePacked(hex"1901", separator, structHash));
    }

    function quoteStructHash(RedeemOrderQuote calldata quote) internal pure returns (bytes32) {
        return keccak256(abi.encode(REDEEM_QUOTE_TYPEHASH, quote));
    }

    function quoteDigest(bytes32 separator, RedeemOrderQuote calldata quote) internal pure returns (bytes32) {
        return digest(separator, quoteStructHash(quote));
    }

    function attestationStructHash(WitnessAttestation calldata att) internal pure returns (bytes32) {
        return keccak256(abi.encode(WITNESS_ATTESTATION_TYPEHASH, att));
    }

    function attestationDigest(bytes32 separator, WitnessAttestation calldata att) internal pure returns (bytes32) {
        return digest(separator, attestationStructHash(att));
    }

    /// @notice Deterministic USDC amount for `wonAmount` at `rate`, rounded DOWN so reverse swaps
    /// never pay out more USDC than the returned won is worth. Uses exact 512-bit intermediate math.
    function usdcFor(uint256 wonAmount, uint256 rate) internal pure returns (uint256 result) {
        if (rate == 0) revert InvalidRate();
        return _mulDivDown(wonAmount, USDC_UNIT, rate);
    }

    function recover(bytes32 hash, bytes calldata signature) internal pure returns (address signer) {
        if (signature.length != 65) revert InvalidSignature();
        (bytes32 r, bytes32 s, uint8 v) = (bytes32(signature[0:32]), bytes32(signature[32:64]), uint8(signature[64]));
        if ((v != 27 && v != 28) || uint256(s) > HALF_ORDER) revert InvalidSignature();
        signer = ecrecover(hash, v, r, s);
        if (signer == address(0)) revert InvalidSignature();
    }

    /// @dev Full-precision `floor(x * y / denominator)` without intermediate overflow.
    function _mulDivDown(uint256 x, uint256 y, uint256 denominator) private pure returns (uint256 result) {
        unchecked {
            uint256 prod0;
            uint256 prod1;
            assembly {
                let mm := mulmod(x, y, not(0))
                prod0 := mul(x, y)
                prod1 := sub(sub(mm, prod0), lt(mm, prod0))
            }
            if (prod1 == 0) {
                return prod0 / denominator;
            }
            if (denominator <= prod1) revert MathOverflow();

            uint256 remainder;
            assembly {
                remainder := mulmod(x, y, denominator)
                prod1 := sub(prod1, gt(remainder, prod0))
                prod0 := sub(prod0, remainder)
            }

            uint256 twos = denominator & (~denominator + 1);
            assembly {
                denominator := div(denominator, twos)
                prod0 := div(prod0, twos)
                twos := add(div(sub(0, twos), twos), 1)
            }
            prod0 |= prod1 * twos;

            uint256 inverse = (3 * denominator) ^ 2;
            inverse *= 2 - denominator * inverse;
            inverse *= 2 - denominator * inverse;
            inverse *= 2 - denominator * inverse;
            inverse *= 2 - denominator * inverse;
            inverse *= 2 - denominator * inverse;
            inverse *= 2 - denominator * inverse;

            result = prod0 * inverse;
        }
    }
}
