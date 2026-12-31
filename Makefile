JOBS ?= 24
VERSION ?= snapshot
export VERSION
export GOWORK := off
export GOFLAGS := -buildvcs=false
unexport REDDESK_LIVE
GO := go
PAR := -p $(JOBS)
BUILD := $(GO) build $(PAR) -trimpath
APP := ./cmd/reddesk
HEAD_TAGS := dev mock vivahead

.PHONY: bench help build run dev dev-live dev-build mock-build head windows-build test test-dev headless race vet fmt-check boundary check package package-windows package-macos deb release-assets release-tag
help:
	@echo 'make dev             launch the local mock desktop'
	@echo 'make dev-live        launch the development desktop with real login'
	@echo 'make build           build bin/reddesk (release profile)'
	@echo 'make head            build bin/reddesk-head for Viva automation'
	@echo 'make check           run offline checks and build all profiles'
	@echo 'make bench           benchmark search, rich text and image decoding'
	@echo 'make package         create Linux amd64 archive in dist/'
	@echo 'make package-windows create Windows amd64 archive in dist/'
	@echo 'make package-macos   create a native macOS DMG in dist/'
	@echo 'make deb             build a Debian package with desktop entry and icon'
	@echo 'make release-assets  build Linux tar.gz, deb, and Windows zip in dist/'
	@echo 'make release-tag VERSION=vX.Y.Z SIGNING_KEY_FILE=...   create local signed release tag'

build:
	@bash tools/version.sh
	CGO_ENABLED=0 GOAMD64=v1 $(BUILD) -ldflags="-s -w -X reddesk/internal/buildinfo.Version=$$VERSION" -o bin/reddesk $(APP)
	@test "$$(bin/reddesk -version)" = "RedDesk $$VERSION"
run: build
	./bin/reddesk
dev-build:
	$(BUILD) -tags dev -o bin/reddesk-dev $(APP)
mock-build:
	$(BUILD) -tags 'dev mock' -o bin/reddesk-mock $(APP)
head:
	$(BUILD) -tags '$(HEAD_TAGS)' -o bin/reddesk-head $(APP)
windows-build:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOAMD64=v1 $(BUILD) -ldflags="-s -w -H=windowsgui -X reddesk/internal/buildinfo.Version=$$VERSION" -o bin/reddesk-check.exe $(APP) && rm -f bin/reddesk-check.exe
dev: mock-build
	./bin/reddesk-mock
dev-live: dev-build
	./bin/reddesk-dev

bench:
	$(GO) test $(PAR) -run "^NoTests" -bench "LocalFilter|MediaCacheHits|RichText|DecodeLargePNG" -benchmem -benchtime=500ms -count=3 ./internal/workbench ./internal/ui
test:
	$(GO) test $(PAR) ./...
test-dev:
	$(GO) test $(PAR) -tags dev ./...
headless:
	$(GO) test $(PAR) -count=1 -tags '$(HEAD_TAGS)' ./internal/ui ./tools/mockserver ./internal/datadir
race:
	$(GO) test $(PAR) -race ./...
vet:
	$(GO) vet $(PAR) ./...
	$(GO) vet $(PAR) -tags '$(HEAD_TAGS)' ./...
fmt-check:
	@files="$$(gofmt -l cmd internal tools)" && { test -z "$$files" || { echo "$$files"; exit 1; }; }
boundary:
	@bash tools/check-boundary.sh
check: fmt-check boundary vet race test-dev headless build dev-build mock-build head windows-build
	go mod verify
package: boundary build
	@bash tools/package.sh
package-windows: boundary
	@bash tools/package-windows.sh
package-macos: boundary
	@JOBS=$(JOBS) bash tools/package-macos.sh
deb: package
	@bash tools/deb.sh
release-assets: deb package-windows
release-tag: release-assets
	@bash tools/sign.sh tag
