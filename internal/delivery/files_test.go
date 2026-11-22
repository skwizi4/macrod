package delivery

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"macro-collector/internal/config"
	"macro-collector/internal/export"
	"macro-collector/internal/notify"
)

type fakeDocs struct {
	sent map[string][]notify.Upload
	fail string
}

func (f *fakeDocs) SendDocuments(_ context.Context, chat string, docs []notify.Upload) error {
	if chat == f.fail {
		return errors.New("blocked")
	}
	f.sent[chat] = docs
	return nil
}

func TestFilesSink(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) string {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	e := export.Exported{Kind: export.KindWeekly, Region: "usa", ISOWeek: "2026-W47", Files: []string{
		write("usa/monetary/current_week.md", "---\nperiod: 2026-11-16..2026-11-22\n---\n# Monetary"),
		write("usa/news/current_week.md", "# News"),
		write("json/usa/monetary.json", "{}"),
		write("archive/2026-W47/usa/monetary/current_week.md", "# old"),
	}}
	tg := &fakeDocs{sent: map[string][]notify.Upload{}, fail: "13"}
	s := &FilesSink{TG: tg, Chats: []string{"13", "777"}, Title: func(string) string { return "США" }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	err := s.Deliver(context.Background(), &Delivery{Event: e})
	if err == nil || !strings.Contains(err.Error(), "chat 13") {
		t.Errorf("err = %v, want the failed chat", err)
	}
	docs := tg.sent["777"]
	if len(docs) != 1 || docs[0].Name != "usa_2026-W47.zip" {
		t.Fatalf("777 got %+v, want one zip", docs)
	}
	zr, err := zip.NewReader(bytes.NewReader(docs[0].Data), int64(len(docs[0].Data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, " ") != "usa/monetary/current_week.md usa/news/current_week.md" {
		t.Errorf("zip has %v (no json, no archive)", names)
	}
	if c := docs[0].Caption; !strings.HasPrefix(c, "✅ Недельный экспорт 2026-W47 — США готов") || !strings.Contains(c, "Период") || strings.Contains(c, "Файлы") {
		t.Errorf("caption %q", c)
	}
	e.Kind = "event_fomc"
	if z, _, err := Archive(e); err != nil || z.Name != "usa_2026-W47_event_fomc.zip" {
		t.Errorf("event zip %q, %v", z.Name, err)
	}
}

// The known_hosts path is absolute even for a relative config folder:
// ssh runs in the repository folder.
func TestKnownHostsAbsolute(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, KnownHostsFile), []byte("github.com ssh-ed25519 AAAA\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	got := knownHosts(&config.Config{Dir: "."})
	if !filepath.IsAbs(got) || got != filepath.Join(dir, KnownHostsFile) {
		if resolved, _ := filepath.EvalSymlinks(filepath.Join(dir, KnownHostsFile)); got != resolved {
			t.Errorf("knownHosts = %q", got)
		}
	}
	if got := knownHosts(&config.Config{Dir: filepath.Join(dir, "none")}); got != "" {
		t.Errorf("missing file: %q", got)
	}
}
