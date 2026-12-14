# Guardian Signer

## Objective

Sign payloads within the Wormhole ecosystem for the purpose of attestation and Guardian identification.

## Background

In order for Guardians to attest to on-chain events or prove their identities when communicating among each other, digital signatures are required. On-chain smart contracts and Guardians hold registries of public keys of trusted Guardian nodes that are permitted to perform certain actions within the Guardian network. Without this system, it would not be possible to distinguish legitimate behavior from malicious.

The Guardian signer is responsible for signing payloads, and can be configured to do so using different [signing technologies](../docs/guardian_signer.md).

## Overview

The Guardian signer is used to sign numerous messages within the Wormhole ecosystem:

- Gossip Messages - Messages that are sent between Guardians, such as heartbeats, governor configs, governor status updates and observation requests.
- On-Chain Observations - Events that occur on-chain that need to be attested to and delivered to different chains, bundled in VAAs (Version 1, and Version 2 for [post-quantum signature schemes](./0018_post_quantum_cryptography.md)).
- Guardian Identification - Wormchain account registration.
- Accountant Observations - Sign observations relevant to token bridge and NTT.
- Cross-Chain Query Responses - Attest to states on other chains.

## Detailed Design

The process for signing gossip messages are as follows:

1. Prepend the message type prefix to the payload.
   - This is to ensure uniqueness of the message, and prevent two gossip messages from being used interchangeably for different operations.
2. Compute the `keccak256` hash of the payload.
3. Compute a signature of the hash using `ethcrypto.Sign()`.

On-chain observations are signed by performing a double-`keccak256` hashing operation on the observation and signing the result. The resulting data structure, which primarily contains information about the observation and the signature, is called a VAA (Verifiable Action Approval).

### Post-quantum signature schemes

Guardians also sign with post-quantum signature schemes (see [Post-Quantum Cryptography](./0018_post_quantum_cryptography.md)), initially ML-DSA-44 (`SchemeMLDSA44`). Every message is signed over a prefixed digest, `keccak256(prefix ‖ data)`, in FIPS 204 pure mode with the empty context string:

- Gossip messages use the same digest as secp256k1: the message type's prefix followed by the payload.
- On-chain observations use the VAA prefix followed by the 32-byte VAA digest, `keccak256(keccak256(body))`. secp256k1 keeps signing the VAA digest itself, without a prefix, so that VAA v1 signatures are unchanged.

A Guardian's post-quantum keys MUST NOT sign anything that is not prefixed this way.

## Prefixes Used

<!-- cspell:disable -->

```go
acct_sub_obsfig_000000000000000000| // token bridge accountant observation
ntt_acct_sub_obsfig_00000000000000| // ntt accountant observation
governor_config_000000000000000000| // gossip governor config
governor_status_000000000000000000| // gossip governor status
heartbeat|                          // gossip heartbeat
signed_observation_request|         // gossip signed observation request
signed_delegate_observation_000000| // gossip signed delegate observation
signed_manager_transaction_0000000| // gossip signed manager transaction
signed_delegate_signatures_bc_0000| // gossip signed delegate observation re-broadcast
mainnet_query_request_000000000000| // query request (mainnet, not signed by guardian)
testnet_query_request_000000000000| // query request (testnet, not signed by guardian)
devnet_query_request_0000000000000| // query request (devnet, not signed by guardian)
query_response_0000000000000000000| // query response
query_response_0000000000000000000| // query response
signed_wormchain_address_00000000|  // wormchain register account as guardian
vaa_digest_00000000000000000000000| // VAA digest (post-quantum schemes only)
```

<!-- cspell:enable -->
