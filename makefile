VERSION ?= dev
ADDON := addon/MonsterJamBiS
DIST := dist

.PHONY: test lua-test go-test bundle app addon-zip release clean

test: lua-test go-test

lua-test:
	lua5.1 tests/run.lua

# The app embeds the addon, so it copies it in before every build or test.
bundle:
	rm -rf app/addonfiles
	mkdir -p app/addonfiles
	cp -r $(ADDON) app/addonfiles/

go-test: bundle
	cd app && go vet ./... && go test ./...

app: bundle
	mkdir -p $(DIST)
	cd app && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -H windowsgui -X main.version=$(VERSION)" -o ../$(DIST)/MonsterJam.exe .

addon-zip:
	mkdir -p $(DIST)
	cd addon && rm -f ../$(DIST)/MonsterJamBiS-addon.zip && zip -qr ../$(DIST)/MonsterJamBiS-addon.zip MonsterJamBiS

release: test app addon-zip

clean:
	rm -rf $(DIST) app/addonfiles
