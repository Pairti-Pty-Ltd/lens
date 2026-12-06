// Package pdfreview describes PDF pages in displayed crop-box coordinates.
package pdfreview

import "context"

type Note struct {
	Page int
	X, Y float64 // Normalized from the displayed top left.
	Text string
}

type Page struct {
	Width, Height float64
	Notes         []Note
}

type Document struct {
	Outline []Bookmark
	Links   []Link
	Version string
	Pages   []Page
}

type Source interface {
	Inspect(context.Context) (Document, error)
	Raster(context.Context, string, int, int) ([]byte, error)
	Add(context.Context, string, Note) error
}

type Bookmark struct {
	Title       string
	Page, Level int
}
type Link struct {
	URL          string
	Page, Target int
}
