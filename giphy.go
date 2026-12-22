package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	stdgif "image/gif"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	defaultGiphyAPIKey = "Gc7131jiJuvI7IdN0HZ1D7nh0ow5BU6g"

	gifPageSize         = 24
	maxGIFDownload      = 25 << 20
	maxCachedGIFBytes   = 32 << 20
	maxCachedGIFEntries = 64
	gifMIME             = transfer.Format("image/gif")
)

var (
	giphyBaseURL    = "https://api.giphy.com/v1/"
	giphyHTTPClient = &http.Client{Timeout: 20 * time.Second}
)

type gifResult struct {
	ID         string
	Title      string
	PreviewURL string
	CopyURL    string
	Width      int
	Height     int
}

type gifPage struct {
	Items      []gifResult
	NextOffset int
	HasMore    bool
}

type giphyImage struct {
	URL    string `json:"url"`
	Width  string `json:"width"`
	Height string `json:"height"`
}

type giphyEnvelope struct {
	Data []struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Images struct {
			FixedWidth  giphyImage `json:"fixed_width"`
			FixedHeight giphyImage `json:"fixed_height"`
			Downsized   giphyImage `json:"downsized"`
			Original    giphyImage `json:"original"`
		} `json:"images"`
	} `json:"data"`
	Pagination struct {
		TotalCount int `json:"total_count"`
		Count      int `json:"count"`
		Offset     int `json:"offset"`
	} `json:"pagination"`
}

func giphyAPIKey() string {
	if key := strings.TrimSpace(os.Getenv("GIPHY_API_KEY")); key != "" {
		return key
	}
	return defaultGiphyAPIKey
}

func fetchGIFPage(ctx context.Context, query string, offset int) (gifPage, error) {
	endpoint := "gifs/trending"
	params := url.Values{}
	params.Set("api_key", giphyAPIKey())
	params.Set("limit", strconv.Itoa(gifPageSize))
	params.Set("offset", strconv.Itoa(offset))
	params.Set("rating", "pg")
	if q := strings.TrimSpace(query); q != "" {
		endpoint = "gifs/search"
		params.Set("q", q)
		params.Set("lang", "en")
	}
	u := strings.TrimRight(giphyBaseURL, "/") + "/" + endpoint + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return gifPage{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := giphyHTTPClient.Do(req)
	if err != nil {
		return gifPage{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return gifPage{}, fmt.Errorf("GIPHY request failed: %s", resp.Status)
	}
	var env giphyEnvelope
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&env); err != nil {
		return gifPage{}, fmt.Errorf("GIPHY response: %w", err)
	}
	items := make([]gifResult, 0, len(env.Data))
	for _, d := range env.Data {
		preview := firstImage(d.Images.FixedWidth, d.Images.FixedHeight, d.Images.Downsized, d.Images.Original)
		if preview.URL == "" {
			continue
		}
		id := strings.TrimSpace(d.ID)
		if id == "" {
			id = preview.URL
		}
		title := strings.TrimSpace(d.Title)
		if title == "" {
			title = "GIF " + id
		}
		items = append(items, gifResult{
			ID:         id,
			Title:      title,
			PreviewURL: preview.URL,
			CopyURL:    firstImage(d.Images.Downsized, d.Images.FixedWidth, d.Images.FixedHeight, d.Images.Original, preview).URL,
			Width:      parseGIFDim(preview.Width),
			Height:     parseGIFDim(preview.Height),
		})
	}
	count := env.Pagination.Count
	if count == 0 {
		count = len(env.Data)
	}
	next := offset + count
	return gifPage{
		Items:      items,
		NextOffset: next,
		HasMore:    count > 0 && next < env.Pagination.TotalCount,
	}, nil
}

func firstImage(images ...giphyImage) giphyImage {
	for _, img := range images {
		if u := strings.TrimSpace(img.URL); u != "" {
			img.URL = u
			return img
		}
	}
	return giphyImage{}
}

func parseGIFDim(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// gifBytesCache keeps recently downloaded thumbnails in memory so scrolling
// rows back into view does not download them again.
var gifBytesCache = struct {
	sync.Mutex
	entries map[string][]byte
	order   []string
	size    int
}{entries: map[string][]byte{}}

func resetGIFCache() {
	gifBytesCache.Lock()
	defer gifBytesCache.Unlock()
	gifBytesCache.entries = map[string][]byte{}
	gifBytesCache.order = nil
	gifBytesCache.size = 0
}

func cachedGIF(u string) []byte {
	gifBytesCache.Lock()
	defer gifBytesCache.Unlock()
	return gifBytesCache.entries[u]
}

func cacheGIF(u string, data []byte) {
	if len(data) > maxCachedGIFBytes {
		return
	}
	gifBytesCache.Lock()
	defer gifBytesCache.Unlock()
	if _, ok := gifBytesCache.entries[u]; ok {
		return
	}
	gifBytesCache.entries[u] = data
	gifBytesCache.order = append(gifBytesCache.order, u)
	gifBytesCache.size += len(data)
	for gifBytesCache.size > maxCachedGIFBytes || len(gifBytesCache.order) > maxCachedGIFEntries {
		oldest := gifBytesCache.order[0]
		gifBytesCache.order = gifBytesCache.order[1:]
		gifBytesCache.size -= len(gifBytesCache.entries[oldest])
		delete(gifBytesCache.entries, oldest)
	}
}

func downloadGIF(ctx context.Context, u string) ([]byte, error) {
	if strings.TrimSpace(u) == "" {
		return nil, fmt.Errorf("GIPHY: empty GIF URL")
	}
	if data := cachedGIF(u); data != nil {
		return data, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := giphyHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GIF download failed: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGIFDownload+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxGIFDownload {
		return nil, fmt.Errorf("GIF is larger than %d MiB", maxGIFDownload>>20)
	}
	cacheGIF(u, data)
	return data, nil
}

func fetchGIFDecoder(ctx context.Context, u string) (ui.VideoDecoder, error) {
	data, err := downloadGIF(ctx, u)
	if err != nil {
		return nil, err
	}
	return ui.NewGIFDecoder(data)
}

func fetchGIFClipboard(ctx context.Context, u string) (transfer.Data, error) {
	data, err := downloadGIF(ctx, u)
	if err != nil {
		return transfer.Data{}, err
	}
	reps := []transfer.Representation{transfer.Bytes(gifMIME, data)}
	if img, err := stdgif.Decode(bytes.NewReader(data)); err == nil {
		var pngData bytes.Buffer
		if png.Encode(&pngData, img) == nil {
			reps = append(reps, transfer.Bytes(transfer.PNG, pngData.Bytes()))
		}
	}
	return transfer.New(transfer.NewItem(reps...)), nil
}
