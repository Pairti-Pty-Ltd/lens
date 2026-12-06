//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"pairti-lense/internal/pdfreview"
	"pairti-lense/internal/ui"
	"strconv"
	"strings"
	"syscall/js"
)

type libraryPDF struct{ base, path string }

func pdfSource(it ui.Item) (pdfreview.Source, func(), error) {
	return libraryPDF{js.Global().Get("location").Get("origin").String(), it.Rel}, func() {}, nil
}
func (p libraryPDF) request(ctx context.Context, q url.Values, n *pdfreview.Note) ([]byte, error) {
	q.Set("path", p.path)
	method := "GET"
	var body io.Reader
	if n != nil {
		b, e := json.Marshal(n)
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(b)
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, p.base+"/api/pdf?"+q.Encode(), body)
	if e != nil {
		return nil, e
	}
	if n != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("PDF: %s", strings.TrimSpace(string(b)))
	}
	return io.ReadAll(res.Body)
}
func (p libraryPDF) Inspect(ctx context.Context) (d pdfreview.Document, e error) {
	b, e := p.request(ctx, url.Values{}, nil)
	if e == nil {
		e = json.Unmarshal(b, &d)
	}
	return
}
func (p libraryPDF) Raster(ctx context.Context, v string, n, size int) ([]byte, error) {
	return p.request(ctx, url.Values{"version": {v}, "page": {strconv.Itoa(n)}, "size": {strconv.Itoa(size)}}, nil)
}
func (p libraryPDF) Add(ctx context.Context, v string, n pdfreview.Note) error {
	_, e := p.request(ctx, url.Values{"version": {v}}, &n)
	return e
}

func (s *shell) promptPDFNote(save func(string)) {
	browserResult(js.Global().Call("promptPDFNote"), func(v js.Value) {
		if v.Type() == js.TypeString {
			save(v.String())
		}
	}, s.showMessage)
}

func openExternal(target string) { js.Global().Call("open", target, "_blank", "noopener,noreferrer") }
