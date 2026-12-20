package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"candle/lang"
	"candle/market"
)

func TestAShareSourceSettings(t *testing.T) {
	for _, source := range []market.AShareSource{market.AShareAuto, market.AShareEastmoney, market.AShareTencent, market.AShareTDX} {
		set := defaultSettings()
		set.AShareSource = source
		file := filepath.Join(t.TempDir(), "settings.json")
		if err := saveSettings(file, set); err != nil {
			t.Fatal(err)
		}
		loaded := loadSettings(file)
		if loaded.AShareSource != source {
			t.Fatalf("saved %q, loaded %q", source, loaded.AShareSource)
		}
		a := testAppFrom(loaded)
		if a.east.AShareSource != source {
			t.Fatalf("startup source %q, want %q", a.east.AShareSource, source)
		}
	}
	for _, data := range []string{`{}`, `{"AShareSource":"unknown"}`} {
		if got := parseSettings([]byte(data)).AShareSource; got != market.AShareAuto {
			t.Fatalf("%s: source %q", data, got)
		}
	}
}

func TestAShareSourcePicker(t *testing.T) {
	for _, language := range []string{"", "en"} {
		t.Run(language, func(t *testing.T) {
			lang.Set(language)
			t.Cleanup(func() { lang.Set("") })
			a := testApp()
			a.file = filepath.Join(t.TempDir(), "settings.json")
			a.open("SSE:600795", "1d")
			a.loading, a.bars = false, fakeBars(100, 86_400_000)
			tt := newTester(a, true)
			defer tt.Close()
			for _, source := range []market.AShareSource{market.AShareTDX, market.AShareTencent, market.AShareEastmoney, market.AShareAuto} {
				gen := a.gen
				click(t, tt, lang.T("A 股数据源"))
				click(t, tt, lang.T(source.Label()))
				if a.set.AShareSource != source || a.east.AShareSource != source || a.gen == gen {
					t.Fatalf("source %q: chosen=%q, feed=%q, reloaded=%v", source, a.set.AShareSource, a.east.AShareSource, a.gen != gen)
				}
				if got := loadSettings(a.file).AShareSource; got != source {
					t.Fatalf("source %q persisted as %q", source, got)
				}
				for _, iv := range []string{"1m", "3m", "5m", "15m", "30m", "1h", "2h", "4h", "12h", "1d", "1w", "1M", "7m", "3h", "2d"} {
					a.open(a.symbol, iv)
					feed := a.barFeedOf(a.symbol).(market.Eastmoney)
					if feed.AShareSource != source || feed.Raw != (source == market.AShareTDX) {
						t.Fatalf("%s source=%q raw=%v", iv, feed.AShareSource, feed.Raw)
					}
				}
				a.open(a.symbol, "1d")
				a.loading, a.bars = false, fakeBars(100, 86_400_000)
				a.publishUI()
				tt.Frame()
				if source == market.AShareTDX {
					click(t, tt, lang.T("不复权"))
					if a.set.Unadjusted || !a.barFeedOf(a.symbol).(market.Eastmoney).Raw {
						t.Fatal("TDX pretended to provide adjusted prices")
					}
				}
				if language == "en" {
					for _, text := range tt.Texts() {
						if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
							t.Fatalf("Chinese in English source picker: %q", text)
						}
					}
				}
			}
			a.open("HKEX:00700", "1d")
			a.publishUI()
			tt.Frame()
			tt.Frame()
			if _, ok := tt.Find(lang.T("A 股数据源")); ok {
				t.Fatal("A-share source picker shown on Hong Kong")
			}
		})
	}
}

func TestAShareSourceDialogCancelAndConfirm(t *testing.T) {
	a := testApp()
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	defer tt.Close()
	openSettings(t, tt, "数据源")
	click(t, tt, "A 股数据源")
	click(t, tt, "通达信")
	if a.east.AShareSource != market.AShareTDX || loadSettings(a.file).AShareSource != market.AShareAuto {
		t.Fatal("dialog preview did not apply or was saved before confirmation")
	}
	click(t, tt, "取消")
	if a.set.AShareSource != market.AShareAuto || a.east.AShareSource != market.AShareAuto {
		t.Fatal("cancel retained the preview source")
	}
	openSettings(t, tt, "数据源")
	click(t, tt, "A 股数据源")
	click(t, tt, "腾讯行情")
	click(t, tt, "确认")
	if a.east.AShareSource != market.AShareTencent || loadSettings(a.file).AShareSource != market.AShareTencent {
		t.Fatal("confirmed source was not applied and persisted")
	}
}

func TestAShareSourceReloadsHiddenCharts(t *testing.T) {
	a := layoutApp("2h", [2]string{"SSE:600795", "1m"})
	hidden := a.cells[1]
	quickTab(a)
	a.open("HKEX:00700", "1d")
	active := a.activeCell()
	tt := newTester(a, true)
	defer tt.Close()
	before, hkBefore := hidden.gen, active.gen
	a.chooseAShareSource(market.AShareTDX)
	tt.Frame()
	if hidden.gen == before || !strings.Contains(hidden.share.key, "tdx") || active.gen != hkBefore {
		t.Fatalf("hidden A-share reloaded=%v, source=%q, HK reloaded=%v", hidden.gen != before, hidden.share.key, active.gen != hkBefore)
	}
	if a.feedMeta(hidden.symbol).Source != "通达信" || a.feedMeta(active.symbol).Source != "东方财富" {
		t.Fatal("chosen-source badge affected Hong Kong")
	}
}

func TestAShareSourceDropsQueuedOldQuotes(t *testing.T) {
	a := testApp()
	a.quotes = map[string]market.Ticker{}
	posted := make(chan func(), 1)
	a.post = func(fn func()) { posted <- fn }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); a.follow(ctx, burst{}, []string{"SSE:600795"}) }()
	select {
	case fn := <-posted:
		cancel()
		fn()
		if len(a.quotes) != 0 {
			t.Fatal("cancelled source's queued quotes reached the new source")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("quote batch never reached the UI queue")
	}
	<-done
}
