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

func (a *application) unadjusted(sym string) bool {
	return a.set.Unadjusted || a.tdxPrices(sym)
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

func (a *application) ashareSourceButton(t *ui.Theme, k palette) {
	a.dropdown("A 股数据源", ashareSourceOptions, string(a.set.AShareSource), func(v string) {
		a.chooseAShareSource(market.AShareSource(v))
	}).Style(s.Width(112), s.Height(28), s.FontSize(12), s.NoShrink(true)).
		Tooltip(lang.T("切换所有 A 股图表的 K 线和报价数据源"))
}

func (a *application) ashareSourceSection(t *ui.Theme, k palette) {
	section(t, "沪深 A 股与指数")
	sectionNote(t, "所有 A 股图表的周期、实时 K 线和报价都跟随此选项。自动模式优先东方财富，由腾讯和通达信补充历史；手动选择后只使用该数据源，失败时显示错误。港股不受影响。")
	row("A 股数据源", func() {
		a.dropdown("A 股数据源", ashareSourceOptions, string(a.set.AShareSource), func(v string) {
			a.chooseAShareSource(market.AShareSource(v))
		})
	})
	sectionNote(t, "通达信支持分钟、小时、日、周、月 K 线，自定义周期由同一数据源合成。通达信 K 线使用不复权价格，历史长度以服务器实际返回为准。")
}
