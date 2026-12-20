package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	windowWidth  = 800
	windowHeight = 640

	headerHeightEmoji = 192
	headerHeightGIF   = 136
	footerHeight      = 92

	searchLeft = 24
	searchTop  = 16
	searchW    = 688
	searchH    = 52

	menuLeft = 724
	menuTop  = 16
	menuW    = 52
	menuH    = 52

	modeRowLeft = 24
	modeRowTop  = 78
	modeRowW    = 752
	modeRowH    = 44

	tabRowLeft = 24
	tabRowTop  = 128
	tabRowW    = 752
	tabRowH    = 48

	emojiCellW = 68
	emojiCellH = 60
	gridGapX   = 8
	gridGapY   = 6
)

const (
	modeEmoji = iota
	modeGIF
)

var (
	colorHeader      = s.Hex("#393939")
	colorFooter      = s.Hex("#393939")
	colorContent     = s.Hex("#1c1d1f")
	colorSearchBg    = s.Hex("#4c4c4c")
	colorSearchLine  = s.Hex("#5e5e5e")
	colorFocus       = s.Hex("#3e73a7")
	colorSearchPlace = s.Hex("#adadad")
	colorText        = s.Hex("#f2f2f2")
	colorLabel       = s.Hex("#9a9a9a")
	colorMenuBg      = s.Hex("#4c4c4c")
	colorMenuHover   = s.Hex("#5a5a5a")
	colorTabBg       = s.Hex("#545454")
	colorTabHover    = s.Hex("#474747")
	colorTabIcon     = s.Hex("#a0a0a0")
	colorTabIconOn   = s.Hex("#f4f4f4")
	colorTileSel     = s.Hex("#172c41")
	colorTileHover   = s.Hex("#2b2c2e")
	colorCopied      = s.Hex("#7cb8ff")

	emojiFont = "Apple Color Emoji, Noto Color Emoji"

	emojiTileText = s.Of(s.Font(emojiFont), s.FontSize(38), s.LineHeight(1))
	emojiHeroText = s.Of(s.Font(emojiFont), s.FontSize(44), s.LineHeight(1))

	tabIcons = []*ui.SVG{
		iconClock, iconSmile, iconPaw, iconFood, iconTrophy,
		iconPlane, iconBulb, iconHeart, iconFlag,
	}
	tabLabels = append([]string{"Recently Used"}, categories...)
)

var defaultRecentIDs = []string{
	"1f606", "1f91e", "1f642", "1f604", "2764-fe0f",
	"1f44d", "1f525", "1f923", "1f60d", "1f62d",
}

// app is the window's model: the query, the emoji picked and previewed,
// the recently used row, and the scroll container of the grid.
type app struct {
	c         *ui.Context
	query     *ui.Signal[string]
	category  *ui.Signal[int]
	selected  *ui.Signal[emoji]
	preview   *ui.Signal[emoji]
	hoveredID *ui.Signal[string]
	fakeHover *ui.Signal[string]
	recent    *ui.Signal[[]emoji]
	copied    *ui.Signal[string]
	copiedSeq int
	scroll    *ui.ListElement[emojiRow, string]

	mode           *ui.Signal[int]
	gifItems       *ui.Signal[[]gifResult]
	gifLoading     *ui.Signal[bool]
	gifLoadingMore *ui.Signal[bool]
	gifError       *ui.Signal[string]
	gifHasMore     *ui.Signal[bool]
	gifTerm        *ui.Signal[string]
	gifSelected    *ui.Signal[gifResult]
	gifPreview     *ui.Signal[string]
	gifHovered     *ui.Signal[string]
	gifScroll      *ui.ListElement[gifRow, string]
	gifLoaded      bool
	gifOffset      int
	gifSeq         int
	gifCancel      context.CancelFunc
	gifDebounce    func()
}

