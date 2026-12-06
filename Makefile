# Pairti Lens. The default target prints this list.
APP_NAME := Lens
BINARY := pairti-lense
BUNDLE_ID := pairti.lens
VERSION := 0.4.1
BUILD := build
GO_TAGS := -tags nofakecgo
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
	@printf '  %-10s %s\n' help 'show this list'
	@printf '  %-10s %s\n' binary 'build the executable into $(BUILD)/$(BINARY)'
	@printf '  %-10s %s\n' test 'run the Go test suite'
	@printf '  %-10s %s\n' wasm 'build the browser editor into $(BUILD)/wasm/'
	@printf '  %-10s %s\n' wasm-serve 'serve the Git library on localhost:8081 (LIBRARY defaults to this checkout)'
	@printf '  %-10s %s\n' app 'build $(APP_NAME).app, sign it, and install it for Spotlight'
	@printf '  %-10s %s\n' clean 'remove $(BUILD)/'
	@printf '  Spotlight name: $(APP_NAME)\n'
	@printf '  Installed at:   $(DEST)\n\n'

# gg v0.52.6 can place glyphs on four textures. Apply the native multi-page
# draw fix to a private copy until the pinned release includes it.
GG_PATCH := patches/gg-v0.52.6-glyph-pages.patch
GG_WORK := $(abspath $(BUILD)/renderer-$(shell cat $(GG_PATCH) patches/prepare-renderer.py go.mod | shasum -a 256 | cut -c1-16)/go.work)

binary test: export GOWORK := $(GG_WORK)
binary test: | $(GG_WORK)

$(GG_WORK):
	python3 patches/prepare-renderer.py "$(@D)" "$(GG_PATCH)"

binary:
	@mkdir -p $(BUILD)
	CGO_ENABLED=0 go build $(GO_TAGS) -o $(BUILD)/$(BINARY) ./cmd/pairti-lense

test:
	CGO_ENABLED=0 go test $(GO_TAGS) ./...

wasm:
	@mkdir -p $(BUILD)/wasm
	GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -o $(BUILD)/wasm/lens.wasm ./cmd/pairti-lense
	cp -f "$$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/pairti-lense/web/index.html $(BUILD)/wasm/

wasm-serve: export LIBRARY := $(LIBRARY)
wasm-serve: wasm
	CGO_ENABLED=0 go build $(GO_TAGS) -o $(BUILD)/lens-library ./cmd/lens-library
	$(BUILD)/lens-library -repo "$$LIBRARY" -assets $(BUILD)/wasm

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
