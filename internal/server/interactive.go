package server

import (
	"bytes"
	_ "embed"
	"io"
	"net/http"
	"regexp"
	"strconv"
)

// Interactive documents have a separate, explicit opt-in URL. Keep both
// the response sandbox and the iframe sandbox. They never share the quiz
// origin, storage or credentials. Allow only inline and embedded resources.
const interactivePolicy = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; connect-src data: blob:; font-src data:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; object-src 'none'; worker-src 'none'"

//go:embed interactive.js
var adapter []byte

var headTag = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)

// A common SIQ container stores HTML and script as m: and b: data in an
// image attribute. Replace its dynamic Function loader with an inline
// decoder. Ordinary HTML documents keep their own initialization logic.
func instrumentHTML(body []byte) []byte {
	if start := bytes.Index(body, []byte(`data-si="m:`)); start >= 0 {
		data := body[start+len(`data-si="`):]
		end := bytes.IndexByte(data, '"')
		if end >= 0 && bytes.Contains(data[:end], []byte("|b:")) && !bytes.Contains(data[:end], []byte("|s:")) {
			left := bytes.LastIndex(body[:start], []byte("<img "))
			right := bytes.IndexByte(data[end:], '>')
			if left >= 0 && right >= 0 && !bytes.Contains(body[left:start], []byte(">")) {
				var page bytes.Buffer
				page.Write(body[:left])
				page.WriteString(`<template id="siq-content" data-si="`)
				page.Write(data[:end])
				page.WriteString(`"></template>`)
				page.Write(data[end+right+1:])
				body = page.Bytes()
			}
		}
	}
	var page bytes.Buffer
	if pos := headTag.FindIndex(body); pos != nil {
		page.Write(body[:pos[1]])
		body = body[pos[1]:]
	} else {
		page.WriteString("<!doctype html>")
	}
	page.WriteString(`<script>`)
	page.Write(adapter)
	page.WriteString(`</script>`)
	page.Write(body)
	return page.Bytes()
}

func interactiveHTML(w http.ResponseWriter, req *http.Request, file io.Reader) {
	const maxSize = 16 << 20
	if dest := req.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "iframe" {
		fail(w, http.StatusForbidden, "Откройте интерактивное задание в игре")
		return
	}
	body, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil || len(body) > maxSize {
		fail(w, http.StatusUnprocessableEntity, "Не удалось открыть HTML. Максимальный размер — 16 МиБ")
		return
	}
	page := instrumentHTML(body)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", interactivePolicy)
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), display-capture=(), payment=(), usb=()")
	w.Header().Set("X-DNS-Prefetch-Control", "off")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(page)))
	if req.Method != "HEAD" {
		_, _ = w.Write(page)
	}
}
