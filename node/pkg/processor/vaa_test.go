package processor

import (
	"testing"
	"time"

	"github.com/certusone/wormhole/node/pkg/common"
	"github.com/certusone/wormhole/node/pkg/guardiansigner"
	gossipv1 "github.com/certusone/wormhole/node/pkg/proto/gossip/v1"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wormhole-foundation/wormhole/sdk/vaa"
	"go.uber.org/zap"
)

// TestHandleMessage_QuorumDoesNotFormGovernanceVAA checks that reaching quorum on a governance message still gossips
// our signature and marks the state submitted, but neither gossips nor stores a signed VAA.
func TestHandleMessage_QuorumDoesNotFormGovernanceVAA(t *testing.T) {
	tests := []struct {
		name    string
		chain   vaa.ChainID
		emitter vaa.Address
		wantVAA bool
	}{
		{name: "governance message", chain: vaa.GovernanceChain, emitter: vaa.GovernanceEmitter, wantVAA: false},
		{name: "ordinary Solana message", chain: vaa.GovernanceChain, emitter: vaa.Address{1, 2, 3}, wantVAA: true},
		{name: "governance emitter address on another chain", chain: vaa.ChainIDEthereum, emitter: vaa.GovernanceEmitter, wantVAA: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			signer, err := guardiansigner.GenerateSignerWithPrivatekeyUnsafe(nil)
			require.NoError(t, err)
			ourAddr := crypto.PubkeyToAddress(signer.PublicKey(t.Context()))

			batchObsvPubC := make(chan *gossipv1.Observation, 1)
			gossipVaaSendC := make(chan []byte, 1)
			p := &Processor{
				logger:         zap.NewNop(),
				guardianSigner: signer,
				ourAddr:        ourAddr,
				gs:             common.NewGuardianSet([]ethcommon.Address{ourAddr}, 0), // our signature alone is quorum
				state:          &aggregationState{signatures: observationMap{}},
				batchObsvPubC:  batchObsvPubC,
				gossipVaaSendC: gossipVaaSendC,
				updatedVAAs:    make(map[string]*updateVaaEntry),
			}

			p.handleMessage(t.Context(), &common.MessagePublication{
				TxID:             ethcommon.Hash{}.Bytes(),
				Timestamp:        time.Unix(1_700_000_000, 0),
				Nonce:            1,
				Sequence:         1,
				ConsistencyLevel: 32,
				EmitterChain:     tc.chain,
				EmitterAddress:   tc.emitter,
				Payload:          []byte{1, 2, 3},
			})

			assert.Len(t, batchObsvPubC, 1, "our signature must always be gossiped")
			require.Len(t, p.state.signatures, 1)
			for _, s := range p.state.signatures {
				assert.True(t, s.submitted)
			}

			want := 0
			if tc.wantVAA {
				want = 1
			}
			assert.Len(t, gossipVaaSendC, want, "gossiped VAAs")
			assert.Len(t, p.updatedVAAs, want, "stored VAAs")
		})
	}
}
