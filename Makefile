.PHONY: build web test check macos windows linux release

GO_BUILD = go build -trimpath -buildvcs=false -ldflags="-s -w"

web:
	npm run build

build: web
	$(GO_BUILD) -o build/knopka .

test: web
	go test -race -count=1 ./...
	go vet ./...

check: test
	npm run check:browser

macos: web
	$(GO_BUILD) -o build/knopka-macos .
	sh packaging/macos/build.sh build/knopka-macos

windows: web
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO_BUILD) -o build/knopka-windows.exe .

linux: web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO_BUILD) -o build/knopka-linux .

release: windows linux
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO_BUILD) -o build/knopka-macos-arm64 .
	python3 packaging/pack.py
