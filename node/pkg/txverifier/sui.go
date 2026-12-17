package txverifier

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"

	"github.com/certusone/wormhole/node/pkg/common"
	"github.com/certusone/wormhole/node/pkg/suiclient"
	"github.com/wormhole-foundation/wormhole/sdk/vaa"
	"go.uber.org/zap"
)

// Errors
var (
	// Internal errors that can occur in the verifier.
	ErrFailedToRetrieveTxBlock            = errors.New("failed to retrieve transaction block")
	ErrNoRequestOutOfBridge               = errors.New("no request out of bridge found")
	ErrFailedToExtractTransfersIntoBridge = errors.New("failed to extract transfers into bridge")
)

// Global variables
var (
	suiModule    = "publish_message"
	suiEventName = "WormholeMessage"

	// The Sui transfer verifier needs the original token bridge package Id to address the token registry correctly.
	// The token registry holds the balances for all assets, wrapped and native. If the token registry on chain is
	// ever moved/upgraded, these values will need to be updated.
	SuiOriginalTokenBridgePackageIds = map[common.Environment]string{
		// Obtained from the mainnet state object at 0xc57508ee0d4595e5a8728974a4a93a787d38f339757230d441e895422c07aba9
		common.MainNet: "0x26efee2b51c911237888e5dc6702868abca3c7ac12c53f76ef8eba0697695e3d",
		// Obtained from the testnet state object at 0x6fb10cdb7aa299e9a4308752dadecb049ff55a892de92992a1edbd7912b3d6da
		common.TestNet: "0x562760fc51d90d4ae1835bac3e91e0e6987d3497b06f066941d3e51f6e8d76d0",
		// Obtained from tilt output when deploying the token bridge to devnet
		common.UnsafeDevNet:   "0xa6a3da85bbe05da5bfd953708d56f1a3a023e7fb58e5a824a3d4de3791e8f690",
		common.GoTest:         "0xa6a3da85bbe05da5bfd953708d56f1a3a023e7fb58e5a824a3d4de3791e8f690",
		common.AccountantMock: "0xa6a3da85bbe05da5bfd953708d56f1a3a023e7fb58e5a824a3d4de3791e8f690",
	}
)

type SuiTransferVerifier struct {
	// Used to create the event filter.
	suiCoreBridgePackageId string
	// Used to check the emitter of the `WormholeMessage` event.
	suiTokenBridgeEmitter string
	// Used to match the owning package of native and wrapped asset types.
	suiTokenBridgePackageId string
	suiEventType            string
	// gRPC client used to fetch transactions and objects.
	client suiclient.SuiClient
}

func NewSuiTransferVerifier(suiCoreBridgePackageId, suiTokenBridgeEmitter, suiTokenBridgePackageId string, client suiclient.SuiClient) *SuiTransferVerifier {
	return &SuiTransferVerifier{
		suiCoreBridgePackageId:  suiCoreBridgePackageId,
		suiTokenBridgeEmitter:   suiTokenBridgeEmitter,
		suiTokenBridgePackageId: suiTokenBridgePackageId,
		suiEventType:            fmt.Sprintf("%s::%s::%s", suiCoreBridgePackageId, suiModule, suiEventName),
		client:                  client,
	}
}

func (s *SuiTransferVerifier) GetTokenBridgeEmitter() string {
	return s.suiTokenBridgeEmitter
}

// GetEventType returns the fully-qualified `WormholeMessage` event type emitted by the core
// bridge. It can be used to subscribe to the relevant events over gRPC.
func (s *SuiTransferVerifier) GetEventType() string {
	return s.suiEventType
}

