package market

import (
	"context"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGateParseSpotKlines(t *testing.T) {
	body := []byte(`[["1797912000","24671516.94786530","45623.7","45914.2","45580.5","45848.6","539.25674000","true"],["1797915600","54920509.83598280","44807.5","45650.9","44723.1","45623.6","1218.88620500","true"]]`)
	bars, err := parseGateSpotKlines(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 2 {
		t.Fatalf("got %d bars", len(bars))
	}
	b := bars[0]
	if b.T != 1797912000000 || b.O != 45848.6 || b.H != 45914.2 || b.L != 45580.5 || b.C != 45623.7 || b.V != 539.25674 {
		t.Fatalf("bar 0: %+v", b)
	}
	if !slices.IsSortedFunc(bars, func(a, b Bar) int { return int(a.T - b.T) }) {
		t.Fatal("not sorted")
	}
}

func TestGateParseFutKlines(t *testing.T) {
	body := []byte(`[{"o":"45827.4","v":23450457,"t":1797912000,"c":"45594.6","l":"45550.8","h":"45888","sum":"107212944.00225"},{"o":"45594.7","v":57389084,"t":1797915600,"c":"44780","l":"44693.2","h":"45629.9","sum":"258434966.75601"}]`)
	bars, err := parseGateFutKlines(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 2 {
		t.Fatalf("got %d bars", len(bars))
	}
	b := bars[0]
	if b.T != 1797912000000 || b.O != 45827.4 || b.H != 45888 || b.L != 45550.8 || b.C != 45594.6 {
		t.Fatalf("bar 0: %+v", b)
	}
	if want := 107212944.00225 / 45594.6; b.V < want*0.999 || b.V > want*1.001 {
		t.Fatalf("volume %v, want about %v", b.V, want)
	}
}

func TestGateIntervals(t *testing.T) {
	for key, want := range map[string]string{"1m": "1m", "1h": "1h", "1d": "1d", "1w": "7d", "1M": "30d"} {
		if got, err := gateInterval(key); err != nil || got != want {
			t.Fatalf("gateInterval(%q) = %q, %v; want %q", key, got, err, want)
		}
	}
	if _, err := gateInterval("3m"); err == nil {
		t.Fatal("3m should be grouped, not native")
	}
	for key, wantBase := range map[string]string{"3m": "1m", "2h": "1h", "6h": "1h", "12h": "4h"} {
		g, ok, err := groupingOf(key, gateLengths, time.UTC)
		if err != nil || !ok || g.base != wantBase {
			t.Fatalf("groupingOf(%q) = %+v, %v, %v; want base %q", key, g, ok, err, wantBase)
		}
	}
	if _, ok, err := groupingOf("1h", gateLengths, time.UTC); err != nil || ok {
		t.Fatalf("1h should be native, got ok=%v err=%v", ok, err)
	}
}

func TestGateTickerAndSplit(t *testing.T) {
	tk, err := gateTicker("GATE:BTC_USDT", "44880.8", "-2.15", "776833318.39")
	if err != nil {
		t.Fatal(err)
	}
	if tk.Symbol != "GATE:BTC_USDT" || tk.Last != 44880.8 || tk.QuoteVolume != 776833318.39 {
		t.Fatalf("ticker: %+v", tk)
	}
	if chg := tk.Change(); chg < -0.0216 || chg > -0.0214 {
		t.Fatalf("change %v, want about -2.15%%", chg*100)
	}
	if base, quote := gateSplitContract("BTC_USDT"); base != "BTC" || quote != "USDT" {
		t.Fatalf("split: %q %q", base, quote)
	}
	if base, quote := gateSplitContract("1000PEPE_USDT"); base != "1000PEPE" || quote != "USDT" {
		t.Fatalf("split: %q %q", base, quote)
	}
}

func TestGateExchangeRegistration(t *testing.T) {
	ex, ok := ExchangeOf("GATE:BTC_USDT.P")
	if !ok || ex.Prefix != gatePrefix || !IsPerp("GATE:BTC_USDT.P") || Code("GATE:BTC_USDT.P") != "BTC_USDT" {
		t.Fatalf("exchange: %+v, %v", ex, ok)
	}
	for tv, want := range map[string]string{
		"GATEIO:BTCUSDT":   "GATE:BTC_USDT",
		"GATEIO:BTCUSDT.P": "GATE:BTC_USDT.P",
		"GATEIO:ETHBTC":    "GATE:ETH_BTC",
		"GATEIO:WIFUSDT":   "GATE:WIF_USDT",
		"GATE:BTC_USDT":    "GATE:BTC_USDT",
		"gateio:solusdt":   "GATE:SOL_USDT",
	} {
		if got := FromTradingView(tv); got != want {
			t.Fatalf("FromTradingView(%q) = %q, want %q", tv, got, want)
		}
	}
	if _, ok := (Gate{}).perpSymbol(gateContract{Name: "BTC_USDT", OrderPriceRound: "bad"}); ok {
		t.Fatal("a contract without a price step was accepted")
	}
}

// A perpetual's book gives sizes in contracts, each worth quanto_multiplier
// of the base coin, so the book and the depth panel weigh a level in coins as
// Binance's and Bybit's do. Spot sizes are already in the base coin.
func TestGateBookQuantities(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/api/v4/futures/usdt/contracts/BTC_USDT":
			body = `{"name":"BTC_USDT","order_price_round":"0.1","quanto_multiplier":"0.0001","in_delisting":false}`
		case "/api/v4/futures/usdt/order_book":
			body = `{"current":1797928572.753,"asks":[{"p":"100.2","s":2000},{"p":"100.3","s":500}],"bids":[{"p":"100.1","s":15000},{"p":"100.0","s":250}]}`
		case "/api/v4/spot/order_book":
			body = `{"id":7,"asks":[["100.2","0.4"]],"bids":[["100.1","1.5"],["100.0","2"]]}`
		default:
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: r}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	})}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	ctx := context.Background()
	g := Gate{HTTP: client, Perp: true}
	bids, asks, id, err := g.bookSnapshot(ctx, "BTC_USDT")
	if err != nil || id != 1797928572753 || !near(bids[100.1], 1.5) || !near(bids[100.0], 0.025) || !near(asks[100.2], 0.2) || !near(asks[100.3], 0.05) {
		t.Fatalf("perp book: bids %v asks %v id %d, %v", bids, asks, id, err)
	}
	ob, err := FetchDepth(ctx, client, "GATE:BTC_USDT.P", 1)
	if err != nil || len(ob.Bids) != 1 || len(ob.Asks) != 1 || ob.Bids[0].Price != 100.1 || !near(ob.Bids[0].Qty, 1.5) || !near(ob.Asks[0].Qty, 0.2) {
		t.Fatalf("perp depth: %+v, %v", ob, err)
	}
	spot := Gate{HTTP: client}
	bids, asks, id, err = spot.bookSnapshot(ctx, "BTC_USDT")
	if err != nil || id != 7 || !near(bids[100.1], 1.5) || !near(asks[100.2], 0.4) {
		t.Fatalf("spot book: bids %v asks %v id %d, %v", bids, asks, id, err)
	}
}
