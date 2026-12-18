package txverifier

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/wormhole-foundation/wormhole/sdk/vaa"
)

// Constants
const (
	MAX_DECIMALS = 8
	// A pair of origin address and origin chain to identify assets moving in and out of the bridge.
	KEY_FORMAT = "%s-%d"

	// CacheMaxSize is the maximum number of entries that should be in any of the caches.
	CacheMaxSize = 100

	// CacheDeleteCount specifies the number of entries to delete from a cache once it reaches CacheMaxSize.
	// Must be less than CacheMaxSize.
	CacheDeleteCount = 10

	// Invariant violation messages.
	INVARIANT_NO_DEPOSIT           = "bridge transfer requested for tokens that were never deposited"
	INVARIANT_INSUFFICIENT_DEPOSIT = "bridge transfer requested for more tokens than were deposited"
	INVARIANT_DUPLICATE_MSG_ID     = "bridge transfer requested for duplicate message IDs"
)

type TxBlockHashKey struct {
	TxHash    common.Hash
	BlockHash common.Hash
}

// msgID is a unique identifier the corresponds to a VAA's "message ID".
// i.e.emitter_chain/emitter_address/sequence tuple. In this package, it is used
// to identify a single LogMessagePublished event, which in turn maps onto a unique
// MessagePublication elsewhere in the Guardian code.
type msgID struct {
	// Sequence of the VAA
	Sequence uint64
	// EmitterChain the VAA was emitted on
	EmitterChain vaa.ChainID
	// EmitterAddress of the contract that emitted the Message
	EmitterAddress vaa.Address
}

// MessageID returns a human-readable emitter_chain/emitter_address/sequence tuple.
func (m *msgID) String() string {
	return fmt.Sprintf("%d/%s/%d", m.EmitterChain, m.EmitterAddress, m.Sequence)
}

func (m *msgID) Empty() bool {
	return m.EmitterChain == 0 && m.EmitterAddress == ZERO_ADDRESS_VAA && m.Sequence == 0
}

// NewMsgID creates a new msgID from a string in the format "chainID/emitterAddress/sequence".
func NewMsgID(in string) (msgID, error) {
	if len(in) == 0 {
		return msgID{}, errors.New("msgIDStr is empty")
	}
	parts := strings.Split(in, "/")
	if len(parts) != 3 {
		return msgID{}, errors.New("invalid msgID: must be in the format chainID/emitterAddress/sequence")
	}

	chainID, err := vaa.StringToKnownChainID(parts[0])
	if err != nil {
		return msgID{}, err
	}

	supported := IsSupported(chainID)
	if !supported {
		return msgID{}, fmt.Errorf("chainID %d (%s) is does not have a Transfer Verifier implementation or is not supported", chainID, chainID.String())
	}

	emitterAddress, err := vaa.StringToAddress(parts[1])
	if err != nil {
		return msgID{}, err
	}

	sequence, err := strconv.ParseUint(parts[2], 10, 64)
	if err != nil {
		return msgID{}, err
	}

	if chainID == vaa.ChainIDUnset || emitterAddress == ZERO_ADDRESS_VAA {
		return msgID{}, errors.New("invalid msgID: chainID or emitterAddress is unset or zero")
	}

	return msgID{
		EmitterChain:   chainID,
		EmitterAddress: emitterAddress,
		Sequence:       sequence,
	}, nil

}

// Custom error type used to signal that a core invariant of the token bridge has been violated.
type InvariantError struct {
	Msg string
}

func (i InvariantError) Error() string {
	return fmt.Sprintf("invariant violated: %s", i.Msg)
}

