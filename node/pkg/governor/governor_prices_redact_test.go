package governor

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// syntheticCoinGeckoKey stands in for a CoinGecko pro API key. It is not a real credential.
const syntheticCoinGeckoKey = "SYNTHETICcoingeckoKEY0123456789"

func TestRedactCoinGeckoQuery(t *testing.T) {
	ids := []string{"bitcoin", "weth"}

	// The public query carries no key and is logged unchanged.
	public := createCoinGeckoQueries(ids, 100, "")[0]
	assert.Equal(t, public, redactCoinGeckoQuery(public))

	pro := createCoinGeckoQueries(ids, 100, syntheticCoinGeckoKey)[0]
	redacted := redactCoinGeckoQuery(pro)
	assert.NotContains(t, redacted, syntheticCoinGeckoKey)

	u, err := url.Parse(redacted)
	require.NoError(t, err)
	assert.Equal(t, "pro-api.coingecko.com", u.Host)
	assert.Equal(t, "REDACTED", u.Query().Get("x_cg_pro_api_key"))
	assert.Equal(t, "bitcoin,weth", u.Query().Get("ids"))
}

func TestQueryCoinGeckoChunkErrorOmitsKey(t *testing.T) {
	// A server that is already closed makes the HTTP client fail with a *url.Error quoting the query.
	srv := httptest.NewServer(nil)
	srv.Close()
	query := srv.URL + "/api/v3/simple/price?ids=bitcoin&vs_currencies=usd&x_cg_pro_api_key=" + syntheticCoinGeckoKey

	core, logs := observer.New(zap.DebugLevel)
	gov := &ChainGovernor{logger: zap.New(core)}

	_, err := gov.queryCoinGeckoChunk(query)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), syntheticCoinGeckoKey)
	assert.Contains(t, err.Error(), "x_cg_pro_api_key=REDACTED")

	require.Equal(t, 1, logs.Len())
	for _, entry := range logs.All() {
		for _, value := range entry.ContextMap() {
			assert.NotContains(t, fmt.Sprint(value), syntheticCoinGeckoKey)
		}
	}
}
