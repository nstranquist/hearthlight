.PHONY: setup build test verify leak-scan leak-scan-selftest run dev clean art art-verify benchmark browser-smoke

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

verify: leak-scan leak-scan-selftest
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

# leak-scan checks generic leak classes: absolute home paths and personal
# hosting subdomains. Patterns require a concrete leading label so they match a
# real hostname and not a prose mention of the wildcard form. The file list
# includes untracked-but-not-ignored files, because scanning only tracked files
# is blind to exactly the files a release adds. Do not write an example hostname
# anywhere in this file.
#
# This gate found two absolute home paths in AGENTS.md and docs/ART_PROVENANCE.md
# on 2026-07-25, before the repository was first published.
LEAK_FILES = git ls-files --cached --others --exclude-standard -z

leak-scan:
	@status=0; \
	set -- '/Users/[a-z]' '/home/[a-z]' '[a-z0-9][a-z0-9-]*\.workers\.dev'; \
	for pat in "$$@"; do \
	  found=$$($(LEAK_FILES) | xargs -0 grep -rilE -- "$$pat" 2>/dev/null | sort -u); \
	  hits=$$(printf '%s' "$$found" | grep -c . || true); \
	  printf '%-34s hits=%s\n' "$$pat" "$$hits"; \
	  if [ "$$hits" != "0" ]; then printf '%s\n' "$$found" | sed 's/^/    /'; status=1; fi; \
	done; \
	[ $$status = 0 ] && echo "leak-scan OK" || { echo "leak-scan FAILED"; exit 1; }

# A gate never observed rejecting anything is not known to work.
leak-scan-selftest:
	@w=workers; d=dev; probe=./.leak-probe.md; \
	printf 'contact https://example-private.%s.%s/admin\n' "$$w" "$$d" > "$$probe"; \
	if $(MAKE) --no-print-directory leak-scan >/dev/null 2>&1; then \
	  rm -f "$$probe"; echo "leak-scan-selftest FAILED: scan accepted a planted leak"; exit 1; \
	fi; \
	rm -f "$$probe"; \
	$(MAKE) --no-print-directory leak-scan >/dev/null 2>&1 || { \
	  echo "leak-scan-selftest FAILED: scan still red after probe removal"; exit 1; }; \
	echo "leak-scan-selftest OK — planted leak rejected, clean tree accepted"