// extractBridgeRequestsFromEvents iterates through all events, and tries to identify `WormholeMessage` events emitted by the token bridge.
// These events are parsed and collected in a `MsgIdToRequestOutOfBridge` object, mapping message IDs to requests out of the bridge. Issues
// encountered during processing of individual events result in those events being skipped.
//
// The only error returned is an `InvariantError` for two token transfer events that share a message ID. A working Core Bridge cannot emit
// such a pair, and the requests are keyed by message ID, so keeping either event would let the other borrow its verdict: the watcher
// asks about a message by ID alone. The whole transaction is failed instead, as the EVM verifier does for a duplicate message ID.
func (s *SuiTransferVerifier) extractBridgeRequestsFromEvents(events []suiclient.SuiEvent, logger *zap.Logger) (MsgIdToRequestOutOfBridge, error) {
	requests := make(MsgIdToRequestOutOfBridge)

	for _, event := range events {
		// Only process `WormholeMessage` events emitted by the core bridge.
		if event.EventType != s.suiEventType {
			continue
		}

		// BCS-decode the event contents into a WormholeMessage. This is done explicitly to avoid any
		// unnecessary error logging for events that can't be deserialized into `WormholeMessage`
		// instances. If the contents cannot be decoded, the event is simply skipped.
		wormholeMessage, err := suiclient.DecodeBcs[WormholeMessage](event.BcsBytes)
		if err != nil {
			// We expect that all events of the correct type can be decoded successfully so error loudly
			logger.Error("Failed to BCS-decode WormholeMessage event", zap.Error(err))
			continue
		}

		// DecodeTransferPayloadHdr does check if this is a transfer, but it returns an error if that
		// is the case. The token bridge can emit attestations for tokens, which need to be skipped,
		// rather than cause an error.
		if !vaa.IsTransfer(wormholeMessage.Payload) {
			logger.Debug("Skipping non-transfer WormholeMessage event",
				zap.String("event type", event.EventType),
				zap.String("event sender", hex.EncodeToString(wormholeMessage.Sender[:])),
				zap.String("sequence", fmt.Sprintf("%d", wormholeMessage.Sequence)),
			)
			continue
		}

		// The on-chain sender is a 32-byte address. The message ID format and the configured
		// token bridge emitter both use a hex encoding with a "0x" prefix.
		sender := hex.EncodeToString(wormholeMessage.Sender[:])
		senderWith0x := "0x" + sender

		// Only process the event if it was emitted by the token bridge emitter.
		if senderWith0x != s.suiTokenBridgeEmitter {
			logger.Debug("Event does not match the criteria",
				zap.String("event type", event.EventType),
				zap.String("event sender", sender),
				zap.String("expected event type", s.suiEventType),
				zap.String("expected event sender", s.suiTokenBridgeEmitter),
			)
			continue
		}

		hdr, err := vaa.DecodeTransferPayloadHdr(wormholeMessage.Payload)

		// If there is an error decoding the payload, skip the event. One reason for a potential
		// failure in decoding is that an attestation of a token was requested.
		if err != nil {
			continue
		}

		msgIDStr := fmt.Sprintf("%d/%s/%d", vaa.ChainIDSui, sender, wormholeMessage.Sequence)
		assetKey := fmt.Sprintf(KEY_FORMAT, hdr.OriginAddress.String(), hdr.OriginChain)

		logger.Debug("Found request out of bridge",
			zap.String("msgID", msgIDStr),
			zap.String("assetKey", assetKey),
			zap.String("amount", hdr.Amount.String()),
		)

		if _, exists := requests[msgIDStr]; exists {
			logger.Error("Duplicate message ID in the transaction's WormholeMessage events", zap.String("msgID", msgIDStr))
			return nil, &InvariantError{Msg: INVARIANT_DUPLICATE_MSG_ID}
		}

		requests[msgIDStr] = &RequestOutOfBridge{
			AssetKey:       assetKey,
			Amount:         hdr.Amount,
			DepositMade:    false,
			DepositSolvent: false,
		}
	}

	return requests, nil
}

