VERSION ?= dev
ADDON := addon/MonsterJamBiS
DIST := dist

.PHONY: test lua-test go-test bundle companion addon-zip release clean

test: lua-test go-test

lua-test:
	lua5.1 tests/run.lua

# The companion embeds the addon, so it copies it in before every build or test.
bundle:
	rm -rf companion/addonfiles
	mkdir -p companion/addonfiles
	cp -r $(ADDON) companion/addonfiles/

go-test: bundle
	cd companion && go vet ./... && go test ./...

companion: bundle
	mkdir -p $(DIST)
	cd companion && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X main.version=$(VERSION)" -o ../$(DIST)/MonsterJamBiS-Companion.exe .

addon-zip:
	mkdir -p $(DIST)
	cd addon && rm -f ../$(DIST)/MonsterJamBiS-addon.zip && zip -qr ../$(DIST)/MonsterJamBiS-addon.zip MonsterJamBiS

release: test companion addon-zip

clean:
	rm -rf $(DIST) companion/addonfiles