func newApp() *app {
	a := &app{
		query:          ui.NewSignal(""),
		category:       ui.NewSignal(0),
		selected:       ui.NewSignal(emojiByID["1f606"]),
		preview:        ui.NewSignal(emojiByID["1f603"]),
		hoveredID:      ui.NewSignal(""),
		fakeHover:      ui.NewSignal("1f603"),
		copied:         ui.NewSignal(""),
		mode:           ui.NewSignal(modeEmoji),
		gifLoading:     ui.NewSignal(false),
		gifLoadingMore: ui.NewSignal(false),
		gifError:       ui.NewSignal(""),
		gifHasMore:     ui.NewSignal(false),
		gifTerm:        ui.NewSignal(""),
		gifSelected:    ui.NewSignal(gifResult{}),
		gifPreview:     ui.NewSignal(""),
		gifHovered:     ui.NewSignal(""),
	}
	a.gifItems = ui.NewSignalFunc[[]gifResult](nil, slices.Equal)
	recent := make([]emoji, 0, len(defaultRecentIDs))
	for _, id := range defaultRecentIDs {
		recent = append(recent, emojiByID[id])
	}
	a.recent = ui.NewSignalFunc(recent, slices.Equal)
	return a
}

func appTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Font = "Noto Sans"
	t.FontSize = 16
	t.Background = colorContent
	t.Surface = colorHeader
	t.SurfaceHover = colorMenuHover
	t.Border = s.Hex("#4a4a4a")
	t.Text = colorText
	t.TextMuted = colorLabel
	t.Accent = colorFocus
	t.Selection = s.RGBA(77, 163, 255, 0.35)
	t.Focus = s.RGBA(77, 163, 255, 0.7)
	t.Radius = 12
	return &t
}

func (a *app) view() {
	a.c = ui.Current()
	a.c.SetTheme(appTheme())
	a.c.Root().Style(s.Background(s.Transparent))
	ui.OnCleanup(func() {
		a.stopGIFDebounce()
		a.cancelGIF()
	})

	ui.Watch(a.query.Get, func(q, prev string) {
		if q == prev {
			return
		}
		a.clearHover()
		a.resetScroll()
		if a.mode.Peek() == modeGIF {
			a.stopGIFDebounce()
			term := strings.TrimSpace(q)
			a.gifDebounce = a.c.After(gifSearchPause, func() {
				a.gifDebounce = nil
				if a.mode.Peek() == modeGIF && strings.TrimSpace(a.query.Peek()) == term {
					a.loadGIFs(term)
				}
			})
		}
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.header()
		a.content()
		a.footer()
	})
}

