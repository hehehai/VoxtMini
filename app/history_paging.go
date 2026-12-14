package main

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/store"
)

const (
	historyPageSize    = 50
	historySearchDelay = 150 * time.Millisecond
)

func (a *app) historyVisible() bool {
	return !a.winAway && !a.settingsOpen && a.currentPage() == "history"
}

func (h *historyView) stopRead() {
	h.seq++ // even a completed read may still be waiting on the main thread
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
}

// Cancel as soon as the field changes, but wait for a pause before searching
// (especially for the first two letters, a scan rather than FTS).
func (a *app) searchHistory() {
	h := &a.hist
	h.stopRead()
	h.cancel = ui.Current().After(historySearchDelay, a.historyShown)
}

// A refresh replaces the prefix the user already loaded. A different
// filter always starts with one page, at the top.
func (a *app) loadHistory() {
	h := &a.hist
	q := store.HistoryQuery{Kind: h.kind(), Search: a.histSearch()}
	if q != h.filter {
		h.filter, h.next, h.keyRow = q, "", ""
		delete(a.scrolls, "page/hist-list")
		h.list, h.read = nil, false
	}
	a.readHistory(0, max(historyPageSize, len(h.list)))
}

func (a *app) historyList() {
	h := &a.hist
	t := curTheme(ui.Current())
	// MyGo mounts just the viewport and a few rows beyond. Reaching the
	// tail by wheel, keyboard, or a resize should all fetch the next page.
	// Wait for layout to finish; a rebuilt or scrolled-away row cancels it.
	seq, n := h.seq, len(h.list)
	l := ui.List(h.list, func(e store.Entry) string { return e.ID }, func(e store.Entry, r ui.ListRow) {
		a.historyRow(e)
		if h.next != "" && h.err == "" && h.cancel == nil && ui.Untrack(r.Index) >= n-5 {
			ui.OnCleanup(ui.Current().After(0, func() {
				if seq == h.seq && a.historyVisible() {
					a.readHistory(n, historyPageSize)
				}
			}))
		}
	}).Key("hist-list").TrackScroll(a.scrollOf("page/hist-list")).Style(s.Grow(1), s.MinHeight(0), s.Gap(px(t, 2)), s.Padding(0, 0, px(t, sp4)))
	// A click keeps keyboard actions on the list, without a focus ring.
	l.Focusable().FocusRing(false)
	a.entryKeys(l, func() *store.Entry { return h.entry(h.keyRow) })
}

// Read one row ahead for the header and check that the next offset still
// starts there. An insert/delete can race the history change notification.
func (a *app) readHistory(offset, n int) {
	h := &a.hist
	h.stopRead()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	h.stale, h.cancel = false, cancel
	seq := h.seq
	q := h.filter
	q.Offset, q.Limit = offset, min(n+1, historyLimit-offset)
	hs := a.lib.store.History()
	a.async(func() {
		defer cancel()
		rows, err := hs.List(ctx, q)
		// A stale read must not rebuild the field during the next edit.
		a.dispatch(func() {
			if seq != h.seq {
				return
			}
			if !a.historyVisible() { // navigation can precede the page's first build
				a.historyShown()
				return
			}
			if a.uiCtx != nil {
				a.uiCtx.Post(func() {
					if seq == h.seq && a.historyVisible() {
						a.bump()
					}
				})
			}
			h.read, h.cancel = true, nil
			if err != nil {
				h.err = err.Error()
				return
			}
			if offset > 0 && !h.continues(rows) {
				a.readHistory(0, offset+n)
				return
			}
			next := ""
			if len(rows) > n {
				// An insert may have pushed the open row beyond this prefix.
				// Keep its panel intact until we reach its position in store order.
				if offset == 0 && h.selectedBeyond(&rows[n]) {
					a.readHistory(0, n+historyPageSize)
					return
				}
				next = rows[n].ID
				rows = rows[:n]
			}
			if offset == 0 {
				h.list = rows
			} else {
				h.list = append(h.list, rows...)
			}
			h.err, h.next = "", next
			if h.selected() == nil {
				h.sel = ""
			}
		})
	})
}

// Even if the first ID still matches, a re-ordered entry could otherwise
// give MyGo two rows with the same key. Refresh instead of splicing them.
func (h *historyView) continues(rows []store.Entry) bool {
	if len(rows) == 0 || rows[0].ID != h.next {
		return false
	}
	incoming := make(map[string]bool, len(rows))
	for i := range rows {
		incoming[rows[i].ID] = true
	}
	for i := range h.list {
		if incoming[h.list[i].ID] {
			return false
		}
	}
	return true
}

// The store orders newest first, breaking ties by descending ID.
func (h *historyView) selectedBeyond(next *store.Entry) bool {
	old := h.selected()
	return old != nil && (old.CreatedAt.Before(next.CreatedAt) || old.CreatedAt.Equal(next.CreatedAt) && old.ID <= next.ID)
}
