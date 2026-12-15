# Bobcine — Bauen und Ausliefern
#
# make            baut Bobcine für diesen Rechner
# make relay      baut den Vermittler für den Fernzugriff
# make helfer     baut den Umwandlungs-Helfer für Windows und Linux
# make test       alle Tests
# make run        startet Bobcine mit einem Datenordner im Projekt
# make docker     baut die Docker-Abbilder
# make release    baut für alle Plattformen (braucht Cross-Compiler, s.u.)

VERSION ?= 0.1.0
LDFLAGS  = -s -w -X main.version=$(VERSION)
GOFLAGS  = -mod=vendor -trimpath

BIN     = bobcine
RELAY   = bobcine-relay
HELFER  = bobcine-helfer
DIST    = dist

.PHONY: all relay helfer test run tidy clean docker release help

all: $(BIN)

$(BIN):
	CGO_ENABLED=1 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/bobcine
	@echo "Fertig: ./$(BIN) ($$(du -h $(BIN) | cut -f1)) — Oberfläche ist mit drin."

# Der Vermittler braucht weder SQLite noch FFmpeg — darum ohne cgo, und
# damit läuft er auf jeder Linux-Maschine, egal wie alt deren Bibliotheken
# sind.
relay: $(RELAY)

$(RELAY):
	CGO_ENABLED=0 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(RELAY) ./cmd/bobcine-relay
	@echo "Fertig: ./$(RELAY) ($$(du -h $(RELAY) | cut -f1)) — läuft auf dem Mietserver."

# Der Umwandlungs-Helfer rechnet auf einem zweiten Rechner alte Filme neu
# (docs/entwicklung/umwandlungs-helfer.md). Ohne cgo, darum ohne
# C-Übersetzer für alle drei Plattformen baubar. Die Windows-Fassung
# liefert die Windows-App mit (samt ffmpeg.exe und ffprobe.exe daneben).
HELFER_ZIELE = windows/amd64 linux/amd64 linux/arm64

helfer:
	@mkdir -p $(DIST)
	@for ziel in $(HELFER_ZIELE); do \
		os=$${ziel%/*}; arch=$${ziel#*/}; endung=""; \
		[ "$$os" = windows ] && endung=".exe"; \
		echo "→ $$os/$$arch"; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" \
			-o $(DIST)/$(HELFER)-$$os-$$arch$$endung ./cmd/bobcine-helfer || exit 1; \
	done
	@ls -lh $(DIST)/$(HELFER)-*

test:
	go test $(GOFLAGS) ./...

run: $(BIN)
	./$(BIN) --data ./bobcine-data --addr :8097 -v

tidy:
	go mod tidy && go mod vendor

clean:
	rm -rf $(BIN) $(RELAY) $(DIST) bobcine-data

# Vom Wurzelverzeichnis aus bauen, damit LICENSE und die Liste der
# Drittsoftware mit ins Abbild kommen.
docker:
	docker build -f Dockerfile -t bobcine:$(VERSION) -t bobcine:latest ..
	docker build -f Dockerfile.relay -t bobcine-relay:$(VERSION) -t bobcine-relay:latest ..

# ---------------------------------------------------------------- Ausliefern
#
# Bobcine bindet SQLite über C ein. Das macht den Server schnell und sparsam,
# heisst aber: für eine andere Plattform braucht es deren C-Übersetzer.
#
# Der bequemste Weg ist Zig — ein Programm, das für alle Ziele übersetzen
# kann (https://ziglang.org/download/). Ist es installiert, genügt:
#
#     make release
#
# Ohne Zig baut `make` die Fassung für diesen Rechner, und das Docker-Abbild
# deckt Linux auf amd64 und arm64 ab.

ZIG := $(shell command -v zig 2>/dev/null)

# Gebaut wird in einen eigenen Ordner je Plattform, und daraus wird ein
# Paket mit Lizenz, Drittsoftware-Liste und Lesemich. Eine nackte
# Binärdatei wäre gegen die Lizenzen der eingebauten Bibliotheken (MIT,
# BSD): deren Hinweise müssen jede Kopie begleiten.
define build_target
	@echo "→ $(1)/$(2)"
	@mkdir -p $(DIST)/$(BIN)-$(1)-$(2)
	@GOOS=$(1) GOARCH=$(2) CGO_ENABLED=1 CC="$(3)" \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/$(BIN)-$(1)-$(2)/$(BIN)$(4) ./cmd/bobcine
	@GOOS=$(1) GOARCH=$(2) CGO_ENABLED=0 \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/$(BIN)-$(1)-$(2)/$(RELAY)$(4) ./cmd/bobcine-relay
	@cp ../LICENSE ../README.md ../THIRD_PARTY.md ../DRITTSOFTWARE.md $(DIST)/$(BIN)-$(1)-$(2)/
	@cp -R ../lizenztexte $(DIST)/$(BIN)-$(1)-$(2)/
	@cd $(DIST) && tar czf $(BIN)-$(1)-$(2).tar.gz $(BIN)-$(1)-$(2) && rm -rf $(BIN)-$(1)-$(2)
endef

release:
ifndef ZIG
	@echo "Für mehrere Plattformen wird Zig gebraucht: https://ziglang.org/download/"
	@echo "Ohne Zig: 'make' baut für diesen Rechner, 'make docker' für Linux."
	@exit 1
endif
	$(call build_target,linux,amd64,zig cc -target x86_64-linux-musl,)
	$(call build_target,linux,arm64,zig cc -target aarch64-linux-musl,)
	$(call build_target,linux,arm,zig cc -target arm-linux-musleabihf,)
	$(call build_target,darwin,arm64,zig cc -target aarch64-macos,)
	$(call build_target,darwin,amd64,zig cc -target x86_64-macos,)
	$(call build_target,windows,amd64,zig cc -target x86_64-windows-gnu,.exe)
	@cd $(DIST) && for f in *.tar.gz; do sha256sum "$$f" >> pruefsummen.txt; done
	@echo; ls -lh $(DIST)

help:
	@sed -n '2,9p' Makefile | sed 's/^# \?//'
