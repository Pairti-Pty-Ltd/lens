//go:build js

package index

import "testing"

func TestBrowserIndexDoesNotOpenACacheFile(t *testing.T) {
	if New().disk != nil {
		t.Fatal("browser index opens a cache file")
	}
}
