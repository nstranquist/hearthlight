.PHONY: setup build test verify run dev clean art art-verify benchmark browser-smoke

BLENDER_WORKSPACE ?= $(HOME)/dev/blender-workspace

setup:
	npm install
	go mod download

build:
	npm run build
	go build -o bin/hearthlight ./cmd/server

test:
	npm test
	go test ./...

verify:
	npm run format:check
	npm test
	go test -race ./...
	go vet ./...
	npm audit --omit=dev
	$(MAKE) build

run: build
	./bin/hearthlight

dev:
	go run ./cmd/server -dev

art:
	cd $(BLENDER_WORKSPACE) && ./bin/blendctl run scripts/blender/projects/hearthlight/build_hearthlight.py

art-verify:
	cd $(BLENDER_WORKSPACE) && ./bin/blendctl validate -strict projects/hearthlight/hearthlight.blend

benchmark:
	go test -run '^$$' -bench 'Benchmark(WorldTick|Snapshot)100Players' -benchmem -count=3 ./internal/game

browser-smoke:
	ndev browser script run scripts/browser-acceptance.yaml --session hearthlight-acceptance --open --allow-drive --json

clean:
	rm -rf dist bin coverage
