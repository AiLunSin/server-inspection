GO ?= go
ifeq ($(OS),Windows_NT)
BIN := sip.exe
else
BIN := sip
endif

.PHONY: build demo test race gate acceptance dist clean

build:
	CGO_ENABLED=0 $(GO) build -trimpath -o dist/$(BIN) ./cmd/sip

demo: build
	./dist/$(BIN) --demo

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

gate:
	bash ../scripts/gate.sh

acceptance:
	bash ../scripts/acceptance.sh

dist:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -o dist/sip-linux-amd64 ./cmd/sip
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -o dist/sip-windows-amd64.exe ./cmd/sip
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build -trimpath -o dist/sip-darwin-arm64 ./cmd/sip

clean:
	rm -rf dist