// Extracts the value at the given path from the JSON object, and casts it to
// type T. If the path does not exist in the object, an error is returned.
func extractFromJsonPath[T any](data json.RawMessage, path string) (T, error) {
	var defaultT T

	if data == nil {
		return defaultT, fmt.Errorf("supplied JSON data is nil")
	}

	var obj map[string]interface{}
	err := json.Unmarshal(data, &obj)
	if err != nil {
		return defaultT, err
	}

	// Split the path and iterate over the keys, except for the final key. For
	// each key, check if it exists in the object. If it does exist and is a map,
	// update the object to the value of the key.
	keys := strings.Split(path, ".")
	for _, key := range keys[:len(keys)-1] {
		if obj[key] == nil {
			return defaultT, fmt.Errorf("key %s not found", key)
		}

		if v, ok := obj[key].(map[string]interface{}); ok {
			obj = v
		} else {
			return defaultT, fmt.Errorf("can't convert to key to map[string]interface{} type")
		}
	}

	// If the final key exists in the object, return the value as T. Otherwise,
	// return an error.
	if value, exists := obj[keys[len(keys)-1]]; exists {
		if v, ok := value.(T); ok {
			return v, nil
		} else {
			return defaultT, fmt.Errorf("can't convert to type %T", *new(T))
		}
	} else {
		return defaultT, fmt.Errorf("key %s not found", keys[len(keys)-1])
	}
}

// Normalize the amount to 8 decimals. If the amount has more than 8 decimals,
// the amount is divided by 10^(decimals-8). If the amount has less than 8
// decimals, the amount is returned as is.
// https://wormhole.com/docs/build/start-building/supported-networks/evm/#addresses
func normalize(amount *big.Int, decimals uint8) (normalizedAmount *big.Int) {
	if amount == nil {
		return nil
	}
	if decimals > MAX_DECIMALS {
		exponent := new(big.Int).SetInt64(int64(decimals - 8))
		multiplier := new(big.Int).Exp(new(big.Int).SetInt64(10), exponent, nil)
		normalizedAmount = new(big.Int).Div(amount, multiplier)
	} else {
		return amount
	}

	return normalizedAmount
}

// denormalize() scales an amount to its native decimal representation by multiplying it by some power of 10.
// See also:
//   - documentation:
//     https://github.com/wormhole-foundation/wormhole/blob/main/whitepapers/0003_token_bridge.md#handling-of-token-amounts-and-decimals
//     https://wormhole.com/docs/build/start-building/supported-networks/evm/#addresses
//   - solidity implementation:
//     https://github.com/wormhole-foundation/wormhole/blob/91ec4d1dc01f8b690f0492815407505fb4587520/ethereum/contracts/bridge/Bridge.sol#L295-L300
func denormalize(
	amount *big.Int,
	decimals uint8,
) (denormalizedAmount *big.Int) {
	if decimals > 8 {
		// Scale from 8 decimals to `decimals`
		exponent := new(big.Int).SetInt64(int64(decimals - 8))
		multiplier := new(big.Int).Exp(new(big.Int).SetInt64(10), exponent, nil)
		denormalizedAmount = new(big.Int).Mul(amount, multiplier)

	} else {
		// No scaling necessary
		denormalizedAmount = new(big.Int).Set(amount)
	}

	return denormalizedAmount
}

// SupportedChains returns a slice of Wormhole Chain IDs that have a Transfer Verifier implementation.
func SupportedChains() []vaa.ChainID {
	return []vaa.ChainID{
		// Mainnets
		vaa.ChainIDEthereum,
		vaa.ChainIDSui,
		// Testnets
		vaa.ChainIDSepolia,
		vaa.ChainIDHolesky,
	}
}

// IsSupported returns true if the chain ID is supported by the Transfer Verifier.
func IsSupported(cid vaa.ChainID) bool {
	return slices.Contains(SupportedChains(), cid)
}

