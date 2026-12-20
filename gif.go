package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	gifCols        = 4
	gifCellW       = 182
	gifCellH       = 130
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
	if a.gifTerm.Peek() == term && (a.gifLoaded || a.gifLoading.Peek()) {
		return
	}
	a.loadGIFs(term)
}

func (a *app) loadGIFs(term string) {
	a.stopGIFDebounce()
	a.cancelGIF()
	a.gifSeq++
	seq := a.gifSeq
	a.gifLoaded = false
	a.gifOffset = 0
	a.gifTerm.Set(term)
	a.gifItems.Set(nil)
	a.gifLoading.Set(true)
	a.gifLoadingMore.Set(false)
	a.gifHasMore.Set(false)
	a.gifError.Set("")
	ctx, cancel := context.WithCancel(context.Background())
	a.gifCancel = cancel
	go func() {
		page, err := fetchGIFPage(ctx, term, 0)
		cancel()
		a.post(func() {
			if seq != a.gifSeq {
				return
			}
			a.gifLoading.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				a.gifError.Set(err.Error())
				return
			}
			a.gifLoaded = true
			a.gifItems.Set(page.Items)
			a.gifOffset = page.NextOffset
			a.gifHasMore.Set(page.HasMore)
		})
	}()
}

func (a *app) loadMoreGIFs() {
	if a.mode.Peek() != modeGIF || !a.gifLoaded || a.gifLoading.Peek() || a.gifLoadingMore.Peek() || !a.gifHasMore.Peek() {
		return
	}
	term := a.gifTerm.Peek()
	offset := a.gifOffset
	seq := a.gifSeq
	a.gifLoadingMore.Set(true)
	a.gifError.Set("")
	ctx, cancel := context.WithCancel(context.Background())
	a.gifCancel = cancel
	go func() {
		page, err := fetchGIFPage(ctx, term, offset)
		cancel()
		a.post(func() {
			if seq != a.gifSeq {
				return
			}
			a.gifLoadingMore.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				a.gifError.Set(err.Error())
				return
			}
			a.gifItems.Set(append(slices.Clone(a.gifItems.Peek()), page.Items...))
			a.gifOffset = page.NextOffset
			a.gifHasMore.Set(page.HasMore)
		})
	}()
}

func (a *app) retryGIFs() {
	if len(a.gifItems.Peek()) == 0 {
		a.loadGIFs(a.gifTerm.Peek())
		return
	}
	a.loadMoreGIFs()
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
	).EstimatedRowHeight(gifCellH+gridGapY).NearEnd(3).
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
	gifRowTiles
	gifRowState
	gifRowNotice
	gifRowSpacer
)

type gifRow struct {
	Key      string
	Kind     gifRowKind
	Title    string
	Detail   string
	GIFs     []gifResult
	TopGap   float32
	GapAfter bool
	Retry    bool
}

func (a *app) gifRows() []gifRow {
	items := a.gifItems.Get()
	errMsg := a.gifError.Get()
	loading := a.gifLoading.Get()
	loadingMore := a.gifLoadingMore.Get()
	term := a.gifTerm.Get()

	if len(items) == 0 {
		switch {
		case loading:
			return []gifRow{{Key: "gif/loading/" + term, Kind: gifRowState, Title: "Loading GIFs…"}}
		case errMsg != "":
			return []gifRow{{Key: "gif/error/" + term, Kind: gifRowState, Title: "Couldn't load GIFs", Detail: errMsg, Retry: true}}
		default:
			title, detail := "No GIFs found", "Try another search"
			if term == "" {
				title, detail = "No trending GIFs", "Try again later"
			}
			return []gifRow{{Key: "gif/empty/" + term, Kind: gifRowState, Title: title, Detail: detail}}
		}
	}

	header := "Trending"
	if term != "" {
		header = "Search Results"
	}
	rows := []gifRow{{Key: "gif/" + term + "/h", Kind: gifRowHeader, Title: header, TopGap: 16}}
	for start := 0; start < len(items); start += gifCols {
		end := min(start+gifCols, len(items))
		rows = append(rows, gifRow{
			Key:      fmt.Sprintf("gif/%s/%d/%s", term, start, items[start].ID),
			Kind:     gifRowTiles,
			GIFs:     items[start:end],
			GapAfter: end < len(items),
		})
	}
	if loadingMore {
		rows = append(rows, gifRow{Key: "gif/more/" + term, Kind: gifRowNotice, Title: "Loading more GIFs…"})
	} else if errMsg != "" {
		rows = append(rows, gifRow{Key: "gif/moreErr/" + term, Kind: gifRowState, Title: "Couldn't load more GIFs", Detail: errMsg, Retry: true})
	}
	rows = append(rows, gifRow{Key: "gif/end/" + term, Kind: gifRowSpacer, TopGap: 16})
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
	case gifRowTiles:
		ui.Column().Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.PaddingLeft(24), s.GapX(gridGapX), s.Align(s.Start)).Children(func() {
				for _, g := range r.GIFs {
					a.gifTile(g)
				}
			})
			if r.GapAfter {
				ui.Box().Style(s.Height(gridGapY))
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

func (a *app) gifTile(g gifResult) {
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
		s.Width(gifCellW), s.Height(gifCellH), s.Radius(10), s.Overflow(s.Clip),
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
