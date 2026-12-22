package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func tinyGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{
		color.Transparent, color.Black, color.White,
	})
	img.SetColorIndex(0, 0, 1)
	img.SetColorIndex(1, 1, 2)
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type fakeGif struct {
	ID     string
	Title  string
	Width  int
	Height int
}

func writeGifJSON(w http.ResponseWriter, items []fakeGif, preview string, total, offset int) {
	data := make([]map[string]any, 0, len(items))
	for _, it := range items {
		images := map[string]string{"url": preview}
		if it.Width > 0 && it.Height > 0 {
			images["width"] = strconv.Itoa(it.Width)
			images["height"] = strconv.Itoa(it.Height)
		}
		data = append(data, map[string]any{
			"id":    it.ID,
			"title": it.Title,
			"images": map[string]any{
				"fixed_width": images,
				"downsized":   images,
				"original":    images,
			},
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data":       data,
		"pagination": map[string]int{"total_count": total, "count": len(items), "offset": offset},
	})
}

func useFakeGiphy(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	oldBase, oldClient := giphyBaseURL, giphyHTTPClient
	giphyBaseURL = srv.URL + "/v1/"
	giphyHTTPClient = srv.Client()
	resetGIFCache()
	t.Cleanup(func() {
		giphyBaseURL, giphyHTTPClient = oldBase, oldClient
		resetGIFCache()
		srv.Close()
	})
	return srv
}

func waitForTester(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts: %v", what, tt.Texts())
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
}

type recordedGiphyRequest struct {
	Path  string
	Query url.Values
}

func TestGIFTabTrendingSearchAndModeIsolation(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	gifData := tinyGIF(t)
	var mu sync.Mutex
	var reqs []recordedGiphyRequest

	var srv *httptest.Server
	mux := http.NewServeMux()
	handleAPI := func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqs = append(reqs, recordedGiphyRequest{Path: r.URL.Path, Query: r.URL.Query()})
		mu.Unlock()
		preview := srv.URL + "/gif/tiny.gif"
		switch r.URL.Query().Get("q") {
		case "":
			writeGifJSON(w, []fakeGif{{ID: "t1", Title: "Trending One"}, {ID: "t2", Title: "Trending Two"}}, preview, 2, 0)
		case "cats":
			writeGifJSON(w, []fakeGif{{ID: "c1", Title: "Cat GIF"}}, preview, 1, 0)
		default:
			writeGifJSON(w, nil, preview, 0, 0)
		}
	}
	mux.HandleFunc("/v1/gifs/trending", handleAPI)
	mux.HandleFunc("/v1/gifs/search", handleAPI)
	mux.HandleFunc("/gif/tiny.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(gifData) })
	srv = useFakeGiphy(t, mux)

	a, tt := newTestApp(t)
	if _, ok := tt.Find("Emoji"); !ok {
		t.Error("missing Emoji tab")
	}
	if _, ok := tt.Find("GIF"); !ok {
		t.Error("missing GIF tab")
	}
	if _, ok := tt.Find("Animals & Nature"); !ok {
		t.Error("emoji categories missing on Emoji tab")
	}

	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "trending GIFs", func() bool {
		return len(a.gifState.Peek().items) == 2 && tt.HasText("Trending One")
	})
	if _, ok := tt.Find("Animals & Nature"); ok {
		t.Error("emoji categories shown on GIF tab")
	}
	if tt.HasText("Rolling on the floor laughing") {
		t.Error("emoji tiles shown on GIF tab")
	}
	if !tt.HasText("Trending") {
		t.Errorf("missing Trending heading; texts: %v", tt.Texts())
	}

	if err := tt.Focus("Search GIFs"); err != nil {
		t.Fatal(err)
	}
	tt.Type("cats")
	tt.Advance(gifSearchPause + 50*time.Millisecond)
	waitForTester(t, tt, "cat GIF search", func() bool {
		return len(a.gifState.Peek().items) == 1 && tt.HasText("Cat GIF")
	})
	if tt.HasText("Trending One") {
		t.Error("old trending tiles still shown after search")
	}
	if !tt.HasText("Search Results") {
		t.Errorf("missing Search Results heading; texts: %v", tt.Texts())
	}

	mu.Lock()
	gotReqs := append([]recordedGiphyRequest(nil), reqs...)
	mu.Unlock()
	if len(gotReqs) < 2 {
		t.Fatalf("requests = %+v", gotReqs)
	}
	trending := gotReqs[0]
	if trending.Path != "/v1/gifs/trending" || trending.Query.Get("api_key") != defaultGiphyAPIKey || trending.Query.Get("q") != "" {
		t.Errorf("trending request = %+v", trending)
	}
	if trending.Query.Get("limit") != "24" || trending.Query.Get("offset") != "0" {
		t.Errorf("trending paging = %v", trending.Query)
	}
	search := gotReqs[1]
	if search.Path != "/v1/gifs/search" || search.Query.Get("q") != "cats" ||
		search.Query.Get("api_key") != defaultGiphyAPIKey || search.Query.Get("limit") != "24" ||
		search.Query.Get("offset") != "0" || search.Query.Get("rating") != "pg" || search.Query.Get("lang") != "en" {
		t.Errorf("search request = %+v", search)
	}

	// Escape clears the query and returns to trending after the pause.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(gifSearchPause + 50*time.Millisecond)
	waitForTester(t, tt, "trending restored", func() bool {
		return len(a.gifState.Peek().items) == 2 && tt.HasText("Trending One")
	})

	// Empty results show the empty state.
	tt.Type("zzzz")
	tt.Advance(gifSearchPause + 50*time.Millisecond)
	waitForTester(t, tt, "empty GIF state", func() bool { return tt.HasText("No GIFs found") })

	if err := tt.Click("Emoji"); err != nil {
		t.Fatal(err)
	}
	if a.mode.Peek() != modeEmoji || a.query.Peek() != "" {
		t.Errorf("mode=%d query=%q after switching to Emoji", a.mode.Peek(), a.query.Peek())
	}
	if _, ok := tt.Find("Animals & Nature"); !ok {
		t.Error("emoji categories not restored on Emoji tab")
	}
	if tt.HasText("Trending One") || tt.HasText("Cat GIF") {
		t.Error("GIF content still shown on Emoji tab")
	}
}

