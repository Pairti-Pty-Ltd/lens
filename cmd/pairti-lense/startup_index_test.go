package main

import (
	"os"
	"strings"
	"testing"
)

func TestStartupChoosesTheIndexForTheBuild(t *testing.T) {
	native, err := os.ReadFile("startup_native.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(native), "index.Dir()") || !strings.Contains(string(native), "index.Open(") {
		t.Fatal("desktop startup does not open the cache index")
	}
	js, err := os.ReadFile("startup_js.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(js)
	if !strings.Contains(text, "index.New()") || strings.Contains(text, "index.Open") {
		t.Fatal("browser startup does not keep the memory index")
	}
	if capAt := strings.Index(string(native), "gg.SetAcceleratorMaxSampleCount(1)"); capAt < 0 || capAt > strings.Index(string(native), "app.New(") {
		t.Fatal("desktop startup does not cap multisampling before the window")
	}
}