func (a *app) header() {
	ui.Box().Style(
		s.Width(s.Fill), s.Height(func() float32 {
			if a.mode.Get() == modeGIF {
				return headerHeightGIF
			}
			return headerHeightEmoji
		}), s.NoShrink(true),
		s.Background(colorHeader), s.Radius(22, 22, 0, 0),
	).Children(func() {
		input := ui.TextInput(a.query)
		input.Placeholder(func() string {
			if a.mode.Get() == modeGIF {
				return "Search GIFs"
			}
			return "Search emoji"
		})
		input.Label(func() string {
			if a.mode.Get() == modeGIF {
				return "Search GIFs"
			}
			return "Search emoji"
		})
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape && k.Mods == 0 && a.query.Peek() != "" {
				a.query.Set("")
				input.Focus()
				return true
			}
			return false
		})
		input.Style(
			s.Position(s.Absolute), s.Left(searchLeft), s.Top(searchTop),
			s.Width(searchW), s.Height(searchH),
			s.Padding(0, 44, 0, 46), s.Radius(12),
			s.Background(colorSearchBg),
			s.BorderWidth(2), s.BorderColor(colorSearchLine),
			s.Hover(s.BorderColor(colorSearchLine)),
			s.Focused(s.BorderColor(colorFocus)),
			s.FontSize(20), s.TextColor(colorText),
			s.PlaceholderColor(colorSearchPlace), s.CaretColor(colorText), s.CaretWidth(2),
		)
		input.FocusRing(false)
		input.AutoFocus()
		input.Children(func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(10), s.Top(0), s.Bottom(0), s.Width(28),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(iconSearch).Style(s.Width(26), s.Height(26), s.TextColor(s.Hex("#c0c0c0")))
			})
			ui.Show(func() bool { return a.query.Get() != "" }, func() {
				clear := ui.Box().Style(
					s.Position(s.Absolute), s.Right(10), s.Top(0), s.Bottom(0), s.Width(30),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				).Role(ui.RoleButton).Label("Clear search").OnClick(func() {
					a.query.Set("")
					input.Focus()
				})
				clear.Draw(func(p *ui.Painter, r ui.Rect) {
					cr := ui.Rect{X: r.X + (r.W-20)/2, Y: r.Y + (r.H-20)/2, W: 20, H: 20}
					p.Fill(cr, s.Hex("#4a4a4a"), 10)
					var x ui.Path
					k := float32(6)
					x.MoveTo(cr.X+k, cr.Y+k).LineTo(cr.X+cr.W-k, cr.Y+cr.H-k)
					x.MoveTo(cr.X+cr.W-k, cr.Y+k).LineTo(cr.X+k, cr.Y+cr.H-k)
					p.StrokePath(&x, 2, colorText)
				})
			})
		})

		menu := ui.Box().Style(
			s.Position(s.Absolute), s.Left(menuLeft), s.Top(menuTop),
			s.Width(menuW), s.Height(menuH), s.Radius(12),
			s.Background(colorMenuBg), s.Hover(s.Background(colorMenuHover)),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		).Role(ui.RoleButton).Label("Menu").Focusable().FocusRing(false)
		menu.Children(func() {
			ui.Icon(iconMenu).Style(s.Width(28), s.Height(28), s.TextColor(colorText))
		})
		menu.PopoverMenuButton(a.buildMenu, ui.PopoverMenuButtonOptions{
			Placement: ui.Placement{Align: s.End},
			Panel: s.Of(
				s.Background(s.Hex("#2c2c2c")), s.BorderWidth(1), s.BorderColor(s.Hex("#474747")),
				s.Radius(14), s.Padding(6),
			),
			Item:      s.Of(s.FontSize(18), s.Padding(9, 12), s.Radius(8)),
			Separator: s.Of(s.Margin(6, 8), s.Background(s.Hex("#474747"))),
		})

		ui.Row().Style(
			s.Position(s.Absolute), s.Left(modeRowLeft), s.Top(modeRowTop),
			s.Width(modeRowW), s.Height(modeRowH), s.Padding(4), s.Gap(4),
			s.Radius(12), s.Background(s.Hex("#2c2c2e")),
			s.BorderWidth(1), s.BorderColor(s.Hex("#4a4a4a")),
		).Children(func() {
			a.modeButton(modeEmoji, "Emoji")
			a.modeButton(modeGIF, "GIF")
		})

		ui.Show(func() bool { return a.mode.Get() == modeEmoji }, func() {
			ui.Row().Style(
				s.Position(s.Absolute), s.Left(tabRowLeft), s.Top(tabRowTop),
				s.Width(tabRowW), s.Height(tabRowH), s.Align(s.Center),
			).Children(func() {
				for i, icon := range tabIcons {
					a.tabButton(i, icon, tabLabels[i])
				}
			})
		})
	})
}

func (a *app) tabButton(index int, icon *ui.SVG, label string) {
	hover := ui.NewSignal(false)
	el := ui.Box().Style(
		s.Grow(1), s.Height(tabRowH), s.Cursor(s.CursorPointer),
	).Role(ui.RoleButton).Label(label).
		AccessSelected(func() bool { return a.category.Get() == index }).
		OnClick(func() { a.setCategory(index) }).
		OnHover(func(in bool) { hover.Set(in) }).
		FocusRing(false)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		active := a.category.Peek() == index
		hv := hover.Peek()
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		if active || hv {
			bg := colorTabHover
			if active {
				bg = colorTabBg
			}
			p.Fill(ui.Rect{X: cx - 22, Y: cy - 22, W: 44, H: 44}, bg, 22)
		}
		color := colorTabIcon
		if active {
			color = colorTabIconOn
		} else if hv {
			color = colorText
		}
		sz := float32(26)
		p.Icon(icon, ui.Rect{X: cx - sz/2, Y: cy - sz/2, W: sz, H: sz}, color)
	})
	ui.Effect(func() {
		a.category.Get()
		el.Repaint()
	})
	ui.Effect(func() {
		hover.Get()
		el.Repaint()
	})
}

