package market

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type tdxQuoteSample struct {
	market          byte
	code            string
	price, previous int64
}

func tdxTestQuoteBody(samples []tdxQuoteSample) []byte {
	body := binary.LittleEndian.AppendUint16(nil, 0xcbb1)
	body = binary.LittleEndian.AppendUint16(body, uint16(len(samples)))
	for _, q := range samples {
		body = append(body, q.market)
		body = append(body, q.code...)
		body = binary.LittleEndian.AppendUint16(body, 2709)
		for _, price := range []int64{q.price, q.previous, -10, 20, -30, 103000000, -q.price, 10000, 1234} {
			body = tdxTestPrice(body, price)
		}
		body = binary.LittleEndian.AppendUint32(body, math.Float32bits(54321))
		for k := 0; k < 24; k++ {
			body = tdxTestPrice(body, int64(k*100-200))
		}
		body = binary.LittleEndian.AppendUint16(body, 234)
		for _, v := range []int64{1234567, -4, 8192, 63} {
			body = tdxTestPrice(body, v)
		}
		body = binary.LittleEndian.AppendUint16(body, 55)
		body = binary.LittleEndian.AppendUint16(body, 987)
	}
	return body
}

func TestTDXQuoteProtocolAndBatches(t *testing.T) {
	var mu sync.Mutex
	var batches []int
	address := newTDXTestServer(t, func(packet []byte) []byte {
		if len(packet) < 22 || binary.LittleEndian.Uint16(packet[0:2]) != 0x010c || binary.LittleEndian.Uint32(packet[2:6]) != 0x02006320 || binary.LittleEndian.Uint32(packet[10:14]) != 0x0005053e || binary.LittleEndian.Uint32(packet[14:18]) != 0 || binary.LittleEndian.Uint16(packet[18:20]) != 0 {
			t.Errorf("quote header: %x", packet)
			return nil
		}
		n := int(binary.LittleEndian.Uint16(packet[20:22]))
		if n < 1 || n > 80 || len(packet) != 22+7*n || int(binary.LittleEndian.Uint16(packet[6:8])) != 12+7*n || int(binary.LittleEndian.Uint16(packet[8:10])) != 12+7*n {
			t.Errorf("unbounded or invalid quote batch: %x", packet)
			return nil
		}
		mu.Lock()
		batches = append(batches, n)
		mu.Unlock()
		var samples []tdxQuoteSample
		for pos := 22; pos < len(packet); pos += 7 {
			samples = append(samples, tdxQuoteSample{packet[pos], string(packet[pos+1 : pos+7]), 542, 4})
		}
		return tdxTestFrame(t, 0x053e, tdxTestQuoteBody(samples), true)
	})
	var ids []string
	for i := 0; i < 163; i++ {
		if i%2 == 0 {
			ids = append(ids, fmt.Sprintf("SSE:%06d", 600000+i))
		} else {
			ids = append(ids, fmt.Sprintf("SZSE:%06d", i))
		}
	}
	request := append(slices.Clone(ids), ids[0], "HKEX:00700", "bad")
	got, err := (Eastmoney{TDX: address}).tdxQuotes(context.Background(), request)
	if err != nil || len(got) != len(ids) {
		t.Fatalf("batch quotes: %d, %v", len(got), err)
	}
	for i, q := range got {
		if q != (Ticker{Symbol: ids[i], Last: 5.42, Open: 5.46}) {
			t.Fatalf("quote %d: %+v", i, q)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(batches, []int{80, 80, 3}) {
		t.Fatalf("batches: %v", batches)
	}
}

func TestTDXQuotePricesAndSuspension(t *testing.T) {
	in, _ := InstrumentOf("SSE:600795")
	for _, tc := range []struct {
		price, diff int64
		last, open  float64
	}{{2700, -175, 27, 25.25}, {542, 4, 5.42, 5.46}, {542, -542, 5.42, 5.42}, {0, 0, 0, 0}} {
		body := tdxTestQuoteBody([]tdxQuoteSample{{1, in.Code, tc.price, tc.diff}})
		got, err := tdxQuoteBody(body, map[string]Instrument{in.Ticker: in})
		if err != nil || tc.price == 0 && len(got) != 0 || tc.price != 0 && (len(got) != 1 || got[0].Last != tc.last || got[0].Open != tc.open) {
			t.Fatalf("price=%d diff=%d: %+v, %v", tc.price, tc.diff, got, err)
		}
	}
}

func TestTDXQuoteMalformedResponses(t *testing.T) {
	in, _ := InstrumentOf("SZSE:000001")
	bySecid := map[string]Instrument{in.Ticker: in}
	body := tdxTestQuoteBody([]tdxQuoteSample{{0, in.Code, 1000, 10}})
	for n := 0; n < len(body); n++ {
		if _, err := tdxQuoteBody(body[:n], bySecid); err == nil {
			t.Fatalf("accepted %d/%d quote bytes", n, len(body))
		}
	}
	for _, malformed := range [][]byte{
		append(slices.Clone(body), 0),
		tdxTestQuoteBody([]tdxQuoteSample{{1, in.Code, 1000, 10}}),
		tdxTestQuoteBody([]tdxQuoteSample{{0, in.Code, -1, 10}}),
		tdxTestQuoteBody([]tdxQuoteSample{{0, in.Code, 1, -10}}),
		tdxTestQuoteBody([]tdxQuoteSample{{0, in.Code, math.MaxInt64, 1}}),
		tdxTestQuoteBody([]tdxQuoteSample{{0, in.Code, 1, 10}, {0, in.Code, 1, 10}}),
	} {
		if _, err := tdxQuoteBody(malformed, bySecid); err == nil {
			t.Fatalf("accepted malformed quote %x", malformed)
		}
	}
	duplicates := tdxTestQuoteBody([]tdxQuoteSample{{0, in.Code, 1, 10}, {0, in.Code, 1, 10}})
	other, _ := InstrumentOf("SSE:600795")
	if _, err := tdxQuoteBody(duplicates, map[string]Instrument{in.Ticker: in, other.Ticker: other}); err == nil {
		t.Fatal("accepted duplicate quotes")
	}
	c := &tdxConn{}
	for _, ins := range [][]Instrument{nil, make([]Instrument, 81), {hkStock("00700")}, {cnStock("SSE", "60079x")}} {
		if _, err := c.quotes(context.Background(), ins); err == nil {
			t.Fatal("accepted invalid quote request")
		}
	}
}

func TestTDXQuoteBackupAndBatchFailure(t *testing.T) {
	in, _ := InstrumentOf("SSE:600795")
	broken := newTDXTestServer(t, func([]byte) []byte { return nil })
	good := newTDXTestServer(t, func([]byte) []byte {
		return tdxTestFrame(t, 0x053e, tdxTestQuoteBody([]tdxQuoteSample{{1, in.Code, 500, 1}}), false)
	})
	previous := tdxHistoryServers
	tdxHistoryServers = []string{broken, good}
	t.Cleanup(func() { tdxHistoryServers = previous })
	got, err := (Eastmoney{AShareSource: AShareTDX}).Quotes(context.Background(), []string{in.ID})
	if err != nil || !slices.Equal(got, []Ticker{{Symbol: in.ID, Last: 5, Open: 5.01}}) {
		t.Fatalf("quote backup: %+v, %v", got, err)
	}
	var calls atomic.Int32
	address := newTDXTestServer(t, func(packet []byte) []byte {
		if calls.Add(1) == 2 {
			return nil
		}
		var samples []tdxQuoteSample
		for pos := 22; pos < len(packet); pos += 7 {
			samples = append(samples, tdxQuoteSample{packet[pos], string(packet[pos+1 : pos+7]), 500, 1})
		}
		return tdxTestFrame(t, 0x053e, tdxTestQuoteBody(samples), true)
	})
	var ids []string
	for i := 0; i < 81; i++ {
		ids = append(ids, fmt.Sprintf("SSE:%06d", 600000+i))
	}
	if got, err := (Eastmoney{AShareSource: AShareTDX, TDX: address}).Quotes(context.Background(), ids); err == nil || len(got) != 0 {
		t.Fatalf("batch failure swallowed: %d quotes, %v", len(got), err)
	}
}

func TestTDXQuoteCancellation(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		if deadline {
			cancel()
			ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
		}
		release := make(chan struct{})
		address := newTDXTestServer(t, func([]byte) []byte {
			if !deadline {
				cancel()
			}
			<-release
			return nil
		})
		got, err := (Eastmoney{AShareSource: AShareTDX, TDX: address}).Quotes(ctx, []string{"SSE:600795"})
		close(release)
		cancel()
		want := context.Canceled
		if deadline {
			want = context.DeadlineExceeded
		}
		if len(got) != 0 || !errors.Is(err, want) {
			t.Fatalf("quote cancellation: %+v, %v", got, err)
		}
	}
}

func TestAShareStrictQuoteEmptyAndError(t *testing.T) {
	for _, source := range []AShareSource{AShareEastmoney, AShareTencent, AShareTDX} {
		for _, failure := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/error=%v", source, failure), func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if source == AShareTDX || source == AShareEastmoney && r.URL.Path != "/api/qt/ulist.np/get" || source == AShareTencent && r.URL.Path != "/q=sh600795" {
						t.Errorf("cross-provider quote: %s", r.URL)
					}
					if failure {
						http.Error(w, "failed", 503)
					} else if source == AShareEastmoney {
						fmt.Fprint(w, `{"data":{"diff":[]}}`)
					}
				}))
				defer srv.Close()
				address := newTDXTestServer(t, func([]byte) []byte {
					if source != AShareTDX {
						t.Error("quote crossed to TDX")
					}
					if failure {
						return nil
					}
					return tdxTestFrame(t, 0x053e, tdxTestQuoteBody(nil), false)
				})
				e := Eastmoney{AShareSource: source, His: srv.URL, Push: srv.URL, Tencent: srv.URL, TDX: address}
				got, err := e.Quotes(context.Background(), []string{"SSE:600795"})
				if len(got) != 0 || (err != nil) != failure {
					t.Fatalf("strict quote empty/error: %+v, %v", got, err)
				}
			})
		}
	}
}
