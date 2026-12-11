.PHONY: run build dist dist-windows dist-mac test clean

VERSION ?= 0.1.1

run:
	go run .

build:
	go build -o student-tracker .

test:
	go vet ./...
	go test ./...

# Everything that goes on a release. Pure-Go SQLite means no C toolchain is
# needed to cross-compile. dist-mac needs a Mac (lipo, codesign, hdiutil).
dist: dist-windows dist-mac

# -H=windowsgui stops Windows opening a console window on double-click.
dist-windows:
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/student-tracker.exe .

dist-mac:
	bash packaging/mac/build.sh $(VERSION)

clean:
	rm -rf dist student-tracker
