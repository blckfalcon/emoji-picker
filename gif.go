package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	gifCols        = 4
	gifCellW       = 182
	gifCellH       = 130
	gifGap         = 8
	gifPad         = 24
	gifBandH       = 400 // row height used to virtualize the masonry columns
	gifSearchPause = 250 * time.Millisecond
)

func (a *app) modeButton(mode int, label string) {
	hover := ui.NewSignal(false)
	el := ui.Box().Style(
		s.Grow(1), s.Height(modeRowH-8), s.Radius(9),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if a.mode.Get() == mode {
				return colorTabBg
			}
			if hover.Get() {
				return colorTabHover
			}
			return s.Transparent
		}),
	).Role(ui.RoleButton).Label(label).
		AccessSelected(func() bool { return a.mode.Get() == mode }).
		OnClick(func() { a.setMode(mode) }).
		OnHover(func(in bool) { hover.Set(in) }).
		FocusRing(false).Children(func() {
		ui.Text(label).Style(
			s.FontSize(16), s.FontWeight(s.Semibold),
			s.TextColor(func() s.Color {
				if a.mode.Get() == mode {
					return colorText
				}
				return colorLabel
			}),
		)
	})
	ui.Effect(func() {
		a.mode.Get()
		el.Repaint()
	})
}

func (a *app) setMode(mode int) {
	if a.mode.Peek() == mode {
		return
	}
	a.stopGIFDebounce()
	a.mode.Set(mode)
	if a.query.Peek() != "" {
		a.query.Set("")
	}
	a.clearHover()
	a.copied.Set("")
	a.resetScroll()
	if mode == modeGIF {
		a.ensureGIFs()
	}
}

func (a *app) stopGIFDebounce() {
	if a.gifDebounce != nil {
		a.gifDebounce()
		a.gifDebounce = nil
	}
}

func (a *app) cancelGIF() {
	if a.gifCancel != nil {
		a.gifCancel()
		a.gifCancel = nil
	}
}

func (a *app) ensureGIFs() {
	a.stopGIFDebounce()
	term := strings.TrimSpace(a.query.Peek())
	st := a.gifState.Peek()
	if st.term == term && st.phase != gifPhaseIdle && st.phase != gifPhaseError {
		return
	}
	a.dispatchGIF(gifEvent{kind: gifEventStart, term: term})
}

// dispatchGIF feeds one event to the GIF state machine and runs any fetch it
// asks for.
func (a *app) dispatchGIF(ev gifEvent) {
	next, cmds := stepGIF(a.gifState.Peek(), ev)
	a.gifState.Set(next)
	for _, cmd := range cmds {
		a.runGIFCmd(cmd)
	}
}

func (a *app) runGIFCmd(cmd gifCmd) {
	a.stopGIFDebounce()
	a.cancelGIF()
	ctx, cancel := context.WithCancel(context.Background())
	a.gifCancel = cancel
	go func() {
		page, err := fetchGIFPage(ctx, cmd.term, cmd.offset)
		cancel()
		if errors.Is(err, context.Canceled) {
			return
		}
		a.post(func() {
			a.dispatchGIF(gifEvent{kind: gifEventDone, reqID: cmd.reqID, page: page, err: err})
		})
	}()
}

func (a *app) loadMoreGIFs() {
	if a.mode.Peek() != modeGIF {
		return
	}
	a.dispatchGIF(gifEvent{kind: gifEventLoadMore})
}

func (a *app) retryGIFs() {
	a.dispatchGIF(gifEvent{kind: gifEventRetry})
}

func (a *app) post(fn func()) {
	if a.c != nil {
		a.c.Post(fn)
	}
}

func (a *app) gifContent() {
	list := ui.List(func() []gifRow { return a.gifRows() },
		func(r gifRow) string { return r.Key },
		func(r gifRow, _ ui.ListRow) { a.gifRow(r) },
	).EstimatedRowHeight(gifBandH).Overscan(3).NearEnd(3).
		EndReached(func(int) { a.loadMoreGIFs() }).
		Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Height(0),
			s.Background(colorContent),
		)
	list.Scrollbars(true).KeepScrollbars(true).ScrollbarStyle(ui.ScrollbarStyle{
		Thumb: colorLabel, Hover: colorText, Active: colorText,
	})
	a.gifScroll = list
}

type gifRowKind uint8

