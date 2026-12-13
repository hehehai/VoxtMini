package sqlitestore

import (
	"strconv"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/store"
)

// Exercise the whole SQLite path, including conversion of the plugin's rows.
func BenchmarkList(b *testing.B) {
	s := openTest(b, b.TempDir())
	at := time.Unix(1700000000, 0)
	for i := range 500 {
		id := strconv.Itoa(i)
		term := store.Term{ID: id, Term: "term " + id, Enabled: true, CreatedAt: at}
		if i%10 == 0 {
			term.Aliases = []string{"alias " + id}
		}
		if err := s.Dictionary().Put(ctx, term); err != nil {
			b.Fatal(err)
		}
		e := entry(id, store.KindTranscribe, at.Add(time.Duration(i)*time.Minute), "draft number "+id, "Draft number "+id+".")
		if err := s.History().Put(ctx, e); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("Dictionary", func(b *testing.B) {
		for b.Loop() {
			if ts, err := s.Dictionary().List(ctx, ""); err != nil || len(ts) != 500 {
				b.Fatalf("got %d terms: %v", len(ts), err)
			}
		}
	})
	b.Run("HistoryPage", func(b *testing.B) {
		for b.Loop() {
			if es, err := s.History().List(ctx, store.HistoryQuery{Limit: 50}); err != nil || len(es) != 50 {
				b.Fatalf("got %d entries: %v", len(es), err)
			}
		}
	})
}