const emojiCols = 10

type emojiRowKind uint8

const (
	rowHeader emojiRowKind = iota
	rowTiles
	rowRecentEmpty
	rowSearchEmpty
	rowSpacer
)

// emojiRow is one row of the virtualized emoji list: a section header, a
// row of tiles, an empty state, or vertical spacing.
type emojiRow struct {
	Key      string
	Kind     emojiRowKind
	Title    string
	Emojis   []emoji
	Recent   bool
	TopGap   float32
	GapAfter bool
}

func (a *app) content() {
	ui.Show(func() bool { return a.mode.Get() == modeEmoji }, a.emojiContent, a.gifContent)
}

func (a *app) emojiContent() {
	list := ui.List(func() []emojiRow { return a.rows() },
		func(r emojiRow) string { return r.Key },
		func(r emojiRow, _ ui.ListRow) { a.emojiRow(r) },
	).EstimatedRowHeight(emojiCellH+gridGapY).Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Height(0),
		s.Background(colorContent),
	)
	list.Scrollbars(true).KeepScrollbars(true).ScrollbarStyle(ui.ScrollbarStyle{
		Thumb: colorLabel, Hover: colorText, Active: colorText,
	})
	a.scroll = list
}

func (a *app) addSection(rows []emojiRow, key, title string, items []emoji, recent bool, topGap float32) []emojiRow {
	rows = append(rows, emojiRow{Key: key + "/h", Kind: rowHeader, Title: title, TopGap: topGap})
	for start := 0; start < len(items); start += emojiCols {
		end := min(start+emojiCols, len(items))
		rows = append(rows, emojiRow{
			Key:      fmt.Sprintf("%s/r%d", key, start/emojiCols),
			Kind:     rowTiles,
			Emojis:   items[start:end],
			Recent:   recent,
			GapAfter: end < len(items),
		})
	}
	return rows
}

func (a *app) rows() []emojiRow {
	var rows []emojiRow
	if q := a.query.Get(); q != "" {
		results := searchEmojis(q)
		if len(results) == 0 {
			return []emojiRow{{Key: "search/empty", Kind: rowSearchEmpty, TopGap: 16}}
		}
		rows = a.addSection(rows, "search", "Search Results", results, false, 16)
	} else if cat := a.category.Get(); cat == 0 {
		recent := a.recent.Get()
		if len(recent) == 0 {
			rows = append(rows,
				emojiRow{Key: "recent/h", Kind: rowHeader, Title: "Recently Used", TopGap: 16},
				emojiRow{Key: "recent/empty", Kind: rowRecentEmpty},
			)
		} else {
			rows = a.addSection(rows, "recent", "Recently Used", recent, true, 16)
		}
		for c := 1; c <= 8; c++ {
			rows = a.addSection(rows, fmt.Sprintf("cat%d", c), categories[c-1], emojisByCategory[c], false, 20)
		}
	} else {
		rows = a.addSection(rows, fmt.Sprintf("cat%d", cat), categories[cat-1], emojisByCategory[cat], false, 16)
	}
	rows = append(rows, emojiRow{Key: "end", Kind: rowSpacer, TopGap: 16})
	return rows
}

