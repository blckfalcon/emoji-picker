package main

import (
	"errors"
	"testing"
)

func TestGIFStateStepLoadAndPageMore(t *testing.T) {
	st, cmds := stepGIF(gifState{}, gifEvent{kind: gifEventStart, term: "cats"})
	if st.phase != gifPhaseLoading || len(cmds) != 1 {
		t.Fatalf("start: phase=%v cmds=%+v", st.phase, cmds)
	}
	cmd := cmds[0]
	if cmd.term != "cats" || cmd.offset != 0 || cmd.reqID != st.pending {
		t.Fatalf("start cmd = %+v (pending %d)", cmd, st.pending)
	}
	st, cmds = stepGIF(st, gifEvent{kind: gifEventDone, reqID: cmd.reqID, page: gifPage{
		Items: []gifResult{{ID: "a"}, {ID: "b"}}, NextOffset: 24, HasMore: true,
	}})
	if st.phase != gifPhaseReady || len(st.items) != 2 || st.offset != 24 || !st.hasMore || st.pending != 0 || len(cmds) != 0 {
		t.Fatalf("first page: %+v cmds=%+v", st, cmds)
	}
	st, cmds = stepGIF(st, gifEvent{kind: gifEventLoadMore})
	if st.phase != gifPhaseLoadingMore || len(cmds) != 1 || cmds[0].term != "cats" || cmds[0].offset != 24 {
		t.Fatalf("load more: %+v cmds=%+v", st, cmds)
	}
	st, cmds = stepGIF(st, gifEvent{kind: gifEventDone, reqID: cmds[0].reqID, page: gifPage{
		Items: []gifResult{{ID: "c"}}, NextOffset: 48, HasMore: false,
	}})
	if st.phase != gifPhaseReady || len(st.items) != 3 || st.items[2].ID != "c" || st.hasMore || st.pending != 0 {
		t.Fatalf("second page: %+v", st)
	}
	before := st
	st, cmds = stepGIF(st, gifEvent{kind: gifEventLoadMore})
	if len(cmds) != 0 || !gifStateEqual(st, before) {
		t.Fatalf("load more without hasMore: %+v cmds=%+v", st, cmds)
	}
}

func TestGIFStateStepEmptyErrorRetry(t *testing.T) {
	st, cmds := stepGIF(gifState{}, gifEvent{kind: gifEventStart, term: "zzz"})
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: cmds[0].reqID, page: gifPage{}})
	if st.phase != gifPhaseEmpty {
		t.Fatalf("empty phase = %v", st.phase)
	}
	if _, cmds := stepGIF(st, gifEvent{kind: gifEventRetry}); cmds != nil {
		t.Fatalf("empty retry should be ignored, cmds=%+v", cmds)
	}

	st, cmds = stepGIF(gifState{}, gifEvent{kind: gifEventStart, term: "cats"})
	failedID := cmds[0].reqID
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: failedID, err: errors.New("boom")})
	if st.phase != gifPhaseError || st.errMsg != "boom" || len(st.items) != 0 || st.pending != 0 {
		t.Fatalf("error state = %+v", st)
	}
	st, cmds = stepGIF(st, gifEvent{kind: gifEventRetry})
	if st.phase != gifPhaseLoading || len(cmds) != 1 || cmds[0].term != "cats" || cmds[0].offset != 0 {
		t.Fatalf("retry: %+v cmds=%+v", st, cmds)
	}
	if cmds[0].reqID == failedID || cmds[0].reqID == 0 {
		t.Fatalf("retry reqID = %d, failed reqID = %d", cmds[0].reqID, failedID)
	}
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: failedID, page: gifPage{
		Items: []gifResult{{ID: "stale"}},
	}})
	if st.phase != gifPhaseLoading || len(st.items) != 0 {
		t.Fatalf("stale failure result applied after retry: %+v", st)
	}
}

func TestGIFStateStepLoadMoreErrorAndRetry(t *testing.T) {
	st, cmds := stepGIF(gifState{}, gifEvent{kind: gifEventStart, term: "cats"})
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: cmds[0].reqID, page: gifPage{
		Items: []gifResult{{ID: "a"}}, NextOffset: 24, HasMore: true,
	}})
	st, cmds = stepGIF(st, gifEvent{kind: gifEventLoadMore})
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: cmds[0].reqID, err: errors.New("net down")})
	if st.phase != gifPhaseReady || st.errMsg != "net down" || len(st.items) != 1 || !st.hasMore || st.pending != 0 {
		t.Fatalf("load-more error state = %+v", st)
	}
	st, cmds = stepGIF(st, gifEvent{kind: gifEventRetry})
	if st.phase != gifPhaseLoadingMore || len(cmds) != 1 || cmds[0].offset != 24 || cmds[0].term != "cats" {
		t.Fatalf("load-more retry: %+v cmds=%+v", st, cmds)
	}
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: cmds[0].reqID, page: gifPage{
		Items: []gifResult{{ID: "b"}}, NextOffset: 48, HasMore: true,
	}})
	if st.phase != gifPhaseReady || st.errMsg != "" || len(st.items) != 2 || st.offset != 48 {
		t.Fatalf("after retry success: %+v", st)
	}
}

func TestGIFStateStepDropsStaleResults(t *testing.T) {
	st, first := stepGIF(gifState{}, gifEvent{kind: gifEventStart, term: "old"})
	st, second := stepGIF(st, gifEvent{kind: gifEventStart, term: "new"})
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: first[0].reqID, page: gifPage{
		Items: []gifResult{{ID: "stale"}}, HasMore: true,
	}})
	if st.phase != gifPhaseLoading || st.term != "new" || len(st.items) != 0 {
		t.Fatalf("stale result applied: %+v", st)
	}
	if st, cmds := stepGIF(gifState{}, gifEvent{kind: gifEventDone, reqID: 0}); len(cmds) != 0 || st.phase != gifPhaseIdle {
		t.Fatalf("zero-id result applied: %+v", st)
	}
	st, _ = stepGIF(st, gifEvent{kind: gifEventDone, reqID: second[0].reqID, page: gifPage{
		Items: []gifResult{{ID: "fresh"}}, NextOffset: 24, HasMore: true,
	}})
	if st.phase != gifPhaseReady || len(st.items) != 1 || st.items[0].ID != "fresh" {
		t.Fatalf("fresh result not applied: %+v", st)
	}
}

func TestGIFStateStepRejectsInvalidEvents(t *testing.T) {
	states := []gifState{
		{},
		{phase: gifPhaseLoading},
		{phase: gifPhaseLoadingMore},
		{phase: gifPhaseError},
		{phase: gifPhaseEmpty},
		{phase: gifPhaseReady},
	}
	for _, st := range states {
		got, cmds := stepGIF(st, gifEvent{kind: gifEventLoadMore})
		if len(cmds) != 0 || !gifStateEqual(got, st) {
			t.Errorf("loadMore on phase %v -> %+v %+v", st.phase, got, cmds)
		}
	}
}

func TestGIFStateEqualComparesItems(t *testing.T) {
	a := gifState{phase: gifPhaseReady, items: []gifResult{{ID: "a"}}}
	b := a
	b.items = []gifResult{{ID: "a"}}
	if !gifStateEqual(a, b) {
		t.Error("equal states reported unequal")
	}
	b.items = []gifResult{{ID: "b"}}
	if gifStateEqual(a, b) {
		t.Error("different items reported equal")
	}
}
