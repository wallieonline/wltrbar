BIN     := wltrbar
DEV_BIN := wltrbar-dev
PREFIX  ?= /usr/local
DESTDIR ?=

PROTOCOLS := xdg-shell wlr-layer-shell-unstable-v1 wlr-foreign-toplevel-management-unstable-v1
PROTO_GEN := $(foreach p,$(PROTOCOLS),wayland/$(p)-client.h wayland/$(p)-protocol.c)

.PHONY: all build dev test vet run run-dev protocols install uninstall clean clean-protocols

all: build

# Small release build: stripped, no local paths
build: $(PROTO_GEN)
	go build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/wltrbar

# Development build: symbols and debug info kept, optimizations/inlining off for debuggers
dev: $(PROTO_GEN)
	go build -gcflags="all=-N -l" -o $(DEV_BIN) ./cmd/wltrbar

test: $(PROTO_GEN)
	go test ./...

vet: $(PROTO_GEN)
	go vet ./...

run: build
	./$(BIN)

run-dev: dev
	./$(DEV_BIN)

protocols: $(PROTO_GEN)

wayland/%-client.h: protocol/%.xml
	@mkdir -p $(@D)
	wayland-scanner client-header $< $@

wayland/%-protocol.c: protocol/%.xml
	@mkdir -p $(@D)
	wayland-scanner private-code $< $@

install: build
	install -Dm755 $(BIN) $(DESTDIR)$(PREFIX)/bin/$(BIN)

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/$(BIN)

clean:
	rm -f $(BIN) $(DEV_BIN)

clean-protocols:
	rm -f $(PROTO_GEN)
