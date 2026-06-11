BINARY := quiver
BUILD_DIR := bin

.PHONY: build test lint registry-gen registry-check clean

build:
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/quiver

test:
	go test ./...

lint:
	go vet ./...

registry-gen: build
	./$(BUILD_DIR)/$(BINARY) registry gen ./marketplace

registry-check: build
	./$(BUILD_DIR)/$(BINARY) registry check ./marketplace

clean:
	rm -rf $(BUILD_DIR)
