package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func newTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.view, windowWidth, windowHeight)
	t.Cleanup(tt.Close)
	return a, tt
}

func TestInitialState(t *testing.T) {
	a, tt := newTestApp(t)
	if !tt.Focused("Search emoji") {
		t.Error("search field is not focused")
	}
	if got := a.selected.Peek().Name; got != "Grinning squinting face" {
		t.Errorf("selected = %q", got)
	}
	if got := a.preview.Peek().ID; got != "1f603" {
		t.Errorf("preview = %s, want 1f603", got)
	}
	if got := a.preview.Peek().Name; got != "Grinning face with big eyes" {
		t.Errorf("preview name = %q", got)
	}
	if len(a.recent.Peek()) != 10 || a.recent.Peek()[0].ID != "1f606" {
		t.Errorf("recent = %+v", a.recent.Peek())
	}
	for _, label := range tabLabels {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing tab %q", label)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestSearchAndEscape(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Type("heart")
	if got := a.query.Peek(); got != "heart" {
		t.Fatalf("query = %q", got)
	}
	if !tt.HasText("Search Results") {
		t.Errorf("missing Search Results; texts: %v", tt.Texts())
	}
	if _, ok := tt.Find("Rolling on the floor laughing"); ok {
		t.Error("category grid still shown during search")
	}
	if !tt.HasText("Red heart") {
		t.Errorf("heart result missing; texts: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if got := a.query.Peek(); got != "" {
		t.Errorf("query after escape = %q", got)
	}
	if _, ok := tt.Find("Rolling on the floor laughing"); !ok {
		t.Error("category grid not restored after clearing search")
	}
	if count := len(searchEmojis("heart")); count == 0 {
		t.Error("heart search returned nothing")
	}
}

func TestTabSwitchShowsOnlyCategory(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Click("Animals & Nature"); err != nil {
		t.Fatal(err)
	}
	if a.category.Peek() != 2 {
		t.Fatalf("category = %d", a.category.Peek())
	}
	if _, ok := tt.Find("Dog face"); !ok {
		t.Error("Animals & Nature tiles missing")
	}
	if _, ok := tt.Find("Rolling on the floor laughing"); ok {
		t.Error("Smileys & People tiles still shown")
	}
	if _, ok := tt.Find("Pizza"); ok {
		t.Error("Food & Drink tiles shown on the wrong tab")
	}
	// Switching tabs while searching clears the query.
	tt.Type("pizza")
	if err := tt.Click("Food & Drink"); err != nil {
		t.Fatal(err)
	}
	if a.query.Peek() != "" || a.category.Peek() != 3 {
		t.Errorf("query=%q category=%d", a.query.Peek(), a.category.Peek())
	}
}

func TestTabSwitchMountsOnlyVisibleRows(t *testing.T) {
	_, tt := newTestApp(t)
	for _, label := range []string{"Animals & Nature", "Recently Used", "Food & Drink", "Recently Used"} {
		before := tt.Stats().Made
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if made := tt.Stats().Made - before; made > 200 {
			t.Errorf("switching to %q made %d nodes, want only the visible rows", label, made)
		}
	}
	if r, ok := tt.Find("Crossed fingers"); !ok || r.Y != headerHeightEmoji+54 {
		t.Errorf("recent grid after tab switch = %+v, found = %v", r, ok)
	}
}

func TestHoverUpdatesPreview(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Hover("Upside-down face"); err != nil {
		t.Fatal(err)
	}
	if a.fakeHover.Peek() != "" {
		t.Error("synthetic hover was not cleared")
	}
	if got := a.preview.Peek().ID; got != "1f643" {
		t.Errorf("preview = %s, want 1f643", got)
	}
	// Leaving the hovered tile returns the preview to the selected emoji.
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	if got := a.preview.Peek().ID; got != "1f606" {
		t.Errorf("preview after leaving = %s, want selected 1f606", got)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestClickCopiesAndUpdatesRecent(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Click("Thumbs up"); err != nil {
		t.Fatal(err)
	}
	if a.selected.Peek().ID != "1f44d" {
		t.Errorf("selected = %s", a.selected.Peek().ID)
	}
	if got := tt.Clipboard(); got != "👍" {
		t.Errorf("clipboard = %q", got)
	}
	if !tt.HasText("Copied") {
		t.Error("Copied hint not shown")
	}
	rec := a.recent.Peek()
	if len(rec) != 10 || rec[0].ID != "1f44d" {
		t.Errorf("recent = %+v", rec)
	}
	// New selection moves to front, old duplicate removed, list stays 10.
	if err := tt.Click("Fire"); err != nil {
		t.Fatal(err)
	}
	rec = a.recent.Peek()
	if len(rec) != 10 || rec[0].ID != "1f525" {
		t.Errorf("recent after fire = %+v", rec)
	}
	for i, e := range rec {
		if e.ID == "1f525" && i != 0 {
			t.Errorf("fire duplicated at %d", i)
		}
	}
	// Hint expires.
	tt.Advance(2 * time.Second)
	if tt.HasText("Copied") {
		t.Error("Copied hint did not expire")
	}
}

func TestMenuClearRecent(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSystemMenus(false)
	if err := tt.Click("Menu"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Clear Recently Used"); err != nil {
		t.Fatalf("clear item: %v; texts: %v", err, tt.Texts())
	}
	if len(a.recent.Peek()) != 0 {
		t.Errorf("recent = %+v", a.recent.Peek())
	}
	if !tt.HasText("No recently used emojis yet") {
		t.Errorf("empty recent message missing: %v", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestRecentClickReorders(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Click("Crossed fingers"); err != nil {
		t.Fatal(err)
	}
	rec := a.recent.Peek()
	if len(rec) != 10 {
		t.Fatalf("len(recent) = %d", len(rec))
	}
	if rec[0].ID != "1f91e" {
		t.Errorf("first = %s", rec[0].ID)
	}
	for i, e := range rec {
		if e.ID == "1f91e" && i != 0 {
			t.Errorf("1f91e duplicated at %d", i)
		}
	}
}

func TestEmoji17Data(t *testing.T) {
	for _, id := range []string{
		"1faea", "1faef", "1fac8", "1f9d1-200d-1fa70",
		"1facd", "1f6d8", "1fa8a", "1fa8e",
	} {
		if _, ok := emojiByID[id]; !ok {
			t.Errorf("missing Emoji 17.0 emoji %s", id)
		}
	}
	if got := emojiByID["1faea"]; got.Name != "Distorted face" || got.Category != 1 {
		t.Errorf("1faea = %+v", got)
	}
	if got := len(searchEmojis("distorted")); got == 0 {
		t.Error("distorted search returned nothing")
	}
}

func TestSearchNoResults(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Type("zzzznotanemoji")
	if !tt.HasText("No emoji found") {
		t.Errorf("missing empty state: %v", tt.Texts())
	}
	// Clear button works.
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	if a.query.Peek() != "" {
		t.Errorf("query = %q", a.query.Peek())
	}
	if !tt.HasText("Recently Used") {
		t.Error("recent section not restored")
	}
}
