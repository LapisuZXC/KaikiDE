# KaikiDE Makefile: all Go binaries (kaiki, kaikid) build with CGO_ENABLED=0; pretty GUI runs via Quickshell QML.
GO            ?= go
DESTDIR       ?=
PREFIX        ?= $(HOME)/.local
BINDIR        ?= $(PREFIX)/bin
TOOLS_BIN     ?= $(shell $(GO) env GOPATH)/bin
GOLANGCI_LINT ?= $(TOOLS_BIN)/golangci-lint
GO_ARCH_LINT  ?= $(TOOLS_BIN)/go-arch-lint
GOVULNCHECK   ?= $(TOOLS_BIN)/govulncheck

include tools.mk

TEST_RUNNER ?= $(GO) test
TEST_FLAGS  ?=
LINT_FLAGS  ?=

COVER_FLAGS := -covermode=atomic -coverpkg=./internal/...

SHELL_DIR ?= $(HOME)/.config/quickshell/kaiki

# The build version (scripts/version.sh): the release on a clean tag, else
# <tag>.r<commits>.g<hash>[.dirty], so two different builds never share one.
VERSION ?= $(shell ./scripts/version.sh 2>/dev/null || echo 0.0.0-dev)
LDFLAGS := -X github.com/LapisuZXC/KaikiDE/internal/app.Version=$(VERSION)

.DEFAULT_GOAL := help

QSB ?= /usr/lib/qt6/bin/qsb

