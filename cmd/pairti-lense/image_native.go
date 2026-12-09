//go:build !js

package main

import (
	"context"
	"image"

	"pairti-lense/internal/ui"
)

func imageLoader(it ui.Item) func(context.Context) (image.Image, error) {
	return func(context.Context) (image.Image, error) { return ui.LoadImageFile(it.Path) }
}
