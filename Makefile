# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
BINARY_NAME=wixoss-crawl
MAIN_FILE=main.go

# Build parameters
OUTPUT_DIR=output

.PHONY: all build clean run help

all: build

build:
	$(GOBUILD) -o $(BINARY_NAME) $(MAIN_FILE)

clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME)
	rm -rf $(OUTPUT_DIR)

run: build
	$(BINARY_NAME)

help:
	@echo "Usage:"
	@echo "  make build         - Build the binary"
	@echo "  make clean         - Remove binary and output directory"
	@echo "  make run           - Build and run with default parameters"
	@echo "  make help          - Show this help message"
