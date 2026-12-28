package server

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstrumentHTML(t *testing.T) {
	const input = `<!doctype html><html><HEAD lang="ru"><title>Test</title></HEAD><body><img data-si="m:QQ==|b:Qg==" onload="start()"><p>After</p></body></html>`
	out := string(instrumentHTML([]byte(input)))
	if !strings.HasPrefix(out, `<!doctype html><html><HEAD lang="ru"><script>`) ||
		!strings.Contains(out, `<template id="siq-content" data-si="m:QQ==|b:Qg=="></template><p>After</p>`) ||
		strings.Contains(out, "onload=") || strings.Count(out, "</script>") != 1 {
		t.Fatal("wrapper was not replaced or a sibling was lost")
	}
	for _, raw := range []string{`<b>Static</b>`, `<img data-si="m:fragment">`, `<script>window.ready=true</script>`} {
		if !bytes.HasSuffix(instrumentHTML([]byte(raw)), []byte(raw)) {
			t.Fatal("ordinary or incomplete HTML was modified")
		}
	}
}

func TestInteractiveIsolation(t *testing.T) {
	s := runServer(t)
	info := decode[preview](t, s.form("/api/preview", nil, fixture(t), 200))
	host := s.create(info.Key)
	item := s.app.lookup(host.Code).pack.data.Rounds[0].Themes[0].Questions[0].Content[1]
	path := "/api/rooms/" + host.Code + "/media/" + item.MediaID
	body, h := s.request("GET", path, nil, nil, 200)
	if strings.Contains(h.Get("Content-Security-Policy"), "allow-scripts") || bytes.Contains(body, adapter) {
		t.Fatal("ordinary HTML must remain inert")
	}
	path += "?interactive=1"
	s.request("GET", path, nil, map[string]string{"Sec-Fetch-Dest": "document"}, 403)
	body, h = s.request("GET", path, nil, map[string]string{"Sec-Fetch-Dest": "iframe"}, 200)
	policy := h.Get("Content-Security-Policy")
	for _, rule := range []string{"sandbox allow-scripts;", "default-src 'none'", "frame-ancestors 'self'", "form-action 'none'", "connect-src data: blob:"} {
		if !strings.Contains(policy, rule) {
			t.Fatal("missing isolation rule", rule)
		}
	}
	if strings.Contains(policy, "allow-same-origin") || strings.Contains(policy, "unsafe-eval") || !bytes.Contains(body, adapter) {
		t.Fatal("unexpected interactive policy or missing adapter")
	}
}

func TestInteractiveReadError(t *testing.T) {
	rec := httptest.NewRecorder()
	interactiveHTML(rec, httptest.NewRequest(http.MethodGet, "/test", nil), io.MultiReader(strings.NewReader("<html>"), badReader{}))
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<html>") {
		t.Fatal("partial HTML returned")
	}
}

type badReader struct{}

func (badReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