// ValidateChains validates that a slice of uints correspond to chain IDs with a Transfer Verifier implementation.
// Returns a slice of the input values converted into valid, known ChainIDs.
// Returns nil when an error occurs.
func ValidateChains(
	// Uints to be validated. This type is selected because it can be used with Cobra's `UintSlice()` function.
	input []uint,
) ([]vaa.ChainID, error) {
	if len(input) == 0 {
		return nil, errors.New("no chain IDs provided for transfer verification")
	}
	knownChains := vaa.GetAllNetworkIDs()
	supportedChains := SupportedChains()

	// NOTE: Using a known capacity and counter here avoids unnecessary reallocations compared to using `append()`.
	enabled := make([]vaa.ChainID, len(input))
	i := uint8(0)
	for _, chain := range input {
		if chain > uint(math.MaxUint16) {
			return nil, fmt.Errorf("uint %d exceeds MaxUint16", chain)
		}
		chainId := vaa.ChainID(chain)

		if !slices.Contains(knownChains, chainId) {
			return nil, fmt.Errorf("chainId %d is not a known Chain ID", chainId)
		}

		if !slices.Contains(supportedChains, chainId) {
			return nil, fmt.Errorf("chainId %d does not have a Transfer Verifier implementation", chainId)
		}

		enabled[i] = chainId
		i++
	}

	return enabled, nil
}

// lockedMap is a thread-safe wrapper around a map. Given the number of caches used by
// the Transfer Verifier, this wrapper avoids the need to manually lock and unlock
// mutexes across all the different get/set call sites.
type lockedMap[K comparable, V any] struct {
	mu    sync.Mutex
	inner map[K]V
}

// Wraps the inner map's read access in a mutex lock/unlock operation.
func (lm *lockedMap[K, V]) Get(key K) (V, bool) {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	val, exists := lm.inner[key]
	return val, exists
}

// Wraps the inner map's write access in a mutex lock/unlock operation.
func (lm *lockedMap[K, V]) Set(key K, value V) {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	lm.inner[key] = value
}

// Get the length of the inner map.
func (lm *lockedMap[K, V]) Len() int {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	return len(lm.inner)
}

// PruneIfFull deletes at least CacheDeleteCount entries at random from the
// inner map, if the amount of entries exceeds CacheMaxSize.
// Returns the number of entries deleted.
func (lm *lockedMap[K, V]) PruneIfFull() int {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	if len(lm.inner) <= CacheMaxSize {
		return 0
	}

	deleteCount := max(CacheDeleteCount, len(lm.inner)-CacheMaxSize)
	deleted := 0
	for key := range lm.inner {
		delete(lm.inner, key)
		deleted++
		if deleted >= deleteCount {
			break
		}
	}
	return deleted
}

// SetIfAbsent inserts a key and value into the map only if the key does not already exist.
func (lm *lockedMap[K, V]) SetIfAbsent(key K, value V) bool {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	if _, exists := lm.inner[key]; exists {
		return false
	}
	lm.inner[key] = value
	return true
}

func NewLockedMap[K comparable, V any]() *lockedMap[K, V] {
	return &lockedMap[K, V]{
		inner: make(map[K]V),
	}
}

// evaluationsLockedMap is a specialized lockedMap for receipt evaluations that supports pruning by block number.
type evaluationsLockedMap struct {
	lockedMap[TxBlockHashKey, *receiptEvaluation]
}

// PruneOlderThan iterates over the cached receipt evaluations and removes those with a
// block number older than the specified block.
// Returns the number of entries removed.
func (elm *evaluationsLockedMap) PruneOlderThan(block uint64) int {
	elm.mu.Lock()
	defer elm.mu.Unlock()

	deleteCount := 0
	for key, evaluation := range elm.inner {
		// evaluations should never be nil, but check it just in case.
		// nil or old evaluations should be removed.
		if evaluation == nil || evaluation.blockNumber < block {
			delete(elm.inner, key)
			deleteCount++
		}
	}
	return deleteCount
}

func NewEvaluationsLockedMap() *evaluationsLockedMap {
	return &evaluationsLockedMap{
		lockedMap: *NewLockedMap[TxBlockHashKey, *receiptEvaluation](),
	}
}