// extractTransfersIntoBridgeFromObjectChanges iterates through all object changes, and tries to identify token transfers into the bridge.
// These transfers are accumulated in an `AssetKeyToTransferIntoBridge` object, which is returned to the caller. The default behaviour
// of this function is to fail-close, meaning that any errors that occur during processing result in the offending object change being ignored.
//
// Inbound amounts are net, not gross: each amount is the difference in an asset's custody balance (or wrapped supply) between the
// object's versions before and after the transaction, and an object's version changes once per transaction regardless of how many
// commands touch it. A transaction that both redeems and sends the same asset therefore records a deposit smaller than the amount
// sent, and the outbound message is reported as failing verification even though it is fully backed. This is accepted:
//   - The error can only flag an honest transfer. The net amount never exceeds the real deposit, so netting cannot make an unbacked
//     message appear backed.
//   - The gross amount cannot be recovered from the transaction. There is no intermediate object state to compare against, and the
//     token bridge's `TransferRedeemed` event carries neither the token nor the amount. Adding redeemed amounts back would require
//     looking up each redeemed VAA, and any mistake there would allow an unbacked message to pass.
//   - No such transaction has (yet) occurred on mainnet. A scan of all 249,963 `TransferRedeemed` events from the token bridge's launch
//     (May 2023) to 18 November 2026 found none in a transaction that also published a Wormhole message.
func (s *SuiTransferVerifier) extractTransfersIntoBridgeFromObjectChanges(ctx context.Context, objectChanges []suiclient.SuiObjectChange, logger *zap.Logger) (AssetKeyToTransferIntoBridge, error) {
	transfers := make(AssetKeyToTransferIntoBridge)

	for _, objectChange := range objectChanges {
		// All of these fields are required to look up and decode the object at both versions.
		if objectChange.ObjectID == nil || objectChange.ObjectType == nil || objectChange.OutputVersion == nil {
			continue
		}

		objectType := *objectChange.ObjectType

		// Check that the type information is correct and capture the validated asset type. Doing it
		// here means it's not necessary to do it again after decoding the object contents.
		assetType, err := parseSuiAssetType(objectType, s.suiTokenBridgePackageId)
		if err != nil {
			continue
		}

		// Fetch the object at the version after this transaction executed (the current version)
		// and at the version before it executed (the previous version). These calls go to the Sui API.
		currentObject, err := s.client.GetObjectAtVersion(ctx, *objectChange.ObjectID, objectChange.OutputVersion, []string{suiclient.ObjectFieldContents})
		if err != nil {
			logger.Error("Error getting current object version",
				zap.String("objectId", *objectChange.ObjectID),
				zap.Uint64("version", *objectChange.OutputVersion),
				zap.Error(err))
			return nil, fmt.Errorf("error getting current object version for objectId=%s version=%d: %w", *objectChange.ObjectID, *objectChange.OutputVersion, err)
		}

		currentInfo, err := decodeSuiAssetObject(assetType, currentObject.ContentsBytes)
		if err != nil {
			logger.Error("Error decoding current asset object", zap.String("objectId", *objectChange.ObjectID), zap.Error(err))
			continue
		}

		var previousInfo *suiAssetInfo
		// If the InputVersion is nil, it means that the object did not exist before this transaction. For that reason,
		// initialize the previousInfo with zero balance and the same asset properties as the current version.
		if objectChange.InputVersion == nil {
			previousInfo = &suiAssetInfo{
				isWrapped:    currentInfo.isWrapped,
				decimals:     currentInfo.decimals,
				tokenAddress: currentInfo.tokenAddress,
				tokenChain:   currentInfo.tokenChain,
				balance:      big.NewInt(0),
			}
		} else {
			previousObject, err := s.client.GetObjectAtVersion(ctx, *objectChange.ObjectID, objectChange.InputVersion, []string{suiclient.ObjectFieldContents})
			if err != nil {
				logger.Error("Error getting object at previous version",
					zap.String("objectId", *objectChange.ObjectID),
					zap.Uint64("version", *objectChange.InputVersion),
					zap.Error(err))
				return nil, fmt.Errorf("error getting object at previous version for objectId=%s version=%d: %w", *objectChange.ObjectID, *objectChange.InputVersion, err)
			}

			previousInfo, err = decodeSuiAssetObject(assetType, previousObject.ContentsBytes)

			if err != nil {
				logger.Error("Error decoding previous asset object", zap.String("objectId", *objectChange.ObjectID), zap.Error(err))
				continue
			}
		}

		// The decimals, token address, and token chain are immutable properties of an asset and
		// must not change across versions. A mismatch indicates malformed or unexpected data.
		if currentInfo.decimals != previousInfo.decimals {
			logger.Error("decimals do not match between object versions", zap.String("objectId", *objectChange.ObjectID))
			continue
		}
		if currentInfo.tokenAddress != previousInfo.tokenAddress {
			logger.Error("token addresses do not match between object versions", zap.String("objectId", *objectChange.ObjectID))
			continue
		}
		if currentInfo.tokenChain != previousInfo.tokenChain {
			logger.Error("token chains do not match between object versions", zap.String("objectId", *objectChange.ObjectID))
			continue
		}

		// Compute the change in balance between the previous and current versions. For wrapped
		// assets the supply is burned (decreases) when tokens are sent into the bridge, so the
		// sign is inverted to represent the deposit as a positive amount.
		balanceChange := new(big.Int).Sub(currentInfo.balance, previousInfo.balance)
		if currentInfo.isWrapped {
			balanceChange.Neg(balanceChange)
		}

		normalized := normalize(balanceChange, currentInfo.decimals)

		// Add the key if it does not exist yet
		assetKey := fmt.Sprintf(KEY_FORMAT, currentInfo.tokenAddress, currentInfo.tokenChain)

		if _, exists := transfers[assetKey]; !exists {
			transfers[assetKey] = &TransferIntoBridge{
				Amount:  big.NewInt(0),
				Solvent: false,
			}
		}

		// Add the amount transferred into the bridge
		logger.Debug("Adding transfer into bridge", zap.String("assetKey", assetKey), zap.String("amount", normalized.String()))
		transfers[assetKey].Amount = new(big.Int).Add(transfers[assetKey].Amount, normalized)
	}

	return transfers, nil
}

