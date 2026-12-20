package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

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

func toolbarSelectAccess(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	if info, ok := tt.AccessByRole(ui.RoleComboBox, name); ok {
		return info, true
	}
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RolePopUpButton && info.Name == name {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func toolbarCombo(t *testing.T, tt *ui.Tester, key, value string, disabled bool) ui.AccessInfo {
	t.Helper()
	info, ok := toolbarSelectAccess(tt, lang.T(key))
	if !ok {
		t.Fatalf("toolbar combo %q missing among %q", lang.T(key), tt.Texts())
	}
	count := 0
	for _, entry := range tt.AccessAll() {
		if (entry.Role == ui.RoleComboBox || entry.Role == ui.RolePopUpButton) && entry.Name == lang.T(key) {
			count++
		}
	}
	r := info.Bounds
	if count != 1 || info.Value != lang.T(value) || info.Disabled != disabled || info.Offscreen || r.W <= 0 || r.H <= 0 || r.Y < tabBarHeight-1 || r.Y+r.H > tabBarHeight+titleBarHeight+1 {
		t.Fatalf("toolbar combo %q: count=%d info=%+v, want value=%q disabled=%v", key, count, info, lang.T(value), disabled)
	}
	return info
}

func selectToolbarOption(t *testing.T, tt *ui.Tester, key, value string) {
	t.Helper()
	info, ok := toolbarSelectAccess(tt, lang.T(key))
	if !ok || info.Disabled || info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("cannot open toolbar combo %q: %+v", key, info)
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
	tt.Frame()
	var want []string
	switch key {
	case "A 股数据源":
		want = []string{"自动", "东方财富", "腾讯行情", "通达信"}
	case "复权方式":
		want = []string{"前复权", "后复权", "不复权"}
	default:
		t.Fatalf("unknown toolbar combo %q", key)
	}
	for i := range want {
		want[i] = lang.T(want[i])
	}
	var got []string
	for _, entry := range tt.AccessAll() {
		if entry.Role == ui.RoleListItem && entry.Selectable {
			got = append(got, entry.Name)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%q options=%q, want %q", key, got, want)
	}
	option, ok := tt.AccessByRole(ui.RoleListItem, lang.T(value))
	if !ok || option.Disabled || option.Offscreen || option.Bounds.W <= 0 || option.Bounds.H <= 0 {
		t.Fatalf("cannot select %q in %q: %+v", value, key, option)
	}
	tt.ClickAt(option.Bounds.Center())
	tt.Frame()
	tt.Frame()
	selected, ok := toolbarSelectAccess(tt, lang.T(key))
	if !ok || selected.Expanded || selected.Value != lang.T(value) {
		t.Fatalf("%q did not select %q: %+v", key, value, selected)
	}
}

func assertToolbarLanguage(t *testing.T, tt *ui.Tester, language string) {
	t.Helper()
	if lang.English() != (language == "en") {
		t.Fatalf("toolbar language changed: want %q, English=%v", language, lang.English())
	}
	if language != "en" {
		return
	}
	for key, want := range map[string]string{"A 股数据源": "A-share data source", "复权方式": "Price adjustment", "前复权": "Forward adjusted", "后复权": "Backward adjusted", "不复权": "Unadjusted"} {
		if got := lang.T(key); got != want {
			t.Fatalf("English toolbar label %q=%q, want %q", key, got, want)
		}
	}
	for _, text := range tt.Texts() {
		if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Fatalf("Chinese in English toolbar: %q", text)
		}
	}
	for _, info := range tt.AccessAll() {
		if (info.Role == ui.RoleComboBox || info.Role == ui.RolePopUpButton) && strings.ContainsFunc(info.Name+info.Value, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Fatalf("Chinese in English combo: %+v", info)
		}
	}
}

func TestAShareSourceToolbarMarkets(t *testing.T) {
	for _, language := range []string{"", "en"} {
		t.Run(language, func(t *testing.T) {
			lang.Set(language)
			t.Cleanup(func() { lang.Set("") })
			for _, tc := range []struct {
				symbol                       string
				source, adjustment, disabled bool
			}{
				{"SSE:600795", true, true, false},
				{"SZSE:000001", true, true, false},
				{"SSE:000001", true, true, true},
				{"SZSE:399006", true, true, true},
				{"HKEX:00700", false, true, false},
				{"HKEX:HSI", false, true, true},
				{"BTCUSDT", false, false, false},
				{"US:AAPL", false, false, false},
				{"FX:EURUSD", false, false, false},
			} {
				a := testApp()
				a.lang.choose(language)
				a.file = filepath.Join(t.TempDir(), "settings.json")
				a.open(tc.symbol, "1d")
				a.loading, a.bars = false, fakeBars(100, 86_400_000)
				tt := newTester(a, true)
				if _, ok := toolbarSelectAccess(tt, lang.T("A 股数据源")); ok != tc.source {
					t.Fatalf("%s: source combo present=%v, want %v; texts=%q", tc.symbol, ok, tc.source, tt.Texts())
				}
				if _, ok := toolbarSelectAccess(tt, lang.T("复权方式")); ok != tc.adjustment {
					t.Fatalf("%s: adjustment combo present=%v, want %v", tc.symbol, ok, tc.adjustment)
				}
				if tc.source {
					toolbarCombo(t, tt, "A 股数据源", "自动", false)
				}
				if tc.adjustment {
					value := "前复权"
					if tc.disabled {
						value = "不复权"
					}
					toolbarCombo(t, tt, "复权方式", value, tc.disabled)
				}
				for _, value := range []string{"前复权", "后复权", "不复权"} {
					if _, ok := tt.AccessByRole(ui.RoleButton, lang.T(value)); ok {
						t.Fatalf("%s: legacy adjustment button %q remains", tc.symbol, value)
					}
				}
				if tc.source && tc.disabled {
					gen := a.gen
					selectToolbarOption(t, tt, "A 股数据源", "通达信")
					if a.gen == gen || a.set.AShareSource != market.AShareTDX || loadSettings(a.file).AShareSource != market.AShareTDX || a.share.key != tc.symbol+" 1d raw tdx" {
						t.Fatalf("%s: index source did not reload and save immediately: %q", tc.symbol, a.share.key)
					}
					toolbarCombo(t, tt, "复权方式", "不复权", true)
				}
				assertToolbarLanguage(t, tt, language)
				tt.Close()
			}
		})
	}
}

func TestAShareSourcePicker(t *testing.T) {
	for _, language := range []string{"", "en"} {
		t.Run(language, func(t *testing.T) {
			lang.Set(language)
			t.Cleanup(func() { lang.Set("") })
			a := testApp()
			a.lang.choose(language)
			a.file = filepath.Join(t.TempDir(), "settings.json")
			a.open("SSE:600795", "1d")
			a.loading, a.bars = false, fakeBars(100, 86_400_000)
			tt := newTester(a, true)
			defer tt.Close()
			for _, source := range []market.AShareSource{market.AShareTDX, market.AShareTencent, market.AShareEastmoney, market.AShareAuto} {
				gen := a.gen
				a.quotes[a.symbol] = market.Ticker{Symbol: a.symbol, Last: 5}
				hk := market.Ticker{Symbol: "HKEX:00700", Last: 400}
				a.quotes[hk.Symbol] = hk
				selectToolbarOption(t, tt, "A 股数据源", source.Label())
				if a.set.AShareSource != source || a.east.AShareSource != source || a.gen == gen {
					t.Fatalf("source %q: chosen=%q, feed=%q, reloaded=%v", source, a.set.AShareSource, a.east.AShareSource, a.gen != gen)
				}
				if got := loadSettings(a.file).AShareSource; got != source {
					t.Fatalf("source %q persisted as %q", source, got)
				}
				if _, ok := a.quotes[a.symbol]; ok || a.quotes[hk.Symbol] != hk {
					t.Fatal("source switch retained old A-share quotes or changed Hong Kong quotes")
				}
				toolbarCombo(t, tt, "A 股数据源", source.Label(), false)
				assertToolbarLanguage(t, tt, language)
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
					if a.set.Adjustment == market.AdjustmentNone || !a.barFeedOf(a.symbol).(market.Eastmoney).Raw {
						t.Fatal("TDX source pretended to provide adjusted prices")
					}
				}
				assertToolbarLanguage(t, tt, language)
			}
			a.open("HKEX:00700", "1d")
			a.publishUI()
			tt.Frame()
			tt.Frame()
			if _, ok := toolbarSelectAccess(tt, lang.T("A 股数据源")); ok {
				t.Fatal("A-share source picker shown on Hong Kong")
			}
		})
	}
}

func TestAShareSourceSettingsHaveNoAShareSection(t *testing.T) {
	for _, language := range []string{"", "en"} {
		t.Run(language, func(t *testing.T) {
			lang.Set(language)
			t.Cleanup(func() { lang.Set("") })
			a := testApp()
			a.lang.choose(language)
			a.open("SSE:600795", "1d")
			tt := newTester(a, true)
			defer tt.Close()
			click(t, tt, lang.T("图表设置"))
			click(t, tt, lang.T("数据源"))
			texts := strings.Join(tt.Texts(), "\n")
			if !strings.Contains(texts, lang.T("国内期货")) {
				t.Fatalf("data source settings did not open: %q", texts)
			}
			for _, removed := range []string{
				"沪深 A 股与指数", "Shanghai and Shenzhen stocks and indices",
				"在主界面顶栏选择 A 股数据源", "Select the A-share source and price adjustment",
				"自动模式保留原版逻辑", "Auto keeps the original routing",
				"东方财富和腾讯的日、周、月线", "Eastmoney and Tencent offer forward-adjusted",
				"通达信支持分钟、小时、日、周、月线", "TDX supports minute, hourly, daily",
				"复权仅影响图表", "Adjustment only affects charts",
			} {
				if strings.Contains(texts, removed) {
					t.Fatalf("settings still contain removed A-share description %q", removed)
				}
			}
			for _, key := range []string{"A 股数据源", "复权方式"} {
				if info, ok := toolbarSelectAccess(tt, lang.T(key)); ok {
					t.Fatalf("settings still contain %q combo: %+v", key, info)
				}
			}
		})
	}
}

func TestAShareSourceToolbarAfterResize(t *testing.T) {
	for _, language := range []string{"", "en"} {
		t.Run(language, func(t *testing.T) {
			lang.Set(language)
			defer lang.Set("")
			a := testApp()
			a.lang.choose(language)
			a.file = filepath.Join(t.TempDir(), "settings.json")
			a.open("SSE:600795", "1d")
			a.loading, a.bars = false, fakeBars(100, 86_400_000)
			tt := newTester(a, true)
			defer tt.Close()
			for i, width := range []float32{1040, 860, 1320} {
				tt.Resize(width, 820)
				for range 6 {
					tt.Frame()
				}
				source, ok := toolbarSelectAccess(tt, lang.T("A 股数据源"))
				if !ok {
					t.Fatalf("source combo missing at width %g", width)
				}
				adjustment, ok := toolbarSelectAccess(tt, lang.T("复权方式"))
				if !ok {
					t.Fatalf("adjustment combo missing at width %g", width)
				}
				for _, info := range []ui.AccessInfo{source, adjustment} {
					r := info.Bounds
					if info.Offscreen || r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > width || r.Y < tabBarHeight-1 || r.Y+r.H > tabBarHeight+titleBarHeight+1 {
						t.Fatalf("toolbar combo inaccessible at width %g: %+v", width, info)
					}
				}
				if source.Bounds.X+source.Bounds.W > adjustment.Bounds.X {
					t.Fatalf("toolbar combos overlap at width %g: source=%+v adjustment=%+v", width, source.Bounds, adjustment.Bounds)
				}
				chosenSource := []market.AShareSource{market.AShareTencent, market.AShareEastmoney, market.AShareAuto}[i]
				chosenAdjustment := []market.PriceAdjustment{market.AdjustmentBackward, market.AdjustmentNone, market.AdjustmentForward}[i]
				selectToolbarOption(t, tt, "A 股数据源", chosenSource.Label())
				selectToolbarOption(t, tt, "复权方式", chosenAdjustment.Label())
				if saved := loadSettings(a.file); saved.AShareSource != chosenSource || saved.Adjustment != chosenAdjustment {
					t.Fatalf("toolbar selections at width %g did not persist", width)
				}
				assertToolbarLanguage(t, tt, language)
			}
		})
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
