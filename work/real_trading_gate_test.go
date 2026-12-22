package main

import (
	"testing"

	"candle/trading"
)

// A Gate chart trades as the trading package's normalized Gate symbol
// ("BTCUSDT", without Gate's underscore), and so does any other crypto chart
// on a Gate account; the trading package adds Gate's underscore back on the
// wire. Charts on other accounts strip it the same way.
func TestRealChartSymbolGate(t *testing.T) {
	gatePerp := trading.Config{Exchange: trading.Gate, Market: trading.Perpetual}
	gateSpot := trading.Config{Exchange: trading.Gate, Market: trading.Spot}
	for _, c := range []struct {
		cfg   trading.Config
		chart string
		want  string
	}{
		{gatePerp, "GATE:BTC_USDT.P", "BTCUSDT"},
		{gateSpot, "GATE:BTC_USDT", "BTCUSDT"},
		{gatePerp, "BTCUSDT.P", "BTCUSDT"},
		{gatePerp, "BYBIT:ETHUSDT.P", "ETHUSDT"},
		{trading.Config{Exchange: trading.Binance, Market: trading.Perpetual}, "GATE:BTC_USDT.P", "BTCUSDT"},
		{trading.Config{Exchange: trading.OKX, Market: trading.Perpetual}, "GATE:BTC_USDT.P", "BTC-USDT-SWAP"},
	} {
		got, err := realChartSymbol(c.cfg, c.chart)
		if err != nil || got != c.want {
			t.Fatalf("%s account on %s: %q, %v; want %q", c.cfg.Exchange, c.chart, got, err, c.want)
		}
	}
	if _, err := realChartSymbol(gatePerp, "GATE:BTC_USDT"); err == nil {
		t.Fatal("a perpetual account traded a spot chart")
	}
	if _, err := realChartSymbol(gateSpot, "GATE:BTC_USDT.P"); err == nil {
		t.Fatal("a spot account traded a perpetual chart")
	}
}
