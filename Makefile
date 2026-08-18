BINARY_NAME=tinkit
BUILD_DIR=dist
GO=go
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
LDFLAGS=-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)

PLATFORMS=linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: build test lint clean release checksums

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/tinkit

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...

clean:
	rm -rf $(BUILD_DIR)

release: clean
	@echo "Building for $(VERSION) ($(COMMIT))..."
	@mkdir -p $(BUILD_DIR)
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; \
		arch=$${platform#*/}; \
		ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		output=$(BUILD_DIR)/$(BINARY_NAME)-$(VERSION)-$$os-$$arch$$ext; \
		echo "  $$os/$$arch..."; \
		GOOS=$$os GOARCH=$$arch $(GO) build -ldflags "$(LDFLAGS)" -o $$output ./cmd/tinkit; \
	done
	@echo "Done. Binaries in $(BUILD_DIR)/"

checksums:
	@cd $(BUILD_DIR) && sha256sum $(BINARY_NAME)-* > checksums.txt
	@echo "Checksums written to $(BUILD_DIR)/checksums.txt"