func (a *app) emojiRow(r emojiRow) {
	switch r.Kind {
	case rowHeader:
		ui.Column().Children(func() {
			if r.TopGap > 0 {
				ui.Box().Style(s.Height(r.TopGap))
			}
			ui.Box().Style(s.Height(26), s.Justify(s.Center), s.PaddingLeft(24)).Children(func() {
				ui.Text(r.Title).Style(s.FontSize(18), s.TextColor(colorLabel), s.SingleLine(true))
			})
			ui.Box().Style(s.Height(12))
		})
	case rowTiles:
		ui.Column().Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.PaddingLeft(24), s.GapX(gridGapX), s.Align(s.Start)).Children(func() {
				for _, e := range r.Emojis {
					a.tile(e, r.Recent)
				}
			})
			if r.GapAfter {
				ui.Box().Style(s.Height(gridGapY))
			}
		})
	case rowRecentEmpty:
		ui.Box().Style(s.Height(emojiCellH), s.PaddingLeft(24), s.PaddingTop(10)).Children(func() {
			ui.Text("No recently used emojis yet").Style(s.FontSize(16), s.TextColor(colorLabel))
		})
	case rowSearchEmpty:
		ui.Column().Children(func() {
			if r.TopGap > 0 {
				ui.Box().Style(s.Height(r.TopGap))
			}
			a.emptySearch()
			ui.Box().Style(s.Height(16))
		})
	case rowSpacer:
		ui.Box().Style(s.Height(r.TopGap))
	}
}

func (a *app) emptySearch() {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(220), s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
	).Children(func() {
		ui.Text("😕").Style(s.Font(emojiFont), s.FontSize(40), s.LineHeight(1))
		ui.Text("No emoji found").Style(s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(colorText))
		ui.Text("Try another word or emoji").Style(s.FontSize(16), s.TextColor(colorLabel))
	})
}

var tileBase = s.Of(
	s.Width(emojiCellW), s.Height(emojiCellH), s.Radius(10),
	s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
)

func (a *app) tile(e emoji, recent bool) {
	hover := ui.NewSignal(false)
	el := ui.Box().BaseStyle(tileBase).Style(s.Background(func() s.Color {
		if recent && a.selected.Get().ID == e.ID {
			return colorTileSel
		}
		if hover.Get() || a.fakeHover.Get() == e.ID {
			return colorTileHover
		}
		return s.Transparent
	})).Role(ui.RoleButton).Label(e.Name).
		AccessSelected(func() bool { return recent && a.selected.Get().ID == e.ID }).
		OnClick(func() { a.selectEmoji(e) }).
		OnHover(func(in bool) { a.hoverTile(e, hover, in) }).
		FocusRing(false)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		l := p.ShapeText(e.Char, emojiTileText, 0)
		p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, colorText)
	})
}

func (a *app) footer() {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(footerHeight), s.NoShrink(true),
		s.Background(colorFooter), s.Radius(0, 0, 22, 22),
		s.Padding(0, 24, 0, 24), s.Align(s.Center), s.Gap(16),
	).Children(func() {
		hero := ui.Box().Style(s.Width(56), s.Height(64), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
		hero.Draw(func(p *ui.Painter, r ui.Rect) {
			if a.mode.Peek() == modeGIF {
				sz := float32(30)
				p.Icon(iconPlay, ui.Rect{X: r.X + (r.W-sz)/2, Y: r.Y + (r.H-sz)/2, W: sz, H: sz}, colorText)
				return
			}
			e := a.preview.Peek()
			l := p.ShapeText(e.Char, emojiHeroText, 0)
			p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, colorText)
		})
		ui.Effect(func() {
			a.mode.Get()
			a.preview.Get()
			hero.Repaint()
		})
		ui.Text(func() string {
			if a.mode.Get() == modeGIF {
				if title := a.gifPreview.Get(); title != "" {
					return title
				}
				return "GIF"
			}
			return a.preview.Get().Name
		}).Style(
			s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colorText), s.SingleLine(true), s.Grow(1),
		)
		ui.Show(func() bool { return a.copied.Get() != "" }, func() {
			ui.Text(func() string { return a.copied.Get() }).Style(
				s.FontSize(16), s.FontWeight(s.Medium), s.TextColor(colorCopied), s.NoShrink(true),
			)
		})
	})
}

