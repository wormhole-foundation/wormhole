package ccq

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/certusone/wormhole/node/pkg/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestValidateRequestInvalidApiKeyIsNotLogged(t *testing.T) {
	// syntheticKey stands in for an API key a client sent. It is not a real credential.
	const syntheticKey = "synthetic_ccq_api_key_0123456789"

	core, logs := observer.New(zap.DebugLevel)
	perms := &Permissions{env: common.MainNet, permMap: PermissionsMap{}}

	status, _, err := validateRequest(zap.New(core), common.MainNet, perms, nil, syntheticKey, nil)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, status)

	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.NotContains(t, entry.Message, syntheticKey)
	for _, value := range entry.ContextMap() {
		assert.NotContains(t, fmt.Sprint(value), syntheticKey)
	}
}
