VERSION ?= 0.3.2
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test release install app clean

build:            ## build for this machine -> bin/macflock
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/macflock ./cmd/macflock

test:
	go vet ./...
	go test -race ./...

release: test app ## everything a GitHub release needs -> dist/
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/macflock-darwin-arm64 ./cmd/macflock
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/macflock-darwin-amd64 ./cmd/macflock
	cd dist && rm -f macflock-macos-arm64.zip && ditto -c -k --keepParent macflock.app macflock-macos-arm64.zip
	cd dist && shasum -a 256 macflock-macos-arm64.zip macflock-darwin-arm64 macflock-darwin-amd64 > SHA256SUMS
	@echo
	@echo "  publish with:"
	@echo "  gh release create v$(VERSION) dist/macflock-macos-arm64.zip dist/macflock-darwin-arm64 dist/macflock-darwin-amd64 dist/SHA256SUMS --title v$(VERSION) --generate-notes"

app:              ## the menu bar app, with the macflock binary inside -> dist/macflock.app
	VERSION=$(VERSION) scripts/build-app.sh

install: build    ## copy to /usr/local/bin
	install -m 0755 bin/macflock /usr/local/bin/macflock

clean:
	rm -rf bin dist