func (a *app) buildMenu(m *ui.Menu) {
	if a.mode.Peek() == modeGIF {
		sel := a.gifSelected.Peek()
		m.Item("Copy GIF Image").Disabled(sel.CopyURL == "").OnClick(func() { a.copyGIF(sel) })
		m.Separator()
		m.Item("Quit").OnClick(func() { mygo.App.Quit() })
		return
	}
	sel := a.selected.Peek()
	hasRecent := len(a.recent.Peek()) > 0
	m.Item("Copy Emoji").OnClick(func() { a.copyText(sel.Char, "Copied") })
	m.Item("Copy Name").OnClick(func() { a.copyText(sel.Name, "Copied name") })
	m.Separator()
	m.Item("Clear Recently Used").Disabled(!hasRecent).OnClick(func() {
		a.recent.Set(nil)
		if a.category.Peek() == 0 && a.query.Peek() == "" && a.scroll.Bounds().W > 0 {
			a.scroll.ScrollTo(0, s.Start)
		}
	})
	m.Separator()
	m.Item("Quit").OnClick(func() { mygo.App.Quit() })
}

func (a *app) setCategory(index int) {
	if a.query.Peek() != "" {
		a.query.Set("")
	}
	a.category.Set(index)
	a.clearHover()
	a.resetScroll()
}

func (a *app) clearHover() {
	a.hoveredID.Set("")
	if a.fakeHover.Peek() != "" {
		a.fakeHover.Set("")
	}
	a.preview.Set(a.selected.Peek())
	a.gifHovered.Set("")
	a.gifPreview.Set(a.gifSelected.Peek().Title)
}

func (a *app) resetScroll() {
	if a.scroll != nil && a.scroll.Bounds().W > 0 {
		a.scroll.ScrollTo(0, s.Start)
	}
	if a.gifScroll != nil && a.gifScroll.Bounds().W > 0 {
		a.gifScroll.ScrollTo(0, s.Start)
	}
}

func (a *app) hoverTile(e emoji, hover *ui.Signal[bool], in bool) {
	if in {
		if a.fakeHover.Peek() != "" {
			a.fakeHover.Set("")
		}
		hover.Set(true)
		a.hoveredID.Set(e.ID)
		a.preview.Set(e)
		return
	}
	hover.Set(false)
	if a.hoveredID.Peek() == e.ID {
		a.hoveredID.Set("")
		a.preview.Set(a.selected.Peek())
	}
}

func (a *app) selectEmoji(e emoji) {
	a.fakeHover.Set("")
	a.hoveredID.Set("")
	a.selected.Set(e)
	a.preview.Set(e)
	a.copyText(e.Char, "Copied")
	cur := a.recent.Peek()
	next := make([]emoji, 0, 10)
	next = append(next, e)
	for _, x := range cur {
		if x.ID != e.ID && len(next) < 10 {
			next = append(next, x)
		}
	}
	a.recent.Set(next)
}

func (a *app) copyText(text, notice string) {
	if a.c != nil {
		a.c.WriteClipboard(text)
	}
	a.flashNotice(notice)
}

func (a *app) flashNotice(notice string) {
	a.copiedSeq++
	seq := a.copiedSeq
	a.copied.Set(notice)
	if a.c != nil {
		a.c.After(1500*time.Millisecond, func() {
			if a.copiedSeq == seq {
				a.copied.Set("")
			}
		})
	}
}

// searchEmojis returns the emoji whose name or keywords match every word
// of the query, in category order.
func searchEmojis(query string) []emoji {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return nil
	}
	var out []emoji
	for _, e := range allEmojis {
		hay := strings.ToLower(e.Name) + " " + e.Keywords
		ok := true
		for _, term := range terms {
			if !strings.Contains(hay, term) && !strings.Contains(e.Char, term) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, e)
		}
	}
	return out
}