func TestGIFClickCopiesImage(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	gifData := tinyGIF(t)
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/gifs/trending", func(w http.ResponseWriter, r *http.Request) {
		writeGifJSON(w, []fakeGif{{ID: "party", Title: "Party Cat"}}, srv.URL+"/gif/party.gif", 1, 0)
	})
	mux.HandleFunc("/gif/party.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(gifData) })
	srv = useFakeGiphy(t, mux)

	a, tt := newTestApp(t)
	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "trending GIF", func() bool { return len(a.gifState.Peek().items) == 1 && tt.HasText("Party Cat") })
	if err := tt.Click("Party Cat"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "image copied", func() bool {
		return tt.HasText("Copied") && len(tt.ClipboardData().Formats()) > 0
	})
	if a.gifSelected.Peek().ID != "party" {
		t.Errorf("selected GIF = %+v", a.gifSelected.Peek())
	}
	data := tt.ClipboardData()
	gotGIF, err := data.Read(gifMIME)
	if err != nil {
		t.Fatalf("image/gif not on clipboard: %v; formats: %v", err, data.Formats())
	}
	if !bytes.Equal(gotGIF, gifData) {
		t.Error("copied GIF bytes differ")
	}
	gotPNG, err := data.Read(transfer.PNG)
	if err != nil {
		t.Fatalf("PNG fallback not on clipboard: %v", err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(gotPNG)); err != nil || cfg.Width != 2 || cfg.Height != 2 {
		t.Errorf("PNG fallback = %+v, %v", cfg, err)
	}
}

