BINARY_NAME=tinkit
BUILD_DIR=dist
GO=go

.PHONY: build test lint clean

build:
	$(GO) build -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/tinkit

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...

clean:
	rm -rf $(BUILD_DIR)