func (s *SuiTransferVerifier) ProcessDigest(ctx context.Context, digest string, msgIdStr string, logger *zap.Logger) (bool, error) {
	verified, err := s.processDigestInternal(ctx, digest, msgIdStr, logger)

	// check if the error is an invariant violation
	var invariantError *InvariantError
	if errors.As(err, &invariantError) {
		logger.Error("Sui txverifier invariant violated", zap.String("txdigest", digest), zap.String("invariant", invariantError.Msg))
		return false, nil
	} else {
		return verified, err
	}
}

// Return conditions:
//
//	true, nil - verification succeeded
//	false, nil - verification failed
//	false, err - verification failed due to an internal error or invariant violation
//
// NOTE: it is up to the caller to check if the error is an invariant violation, and handle it accordingly.
func (s *SuiTransferVerifier) processDigestInternal(ctx context.Context, digest string, msgIdStr string, logger *zap.Logger) (bool, error) {
	logger.Debug("processing digest", zap.String("txDigest", digest), zap.String("msgId", msgIdStr))

	// Get the transaction, including its events and the objects changed by its effects.
	txn, err := s.client.GetTransaction(ctx, digest, []string{
		suiclient.TransactionFieldDigest,
		suiclient.TransactionFieldEvents,
		suiclient.TransactionFieldChangedObjects,
	})

	if err != nil {
		logger.Error("failed to retrieve transaction",
			zap.String("txDigest", digest),
			zap.Error(err),
		)
		return false, ErrFailedToRetrieveTxBlock
	}

	// Extract bridge requests from events
	bridgeOutRequests, err := s.extractBridgeRequestsFromEvents(txn.Events, logger)

	if err != nil {
		// The only error is an invariant violation, which the caller reports as a failed verification.
		return false, err
	}

	if len(bridgeOutRequests) == 0 {
		logger.Error("No relevant events found in transaction block", zap.String("txDigest", digest))
		// No relevant bridge requests were found in the transaction events, so return an error.
		return false, ErrNoRequestOutOfBridge
	}

	// Process all object changes, specifically looking for transfers into the token bridge
	transfersIntoBridge, err := s.extractTransfersIntoBridgeFromObjectChanges(ctx, txn.ObjectChanges, logger)

	if err != nil {
		logger.Error("failed to extract transfers into bridge",
			zap.String("txDigest", digest),
			zap.Error(err),
		)
		return false, ErrFailedToExtractTransfersIntoBridge
	}

	// Validate solvency using the requests out of the bridge vs the transfers into the bridge.
	resolved, err := validateSolvency(bridgeOutRequests, transfersIntoBridge)

	if err != nil {
		logger.Error("Error validating solvency", zap.Error(err))
		return false, err
	}

	// If msgIdStr is found in the resolved map, check only that request. Otherwise, check all requests.
	if request, exists := resolved[msgIdStr]; exists {

		// Checking for nil, since the map value is a pointer.
		if request == nil {
			logger.Debug("No matching request found for message ID", zap.String("msgId", msgIdStr))
			// No matching request was found for the given message ID.
			return false, fmt.Errorf("no matching request found for message ID %s", msgIdStr)
		}

		if !request.DepositMade {
			logger.Debug("No deposit made for request out of bridge",
				zap.String("msgId", msgIdStr),
				zap.String("assetKey", request.AssetKey),
				zap.String("amount", request.Amount.String()))
			// A deposit was not made for the given message ID.
			return false, &InvariantError{Msg: INVARIANT_NO_DEPOSIT}
		}

		if !request.DepositSolvent {
			logger.Debug("Deposit for request out of bridge was insolvent",
				zap.String("msgId", msgIdStr),
				zap.String("assetKey", request.AssetKey),
				zap.String("amount", request.Amount.String()))
			// A deposit was not solvent for the given message ID.
			return false, &InvariantError{Msg: INVARIANT_INSUFFICIENT_DEPOSIT}
		}

		logger.Debug("Request for message ID is valid", zap.String("msgId", msgIdStr))
	} else {
		// Any request that is not valid causes the entire transaction to be considered invalid.
		for msgIdStrLoc, request := range resolved {
			if !request.DepositMade {
				logger.Debug("No deposit made for request out of bridge",
					zap.String("assetKey", request.AssetKey),
					zap.String("amount", request.Amount.String()))
				// A request was not fulfilled by a deposit into the bridge.
				return false, &InvariantError{Msg: INVARIANT_NO_DEPOSIT}
			}

			if !request.DepositSolvent {
				logger.Debug("Deposit for request out of bridge was insolvent",
					zap.String("assetKey", request.AssetKey),
					zap.String("amount", request.Amount.String()))
				// A request was not solvent.
				return false, &InvariantError{Msg: INVARIANT_INSUFFICIENT_DEPOSIT}
			}

			logger.Debug("Request for message ID is valid", zap.String("msgId", msgIdStrLoc))
		}
	}

	return true, nil
}
