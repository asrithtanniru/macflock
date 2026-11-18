VERSION ?= 0.2.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test release install clean

build:            ## build for this machine -> bin/macflock
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/macflock ./cmd/macflock

test:
	go vet ./...
	go test -race ./...

release:          ## Apple Silicon + Intel binaries -> dist/
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/macflock-darwin-arm64 ./cmd/macflock
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/macflock-darwin-amd64 ./cmd/macflock

install: build    ## copy to /usr/local/bin
	install -m 0755 bin/macflock /usr/local/bin/macflock

clean:
	rm -rf bin dist