const (
	gifRowHeader gifRowKind = iota
	gifRowMasonry
	gifRowState
	gifRowNotice
	gifRowSpacer
)

// gifPlacement is one GIF tile in the masonry layout, relative to the top of
// its virtualized band row.
type gifPlacement struct {
	GIF gifResult
	X   float32
	Y   float32
	H   float32
}

type gifRow struct {
	Key    string
	Kind   gifRowKind
	Title  string
	Detail string
	Tiles  []gifPlacement
	Height float32
	TopGap float32
	Retry  bool
}

func gifTileHeight(g gifResult) float32 {
	if g.Width > 0 && g.Height > 0 {
		ratio := float32(g.Height) / float32(g.Width)
		if ratio >= 0.2 && ratio <= 5 {
			return gifCellW * ratio
		}
	}
	return gifCellH
}

// layoutGIFs places GIFs into fixed-width columns, each in the shortest
// column, so every tile keeps its aspect ratio without leaving holes.
func layoutGIFs(items []gifResult) ([]gifPlacement, float32) {
	colBottom := [gifCols]float32{}
	out := make([]gifPlacement, 0, len(items))
	var total float32
	for _, g := range items {
		col := 0
		for c := 1; c < gifCols; c++ {
			if colBottom[c] < colBottom[col] {
				col = c
			}
		}
		h := gifTileHeight(g)
		y := colBottom[col]
		if y > 0 {
			y += gifGap
		}
		out = append(out, gifPlacement{
			GIF: g,
			X:   gifPad + float32(col)*(gifCellW+gifGap),
			Y:   y,
			H:   h,
		})
		colBottom[col] = y + h
		if colBottom[col] > total {
			total = colBottom[col]
		}
	}
	return out, total
}

func (a *app) gifRows() []gifRow {
	st := a.gifState.Get()
	if st.phase == gifPhaseLoading {
		return []gifRow{{Key: "gif/loading/" + st.term, Kind: gifRowState, Title: "Loading GIFs…"}}
	}
	if st.phase == gifPhaseError {
		return []gifRow{{Key: "gif/error/" + st.term, Kind: gifRowState, Title: "Couldn't load GIFs", Detail: st.errMsg, Retry: true}}
	}
	if st.phase != gifPhaseReady && st.phase != gifPhaseLoadingMore {
		title, detail := "No GIFs found", "Try another search"
		if st.term == "" {
			title, detail = "No trending GIFs", "Try again later"
		}
		return []gifRow{{Key: "gif/empty/" + st.term, Kind: gifRowState, Title: title, Detail: detail}}
	}

	header := "Trending"
	if st.term != "" {
		header = "Search Results"
	}
	rows := []gifRow{{Key: "gif/" + st.term + "/h", Kind: gifRowHeader, Title: header, TopGap: 16}}
	placements, totalH := layoutGIFs(st.items)
	if totalH > 0 {
		count := int((totalH-1)/gifBandH) + 1
		bands := make([][]gifPlacement, count)
		for _, p := range placements {
			bi := min(int(p.Y/gifBandH), count-1)
			p.Y -= float32(bi) * gifBandH
			bands[bi] = append(bands[bi], p)
		}
		for bi, tiles := range bands {
			h := float32(gifBandH)
			if bi == count-1 {
				h = totalH - float32(count-1)*gifBandH
			}
			rows = append(rows, gifRow{
				Key:    fmt.Sprintf("gif/%s/b%d", st.term, bi),
				Kind:   gifRowMasonry,
				Tiles:  tiles,
				Height: h,
			})
		}
	}
	if st.phase == gifPhaseLoadingMore {
		rows = append(rows, gifRow{Key: "gif/more/" + st.term, Kind: gifRowNotice, Title: "Loading more GIFs…"})
	} else if st.errMsg != "" {
		rows = append(rows, gifRow{Key: "gif/moreErr/" + st.term, Kind: gifRowState, Title: "Couldn't load more GIFs", Detail: st.errMsg, Retry: true})
	}
	rows = append(rows, gifRow{Key: "gif/end/" + st.term, Kind: gifRowSpacer, TopGap: 16})
	return rows
}

