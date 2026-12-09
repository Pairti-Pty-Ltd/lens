//go:build js && wasm

package main

import (
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"
	"syscall/js"

	"pairti-lense/internal/ui"
)

func imageLoader(it ui.Item) func(context.Context) (image.Image, error) {
	base := js.Global().Get("location").Get("origin").String()
	return func(ctx context.Context) (image.Image, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/image?"+url.Values{"path": {it.Rel}}.Encode(), nil)
		if err != nil {
			return nil, err
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
			return nil, fmt.Errorf("Image: %s", strings.TrimSpace(string(b)))
		}
		return ui.LoadImage(res.Body)
	}
}
