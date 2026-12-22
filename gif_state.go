package main

import "slices"

// gifPhase is where the GIF search lifecycle stands. One phase plus the
// fields on gifState replaces the old mix of loading/loaded/error fields.
type gifPhase uint8

const (
	gifPhaseIdle gifPhase = iota
	gifPhaseLoading
	gifPhaseReady
	gifPhaseLoadingMore
	gifPhaseError
	gifPhaseEmpty
)

// gifState is the whole GIF search state, changed only by stepGIF.
type gifState struct {
	phase   gifPhase
	term    string
	items   []gifResult
	offset  int // offset of the next page to fetch
	hasMore bool
	errMsg  string
	seq     int // last request id given out
	pending int // id of the in-flight request, 0 when settled
}

// gifStateEqual lets the gifState signal wake readers only on real changes.
func gifStateEqual(a, b gifState) bool {
	return a.phase == b.phase && a.term == b.term && a.offset == b.offset &&
		a.hasMore == b.hasMore && a.errMsg == b.errMsg &&
		a.seq == b.seq && a.pending == b.pending &&
		slices.Equal(a.items, b.items)
}

// gifEventKind selects which gifEvent fields stepGIF reads.
type gifEventKind uint8

const (
	gifEventStart gifEventKind = iota
	gifEventDone
	gifEventLoadMore
	gifEventRetry
)

// gifEvent is an input to the GIF state machine. Done events carry the id of
// the request they answer so stale responses are dropped by stepGIF.
type gifEvent struct {
	kind  gifEventKind
	term  string
	reqID int
	page  gifPage
	err   error
}

// gifCmd asks the app to run one GIF page fetch.
type gifCmd struct {
	reqID  int
	term   string
	offset int
}

// stepGIF advances the GIF state machine; it returns the next state and the
// page fetch to run, if any.
func stepGIF(st gifState, ev gifEvent) (gifState, []gifCmd) {
	switch ev.kind {
	case gifEventStart:
		st.seq++
		st.pending = st.seq
		st.phase = gifPhaseLoading
		st.term = ev.term
		st.items = nil
		st.offset = 0
		st.hasMore = false
		st.errMsg = ""
		return st, []gifCmd{{reqID: st.pending, term: ev.term}}
	case gifEventLoadMore:
		if st.phase != gifPhaseReady || !st.hasMore {
			return st, nil
		}
		return startGIFMore(st)
	case gifEventRetry:
		switch st.phase {
		case gifPhaseError:
			return stepGIF(st, gifEvent{kind: gifEventStart, term: st.term})
		case gifPhaseReady:
			if st.errMsg == "" || !st.hasMore {
				return st, nil
			}
			return startGIFMore(st)
		}
		return st, nil
	case gifEventDone:
		if ev.reqID == 0 || ev.reqID != st.pending {
			return st, nil
		}
		st.pending = 0
		if st.phase == gifPhaseLoading {
			if ev.err != nil {
				st.phase = gifPhaseError
				st.errMsg = ev.err.Error()
				return st, nil
			}
			st.items = ev.page.Items
			st.offset = ev.page.NextOffset
			st.hasMore = ev.page.HasMore
			if len(st.items) == 0 {
				st.phase = gifPhaseEmpty
			} else {
				st.phase = gifPhaseReady
			}
			return st, nil
		}
		if ev.err != nil {
			st.phase = gifPhaseReady
			st.errMsg = ev.err.Error()
			return st, nil
		}
		st.phase = gifPhaseReady
		st.errMsg = ""
		st.items = append(slices.Clone(st.items), ev.page.Items...)
		st.offset = ev.page.NextOffset
		st.hasMore = ev.page.HasMore
		return st, nil
	}
	return st, nil
}

func startGIFMore(st gifState) (gifState, []gifCmd) {
	st.seq++
	st.pending = st.seq
	st.phase = gifPhaseLoadingMore
	st.errMsg = ""
	return st, []gifCmd{{reqID: st.pending, term: st.term, offset: st.offset}}
}
