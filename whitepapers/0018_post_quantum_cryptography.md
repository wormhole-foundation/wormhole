# Post-Quantum Cryptography

## Objective

Support alternative, Post-Quantum Cryptography (PQC) signature schemes for Wormhole.

## Background

Today, Wormhole Guardians are identified by their 20-byte EVM address that corresponds to their secp256k1 ECDSA public key.

A Guardian Set refers to an array of 20-byte Guardian addresses.

Each Guardian's signature in a VAA v1 is a single `guardian_index` byte followed by a 65-byte `r(32) | s(32) | v(1)` where `v` is the raw recovery byte (0 or 1).

Off-chain, inter-guardian communication relies on a libp2p implementation that uses Ed25519. Most gossip payloads are additionally signed with the guardian's secp256k1 key.

secp256k1 and Ed25519 are elliptic-curve schemes that [recent guidance](https://www.nsa.gov/Press-Room/Press-Releases-Statements/Press-Release-View/Article/4662430/nsa-advises-immediate-transition-to-post-quantum-cryptography-to-protect-nation/) has suggested an immediate transition away from.

Gossip uses QUIC with libp2p TLS 1.3. Since Go 1.24, TLS defaults to the hybrid `X25519MLKEM768` key exchange, so the key exchange may be post-quantum, but authentication is still elliptic-curve.

Ethereum has proposed [[1](https://ethereum.org/roadmap/security/quantum-resistance/),[2](https://pq.ethereum.org/)] account abstraction, specifically [EIP-8141](https://eips.ethereum.org/EIPS/eip-8141), along with future precompiles to support post-quantum signature verification. As of this writing, a specific signature scheme is not listed for account signatures.

Solana [has proposed](https://solana.com/news/solana-is-going-post-quantum) support for the following NIST post-quantum signature schemes (as of this writing, the exact variants are unclear):

- Falcon-512 (FN-DSA)
- Dilithium2 (ML-DSA-44)
- SLH-DSA-128s (FIPS 205)

## Goals

- Maintain on-chain integrator-facing Core interfaces
- Support an optional set of PQC signature schemes
- Maintain backwards-compatibility during an initial migration period
- Support disabling the on-chain verification of a signature scheme in the event it is compromised
- Support the future adoption of new signature schemes without breaking changes
- Keep the message hash identical across VAA versions
- Maintain the potential for sub-second guardian quorum (from observation to signed VAA)

## Non-Goals

- Backwards compatibility for non-Core integrators - e.g. integrators who perform their own verification based on the pre-existing guardian set, including Solana shim users, will not be able to verify PQC signatures without changes
- Backwards compatibility for integrators who explicitly expect a v1 VAA

## Overview

This design aims for the minimally invasive change that can most rapidly reach production, adapt to future signature schemes, and provide flexibility to integrators. Effectively, it represents what the protocol might have implemented if the original design had considered alternate signature schemes.

The proposed initial PQ scheme is ML-DSA-44 (FIPS 204). Of the finalized FIPS post-quantum signature standards, it has the smallest signatures (2,420 bytes, versus 7,856 for SLH-DSA-128s). It is supported by AWS KMS and is among the schemes Solana plans to support. Other schemes, such as FN-DSA once FIPS 206 is final, can be added later as new SchemeIDs without breaking changes.

## Detailed Design

### Core (On-Chain)

#### Guardian Sets

A Guardian Set has one index shared by all schemes. For each scheme listed in its `GuardianSetUpgradeV2`, it holds one key commitment per Guardian. Core MUST:

- accept upgrades that list schemes it cannot yet verify, and keep those commitments, so that every chain's Guardian Set index advances together
- treat a scheme not listed in an upgrade as having no keys in that set
- expire the previous set for all schemes at once, as today
- reject the original Guardian Set upgrade (action 2) once any PQ scheme is accepted, since it would install a set without PQ keys
- reject a `GuardianSetUpgradeV2` that lacks keys for any scheme accepted on this chain; to retire a scheme, governance first removes it from every chain's accepted schemes

Verifiers obtain full public keys either from on-chain storage or from the caller, and MUST check each against its commitment before use.

#### Key Publication

The canonical chain (currently Ethereum) MUST provide a permissionless way to publish a Guardian's full public key for a given Guardian Set index, scheme, and Guardian index. A key is accepted only if it matches that set's commitment, so keys are published after the corresponding `GuardianSetUpgradeV2` has been applied on the canonical chain. Published keys are the source used by Guardians. Schemes whose commitment is the key itself need no publication. Other chains MAY store full keys the same way where their verifiers need them. Since Guardians verify the full keys before signing a `GuardianSetUpgradeV2`, the ceremony that produces it SHOULD also prepare their publication, so that keys are published as soon as the upgrade is applied on the canonical chain (e.g. in the same transaction).

#### Verification Policy

Each chain keeps a verification policy in on-chain state, set by governance:

- accepted schemes: a valid VAA MUST reach quorum in at least one of them
- required schemes: a valid VAA MUST reach quorum in all of them, and they MUST be a subset of the accepted schemes
- governance-required schemes: a valid governance VAA MUST also reach quorum in all of them, and they MUST be a subset of the accepted schemes

Each set is a bitmap in which bit n corresponds to SchemeID n. The accepted schemes MUST never be empty, and every accepted scheme MUST be known to the chain and have keys in its current Guardian Set. A scheme is disabled on a chain by removing it from the accepted schemes (and therefore from the required and governance-required schemes); governance may accept it again later. Initially, the accepted, required and governance-required schemes are all `SchemeSecp256k1`, which matches today's behavior.

A scheme is known to a chain if the chain verifies it natively (e.g. `SchemeSecp256k1`) or the policy names a verifier for it. The policy names exactly one verifier for each accepted scheme that the chain does not verify natively. A verifier is a chain-specific program that implements its runtime's standard interface: given a key commitment, the VAA signing digest and one signature, it reports whether the signature is valid. Core still checks Guardian indices, quorum, Guardian Set expiry and the policy. Verifiers SHOULD be immutable. Removing a scheme from the accepted schemes also removes its verifier, so accepting it again names a verifier again. Naming verifiers in the policy lets governance adopt a new scheme, fix a verifier or move to a cheaper one (e.g. a precompile) without upgrading Core.

Core SHOULD also provide a way for an integrator to require additional schemes for the VAAs it verifies, beyond the chain's policy but never fewer, so that high-value integrations can require hybrid verification.

#### Validity

A VAA is valid only if blocks of known, accepted schemes satisfy the policy: every required scheme, and at least one accepted scheme, must reach quorum against the VAA's Guardian Set. Blocks of unknown or unaccepted schemes are never verified and never count. Every block MUST be well-formed; a malformed block of any scheme makes the VAA invalid. A signature of the wrong length for its scheme is invalid, and is found when its block is verified.

#### Governance

Governance VAAs MUST be valid and MUST also reach quorum in **every** governance-required scheme. Once a PQ scheme is governance-required, governance is hybrid.

The governance-required schemes are separate from the accepted schemes so that a scheme can be enabled before governance depends on it. Governance first accepts a new scheme, which exercises its verifier on each chain with real VAAs, and only then makes it governance-required. A verifier that rejects valid signatures for a scheme that is accepted but not governance-required cannot lock governance, since governance VAAs do not need that scheme, so a later `SetVerificationPolicy` can fix or remove it. Since governance VAAs must be valid, required schemes also apply to them, so a scheme SHOULD be governance-required before it is required: accept, then require for governance, then require.

The policy is changed only through the `SetVerificationPolicy` governance action, which sets one chain's complete policy (accepted, required and governance-required schemes, and verifiers). A chain MUST reject a policy unless its accepted schemes are non-empty, its required and governance-required schemes are subsets of its accepted schemes, every accepted scheme that the chain does not verify natively has exactly one verifier, every verifier is for such a scheme, and every accepted scheme has keys in its current Guardian Set. Each policy is complete, so a chain applies only the newest policy it receives and never has to apply missed policies first. A policy whose index is not greater than the last applied one MUST be rejected, so policies cannot go backwards.

#### Integrator Interfaces

Existing interfaces keep their shape, e.g.:

- `parseAndVerifyVM` accepts VAA v1 and v2 and applies the chain's policy.
- `parseVM` returns an empty signature list for VAA v2.
- `verifyVM` and `verifySignatures` verify VAA v1 only. `verifyVM` applies the chain's policy, treating a VAA v1 as a VAA v2 with only a `SchemeSecp256k1` block.
- The VAA hash, and therefore replay protection, is identical across versions.
- On Solana, posted VAAs keep their existing address, derived from the body hash. Core also records which schemes verified each posted VAA, so integrators that require additional schemes can check them. Posting a VAA again with additional schemes adds them to the record.

Only interfaces that apply the chain's policy (e.g. `parseAndVerifyVM` and posting a VAA on Solana) enforce accepted and required schemes. Callers that verify secp256k1 signatures themselves, whether through `verifySignatures` or by reading Guardian Set state directly, do not, and remain vulnerable to an ECDSA compromise for as long as they do so.

### Guardian

#### Keys

Each Guardian MUST hold one key for every scheme in the current Guardian Set; initially `SchemeSecp256k1` and `SchemeMLDSA44`. Keys are held by the Guardian's signer, optionally using a KMS where the scheme is supported and local keys otherwise (see KMS support). A new key is introduced through `GuardianSetUpgradeV2`. Before signing an upgrade, Guardians SHOULD check that every new key is held by its owner by verifying a signature from that key.

#### Guardian Set information

Guardians MUST read the Guardian Set, including each scheme's key commitments, from the canonical on-chain source (currently Ethereum), as today. Because PQ public keys cannot be recovered from signatures, each Guardian MUST hold every other Guardian's full public key for each PQ scheme in order to verify observations. Guardians MUST obtain these keys from their on-chain publication and MUST check each against the set's commitments. A Guardian does not aggregate a scheme for which it lacks verified keys for the whole set.

Until a Guardian holds verified keys for every PQ scheme of a new Guardian Set, it continues to produce VAAs with the previous Guardian Set, which remains valid for the Guardian Set expiry period. Full public keys MUST therefore be published within that period after the upgrade is applied.

#### Signing

For each observation, a Guardian signs the same digest as VAA v1, the double-keccak256 of the body, once per scheme, as each scheme defines. `SchemeSecp256k1` signs the digest itself, exactly as in VAA v1. `SchemeMLDSA44` signs `keccak256(prefix ‖ digest)` with the VAA prefix of the [Guardian Signer](./0009_guardian_signer.md) whitepaper, in FIPS 204 pure mode with the empty context string. Initially every message is signed with `SchemeSecp256k1` and `SchemeMLDSA44`. Each scheme's signatures are computed independently, so a slower scheme does not delay the others. ML-DSA signing is randomized, so a Guardian's signature bytes for a message are not deterministic. TBD for future schemes: whether a scheme is signed for every message or only on request (e.g. SLH-DSA).

Internal gossip messages (heartbeats, governor configuration and status, observation requests, etc) and delegated guardian observations MUST be signed with both `SchemeSecp256k1` and `SchemeMLDSA44` for post-quantum protection. For `SchemeSecp256k1`, signing is unchanged: the signature is over `keccak256(prefix ‖ data)`, using the message type's prefix (see the [Guardian Signer](./0009_guardian_signer.md) whitepaper). For `SchemeMLDSA44`, the same digest is signed in FIPS 204 pure mode with the empty context string. Every message a Guardian signs with `SchemeMLDSA44`, VAAs included, is therefore `keccak256(prefix ‖ data)` with a prefix from the Guardian Signer whitepaper, and a Guardian's ML-DSA key MUST NOT sign anything else. Receivers verify the signature for every scheme in the current Guardian Set.

#### Observations

Observations gossiped between Guardians carry one signature per scheme. A Guardian MUST verify each peer signature against that peer's key for the scheme before counting it toward quorum. Gossip MUST handle the larger observations that PQ signatures produce.

#### Quorum and VAA production

Quorum is reached separately for each scheme. When a scheme reaches quorum, its signature block is added to the message's VAA v2. Blocks can be added later as more schemes reach quorum, and the body and hash never change. A VAA v1 is equivalent to the VAA v2's `SchemeSecp256k1` block. It is produced, with the same latency as today, for as long as secp256k1 is in the Guardian Set. Reobservation produces signatures for every scheme.

#### API

Changes are additive; existing routes return the same responses. See GET Signed VAA v2 and GET Guardian Set (updated).

#### Unaffected components

The Governor, Accountant limits and Notary act on the message, not its signatures, and are unchanged.

#### Scope

The following are currently considered out of scope:

- the libp2p Ed25519 peer identity and libp2p's own message signing
- [CCQ](./0013_ccq.md) responses, which are verified on-chain
- manager service transactions
- accountant observations submitted to Wormchain

### API / database schema

#### VAA v2

```go
VAA struct {
    // --------------------------------------------------------------------
    // HEADER - these values are not part of the observation and instead
    // carry metadata used to interpret the observation. It is not signed.
    //
    // Because the header is not signed, verifiers MUST derive their
    // verification policy (accepted and required) from
    // on-chain state and never from header contents. Relayers MAY remove
    // signature blocks without invalidating the VAA.

    // Protocol version of the entire VAA.
    Version uint8 = 2  // <-- CHANGED

    // GuardianSetIndex is the index of the guardian set that signed this VAA.
    // A guardian set defines one public key commitment per guardian for each supported
    // scheme. Guardian i is the same guardian in every scheme.
    GuardianSetIndex uint32

    // Number of signature blocks included in this VAA.
    LenSignatureBlocks uint8 // <-- NEW

    // SignatureBlocks contain one block per signature scheme, in strictly
    // ascending SchemeID order with no duplicates.
    SignatureBlocks []*SignatureBlock // <-- NEW

    // --------------------------------------------------------------------
    // BODY - unchanged from VAA v1. These fields are *deterministically* set
    // by the Guardian nodes when making an observation. They uniquely identify
    // a message and are used for replay protection.
    //
    // Any given message MUST NEVER result in two different VAAs. The body,
    // and therefore the hash of the body, is identical across VAA versions
    // and signature schemes.
    //
    // These fields are part of the signed digest.
    Timestamp        time.Time // uint32
    Nonce            uint32
    EmitterChain     ChainID
    EmitterAddress   Address
    Sequence         uint64
    ConsistencyLevel uint8
    Payload          []byte
}

// SchemeID identifies one exact signature scheme variant. A change in
// variant (e.g. parameters, encoding or pre-hash mode) MUST be assigned a
// new SchemeID.
SchemeID uint8

const (
    // 0 is reserved and invalid.
    SchemeInvalid SchemeID = 0

    // secp256k1 ECDSA, encoded exactly as a VAA v1 signature:
    // r(32) | s(32) | v(1), where v is the raw recovery byte (0 or 1).
    // Verified against the guardian set's 20-byte addresses.
    SchemeSecp256k1 SchemeID = 1

    // ML-DSA-44 per FIPS 204, pure mode (ML-DSA.Sign / ML-DSA.Verify, not
    // HashML-DSA), with the empty context string, over the 32-byte message
    //   M = keccak256("vaa_digest_00000000000000000000000|" ‖ digest)
    // where digest = keccak256(keccak256(body)) is the VAA signing digest and
    // the prefix is the VAA prefix of the Guardian Signer whitepaper. The
    // message formatted for signing is therefore
    //   M′ = 0x00 ‖ 0x00 ‖ M
    // Public key: 1,312 bytes (pkEncode). Signature: 2,420 bytes (sigEncode).
    // Commitment: keccak256(pk).
    SchemeMLDSA44 SchemeID = 2

    // Further schemes are defined as they are adopted, for example:
    // SchemeFNDSA512      SchemeID = 3 // FIPS 206 FN-DSA-512, padded encoding
    // SchemeSLHDSA128s    SchemeID = 4 // FIPS 205 SLH-DSA-SHA2-128s
)

// SignatureBlock contains the signatures of one scheme.
SignatureBlock struct {
    // Scheme of all signatures in this block.
    SchemeID SchemeID

    // Length, in bytes, of the remainder of this block (LenSignatures and
    // Signatures). Allows parsers to skip blocks of unknown schemes. Parsers
    // MUST check that either LenSignatures is 0 and BlockLen is 1, or
    // BlockLen - 1 is a multiple of LenSignatures and each signature is at
    // least one byte. A signature's length for its scheme is checked when it
    // is verified: by Core for schemes it verifies natively, otherwise by the
    // scheme's verifier.
    BlockLen uint32

    // Number of signatures included in this block.
    LenSignatures uint8

    // Signatures in strictly ascending guardian index order.
    Signatures []*Signature
}

// Signature of a single guardian.
Signature struct {
    // Index of the guardian in the guardian set.
    Index uint8
    // Signature bytes. The length is fixed per scheme, e.g. 65 bytes for
    // SchemeSecp256k1.
    Signature []byte
}
```

#### GuardianSetUpgradeV2

```go
// GuardianSetUpgradeV2 is a VAA that instructs an implementation to upgrade the
// current guardian set, including a key commitment per guardian for each
// signature scheme.
GuardianSetUpgradeV2 struct {
    // Core Wormhole Module
    Module [32]byte = "Core"
    // Action index (6 for GuardianSet Upgrade V2)
    Action uint8 = 6
    // This update is chain independent
    Chain uint16 = 0

    // New GuardianSet index, shared across all schemes
    NewGuardianSetIndex uint32
    // Number of guardians in the new set
    NumGuardians uint8
    // Number of schemes with keys in the new set
    NumSchemes uint8
    // Key commitments per scheme, in strictly ascending SchemeID order with no duplicates
    Schemes []SchemeKeys
}

// SchemeKeys commits to one key per guardian for a single scheme.
SchemeKeys struct {
    SchemeID SchemeID
    // Exactly NumGuardians 32-byte commitments, in guardian index order.
    // Each SchemeID defines its commitment: keccak256(pk) of its public key
    // encoding, or, for schemes whose public key is exactly 32 bytes, the
    // key itself.
    //
    //   SchemeSecp256k1  keccak256(X(32) || Y(32)), the 64-byte uncompressed
    //                    point without the 0x04 prefix. The guardian's
    //                    20-byte address is commitment[12:].
    //   SchemeMLDSA44    keccak256(1,312-byte pk, FIPS 204 pkEncode)
    //   SchemeFNDSA512   e.g. keccak256(897-byte pk, FIPS 206, not finalized)
    //   SchemeSLHDSA128s e.g. the 32-byte pk itself, PK.seed(16) || PK.root(16)
    //                    per FIPS 205
    KeyCommitments [][32]byte
}
```

The key commitment is used instead of the full public key primarily as a size optimization. e.g. Solana's v1 transaction size limit is 4,096 bytes, a 19-guardian set with full keys for the 4 mentioned schemes would be ~43KB vs ~2.4KB with commitments.

For schemes whose commitment is a hash (e.g. secp256k1, ML-DSA and FN-DSA), full public keys are published on-chain via a permissionless submission checked against the commitments (see Core). For the ML-DSA and FN-DSA schemes, the public keys are required for verification and cannot be recovered from signatures, so they must either be stored on-chain or passed in at verification time. Because every key is checked against its on-chain commitment, the submitter does not need to be trusted.

#### SetVerificationPolicy

```go
// SetVerificationPolicy is a VAA that sets a chain's complete signature
// scheme verification policy.
SetVerificationPolicy struct {
    // Core Wormhole Module
    Module [32]byte = "Core"
    // Action index (7 for Set Verification Policy)
    Action uint8 = 7
    // Target chain ID (chain-specific; 0 is invalid)
    Chain uint16

    // MUST be greater than the PolicyIndex of the last policy applied on this
    // chain. Gaps are allowed: unlike GuardianSetIndex, it need not increase
    // by exactly 1, and a chain may skip directly to the latest policy.
    // Since each policy is complete, a chain never needs a policy it missed
    // (e.g. while offline), and requiring every index would block later
    // policies behind one that can no longer be applied or should not be
    // (e.g. one whose verifier was compromised), unless governance reissued
    // a replacement under the same index. Gaps also let governance use the
    // same, latest index for every chain it updates.
    PolicyIndex uint64

    // Bit n corresponds to SchemeID n; bit 0 MUST be 0 in each.
    // Accepted MUST be non-empty, and Required and GovernanceRequired MUST be
    // subsets of Accepted (see Core: Governance).
    Accepted           [32]byte // uint256 bitmap
    Required           [32]byte // uint256 bitmap
    GovernanceRequired [32]byte // uint256 bitmap

    // Number of verifiers
    NumVerifiers uint8
    // One verifier for each accepted scheme that this chain does not verify
    // natively, and no others, in strictly ascending SchemeID order.
    Verifiers []SchemeVerifier
}

// SchemeVerifier names the program that verifies one scheme on the target chain.
SchemeVerifier struct {
    SchemeID SchemeID
    // Chain-specific address of a program implementing the runtime's
    // standard verifier interface. SHOULD be immutable.
    Verifier [32]byte
}
```

On EVM, the standard verifier interface is:

```solidity
interface ISchemeVerifier {
    /// True iff `signature` is valid for `digest` under the key with this commitment.
    function verify(bytes32 commitment, bytes32 digest, bytes calldata signature) external view returns (bool);
}
```

#### GET Signed VAA v2

```
GET /v2/signed_vaa/{chain}/{emitter}/{sequence}[?schemes={id}[,{id}...]]
```

Returns the VAA v2 for the given message ID.

- `schemes` (optional): a comma-separated list of decimal `SchemeID`s, e.g. `?schemes=1,3`. The returned VAA contains only the signature blocks of the listed schemes, in ascending `SchemeID` order regardless of the order or repetition in the request. If `schemes` is omitted or empty, the VAA contains every scheme that has reached quorum.

Response, the same shape as `/v1/signed_vaa`:

```json
{ "vaaBytes": "<base64-encoded VAA v2>" }
```

| Status | Condition                                                                                                                         |
| ------ | --------------------------------------------------------------------------------------------------------------------------------- |
| 200    | The VAA exists and every requested scheme has reached quorum                                                                      |
| 400    | `schemes` is malformed (not a comma-separated list of integers in 1–255)                                                          |
| 404    | The VAA is not found, a requested scheme has not reached quorum or is not recognized, or the Guardian does not support this route |

`/v1/signed_vaa/{chain}/{emitter}/{sequence}` is unchanged. It returns VAA v1, which is equivalent to the VAA v2's `SchemeSecp256k1` block, for as long as VAA v1 is produced.

#### GET Guardian Set (updated)

<!-- cspell:disable -->

```
GET /v1/guardianset/current[?schemes={id}[,{id}...]]
GET /v1/guardianset/index/{index}[?schemes={id}[,{id}...]]     (new)
```

<!-- cspell:enable -->

Returns the current Guardian Set, or the Guardian Set with the given index. The information is read from the canonical on-chain source (currently Ethereum): addresses and key commitments from Core, and full public keys from their on-chain publication, each checked against its commitment.

- `schemes` (optional): a comma-separated list of decimal `SchemeID`s, with the same rules as GET Signed VAA v2. If present, `schemes` in the response is limited to the listed schemes. If omitted or empty, all schemes are returned.

Response:

```json
{
  "guardianSet": {
    "index": 5,
    "addresses": ["0x58CC3AE5C097b213cE3c81979e1B9f9570746AA5", "..."],
    "schemes": [
      {
        "schemeId": 1,
        "commitments": ["0xc0a6c424...29395bdf", "..."],
        "publicKeys": ["0x79be667e...fb10d4b8", "..."]
      },
      {
        "schemeId": 2,
        "commitments": ["0x...", "..."],
        "publicKeys": ["0x...", "..."]
      }
    ]
  }
}
```

- `addresses` is unchanged: the 20-byte secp256k1 address of each Guardian, in Guardian index order. It is empty if the set has no `SchemeSecp256k1` keys.
- `schemes` is new. It has one entry per scheme in the set, in ascending `SchemeID` order. `commitments` and `publicKeys` are hex-encoded with a leading 0x, in Guardian index order, with one entry per Guardian. `commitments` are as defined in `GuardianSetUpgradeV2`; for a scheme whose public key is its commitment, both lists are identical. Clients should check each public key against its commitment.
- For Guardian Sets created by the original Guardian Set upgrade (action 2), `schemes` is empty: only addresses exist on-chain for those sets.

| Status | Condition                                                                                                                   |
| ------ | --------------------------------------------------------------------------------------------------------------------------- |
| 200    | The Guardian Set exists                                                                                                     |
| 400    | `index` or `schemes` is malformed                                                                                           |
| 404    | No Guardian Set with that index is known, a requested scheme is not in the set, or the Guardian does not support this route |

## Caveats

- A Wormhole integration is only as secure as the weakest chain it accepts an attestation from. PQC in Wormhole doesn't help an integration if a chain it accepts attestations from is compromised first.
- It’s too early to know exactly which signature scheme's verification implementations will be supported efficiently on-chain
- The cost in all dimensions (time, compute, gas, storage, etc) will increase significantly
- Existing integrators who check VAA version or verify signatures directly (or via optimized SDK / shim / etc) will break when they receive v2 VAAs or when ECDSA signing / VAA v1 generation stops

### Core Bootstrapping

A new Core deployment starts with the initial Guardian Set of the single original Guardian and replays every Guardian Set upgrade governance VAA up to the current set, as today. The keys of early Guardian Sets are secp256k1 and will eventually be broken, and anyone can submit governance to a new deployment (e.g. `submitNewGuardianSet` on EVM), so an attacker holding such a key could hijack the deployment before the replay completes. The validation already required of new deployments covers this: after the last upgrade is replayed, the deployment's Guardian Set and other governance-controlled state (e.g. its implementation) MUST match the expected values. A deployment MUST NOT go live until the Guardian Set expiry period (e.g. 24 hours on EVM) has passed since the last upgrade was replayed, since until then every previous Guardian Set, including the original, can still sign VAAs it accepts.

Pre-existing deployments should include the requisite upgrade and land the governance that registers PQ keys, which is itself signed with ECDSA, before a credible threat.

### Incident Response Time and Hybrid Verification

Disabling a compromised scheme requires Guardian governance - a `SetVerificationPolicy` VAA for each chain - and relaying the resulting governance VAA to every chain. In the event of an actionable compromise, an attacker may move faster than that. To mitigate such attacks, high-value integrations should consider hybrid verification that requires more than one signature scheme.

### Single PQ scheme

Initially ML-DSA-44 is the only PQ scheme. If it is disabled, governance falls back to the remaining governance-required schemes, i.e. secp256k1 alone. Adopting a second PQ scheme, at least for governance, removes this single point of failure.

### KMS support

The guardian has support for AWS KMS, which as of this writing, only has support for `ML-DSA-44` of the three schemes that Solana plans to support. The guardian's KMS integration is currently secp256k1-only, so ML-DSA support is new code. Also, ML-DSA keys can't be imported into or exported from AWS KMS. `SchemeMLDSA44` uses the empty context string, which the `RAW` message type supports; a non-empty context string would need the [`EXTERNAL_MU`](https://aws.amazon.com/blogs/security/how-to-create-post-quantum-signatures-using-aws-kms-and-ml-dsa/) message type.

### Standards

As mentioned previously, these schemes and implementations are relatively fresh. The most important aspect is to enable a nimble and diverse approach while maintaining operational effectiveness.

As of December 2026

- FIPS 204 ML-DSA-44 is not compatible with "Dilithium2" (round 3)
- FIPS 205 SLH-DSA defines both SHA2 and SHAKE variants
- FIPS 206 FN-DSA (previously Falcon) is not finalized and may differ from round-3 Falcon

Guardians and every on-chain verifier must agree on the exact variant.

For example, for ML-DSA-44, EVM verification requires a precompile that accepts FIPS 204 pure-mode signatures; the [current EIP-8051 draft](https://github.com/ethereum/EIPs/blob/097e4a9c8648aab13c15b417dbddb2c68a1155f7/EIPS/eip-8051.md) (as of December 2026) does not, since it computes μ over the 32-byte message without pure mode's `0x00 ‖ len(ctx) ‖ ctx` formatting and with a 32-byte `tr`.

## Alternatives Considered

### One scheme per VAA (a VAA version per scheme)

Instead of containing any number of schemes, a v2 VAA could have included only one scheme in the header or a different version per scheme. However, this would have required integrators to store intermediate verification state of required schemes. This proposal allows a relayer to construct the v2 VAA with the schemes an integrator requires.

### More than 255 possible SchemeIDs

Keeping SchemeID restricted to a uint8 (255 usable schemes) allows for a bitmap of accepted or required schemes to be represented as a uint256. This comes with a tradeoff of the 256th scheme requiring a protocol change.

### Commitment-to-key lookup

Instead of publishing every full public key in a guardian set on-chain _after_ the `GuardianSetUpgradeV2` lands on-chain, the Core (or another contract) could instead host a lookup of commitments to full public keys per scheme.

This would let anyone publish keys before the GuardianSetUpgradeV2 is submitted, so each scheme would be usable as soon as the new set takes effect. Guardians would not need to keep producing VAAs with the previous set while keys are published. Submissions would also be simpler (no set index, scheme or Guardian index), and a key reused across sets would only be stored once.

It was not chosen because it adds a separate content-addressed store and a lookup to every verifier that needs full keys, and the delay of storing the keys afterwards is short when their publication is prepared alongside the upgrade, and covered by the previous set's expiry period.

### FIPS 204 context strings

ML-DSA supports domain separation natively: pure mode signs `M′ = 0x00 ‖ len(ctx) ‖ ctx ‖ M` for a context string `ctx` of up to 255 bytes. `SchemeMLDSA44` could have signed the VAA digest with a context such as `wormhole_vaa`, and gossip digests with each message type's prefix as the context.

Instead, `SchemeMLDSA44` uses the empty context and puts the prefix into the signed digest, `keccak256(prefix ‖ data)`, as the [Guardian Signer](./0009_guardian_signer.md) whitepaper already does for secp256k1. Both give the same domain separation, but the prefix:

- makes the message a scheme signs for each message type the same 32-byte digest, built the same way in every scheme, so signers take a digest and nothing scheme-specific
- works with the AWS KMS `RAW` message type, which does not support a context string
- lets chains deploy an existing empty-context verifier unmodified, along with the testing and proofs behind it

secp256k1 VAA signatures stay unprefixed, so that a VAA v2's `SchemeSecp256k1` block remains exactly the VAA v1 signatures.

### Direct on-chain Guardian attestation

The Guardians only need to generate secp256k1 signatures as a portable way to attest to messages that can then be verified on any chain. It is possible, however, for the Guardians to directly submit transactions which attest a message. Every chain could then inherit the security of its native transaction verification.

#### Changes required

To remove the need for secp256k1 signatures on VAAs, while keeping on-chain integrator interfaces compatible, the following changes would be required:

- A Guardian Set would instead need to be represented, per chain, by a list of accounts / callers on that chain. These are the permissioned accounts / callers who can attest to messages.
- Guardian Set rotation would therefore be akin to an admin handoff, per chain. Instead of one universal Guardian Set, Guardian Sets would be per chain.
- Verification state would be stored on-chain, per Guardian Set, per digest. For example, each Guardian's attestation transaction could flip a bit in a u256 bitmap corresponding to their index in the Guardian Set. Verification could then be performed for a message simply by checking the verification state.
- Some additional method would be required to signal to the Guardians that attestations need to be posted to another chain and likely collect payment for the destination costs required. This could be done by relayers and may not be substantially different in complexity from the changes already required by this design.
- Instead of signing and gossiping signatures, Guardians could then submit transactions directly to the destination chains.
- Each Guardian could configure the signature scheme required by its accounts, per chain, as the chain allows.

Other Guardian-signed messages, such as Accountant observations and heartbeats, would still require signatures and gossip.

It may be possible to reclaim the storage cost of these verifications in a similar way to the Solana rent reclamation. Even though there exists an off-chain artifact of Guardians' attestation in a VAA today, it is already not permanently valid on-chain as it is no longer valid after the available signatures no longer represent a quorum of Guardians in the active set. Nevertheless, this mechanism may be slightly different than what integrators expect of VAA expiry today.

#### Pros

- Inter-Guardian or public Guardian communication (e.g. gossip) would no longer be required to reach VAA quorum.
- Quorum would be visible publicly, on-chain, reducing the need for additional infrastructure.
- Verification on each chain would inherit the transaction security of that chain or as opted by each Guardian. This allows for enforcing PQC as soon as a chain reasonably supports it.
- Guardians could adopt a diversity of signature schemes or approval could be delegated to a contract requiring a blend of schemes, as chains allow.
- Attestation is cheap compared to post-quantum verification. A quorum of small transactions that each flip a bit costs well under 1M gas in total on EVM, versus roughly 16M gas to verify a quorum of `SchemeMLDSA44` signatures, though the exact cost relies on the configuration of each guardian and the cost imposed by each chain.

#### Cons

- Guardians now need to manage hot wallets and balances for every chain and the Guardian node (or related software) needs to support the corresponding transaction submission.
- The first caller will likely incur a higher cost to post their attestation. It's unclear whether this cost can be reclaimed, though as mentioned above it may be possible.
- Security of each chain's integrations (and downstream impacts) now relies solely on the transaction verification of each chain and the Guardians' individual configuration choices there. This is not _entirely_ unlike how each chain's integrations are reliant on the signature verification implementation of each chain's Core.
- Forging an attestation requires compromising a quorum of Guardians' accounts on that chain, so each chain is as secure as its best-configured superminority of Guardians. If that fails, it is equivalent to a signature verification bypass, and the chain's deployments may be unrecoverable.
- Likewise, a chain may become bricked if a superminority of Guardians permanently loses the ability to submit transactions successfully, as the remaining Guardians cannot reach quorum, even to rotate the Guardian Set.
- Today, one Guardian Set can be submitted to every chain. With this approach, chains are managed with completely independent Guardian Sets and nothing innately links them to the same entity.

#### Conclusion

Logistically, this is arguably more of a Wormhole v3 than it is a VAA v2, especially as there will be no portable, off-chain "Verifiable Action Approval" artifact anymore.

It could maintain backwards compatibility on-chain for certain integrators in the same way as this design. In fact, it could be combined with this design as a verifier for a new scheme, initially accepted alongside secp256k1 and later replacing it.

## Security Considerations

Signature verification is perhaps _the_ most security sensitive part of the Wormhole implementation. Changes should be made with extreme caution and well vetted.

Governance VAAs must reach quorum in every governance-required scheme. Once a PQ scheme is governance-required, an ECDSA compromise alone cannot forge governance. Until then, including while a PQ scheme is accepted but not yet governance-required, an ECDSA compromise can still forge governance, so that window should be kept short.

Accepting a PQ scheme does not by itself protect ordinary VAAs: while `SchemeSecp256k1` is accepted on a chain and no PQ scheme is required, an ECDSA compromise can still forge VAAs there. Full protection requires requiring a PQ scheme or removing `SchemeSecp256k1` from the accepted schemes. This applies only to integrators that verify through the Core's policy-aware interfaces.

Core trusts the verifiers named in its policy: a faulty or malicious verifier can accept forged signatures for its scheme. Choosing verifiers gives governance no power it lacks today, since governance can already upgrade Core, but each verifier warrants the same review as Core's own signature verification.

A verifier that rejects valid signatures locks governance on its chain once its scheme is governance-required or required. Governance VAAs must then reach quorum in that scheme, so no governance VAA can pass there: not the `SetVerificationPolicy` that would replace the verifier, and not a Core upgrade. Each verifier MUST therefore be tested on its target chain, by verifying real signatures from the current Guardian Set's keys, before its scheme is governance-required or required. Accepting the scheme first, without requiring it, allows this test with real VAAs, and a verifier that fails it can still be replaced.
