# Emoji Picker

A native desktop emoji and GIF picker written in Go with [MyGo](https://github.com/egoist/mygo). It opens as a compact 800×640 dark window: search or browse emojis and click one to copy it, or switch to the GIF tab to browse trending GIFs and search through GIPHY.

![Emoji Picker screenshot](screenshot.png)

## Features

### Emoji tab

- Search **1,727 emojis** (Unicode Emoji 17.0) by name, keywords, or the emoji character itself. All words in the query must match.
- Browse **Recently Used** and eight categories: Smileys & People, Animals & Nature, Food & Drink, Activities, Travel & Places, Objects, Symbols, and Flags.
- Hover a tile to preview it in the footer; click it to copy the emoji to the clipboard and move it to the front of Recently Used (last 10 kept, duplicates removed).
- Virtualized grid: only visible rows are mounted, so switching categories stays fast.
- Clear button and `Esc` clear the current search.
- **Menu:** Copy Emoji, Copy Name, Clear Recently Used, and Quit.

### GIF tab

- Shows **trending GIFs** from GIPHY.
- Animated thumbnails in a 4-column masonry grid that keeps each GIF's aspect ratio, loaded 24 per page as you scroll near the end.
- Click a GIF to copy it to the clipboard as an image.
- Loading, empty, error, and retry states; failed “load more” requests can be retried without losing the already loaded GIFs.
- Bounded in-memory cache (64 GIFs / 32 MiB) so scrolling back does not re-download thumbnails.
- **Menu:** Copy GIF Image for the selected GIF, and Quit.

### Window and UI

- 800×640 frameless, transparent window with rounded corners and a dark theme.
- Drawn natively by MyGo's `ui` package with Go signals and no webview or cgo.
- Inline SVG icons for search, menu, and category tabs; embedded app icon.

## Requirements

- **Go 1.27.5 or newer** (see `go.mod`).
- A desktop session with graphics support. MyGo renders natively on macOS, Linux, and Windows.
- On Linux, **Noto Sans** and **Noto Color Emoji** are used for UI text and emoji glyphs.
- Network access for the GIF tab.

## Getting started

MyGo is vendored in [`repos/mygo`](repos/mygo) and wired in through a `replace` directive in `go.mod`, so there is nothing extra to install beyond Go.

```sh
git clone git@github.com:blckfalcon/emoji-picker.git
cd emoji-picker
go run .
```

Build a binary and run the test suite:

```sh
go build -o emoji-picker .
go test ./...
```

### GIPHY API key

A default GIPHY API key is built in, so the GIF tab works out of the box. To use your own key, set `GIPHY_API_KEY`; whitespace is trimmed and an empty value falls back to the default:

```sh
GIPHY_API_KEY=your_key_here go run .
```

GIF requests use the `pg` rating and English (`en`) search results.

## Using the app

1. Start typing in the focused search field to filter emojis.
2. Use the icon tabs to switch categories, or press `Esc` / click the clear button to clear the search.
3. Click a tile to copy it. The footer shows the current hover preview, and briefly confirms copies and copy failures.
4. Switch to **GIF** in the mode row to load trending GIFs or search for one. Click a GIF to copy its image.
5. Open the top-right **menu** to copy the selected emoji's name or the selected GIF image, clear Recently Used, or quit.

State is in memory only: the app starts with a default set of 10 recent emojis and resets on each launch.