func (a *app) gifRow(r gifRow) {
	switch r.Kind {
	case gifRowHeader:
		ui.Column().Children(func() {
			if r.TopGap > 0 {
				ui.Box().Style(s.Height(r.TopGap))
			}
			ui.Box().Style(s.Height(26), s.Justify(s.Center), s.PaddingLeft(24)).Children(func() {
				ui.Text(r.Title).Style(s.FontSize(18), s.TextColor(colorLabel), s.SingleLine(true))
			})
			ui.Box().Style(s.Height(12))
		})
	case gifRowMasonry:
		ui.Box().Style(s.Width(s.Fill), s.Height(r.Height)).Children(func() {
			for _, p := range r.Tiles {
				a.gifTile(p)
			}
		})
	case gifRowState:
		ui.Column().Style(
			s.Width(s.Fill), s.Height(200), s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
		).Children(func() {
			ui.Text(r.Title).Style(s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(colorText))
			if r.Detail != "" {
				ui.Text(r.Detail).Style(s.FontSize(15), s.TextColor(colorLabel), s.MaxWidth(680))
			}
			if r.Retry {
				ui.Button("Retry").OnClick(a.retryGIFs)
			}
		})
	case gifRowNotice:
		ui.Box().Style(s.Padding(14, 24)).Children(func() {
			ui.Text(r.Title).Style(s.FontSize(16), s.TextColor(colorLabel))
		})
	case gifRowSpacer:
		ui.Box().Style(s.Height(r.TopGap))
	}
}

func gifPlaceholder() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("GIF").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorLabel))
	})
}

func (a *app) gifTile(p gifPlacement) {
	g := p.GIF
	hover := ui.NewSignal(false)
	player := ui.NewSignal[*ui.VideoPlayer](nil)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(func() {
		cancel()
		if p := player.Peek(); p != nil {
			p.Close()
		}
	})
	if a.c != nil {
		c := a.c
		go func() {
			dec, err := fetchGIFDecoder(ctx, g.PreviewURL)
			if err != nil {
				return
			}
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				p, err := ui.NewVideoPlayer(dec)
				if err != nil {
					return
				}
				p.SetLoop(true)
				player.Set(p)
			})
		}()
	}
	el := ui.Box().Style(
		s.Position(s.Absolute), s.Left(p.X), s.Top(p.Y),
		s.Width(gifCellW), s.Height(p.H), s.Radius(10), s.Overflow(s.Clip),
		s.Background(colorTileHover), s.Cursor(s.CursorPointer),
		s.BorderWidth(2),
		s.BorderColor(func() s.Color {
			if a.gifSelected.Get().ID == g.ID {
				return colorFocus
			}
			if hover.Get() {
				return colorSearchLine
			}
			return s.Transparent
		}),
	).Role(ui.RoleButton).Label(g.Title).
		AccessSelected(func() bool { return a.gifSelected.Get().ID == g.ID }).
		OnClick(func() { a.selectGIF(g) }).
		OnHover(func(in bool) { a.hoverGIF(g, hover, in) }).
		FocusRing(false)
	el.Children(func() {
		ui.Show(func() bool { return player.Get() != nil }, func() {
			ui.Video(player.Peek()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		}, gifPlaceholder)
	})
}

func (a *app) hoverGIF(g gifResult, hover *ui.Signal[bool], in bool) {
	if in {
		hover.Set(true)
		a.gifHovered.Set(g.ID)
		a.gifPreview.Set(g.Title)
		return
	}
	hover.Set(false)
	if a.gifHovered.Peek() == g.ID {
		a.gifHovered.Set("")
		a.gifPreview.Set(a.gifSelected.Peek().Title)
	}
}

func (a *app) selectGIF(g gifResult) {
	a.gifSelected.Set(g)
	a.gifHovered.Set("")
	a.gifPreview.Set(g.Title)
	a.copyGIF(g)
}

func (a *app) copyGIF(g gifResult) {
	url := g.CopyURL
	if url == "" {
		a.flashNotice("Copy failed")
		return
	}
	c := a.c
	if c == nil {
		return
	}
	a.copiedSeq++
	seq := a.copiedSeq
	a.copied.Set("Copying…")
	go func() {
		data, err := fetchGIFClipboard(context.Background(), url)
		c.Post(func() {
			if seq != a.copiedSeq {
				return
			}
			if err != nil {
				a.flashNotice("Copy failed")
				return
			}
			c.Clipboard().SetData(data)
			a.flashNotice("Copied")
		})
	}()
}