func TestGIFInfiniteScrollLoadsNextPage(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	gifData := tinyGIF(t)
	var mu sync.Mutex
	var offsets []string
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/gifs/trending", func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		mu.Lock()
		offsets = append(offsets, offset)
		mu.Unlock()
		var items []fakeGif
		if offset == "0" {
			for i := range 24 {
				items = append(items, fakeGif{ID: "a" + string(rune('a'+i)), Title: "First " + string(rune('A'+i))})
			}
		} else {
			for i := range 24 {
				items = append(items, fakeGif{ID: "b" + string(rune('a'+i)), Title: "Second " + string(rune('A'+i))})
			}
		}
		writeGifJSON(w, items, srv.URL+"/gif/tiny.gif", 48, map[string]int{"0": 0, "24": 24}[offset])
	})
	mux.HandleFunc("/gif/tiny.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(gifData) })
	srv = useFakeGiphy(t, mux)

	a, tt := newTestApp(t)
	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "first page", func() bool { return len(a.gifState.Peek().items) == 24 })
	tt.Scroll(ui.Point{X: 400, Y: 350}, 0, 1400)
	waitForTester(t, tt, "second page", func() bool { return len(a.gifState.Peek().items) == 48 })
	if a.gifState.Peek().items[47].Title != "Second X" {
		t.Errorf("last item = %+v", a.gifState.Peek().items[47])
	}
	mu.Lock()
	gotOffsets := append([]string(nil), offsets...)
	mu.Unlock()
	if len(gotOffsets) != 2 || gotOffsets[0] != "0" || gotOffsets[1] != "24" {
		t.Errorf("requested offsets = %v", gotOffsets)
	}
}

func TestGIFMasonryLayout(t *testing.T) {
	items := []gifResult{
		{ID: "tall", Width: 200, Height: 400},
		{ID: "wide", Width: 400, Height: 100},
		{ID: "square", Width: 200, Height: 200},
		{ID: "third", Width: 200, Height: 300},
		{ID: "next", Width: 200, Height: 200},
	}
	got, total := layoutGIFs(items)
	if len(got) != len(items) {
		t.Fatalf("placements = %d, want %d", len(got), len(items))
	}
	wantH := []float32{364, 45.5, 182, 273, 182}
	for i, p := range got {
		if p.H != wantH[i] {
			t.Errorf("item %d height = %v, want %v", i, p.H, wantH[i])
		}
	}
	for i := range 4 {
		wantX := float32(gifPad + i*(gifCellW+gifGap))
		if got[i].X != wantX || got[i].Y != 0 {
			t.Errorf("item %d at (%v,%v), want (%v,0)", i, got[i].X, got[i].Y, wantX)
		}
	}
	if got[4].X != got[1].X || got[4].Y != got[1].H+gifGap {
		t.Errorf("fifth tile at (%v,%v), want under shortest column at (%v,%v)", got[4].X, got[4].Y, got[1].X, got[1].H+gifGap)
	}
	if total != 364 {
		t.Errorf("content height = %v, want 364", total)
	}
	if h := gifTileHeight(gifResult{}); h != gifCellH {
		t.Errorf("missing dimensions height = %v, want %v", h, gifCellH)
	}
}

func TestGIFMasonryRendersAspectRatios(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	gifData := tinyGIF(t)
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/gifs/trending", func(w http.ResponseWriter, r *http.Request) {
		writeGifJSON(w, []fakeGif{
			{ID: "tall", Title: "Tall GIF", Width: 200, Height: 400},
			{ID: "wide", Title: "Wide GIF", Width: 400, Height: 100},
		}, srv.URL+"/gif/tiny.gif", 2, 0)
	})
	mux.HandleFunc("/gif/tiny.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(gifData) })
	srv = useFakeGiphy(t, mux)

	_, tt := newTestApp(t)
	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "masonry GIFs", func() bool {
		return tt.HasText("Tall GIF") && tt.HasText("Wide GIF")
	})
	tall, ok := tt.Find("Tall GIF")
	if !ok {
		t.Fatal("tall GIF not found")
	}
	wide, ok := tt.Find("Wide GIF")
	if !ok {
		t.Fatal("wide GIF not found")
	}
	if tall.W != gifCellW || wide.W != gifCellW {
		t.Errorf("tile widths = %v, %v, want %v", tall.W, wide.W, gifCellW)
	}
	if diff := tall.H - gifCellW*2; diff < -0.5 || diff > 0.5 {
		t.Errorf("tall tile height = %v, want %v", tall.H, gifCellW*2)
	}
	if diff := wide.H - gifCellW*0.25; diff < -0.5 || diff > 0.5 {
		t.Errorf("wide tile height = %v, want %v", wide.H, gifCellW*0.25)
	}
	if wide.X <= tall.X || wide.Y != tall.Y {
		t.Errorf("columns not side by side at the top: tall=%+v wide=%+v", tall, wide)
	}
}

