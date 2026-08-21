BINARY_NAME=tinkit
BUILD_DIR=dist
GO=go
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
LDFLAGS=-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)

PLATFORMS=linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

# release, checksums and clean use POSIX shell constructs and are meant to run
# under sh (CI, macOS, Linux, or Git Bash / WSL on Windows). build, test and
# lint are single commands and run anywhere.
.PHONY: build test lint clean release checksums

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/tinkit

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...

clean:
	rm -rf $(BUILD_DIR)

# Release assets deliberately carry no version in their filenames. The README
# hands people
# `releases/latest/download/tinkit-linux-amd64`, which only resolves if the
# asset name is stable across releases; the version travels in the tag and is
# compiled into the binary via -X main.version. Naming the files
# tinkit-$(VERSION)-linux-amd64 made every documented install command 404.
#
# go build creates the output directory itself, so there is no mkdir here -- the
# `mkdir -p` this recipe used to start with created a literal `-p` directory
# whenever make fell through to cmd.exe on Windows.
release: clean
	@echo "Building for $(VERSION) ($(COMMIT))..."
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; \
		arch=$${platform#*/}; \
		ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		output=$(BUILD_DIR)/$(BINARY_NAME)-$$os-$$arch$$ext; \
		echo "  $$os/$$arch..."; \
		GOOS=$$os GOARCH=$$arch $(GO) build -ldflags "$(LDFLAGS)" -o $$output ./cmd/tinkit; \
	done
	@echo "Done. Binaries in $(BUILD_DIR)/"

# sha256sum is coreutils; macOS ships shasum instead.
checksums:
	@cd $(BUILD_DIR) && \
		if command -v sha256sum >/dev/null 2>&1; then \
			sha256sum $(BINARY_NAME)-* > checksums.txt; \
		else \
			shasum -a 256 $(BINARY_NAME)-* > checksums.txt; \
		fi
	@echo "Checksums written to $(BUILD_DIR)/checksums.txt"
