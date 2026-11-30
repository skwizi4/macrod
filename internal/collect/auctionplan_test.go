package collect

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"macro-collector/internal/config"
	"macro-collector/internal/sources/finanzagentur"
	"macro-collector/internal/store"
)

// The recorded Q4 2026 outlook (as of September 2026): the capital market
// plan of the quarter is the annual preview's €59.0 bn, the Bubill plan
// €47.0 bn; green issues state no volume. Stored as observations of the
// first day of the quarter, in millions of euros.
func TestAuctionPlanByQuarter(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "finanzagentur", "Issuance_outlook_2026_Update_Q4_en.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	ps, err := finanzagentur.ParseOutlook(b)
	if err != nil {
		t.Fatal(err)
	}
	capital, bubill := AuctionPlanByQuarter(ps)
	q4 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if len(capital) != 1 || capital[q4] != 59_000 || bubill[q4] != 47_000 {
		t.Fatalf("capital %v, bubill %v", capital, bubill)
	}

	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cfg := &config.Config{Finanzagentur: config.Finanzagentur{Agent: "eu_fiscal"}}
	if err := StoreAuctionPlan(ctx, st, cfg, ps, time.Now()); err != nil {
		t.Fatal(err)
	}
	obs, err := st.Observations(ctx, finanzagentur.Source, finanzagentur.SeriesAuctionPlanQ, time.Time{})
	if err != nil || len(obs) != 1 || !obs[0].Date.Equal(q4) || obs[0].Value != 59_000 {
		t.Errorf("stored %v %v", obs, err)
	}
}
