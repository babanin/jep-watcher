.PHONY: build run clean test lint deps

BINARY_NAME=jep-watcher
BUILD_DIR=bin

build:
	@echo "Building..."
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/jep-watcher

run: build
	@echo "Running..."
	./$(BUILD_DIR)/$(BINARY_NAME)

run-debug: build
	@echo "Running with debug logging..."
	./$(BUILD_DIR)/$(BINARY_NAME) -debug

clean:
	@echo "Cleaning..."
	rm -rf $(BUILD_DIR)
	rm -rf data/

test:
	@echo "Running tests..."
	go test -v ./...

lint:
	@echo "Linting..."
	golangci-lint run

deps:
	@echo "Downloading dependencies..."
	go mod download
	go mod tidy

# Development helpers
.PHONY: check-env
check-env:
	@echo "Checking required environment variables..."
	@test -n "$$TELEGRAM_BOT_TOKEN" || (echo "TELEGRAM_BOT_TOKEN is not set" && exit 1)
	@test -n "$$TELEGRAM_CHAT_ID" || (echo "TELEGRAM_CHAT_ID is not set" && exit 1)
	@test -n "$$CLAUDE_API_KEY" || (echo "CLAUDE_API_KEY is not set" && exit 1)
	@echo "All required environment variables are set!"
