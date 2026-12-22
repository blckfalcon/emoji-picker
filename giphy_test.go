package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/transfer"
)

func TestGiphyKeyOverride(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "  own-key  ")
	if got := giphyAPIKey(); got != "own-key" {
		t.Errorf("key override = %q", got)
	}
	t.Setenv("GIPHY_API_KEY", "")
	if got := giphyAPIKey(); got != defaultGiphyAPIKey {
		t.Errorf("default key = %q", got)
	}
}

func TestFetchGIFPageParsesSearch(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "test-key")
	var gotQuery map[string]string
	srv := useFakeGiphy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/gifs/search" {
			t.Errorf("path = %q", r.URL.Path)
		}
		gotQuery = map[string]string{
			"api_key": r.URL.Query().Get("api_key"),
			"q":       r.URL.Query().Get("q"),
			"limit":   r.URL.Query().Get("limit"),
			"offset":  r.URL.Query().Get("offset"),
			"rating":  r.URL.Query().Get("rating"),
			"lang":    r.URL.Query().Get("lang"),
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{
					"id": "one", "title": "Cat",
					"images": map[string]any{
						"fixed_width": map[string]string{"url": "https://x/preview1.gif", "width": "200", "height": "150"},
						"downsized":   map[string]string{"url": "https://x/copy1.gif"},
						"original":    map[string]string{"url": "https://x/orig1.gif"},
					},
				},
				{
					"id": "two", "title": "",
					"images": map[string]any{
						"fixed_height": map[string]string{"url": "https://x/preview2.gif"},
						"original":     map[string]string{"url": "https://x/orig2.gif"},
					},
				},
				{"id": "bad", "title": "No images", "images": map[string]any{}},
			},
			"pagination": map[string]int{"total_count": 10, "count": 3, "offset": 3},
		})
	}))
	_ = srv

	page, err := fetchGIFPage(context.Background(), " cats ", 3)
	if err != nil {
		t.Fatal(err)
	}
	wantQuery := map[string]string{
		"api_key": "test-key", "q": "cats", "limit": "24", "offset": "3", "rating": "pg", "lang": "en",
	}
	for k, want := range wantQuery {
		if got := gotQuery[k]; got != want {
			t.Errorf("query %s = %q, want %q", k, got, want)
		}
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %+v", page.Items)
	}
	if page.Items[0] != (gifResult{ID: "one", Title: "Cat", PreviewURL: "https://x/preview1.gif", CopyURL: "https://x/copy1.gif", Width: 200, Height: 150}) {
		t.Errorf("item 0 = %+v", page.Items[0])
	}
	if page.Items[1] != (gifResult{ID: "two", Title: "GIF two", PreviewURL: "https://x/preview2.gif", CopyURL: "https://x/preview2.gif"}) {
		t.Errorf("item 1 = %+v", page.Items[1])
	}
	if page.NextOffset != 6 || !page.HasMore {
		t.Errorf("paging = next %d hasMore %v", page.NextOffset, page.HasMore)
	}
}

func TestFetchGIFPageTrendingAndErrors(t *testing.T) {
	t.Setenv("GIPHY_API_KEY", "")
	var gotPath, gotQ string
	srv := useFakeGiphy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQ = r.URL.Path, r.URL.Query().Get("q")
		_, _ = w.Write([]byte(`{"data":[],"pagination":{"total_count":0,"count":0,"offset":0}}`))
	}))
	_ = srv
	page, err := fetchGIFPage(context.Background(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/gifs/trending" || gotQ != "" {
		t.Errorf("trending request = %s q=%q", gotPath, gotQ)
	}
	if len(page.Items) != 0 || page.HasMore {
		t.Errorf("empty page = %+v", page)
	}

	useFakeGiphy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	if _, err := fetchGIFPage(context.Background(), "cats", 0); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("error = %v", err)
	}
}

func TestFetchGIFClipboardAndCache(t *testing.T) {
	gifData := tinyGIF(t)
	var hits atomic.Int32
	useFakeGiphy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gif/test.gif" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		_, _ = w.Write(gifData)
	}))

	// The fake base URL is for the API; media URLs are absolute.
	base := giphyBaseURL
	mediaURL := strings.TrimSuffix(base, "/v1/") + "/gif/test.gif"
	for range 2 {
		data, err := fetchGIFClipboard(context.Background(), mediaURL)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := data.Read(gifMIME); err != nil || !bytes.Equal(got, gifData) {
			t.Errorf("gif clipboard = %v, %v", got, err)
		}
		if pngBytes, err := data.Read(transfer.PNG); err != nil || len(pngBytes) == 0 {
			t.Errorf("png clipboard = %v, %v", pngBytes, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("downloaded %d times, want 1 (cached)", hits.Load())
	}
	if _, err := fetchGIFClipboard(context.Background(), mediaURL+".missing"); err == nil {
		t.Error("missing GIF downloaded without error")
	}
	if _, err := downloadGIF(context.Background(), ""); err == nil {
		t.Error("empty URL downloaded without error")
	}
}