func TestGIFMasonryTallTileSpansBands(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	gifData := tinyGIF(t)
	var srv *httptest.Server
	var items []fakeGif
	items = append(items, fakeGif{ID: "tall", Title: "Tall GIF", Width: 200, Height: 800})
	for i := range 7 {
		items = append(items, fakeGif{
			ID: "s" + string(rune('a'+i)), Title: "Short " + string(rune('A'+i)), Width: 200, Height: 200,
		})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/gifs/trending", func(w http.ResponseWriter, r *http.Request) {
		writeGifJSON(w, items, srv.URL+"/gif/tiny.gif", len(items), 0)
	})
	mux.HandleFunc("/gif/tiny.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(gifData) })
	srv = useFakeGiphy(t, mux)

	a, tt := newTestApp(t)
	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "tall GIF", func() bool { return tt.HasText("Tall GIF") })
	tt.Scroll(ui.Point{X: 400, Y: 350}, 0, 1400)
	tt.Frame()
	// The tall tile starts in the first band and extends into the next
	// band's row; its lower part must still take clicks.
	tt.ClickAt(ui.Point{X: 100, Y: 450})
	waitForTester(t, tt, "tall GIF clicked", func() bool { return a.gifSelected.Peek().ID == "tall" })
}

func TestGIFTileAnimates(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	pal := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}}
	red := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	green := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	for i := range green.Pix {
		green.Pix[i] = 1
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{red, green}, Delay: []int{20, 20}}); err != nil {
		t.Fatal(err)
	}
	animData := buf.Bytes()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/gifs/trending", func(w http.ResponseWriter, r *http.Request) {
		writeGifJSON(w, []fakeGif{{ID: "flip", Title: "Color Flip"}}, srv.URL+"/gif/anim.gif", 1, 0)
	})
	mux.HandleFunc("/gif/anim.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(animData) })
	srv = useFakeGiphy(t, mux)

	_, tt := newTestApp(t)
	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "animated GIF tile", func() bool {
		if !tt.HasText("Color Flip") {
			return false
		}
		c := tt.Image().RGBAAt(115, 255)
		return (c.R > 200 && c.G < 50) || (c.G > 200 && c.R < 50)
	})
	seenRed, seenGreen := false, false
	for range 8 {
		c := tt.Image().RGBAAt(115, 255)
		seenRed = seenRed || c.R > 200 && c.G < 50
		seenGreen = seenGreen || c.G > 200 && c.R < 50
		tt.Advance(100 * time.Millisecond)
	}
	if !seenRed || !seenGreen {
		t.Errorf("GIF did not animate: red=%v green=%v", seenRed, seenGreen)
	}
}

func TestGIFErrorRetry(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	gifData := tinyGIF(t)
	var mu sync.Mutex
	tries := 0
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/gifs/trending", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tries++
		n := tries
		mu.Unlock()
		if n == 1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		writeGifJSON(w, []fakeGif{{ID: "ok", Title: "Recovered GIF"}}, srv.URL+"/gif/tiny.gif", 1, 0)
	})
	mux.HandleFunc("/gif/tiny.gif", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(gifData) })
	srv = useFakeGiphy(t, mux)

	a, tt := newTestApp(t)
	if err := tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "GIF error", func() bool { return tt.HasText("Couldn't load GIFs") })
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	waitForTester(t, tt, "recovered GIF", func() bool {
		return len(a.gifState.Peek().items) == 1 && tt.HasText("Recovered GIF")
	})
}
