package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

var ashareSourceOptions = []option{
	{string(market.AShareAuto), "自动"},
	{string(market.AShareEastmoney), "东方财富"},
	{string(market.AShareTencent), "腾讯行情"},
	{string(market.AShareTDX), "通达信"},
}

func (a *application) tdxPrices(sym string) bool {
	return market.IsAShare(sym) && a.set.AShareSource == market.AShareTDX
}

var adjustmentOptions = []option{
	{string(market.AdjustmentForward), "前复权"},
	{string(market.AdjustmentBackward), "后复权"},
	{string(market.AdjustmentNone), "不复权"},
}

func (a *application) priceAdjustment(sym, interval string) market.PriceAdjustment {
	iv, _ := market.ParseInterval(interval)
	e := a.east
	e.Adjustment, e.Raw = a.set.Adjustment, false
	return e.EffectiveAdjustment(sym, iv)
}

func (a *application) barPricesAreQuotes(sym, interval string) bool {
	return !market.IsEastmoney(sym) || a.priceAdjustment(sym, interval) == market.AdjustmentNone
}

func (a *application) chooseAdjustment(value market.PriceAdjustment) {
	value = value.Normalized()
	if a.set.Adjustment == value {
		return
	}
	a.set.Adjustment, a.east.Adjustment = value, value
	a.save()
	for _, cl := range a.allCells() {
		if market.IsEastmoney(cl.symbol) || slices.ContainsFunc(cl.compares, func(c *compareSeries) bool { return market.IsEastmoney(c.Symbol) }) {
			a.on(cl, func() { a.open(cl.symbol, cl.interval) })
		}
	}
}

func (a *application) chooseAShareSource(source market.AShareSource) {
	source = source.Normalized()
	if a.set.AShareSource == source {
		return
	}
	a.set.AShareSource = source
	a.applyAShareSource()
	a.save()
}

func (a *application) applyAShareSource() {
	if a.east.AShareSource == a.set.AShareSource {
		return
	}
	a.east.AShareSource = a.set.AShareSource
	for sym := range a.quotes {
		if market.IsAShare(sym) {
			delete(a.quotes, sym)
		}
	}
	a.watchQuotes()
	for _, cl := range a.allCells() {
		if market.IsAShare(cl.symbol) || slices.ContainsFunc(cl.compares, func(c *compareSeries) bool { return market.IsAShare(c.Symbol) }) {
			a.on(cl, func() { a.open(cl.symbol, cl.interval) })
		}
	}
}

func (a *application) priceControls() {
	selectControl := func(key string, opts []option, cur string, set func(string)) ui.Element {
		width := float32(84)
		for _, o := range opts {
			width = max(width, ui.Current().ShapeText(lang.T(o.label), s.Of(s.FontSize(12)), 0).Width+36)
		}
		return a.dropdown(key, opts, cur, set).Style(s.Width(width), s.MinWidth(0), s.Height(28), s.FontSize(12), s.NoShrink(true))
	}
	ui.Row().Style(s.NoShrink(true), s.Gap(4), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
		if market.IsAShare(a.symbol) {
			selectControl("A 股数据源", ashareSourceOptions, string(a.set.AShareSource), func(v string) {
				a.chooseAShareSource(market.AShareSource(v))
			}).Tooltip(lang.T("切换所有 A 股图表的 K 线和报价数据源"))
		}
		in, _ := market.InstrumentOf(a.symbol)
		off := a.intervalMs() < 86_400_000 || in.Index || a.tdxPrices(a.symbol)
		tip := lang.T("复权仅影响图表；报价、涨跌幅和交易价格仍使用不复权行情。切换复权后，已有画线不会自动换算。")
		if off {
			tip = lang.T("分钟、小时和指数不复权；通达信仅提供不复权数据")
		}
		selectControl("复权方式", adjustmentOptions, string(a.priceAdjustment(a.symbol, a.interval)), func(v string) {
			a.chooseAdjustment(market.PriceAdjustment(v))
		}).Disabled(off).Tooltip(tip)
	})
}
