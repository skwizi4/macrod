package fedtexts

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"macro-collector/internal/sources/httpx"
)

// Record saves the feeds with their two newest items, the FOMC calendar
// with the last meeting's documents and the Beige Book with its latest
// summary, each under its base name; a meeting document not published yet
// is skipped. The server serves testdata/fed (an item page that is not
// recorded there gets a stand-in body).
func TestFixturesRecord(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		name := path.Base(r.URL.Path)
		if strings.HasPrefix(name, "FOMCpresconf") {
			http.NotFound(w, r) // posted days after the meeting
			return
		}
		if b, err := os.ReadFile(filepath.Join(fixtureDir, name)); err == nil {
			w.Write(b)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/newsevents/") {
			w.Write([]byte("page " + name))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f := &Fixtures{
		Client:  New(httpx.WithInterval(0), httpx.WithRetries(0, time.Millisecond)),
		BaseURL: srv.URL,
		Feeds: []string{"https://www.federalreserve.gov/feeds/press_monetary.xml",
			"https://www.federalreserve.gov/feeds/speeches.xml", "https://www.federalreserve.gov/feeds/testimony.xml"},
		FOMCCalendar: srv.URL + "/monetarypolicy/fomccalendars.htm",
		BeigeBook:    srv.URL + "/monetarypolicy/publications/beige-book-default.htm",
		Location:     ny,
		Now:          func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) },
	}
	got, err := f.Record(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"press_monetary.xml", "speeches.xml", "testimony.xml", "bowman20261014a.htm", "waller20261008a.htm",
		"fomccalendars.htm", "monetary20261028a1.htm", "beige-book-default.htm", "beigebook202610-summary.htm"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s not recorded; got %v", want, got)
		}
	}
	if n := len(got); n != 3+3*fixtureItems+2+2 {
		t.Errorf("recorded %d files, want %d: %v", n, 3+3*fixtureItems+2+2, got)
	}
	if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "FOMCpresconf") }) {
		t.Errorf("unpublished transcript recorded: %v", got)
	}
	if !slices.Contains(asked, "/mediacenter/files/FOMCpresconf20261028.pdf") {
		t.Errorf("transcript of 2026-10-28 not asked for: %v", asked)
	}
	// The files are the served bytes.
	for _, name := range []string{"speeches.xml", "fomccalendars.htm"} {
		want, _ := os.ReadFile(filepath.Join(fixtureDir, name))
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(b, want) {
			t.Errorf("%s differs from the served page (%v)", name, err)
		}
	}
}

func TestLastMeeting(t *testing.T) {
	ms := []Meeting{
		{End: time.Date(2026, 9, 16, 0, 0, 0, 0, time.UTC)},
		{End: time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)},
		{End: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)},
	}
	for now, want := range map[string]string{
		"2026-10-27": "2026-09-16", "2026-10-28": "2026-10-28", "2026-12-31": "2026-12-09",
	} {
		n, _ := time.Parse(time.DateOnly, now)
		if d, ok := lastMeeting(ms, n); !ok || d.Format(time.DateOnly) != want {
			t.Errorf("at %s: %s %v, want %s", now, d.Format(time.DateOnly), ok, want)
		}
	}
	if _, ok := lastMeeting(ms, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); ok {
		t.Error("a meeting before the first one")
	}
}
