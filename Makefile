.PHONY: build web test check macos windows linux release macos-server

GO_BUILD = go build -trimpath -buildvcs=false -ldflags="-s -w"
RELEASE_BUILD = go build -trimpath -buildvcs=false -ldflags="-s -w -X quizlan/internal/siq.bundledFFmpeg=$(1)"

web:
	npm run build

build: web
	$(GO_BUILD) -o build/knopka .

test: web
	go test -race -count=1 ./...
	go vet ./...

check: test
	npm run check:browser

macos-server: web
	sh packaging/macos/ffmpeg.sh build/ffmpeg/macos
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(call RELEASE_BUILD,ffmpeg) -o build/knopka-macos .

macos: macos-server
	sh packaging/macos/build.sh build/knopka-macos

windows: web
	python3 packaging/ffmpeg.py windows
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(call RELEASE_BUILD,libexec/ffmpeg.exe) -o build/windows/Кнопка.exe .

linux: web
	python3 packaging/ffmpeg.py linux
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(call RELEASE_BUILD,libexec/ffmpeg) -o build/linux/knopka .

release: windows linux macos-server
	python3 packaging/pack.py
	python3 packaging/ffmpeg.py sources
