package governor

// manualTokenList() returns a list of mainnet tokens that are added manually because they cannot be auto generated.
func manualTokenList() []TokenConfigEntry {
	return []TokenConfigEntry{
		{Chain: 1, Addr: "04e9da6b6c0093acbdcfa7ba13a6087795069e6846c22e7cf470368144659073", Symbol: "LBTC", CoinGeckoId: "lombard-staked-btc", Decimals: 8, Price: 71314}, // https://www.coingecko.com/en/coins/lombard-staked-btc
		{Chain: 2, Addr: "00000000000000000000000085f17cf997934a597031b2e18a9ab6ebd4b9f6a4", Symbol: "NEAR", CoinGeckoId: "near", Decimals: 24, Price: 4.34},               // Near on ethereum
		{Chain: 2, Addr: "0000000000000000000000006a9a65b84843f5fd4ac9a0471c4fc11afffbce4a", Symbol: "ENZOBTC", CoinGeckoId: "lorenzo-wrapped-bitcoin", Decimals: 8, Price: 90_350.44},
		{Chain: 4, Addr: "000000000000000000000000ffda10b7fd9cf172e0502a6bc0e5e355516c5232", Symbol: "SFUND", CoinGeckoId: "seedify-fund", Decimals: 18, Price: 0.1121},                                             // New contract (Oct 2025) https://x.com/SeedifyFund/status/1976695528902869499
		{Chain: 5, Addr: "000000000000000000000000fce60bbc52a5705cec5b445501fbaf3274dc43d0", Symbol: "ACRED", CoinGeckoId: "apollo-diversified-credit-securitize-fund", Decimals: 6, Price: 1081},                   // https://www.coingecko.com/en/coins/apollo-diversified-credit-securitize-fund
		{Chain: 5, Addr: "0000000000000000000000004c5ca366e26409845624e29b62c388a06961a792", Symbol: "HLSCOPE", CoinGeckoId: "hamilton-lane-senior-credit-opportunities-securitize-fund", Decimals: 6, Price: 1240}, // https://www.coingecko.com/en/coins/hamilton-lane-senior-credit-opportunities-securitize-fund
		{Chain: 6, Addr: "0000000000000000000000007f4546ef315efc65336187fe3765ea779ac90183", Symbol: "VBILL", CoinGeckoId: "vaneck-treasury-fund", Decimals: 6, Price: 1.00},                                        // https://www.coingecko.com/en/coins/vaneck-treasury-fund
		{Chain: 8, Addr: "000000000000000000000000000000000000000000000000000000000004c5c1", Symbol: "USDt", CoinGeckoId: "tether", Decimals: 6, Price: 1.002},
		{Chain: 13, Addr: "0000000000000000000000005fff3a6c16c2208103f318f4713d4d90601a7313", Symbol: "KLEVA", CoinGeckoId: "kleva", Decimals: 18, Price: 0.086661},
		{Chain: 13, Addr: "0000000000000000000000005096db80b21ef45230c9e423c373f1fc9c0198dd", Symbol: "WEMIX", CoinGeckoId: "wemix-token", Decimals: 18, Price: 1.74},
		{Chain: 15, Addr: "0000000000000000000000000000000000000000000000000000000000000000", Symbol: "NEAR", CoinGeckoId: "near", Decimals: 24, Price: 4.34},
		// The script used to populate the generated token lists has some gaps relating to native gas tokens. Injective is affected, so it gets added here.
		{Chain: 19, Addr: "017038850bf3af746c36803cce35009268f00d22ae2b55ffb59ac5f2a6add40b", Symbol: "INJ", CoinGeckoId: "injective-protocol", Decimals: 18, Price: 2.87}, // Addr: inj, Notional: 433.8220134913
		{Chain: 32, Addr: "01881043998ff2b738519d444d2dd0da3da4545de08290c1076746538d5333df", Symbol: "SEI", CoinGeckoId: "sei-network", Decimals: 6, Price: 0.3},
		// X LAYER (tokens over $50,000 24h volume)
		{Chain: 37, Addr: "0000000000000000000000001e4a5963abfd975d8c9021ce480b42188849d41d", Symbol: "USDT", CoinGeckoId: "polygon-hermez-bridged-usdt-x-layer", Decimals: 6, Price: 0.9987},
		{Chain: 37, Addr: "000000000000000000000000e538905cf8410324e03a5a23c1c177a474d59b2b", Symbol: "WOKB", CoinGeckoId: "wrapped-okb", Decimals: 18, Price: 80.52},
		{Chain: 37, Addr: "0000000000000000000000005a77f1443d16ee5761d310e38b62f77f726bc71c", Symbol: "WETH", CoinGeckoId: "weth", Decimals: 18, Price: 1578.17},
		{Chain: 37, Addr: "00000000000000000000000074b7f16337b8972027f6196a17a631ac6de26d22", Symbol: "USDC", CoinGeckoId: "polygon-hermez-bridged-usdc-x-layer", Decimals: 6, Price: 0.9991},
		{Chain: 37, Addr: "000000000000000000000000ea034fb02eb1808c2cc3adbc15f447b93cbe08e1", Symbol: "WBTC", CoinGeckoId: "polygon-hermez-bridged-wbtc-x-layer", Decimals: 8, Price: 51848},
		{Chain: 37, Addr: "000000000000000000000000c5015b9d9161dca7e18e32f6f25c4ad850731fd4", Symbol: "DAI", CoinGeckoId: "polygon-hermez-bridged-dai-x-layer", Decimals: 18, Price: 1.00},
		// BERACHAIN (non-bridged tokens over $1,000,000 24h volume)
		{Chain: 39, Addr: "0000000000000000000000006969696969696969696969696969696969696969", Symbol: "WBERA", CoinGeckoId: "wrapped-bera", Decimals: 18, Price: 6.62},
		{Chain: 39, Addr: "000000000000000000000000fcbd14dc51f0a4d49d5e53c2e0950e0bc26d0dce", Symbol: "HONEY", CoinGeckoId: "honey-3", Decimals: 18, Price: 0.9985},
		{Chain: 39, Addr: "0000000000000000000000006fc6545d5cde268d5c7f1e476d444f39c995120d", Symbol: "BERAETH", CoinGeckoId: "berachain-staked-eth", Decimals: 18, Price: 2713.26},
		{Chain: 39, Addr: "00000000000000000000000036e9fe653e673fda3857dbe5afbc884af8a316a2", Symbol: "BERAFI", CoinGeckoId: "berafi", Decimals: 18, Price: 0.00117},
		// SEIEVM (tokens over $500,000 24h volume)
		{Chain: 40, Addr: "0000000000000000000000009151434b16b9763660705744891fA906F660EcC5", Symbol: "USDT0", CoinGeckoId: "usdt0", Decimals: 6, Price: 1.00},
		{Chain: 40, Addr: "000000000000000000000000e30fedd158a2e3b13e9badaeabafc5516e95e8c7", Symbol: "WSEI", CoinGeckoId: "wrapped-sei", Decimals: 18, Price: 0.2236},
		{Chain: 40, Addr: "0000000000000000000000003894085ef7ff0f0aedf52e2a2704928d1ec074f1", Symbol: "USDC", CoinGeckoId: "ibc-bridged-usdc", Decimals: 6, Price: 1.00},
		{Chain: 40, Addr: "000000000000000000000000541fd749419ca806a8bc7da8ac23d346f2df8b77", Symbol: "SOLVBTC", CoinGeckoId: "solv-btc", Decimals: 18, Price: 106222},
		{Chain: 40, Addr: "000000000000000000000000cc0966d8418d412c599a6421b760a847eb169a8c", Symbol: "XSOLVBTC", CoinGeckoId: "solv-protocol-solvbtc-bbn", Decimals: 18, Price: 105810},
		// UNICHAIN (tokens over $1,000,000 24h volume)
		{Chain: 44, Addr: "000000000000000000000000078D782b760474a361dDA0AF3839290b0EF57AD6", Symbol: "USDC", CoinGeckoId: "usd-coin", Decimals: 6, Price: 1.00},
		{Chain: 44, Addr: "0000000000000000000000004200000000000000000000000000000000000006", Symbol: "WETH", CoinGeckoId: "unichain-bridged-weth-unichain", Decimals: 18, Price: 2722.24},
		{Chain: 44, Addr: "0000000000000000000000008f187aA05619a017077f5308904739877ce9eA21", Symbol: "UNI", CoinGeckoId: "uniswap", Decimals: 18, Price: 9.43},
		{Chain: 44, Addr: "00000000000000000000000020CAb320A855b39F724131C69424240519573f81", Symbol: "DAI", CoinGeckoId: "dai", Decimals: 18, Price: 1.0},
		// WORLDCHAIN (tokens over $50,000 24h volume)
		{Chain: 45, Addr: "0000000000000000000000002cFc85d8E48F8EAB294be644d9E25C3030863003", Symbol: "WLD", CoinGeckoId: "worldcoin-wld", Decimals: 18, Price: 2.47},
		{Chain: 45, Addr: "00000000000000000000000003C7054BCB39f7b2e5B2c7AcB37583e32D70Cfa3", Symbol: "WBTC", CoinGeckoId: "bridged-wrapped-bitcoin-worldchain", Decimals: 8, Price: 86683.84},
		{Chain: 45, Addr: "0000000000000000000000004200000000000000000000000000000000000006", Symbol: "WETH", CoinGeckoId: "wrapped-eth-world-chain", Decimals: 18, Price: 3311.13},
		{Chain: 45, Addr: "00000000000000000000000079A02482A880bCE3F13e09Da970dC34db4CD24d1", Symbol: "USDC.e", CoinGeckoId: "bridged-usdc-world-chain", Decimals: 6, Price: 1.00},
		// INK (tokens over $500,000 24h volume)
		{Chain: 46, Addr: "0000000000000000000000000200c29006150606b650577bbe7b6248f58470c1", Symbol: "USDT0", CoinGeckoId: "usdt0", Decimals: 6, Price: 1.00},
		{Chain: 46, Addr: "000000000000000000000000f1815bd50389c46847f0bda824ec8da914045d14", Symbol: "USDC.E", CoinGeckoId: "stargate-bridged-usdc-ink", Decimals: 6, Price: 1.00},
		{Chain: 46, Addr: "000000000000000000000000ae4efbc7736f963982aacb17efa37fcbab924cb3", Symbol: "SOLVBTC", CoinGeckoId: "solv-btc", Decimals: 18, Price: 106222},
		{Chain: 46, Addr: "000000000000000000000000c99f5c922dae05b6e2ff83463ce705ef7c91f077", Symbol: "XSOLVBTC", CoinGeckoId: "solv-protocol-solvbtc-bbn", Decimals: 18, Price: 105810},
		// MONAD (tokens over $500,000 24h volume)
		{Chain: 48, Addr: "0000000000000000000000003bd359C1119dA7Da1D913D1C4D2B7c461115433A", Symbol: "WMON", CoinGeckoId: "wrapped-monad", Decimals: 18, Price: 0.03481},
		{Chain: 48, Addr: "000000000000000000000000754704bc059f8c67012fed69bc8a327a5aafb603", Symbol: "USDC", CoinGeckoId: "usd-coin", Decimals: 6, Price: 1.00},
		{Chain: 48, Addr: "00000000000000000000000000000000eFE302BEAA2b3e6e1b18d08D69a9012a", Symbol: "AUSD", CoinGeckoId: "agora-dollar", Decimals: 6, Price: 1.00},
		{Chain: 48, Addr: "000000000000000000000000e7cd86e13AC4309349F30B3435a9d337750fC82D", Symbol: "USDT0", CoinGeckoId: "usdt0", Decimals: 6, Price: 1.00},
		// MATIC is 1:1 swappable with POL
		{Chain: 2, Addr: "0000000000000000000000007d1afa7b718fb893db30a3abc0cfc608aacfebb0", Symbol: "MATIC", CoinGeckoId: "polygon-ecosystem-token", Decimals: 18, Price: 0.2},
		{Chain: 4, Addr: "000000000000000000000000cc42724c6683b7e57334c4e856f4c9965ed682bd", Symbol: "MATIC", CoinGeckoId: "polygon-ecosystem-token", Decimals: 18, Price: 0.2},
		{Chain: 16, Addr: "0000000000000000000000003405a1bd46b85c5c029483fbecf2f3e611026e45", Symbol: "MATIC", CoinGeckoId: "polygon-ecosystem-token", Decimals: 18, Price: 0.2},
		// ZEROGRAVITY
		{Chain: 67, Addr: "0000000000000000000000001Cd0690fF9a693f5EF2dD976660a8dAFc81A109c", Symbol: "W0G", CoinGeckoId: "wrapped-0g", Decimals: 18, Price: 0.91},
	}
}
