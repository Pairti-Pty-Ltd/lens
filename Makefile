# Pairti Lens. The default target prints this list.
APP_NAME := Lens
BINARY := pairti-lense
BUNDLE_ID := pairti.lens
VERSION := 0.4.7
BUILD := build
# nofakecgo fixes a duplicate _cgo_init on macOS; on Linux it fails to link.
GO_TAGS :=
ifeq ($(shell uname -s),Darwin)
GO_TAGS := -tags nofakecgo
endif
LIBRARY ?= $(CURDIR)
APP := $(BUILD)/$(APP_NAME).app
DEST := $(HOME)/Applications/$(APP_NAME).app
ICON_PNG := assets/AppIcon.png
ICONSET := $(BUILD)/AppIcon.iconset
ICON_ICNS := $(BUILD)/AppIcon.icns

.DEFAULT_GOAL := help

.PHONY: help binary test app clean wasm wasm-serve

help:
	@printf '\n  Pairti Lens\n\n'
	@printf '  %-16s %s\n' help 'show this list'
	@printf '  %-16s %s\n' binary 'build the executable into $(BUILD)/$(BINARY)'
	@printf '  %-16s %s\n' test 'run the Go test suite'
	@printf '  %-16s %s\n' bench 'benchmark the generated editor and report corpus'
	@printf '  %-16s %s\n' profile 'write Go CPU and heap profiles under build/perf/'
	@printf '  %-16s %s\n' perf-window 'measure actions in a native macOS window'
	@printf '  %-16s %s\n' perf-browser 'measure the WASM workspace in headless Chrome'
	@printf '  %-16s %s\n' perf-samples 'repeat window and browser measurements and summarize percentiles'
	@printf '  %-16s %s\n' wasm 'build the browser editor into $(BUILD)/wasm/'
	@printf '  %-16s %s\n' wasm-serve 'serve the Git library on localhost:8081 (LIBRARY defaults to this checkout)'
	@printf '  %-16s %s\n' website 'check the site in web/ (scripts/check-hosting.sh)'
	@printf '  %-16s %s\n' website-serve 'check, then serve web/ on localhost:8090'
	@printf '  %-16s %s\n' website-preview 'check, upload a noindex preview, run Lighthouse: CHANNEL=<name>'
	@printf '  %-16s %s\n' website-publish 'check, Lighthouse on a release preview, then live (type PUBLISH)'
	@printf '  %-16s %s\n' website-rollback 'release an earlier published-* tag live (type YES)'
	@printf '  %-16s %s\n' website-lighthouse 'run the Lighthouse budgets on the live site, or URL=<preview>'
	@printf '  %-16s %s\n' website-images 'make the smaller WebP pictures and phone-size recordings in web/media/'
	@printf '  %-16s %s\n' website-indexnow 'tell IndexNow search engines the live site changed'
	@printf '  %-16s %s\n' app 'build $(APP_NAME).app, sign it, and install it for Spotlight'
	@printf '  %-16s %s\n' clean 'remove $(BUILD)/'
	@printf '  Spotlight name: $(APP_NAME)\n'
	@printf '  Installed at:   $(DEST)\n\n'

binary:
	@mkdir -p $(BUILD)
	CGO_ENABLED=0 go build $(GO_TAGS) -o $(BUILD)/$(BINARY) ./cmd/pairti-lense

test:
	CGO_ENABLED=0 go test $(GO_TAGS) ./...

PERF_DIR := $(abspath $(BUILD)/perf)
BENCH ?= BenchmarkLens
BENCHTIME ?= 3x
BENCHPKG ?= ./internal/ui ./internal/report ./internal/pdfreview ./internal/index
PROFILEPKG ?= ./internal/ui
.PHONY: fixtures bench profile

fixtures:
	GOWORK=off CGO_ENABLED=0 go run $(GO_TAGS) internal/perf/testdata/generate.go "$(PERF_DIR)/corpus"

bench profile: export LENS_PERF_CORPUS := $(PERF_DIR)/corpus
bench: fixtures
	CGO_ENABLED=0 go test $(GO_TAGS) -p 1 -run '^$$' -bench '$(BENCH)' -benchtime '$(BENCHTIME)' -benchmem $(BENCHPKG)