// upsert inserts a new key and value into a map or update the value if the key already exists.
func upsert(
	dict *map[string]*big.Int,
	key string,
	amount *big.Int,
) error {
	if dict == nil || *dict == nil || amount == nil {
		return ErrInvalidUpsertArgument
	}
	d := *dict
	if _, exists := d[key]; !exists {
		d[key] = new(big.Int).Set(amount)
	} else {
		d[key] = new(big.Int).Add(d[key], amount)
	}
	return nil
}

type MsgIdToRequestOutOfBridge map[string]*RequestOutOfBridge

// Represents a request to move assets out of the Sui token bridge
type RequestOutOfBridge struct {
	AssetKey string
	Amount   *big.Int

	// Validation parameters
	DepositMade    bool // True if `assetKey` was deposited into the bridge
	DepositSolvent bool // True if `assetKey` is considered solvent
}

type AssetKeyToTransferIntoBridge map[string]*TransferIntoBridge

// Represents a transfer of assets into the Sui token bridge
type TransferIntoBridge struct {
	Amount  *big.Int
	Solvent bool
}

// validateSolvency checks whether or not the transfers into the brigde are sufficient to cover the
// requests to transfer assets out of the bridge.
//   - if an asset is considered insolvent, all requests out of the bridge for that asset are marked
//     as invalid.
//   - if an asset is considered solvent, all requests out of the bridge for that asset are marked
//     as valid.
//
// The typical case where this would be important is when multiple bridge transfers are requested in
// the same transaction. If the transfers are of different assets, it's important that one asset's
// insolvency does not affect the validity of other bridge transfers.
func validateSolvency(
	requests MsgIdToRequestOutOfBridge,
	transfers AssetKeyToTransferIntoBridge,
) (MsgIdToRequestOutOfBridge, error) {
	resolved := make(MsgIdToRequestOutOfBridge)

	insolventAssetKeys := []string{}

	// Check that all requests and transfers have non-nil amounts.
	// This function assumes that amounts are non-nil, so an error is returned if
	// any amount is nil. An empty resolution map is also returned.
	for msgIdStr, request := range requests {
		if request.Amount == nil {
			return resolved, fmt.Errorf("nil amount in request out of bridge for msgID %s", msgIdStr)
		}
	}

	for assetKey, transfer := range transfers {
		if transfer.Amount == nil {
			return resolved, fmt.Errorf("nil amount in transfer into bridge for assetKey %s", assetKey)
		}
	}

	// First pass: check if assets were deposited for the requests out of the bridge,
	// and subtract the requested amounts from the transfers into the bridge.
	for _, request := range requests {
		transfer, exists := transfers[request.AssetKey]
		if !exists {
			// No transfer into the bridge for this asset. Set depositMade to false.
			request.DepositMade = false
			continue
		}

		// Mark that a deposit was made for this asset.
		request.DepositMade = true

		// Subtract the requested amount from the transfer amount
		transfer.Amount = new(big.Int).Sub(transfer.Amount, request.Amount)

		// The moment the transfer amount goes negative, the asset is insolvent.
		if transfer.Amount.Sign() < 0 {
			insolventAssetKeys = append(insolventAssetKeys, request.AssetKey)
		}
	}

	// Second pass: check each request's assetKey against the list of insolvent assets.
	// If the assetKey is not in the list, then mark the request as solvent.
	for msgIdStr, request := range requests {
		if !request.DepositMade {
			// No deposit was made for this asset. Mark as insolvent.
			request.DepositSolvent = false
		} else if slices.Contains(insolventAssetKeys, request.AssetKey) {
			// Asset is insolvent.
			request.DepositSolvent = false
		} else {
			// Asset is solvent.
			request.DepositSolvent = true
		}

		resolved[msgIdStr] = request
	}

	return resolved, nil
}