QMLLINT   ?= /usr/lib/qt6/bin/qmllint
QML_FILES := $(wildcard shell/*.qml packaging/sddm/kaiki/*.qml)
QMLCHECK  := CGO_ENABLED=0 $(GO) run ./tools/qmlcheck -qmllint $(QMLLINT)

.PHONY: shaders effects shell-parts sounds install-sounds script-test help build install install-pkg install-shell install-wallpapers smoke vet lint arch-lint qml-lint qml-baseline test monitor-test monitor measure test-integration coverage govulncheck check tools clean

## help: list available targets
help:
	@printf 'KaikiDE (kaiki)\n\nUsage: make <target>\n\n'
	@grep -hE '^## [-a-zA-Z0-9_/]+: ' $(MAKEFILE_LIST) | sed 's/^## //' | \
		awk '{ i = index($$0, ": "); name = substr($$0, 1, i - 1); desc = substr($$0, i + 2); \
			if (system("[ -t 1 ]") == 0) printf "  \033[36m%-18s\033[0m %s\n", name, desc; else printf "  %-18s %s\n", name, desc }'

## build: build CGO-free bin/kaiki and bin/kaikid
build:
	CGO_ENABLED=0 $(GO) build -ldflags "$(LDFLAGS)" -o bin/kaiki ./cmd/kaiki
	CGO_ENABLED=0 $(GO) build -ldflags "$(LDFLAGS)" -o bin/kaikid ./cmd/kaikid

## install: build and install kaiki, kaikid, built-in wallpapers and the sound theme
install: build install-wallpapers install-sounds
	install -Dm755 bin/kaiki $(BINDIR)/kaiki
	install -Dm755 bin/kaikid $(BINDIR)/kaikid
	install -Dm755 scripts/repair.sh $(PREFIX)/lib/kaiki/repair.sh

## install-pkg: install binaries, Quickshell QML, wallpapers, and systemd user units into $(DESTDIR)
install-pkg: build
	install -Dm755 bin/kaiki $(DESTDIR)/usr/bin/kaiki
	install -Dm755 bin/kaikid $(DESTDIR)/usr/bin/kaikid
	install -Dm755 scripts/repair.sh $(DESTDIR)/usr/lib/kaiki/repair.sh
	install -dm755 $(DESTDIR)/etc/xdg/quickshell/kaiki
	install -Dm644 shell/*.qml $(DESTDIR)/etc/xdg/quickshell/kaiki/
	install -Dm644 shell/shaders/*.qsb -t $(DESTDIR)/etc/xdg/quickshell/kaiki/shaders/
	for dir in configs/wallpapers/*/; do \
		theme=$$(basename "$$dir"); \
		install -dm755 $(DESTDIR)/usr/share/kaiki/wallpapers/$$theme; \
		install -Dm644 "$$dir"* $(DESTDIR)/usr/share/kaiki/wallpapers/$$theme/; \
	done
	$(call install_sounds,$(DESTDIR)/usr/share)
	install -Dm644 packaging/sddm/kaiki/* -t $(DESTDIR)/usr/share/sddm/themes/kaiki/
	ln -sfn /var/lib/kaiki/login/theme.conf $(DESTDIR)/usr/share/sddm/themes/kaiki/theme.conf.user
	install -Dm644 packaging/sddm/kaiki.conf $(DESTDIR)/usr/share/kaiki/sddm.conf
	install -Dm644 packaging/systemd/kaikid.service $(DESTDIR)/usr/lib/systemd/user/kaikid.service
	install -Dm644 packaging/systemd/kaiki-shell.service $(DESTDIR)/usr/lib/systemd/user/kaiki-shell.service

## install-shell: install Quickshell QML files into $(SHELL_DIR)
install-shell:
	mkdir -p $(SHELL_DIR)/shaders
	install -Dm644 shell/*.qml $(SHELL_DIR)/
	install -Dm644 shell/shaders/*.qsb $(SHELL_DIR)/shaders/

## shaders: rebuild shell/shaders/*.qsb from the .frag sources (needs qt6-shadertools)
shaders:
	for f in shell/shaders/*.frag; do $(QSB) --qt6 -o "$$f.qsb" "$$f" || exit 1; done
	cd shell/shaders && sha256sum *.frag > sources.sha256

## effects: compile the gaze window effects (needs the toolchain `kaiki anim build-hyprimate` downloads)
HYPRIMATE_DIR ?= $(HOME)/.local/share/kaiki/hyprimate
WASI_SDK ?= $(HYPRIMATE_DIR)/toolchain/wasi-sdk
effects:
	cd internal/anim/gaze && for e in open close move resize; do \
		$(WASI_SDK)/bin/clang --target=wasm32-wasi --sysroot=$(WASI_SDK)/share/wasi-sysroot -O2 -ffreestanding -nostartfiles \
			-Wall -Wextra -Werror -I $(HYPRIMATE_DIR)/src/sdk/include src/$$e.c -o $$e.wasm \
			-Wl,--no-entry -Wl,--export-memory -Wl,--gc-sections -Wl,--strip-all && chmod 644 $$e.wasm || exit 1; \
	done
	cd internal/anim/gaze/src && sha256sum *.h *.c > sources.sha256

## shell-parts: write shell/PartsCatalog.qml from the registry of parts (internal/feature)
shell-parts:
	CGO_ENABLED=0 $(GO) run ./tools/shellparts

## sounds: render the bundled sound theme into configs/sounds with tools/soundgen (pure Go)
sounds:
	CGO_ENABLED=0 $(GO) run ./tools/soundgen -out configs/sounds

# Install the bundled sound themes under $(1)/sounds/<theme>. They are
# KaikiDE's own files, so an update replaces them; sources.sha256 is a
# repository check and stays behind.
define install_sounds
	for dir in configs/sounds/*/; do \
		theme=$$(basename "$$dir"); \
		install -Dm644 "$$dir"index.theme "$(1)/sounds/$$theme/index.theme"; \
		install -Dm644 "$$dir"stereo/* -t "$(1)/sounds/$$theme/stereo/"; \
	done
endef

## install-sounds: install the bundled sound theme into ~/.local/share/sounds
install-sounds:
	$(call install_sounds,$(HOME)/.local/share)

## install-wallpapers: install built-in OSS wallpapers into empty user theme dirs
install-wallpapers:
	for dir in configs/wallpapers/*/; do \
		theme=$$(basename "$$dir"); \
		dest="$(HOME)/.local/share/kaiki/wallpapers/$$theme"; \
		install -dm755 "$$dest"; \
		if [ -z "$$(find "$$dest" -maxdepth 1 -type f 2>/dev/null)" ]; then \
			install -Dm644 "$$dir"* "$$dest/"; \
		fi; \
	done

## smoke: build and run live binary CLI + daemon IPC smoke test
smoke: build
	./scripts/smoke.sh ./bin

## vet: run go vet across the repo
vet:
	$(GO) vet ./...

## lint: run golangci-lint
lint:
	$(GOLANGCI_LINT) run $(LINT_FLAGS) ./...

## arch-lint: check module boundaries via go-arch-lint
arch-lint:
	$(GO_ARCH_LINT) check

## qml-lint: check the QML with qmllint against tools/qmlcheck/baseline.txt (QML_REQUIRE=1: fail without Quickshell)
qml-lint:
	$(QMLCHECK) $(if $(QML_REQUIRE),-require) $(QML_FILES)

## qml-baseline: write the known QML findings anew, after fixing some
qml-baseline:
	$(QMLCHECK) -write $(QML_FILES)

## test: run unit tests with race detector (-race)
test:
	$(TEST_RUNNER) -race $(TEST_FLAGS) ./...

## test-integration: run the integration tests (build tag integration; each brings its own private bus or socket)
test-integration:
	$(TEST_RUNNER) -race -count=1 -tags=integration $(TEST_FLAGS) -run '^TestIntegration' ./...

## coverage: measure coverage across ./internal/...
coverage:
	$(GO) test $(COVER_FLAGS) -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -n 1

## govulncheck: scan code and dependencies for vulnerabilities
govulncheck:
	$(GOVULNCHECK) ./...

## monitor-test: vet and test the kaikid build that tools/monitor runs (build tag monitor)
monitor-test:
	$(GO) vet -tags=monitor ./internal/app ./cmd/kaikid
	$(TEST_RUNNER) -race -count=1 -tags=monitor $(TEST_FLAGS) -run '^TestMonitor' ./internal/app

## monitor: turn monitoring of the desktop's kaikid on or off, with Grafana (SANDBOX=1: a kaikid of its own)
monitor:
	$(GO) run ./tools/monitor toggle $(if $(SANDBOX),--sandbox)

## measure: measure kaikid and print a report (LIVE=1: the desktop's kaikid)
measure:
	$(GO) run ./tools/monitor measure $(if $(LIVE),--live)

## script-test: test the release helper scripts and check CHANGELOG.md against pkgver
script-test:
	./scripts/tests/run.sh
	./scripts/check-changelog.sh

## check: run full pre-commit checks (vet, lint, arch-lint, qml-lint, test, monitor-test, script-test)
check: vet lint arch-lint qml-lint test monitor-test script-test

# Install tool of pinned version matching current Go toolchain.
define ensure
@bin="$(TOOLS_BIN)/$(1)"; \
if [ "$$($(GO) version -m "$$bin" 2>/dev/null | awk '$$1=="mod"{print $$3}')" = "$(2)" ] \
	&& [ "$$($(GO) version -m "$$bin" 2>/dev/null | sed -n '1s/^.*: //p')" = "$$($(GO) env GOVERSION)" ]; then :; \
else echo "install $(1) $(2)"; rm -f "$$bin"; GOBIN="$(TOOLS_BIN)" $(GO) install $(3)@$(2); fi
endef

## tools: install pinned golangci-lint, go-arch-lint, and govulncheck
tools:
	$(call ensure,golangci-lint,$(GOLANGCI_LINT_VERSION),github.com/golangci/golangci-lint/v2/cmd/golangci-lint)
	$(call ensure,go-arch-lint,$(GO_ARCH_LINT_VERSION),github.com/fe3dback/go-arch-lint)
	$(call ensure,govulncheck,$(GOVULNCHECK_VERSION),golang.org/x/vuln/cmd/govulncheck)

## clean: remove local build artifacts
clean:
	rm -rf bin coverage.out coverage.tmp govulncheck.json