profile: fixtures
	CGO_ENABLED=0 go test $(GO_TAGS) -run '^$$' -bench '$(BENCH)' -benchtime '$(BENCHTIME)' -benchmem -o "$(PERF_DIR)/profile.test" -cpuprofile "$(PERF_DIR)/cpu.pprof" -memprofile "$(PERF_DIR)/heap.pprof" $(PROFILEPKG)

.PHONY: perf-window perf-window-bin
perf-window-bin: fixtures
	CGO_ENABLED=0 go build -tags 'nofakecgo lensperf' -o "$(PERF_DIR)/window" ./cmd/pairti-lense

perf-window: perf-window-bin
	"$(PERF_DIR)/window" "$(PERF_DIR)/corpus"

.PHONY: perf-browser perf-browser-bin perf-samples
perf-browser-bin: fixtures
	@mkdir -p "$(PERF_DIR)/web"
	GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -tags 'nofakecgo lensperf' -o "$(PERF_DIR)/web/lens.wasm" ./cmd/pairti-lense
	cp -f "$$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/pairti-lense/web/index.html "$(PERF_DIR)/web/"
	CGO_ENABLED=0 go build $(GO_TAGS) -o "$(PERF_DIR)/library" ./cmd/lens-library

perf-browser: perf-browser-bin
	node internal/perf/testdata/browser.mjs "$(PERF_DIR)"

RUNS ?= 5
perf-samples: perf-window-bin perf-browser-bin
	python3 internal/perf/testdata/samples.py "$(PERF_DIR)" "$(RUNS)"

wasm:
	@mkdir -p $(BUILD)/wasm
	GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -o $(BUILD)/wasm/lens.wasm ./cmd/pairti-lense
	cp -f "$$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/pairti-lense/web/index.html $(BUILD)/wasm/

wasm-serve: export LIBRARY := $(LIBRARY)
wasm-serve: wasm
	CGO_ENABLED=0 go build $(GO_TAGS) -o $(BUILD)/lens-library ./cmd/lens-library
	$(BUILD)/lens-library -repo "$$LIBRARY" -assets $(BUILD)/wasm

# The website is static files in web/. "Building" it is the hosting check.
# Deploys use your own `firebase login`; nothing on GitHub can deploy it.
.PHONY: website website-serve website-preview website-publish website-rollback website-indexnow website-images website-lighthouse
website:
	./scripts/check-hosting.sh

website-serve: website
	python3 -m http.server -b 127.0.0.1 -d web 8090

website-preview: website
	@test -n "$(CHANNEL)" || { echo "usage: make website-preview CHANNEL=<name>" >&2; exit 1; }
	./scripts/preview "$(CHANNEL)"

website-publish: website
	./scripts/publish

website-rollback:
	./scripts/rollback

website-indexnow:
	./scripts/indexnow

website-images:
	./scripts/website-images

