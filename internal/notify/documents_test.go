package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendDocumentsAlbums(t *testing.T) {
	type call struct {
		method, chat, caption string
		media                 []inputMedia
		files                 map[string]string // form field → file name
	}
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, `{"ok":false,"error_code":400,"description":"not multipart"}`, http.StatusBadRequest)
			return
		}
		c := call{method: strings.TrimPrefix(r.URL.Path, "/bot"+token+"/"), chat: r.FormValue("chat_id"), caption: r.FormValue("caption"), files: map[string]string{}}
		if m := r.FormValue("media"); m != "" {
			_ = json.Unmarshal([]byte(m), &c.media)
		}
		for field, fh := range r.MultipartForm.File {
			f, _ := fh[0].Open()
			body, _ := io.ReadAll(f)
			c.files[field] = fh[0].Filename + "=" + string(body)
		}
		calls = append(calls, c)
		_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
	}))
	defer srv.Close()

	var docs []Upload
	for i := range 11 {
		docs = append(docs, Upload{Name: fmt.Sprintf("f%d.md", i), Data: []byte(fmt.Sprintf("# %d", i))})
	}
	docs[0].Caption = "✅ Недельный экспорт 2026-W47 — США готов"
	if err := New(srv.URL, token, "1").SendDocuments(context.Background(), "777", docs); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("%d requests, want 2", len(calls))
	}
	a := calls[0]
	if a.method != "sendMediaGroup" || a.chat != "777" || len(a.media) != 10 || len(a.files) != 10 {
		t.Fatalf("album %+v", a)
	}
	if a.media[0].Type != "document" || a.media[0].Media != "attach://file0" || a.media[0].Caption != docs[0].Caption || a.media[1].Caption != "" {
		t.Errorf("media %+v", a.media[:2])
	}
	if a.files["file9"] != "f9.md=# 9" {
		t.Errorf("file9 = %q", a.files["file9"])
	}
	b := calls[1]
	if b.method != "sendDocument" || b.chat != "777" || b.files["document"] != "f10.md=# 10" || b.caption != "" {
		t.Errorf("single %+v", b)
	}
}

func TestSendDocumentsErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`))
	}))
	defer srv.Close()
	err := New(srv.URL, token, "1").SendDocuments(context.Background(), "777", []Upload{{Name: "a.md", Data: []byte("x")}})
	if err == nil || !strings.Contains(err.Error(), "blocked") || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("err = %v", err)
	}
}
