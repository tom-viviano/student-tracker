.PHONY: run build dist test clean

run:
	go run .

build:
	go build -o student-tracker .

test:
	go vet ./...
	go test ./...

# Cross-compile for every target. Pure-Go SQLite means no C toolchain is
# needed. -H=windowsgui stops Windows opening a console window on double-click.
dist:
	GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/student-tracker-mac-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/student-tracker-mac-intel .
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/student-tracker.exe .

clean:
	rm -rf dist student-tracker