website-lighthouse:
	./scripts/lighthouse $(or $(URL),https://lens.pairti.com.au/) $(if $(URL),preview,live)

$(ICON_ICNS): $(ICON_PNG)
	@mkdir -p $(ICONSET)
	sips -z 16 16 $(ICON_PNG) --out $(ICONSET)/icon_16x16.png >/dev/null
	sips -z 32 32 $(ICON_PNG) --out $(ICONSET)/icon_16x16@2x.png >/dev/null
	sips -z 32 32 $(ICON_PNG) --out $(ICONSET)/icon_32x32.png >/dev/null
	sips -z 64 64 $(ICON_PNG) --out $(ICONSET)/icon_32x32@2x.png >/dev/null
	sips -z 128 128 $(ICON_PNG) --out $(ICONSET)/icon_128x128.png >/dev/null
	sips -z 256 256 $(ICON_PNG) --out $(ICONSET)/icon_128x128@2x.png >/dev/null
	sips -z 256 256 $(ICON_PNG) --out $(ICONSET)/icon_256x256.png >/dev/null
	sips -z 512 512 $(ICON_PNG) --out $(ICONSET)/icon_256x256@2x.png >/dev/null
	sips -z 512 512 $(ICON_PNG) --out $(ICONSET)/icon_512x512.png >/dev/null
	sips -z 1024 1024 $(ICON_PNG) --out $(ICONSET)/icon_512x512@2x.png >/dev/null
	iconutil -c icns $(ICONSET) -o $(ICON_ICNS)

app: binary $(ICON_ICNS)
	@mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	cp $(BUILD)/$(BINARY) "$(APP)/Contents/MacOS/$(BINARY)"
	cp $(ICON_ICNS) "$(APP)/Contents/Resources/AppIcon.icns"
	cp -f doc/editor-keymap.md doc/mcp-setup.md "$(APP)/Contents/Resources/"
	@mkdir -p "$(APP)/Contents/Resources/licenses"
	cp -f cmd/lens-bundle-tools/licenses/* "$(APP)/Contents/Resources/licenses/"
	CGO_ENABLED=0 go run $(GO_TAGS) ./cmd/lens-bundle-tools "$(APP)/Contents"
	@set -e; for tool in typst pandoc pdftoppm; do \
		bin="$(APP)/Contents/MacOS/$$tool"; \
		case "$$(go env GOARCH)" in arm64) cpu=arm64;; amd64) cpu=x86_64;; *) exit 1;; esac; \
		lipo "$$bin" -verify_arch "$$cpu"; \
		deps=$$(otool -L "$$bin"); \
		printf '%s\n' "$$deps" | awk 'NR > 1 && $$1 !~ /^\/(usr\/lib|System\/Library)\// { print "external dependency:", $$0; exit 1 }'; \
		codesign --force --sign - "$$bin"; \
	done
	@printf '%s\n' \
		'<?xml version="1.0" encoding="UTF-8"?>' \
		'<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">' \
		'<plist version="1.0"><dict>' \
		'<key>CFBundleName</key><string>$(APP_NAME)</string>' \
		'<key>CFBundleDisplayName</key><string>$(APP_NAME)</string>' \
		'<key>CFBundleIdentifier</key><string>$(BUNDLE_ID)</string>' \
		'<key>CFBundleExecutable</key><string>$(BINARY)</string>' \
		'<key>CFBundlePackageType</key><string>APPL</string>' \
		'<key>CFBundleShortVersionString</key><string>$(VERSION)</string>' \
		'<key>CFBundleVersion</key><string>1</string>' \
		'<key>CFBundleIconFile</key><string>AppIcon</string>' \
		'<key>CFBundleDocumentTypes</key><array><dict><key>CFBundleTypeName</key><string>Markdown document</string><key>CFBundleTypeRole</key><string>Editor</string><key>LSHandlerRank</key><string>Alternate</string><key>LSItemContentTypes</key><array><string>net.daringfireball.markdown</string></array></dict></array>' \
		'<key>UTImportedTypeDeclarations</key><array><dict><key>UTTypeIdentifier</key><string>net.daringfireball.markdown</string><key>UTTypeConformsTo</key><array><string>public.plain-text</string></array><key>UTTypeTagSpecification</key><dict><key>public.filename-extension</key><array><string>md</string><string>markdown</string></array></dict></dict></array>' \
		'<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>' \
		'<key>LSMinimumSystemVersion</key><string>12.0</string>' \
		'<key>NSHighResolutionCapable</key><true/>' \
		'</dict></plist>' \
		> "$(APP)/Contents/Info.plist"
	plutil -lint "$(APP)/Contents/Info.plist"
	codesign --force --sign - "$(APP)"
	codesign --verify --strict --deep "$(APP)"
	@mkdir -p "$(HOME)/Applications"
	rm -rf "$(DEST)"
	mv -f "$(APP)" "$(DEST)"
	codesign --force --sign - "$(DEST)"
	@mdimport "$(DEST)" >/dev/null 2>&1 || true
	@printf '\n  Installed %s\n  Spotlight: %s\n\n' "$(DEST)" "$(APP_NAME)"

clean:
	rm -rf $(BUILD)
