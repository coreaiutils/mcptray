BINARY := bin/mcptray
LDFLAGS := -s -w

.PHONY: build test test-race vet lint e2e bundle-linux bundle-darwin bundle-all clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY) .

test:
	go test -count=1 ./...

test-race:
	go test -race -count=1 ./...

vet:
	go vet ./...
	go tool mygo vet .

lint: vet

e2e:
	bash ./scripts/e2e_verify.sh

bundle-linux:
	go tool mygo build -platform linux/amd64,linux/arm64

bundle-darwin:
	go tool mygo build -platform darwin/universal

bundle-all:
	go tool mygo build -platform linux/amd64,darwin/universal

clean:
	rm -rf bin build
