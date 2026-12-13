OUT_DIR := dist
LDFLAGS := -s -w

.PHONY: all test build-all clean

all: build-all

test:
	go test -v ./...
	GOOS=windows GOARCH=amd64 go vet ./...
	GOOS=windows GOARCH=386 go vet ./...

build-all:
	bash ./build.sh

clean:
	rm -rf $(OUT_DIR)
