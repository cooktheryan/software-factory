.PHONY: fetch-schemas build vet lint fmt test cover check-patch-coverage run-api run-operator gen deploy

fetch-schemas:
	mkdir -p schemas
	curl -fsSL https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas/factory.schema.json -o schemas/factory.schema.json
	curl -fsSL https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas/worker.schema.json -o schemas/worker.schema.json
	curl -fsSL https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas/runner.schema.json -o schemas/runner.schema.json
	curl -fsSL https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas/automation.schema.json -o schemas/automation.schema.json
	curl -fsSL https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas/webhook.schema.json -o schemas/webhook.schema.json
	curl -fsSL https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas/common.schema.json -o schemas/common.schema.json
	echo "schemas fetched"

build:
	npm run build

vet:
	go vet ./...

lint:
	npm run lint
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal ./api

test:
	go test ./... -count=1

cover:
	go test -coverprofile=coverage.out -count=1 ./...
	go tool cover -func=coverage.out | tail -1
	go tool cover -html=coverage.out -o coverage.html
	@echo "coverage.html written"

# Gold standard: fullsend/skills/check-patch-coverage — 80% target, 75% enforced floor (5% threshold)
# Mirrors COVERAGE.md; runs only on changed Go production files vs main (or origin/main).
check-patch-coverage:
	@set -e; \
	BASE=""; for b in main origin/main HEAD~1; do \
	  if git rev-parse --verify "$$b" >/dev/null 2>&1; then BASE="$$b"; break; fi; \
	done; \
	if [ -z "$$BASE" ]; then \
	  echo "check-patch-coverage: no comparison base (main/origin/main/HEAD~1) — refusing to silently pass"; exit 1; \
	fi; \
	CHANGED_GO=$$(git diff --name-only "$$BASE" -- '*.go' | grep -v '_test.go' | grep -v 'zz_generated' || true); \
	if [ -z "$$CHANGED_GO" ]; then echo "no changed Go production files vs $$BASE — patch coverage N/A"; exit 0; fi; \
	echo "Changed Go files (vs $$BASE):"; echo "$$CHANGED_GO"; \
	PKGS=$$(echo "$$CHANGED_GO" | xargs -I{} dirname {} | sort -u | sed 's|^|./|' | tr '\n' ' '); \
	echo "Affected packages: $$PKGS"; \
	MISSING=""; for dir in $$PKGS; do d=$${dir#./}; if ! ls $$d/*_test.go >/dev/null 2>&1; then echo "⚠  Package $$d has no _test.go — codecov/patch will be 0%"; MISSING="$$MISSING $$d"; fi; done; \
	if [ -n "$$MISSING" ]; then echo "Create _test.go in:$$MISSING"; exit 1; fi; \
	go test -coverprofile=coverage.out -count=1 $$PKGS; \
	echo "--- per-file patch coverage (changed files, floor 75%) ---"; \
	FAIL=0; \
	for f in $$CHANGED_GO; do \
	  FUNCS=$$(go tool cover -func=coverage.out | awk -v f="$$f" '{ idx=index($$1,":"); file=substr($$1,1,idx-1); if (length(file) >= length(f) && substr(file, length(file)-length(f)+1) == f) { split($$1,a,":"); print a[2], $$2 } }'); \
	  MAIN_START=$$(echo "$$FUNCS" | awk '$$2 == "main" { print $$1 }'); \
	  MAIN_END=999999; \
	  if [ -n "$$MAIN_START" ]; then \
	    NEXT=$$(echo "$$FUNCS" | awk -v s="$$MAIN_START" '$$1+0 > s+0 { print $$1; exit }'); \
	    if [ -n "$$NEXT" ]; then MAIN_END=$$((NEXT - 1)); fi; \
	  fi; \
	  COV=$$(awk -v f="$$f" -v m="$${MAIN_START:-0}" -v e="$$MAIN_END" ' \
	    { idx = index($$1, ":"); if (idx == 0) next; file = substr($$1, 1, idx-1); \
	      range = substr($$1, idx+1); split(range, pos, "."); \
	      if (m > 0 && pos[1]+0 >= m+0 && pos[1]+0 <= e+0) next; \
	      if (length(file) >= length(f) && substr(file, length(file)-length(f)+1) == f) { \
	        total += $$2; if ($$3+0 > 0) covered += $$2 } } \
	    END { if (total > 0) printf "%.0f", 100*covered/total; else print "0" }' coverage.out); \
	  printf "%-50s %s%%\n" "$$f" "$$COV"; \
	  if [ "$$COV" -lt 75 ]; then echo "⚠  $$f is below the 75% floor"; FAIL=1; fi; \
	done; \
	go tool cover -func=coverage.out | tail -1; \
	if [ "$$FAIL" = "1" ]; then echo "check-patch-coverage: some changed files below 75% floor"; exit 1; fi; \
	echo "check-patch-coverage OK (target 80%, floor 75%)"

run-api:
	go run ./cmd/api --kubeconfig ~/.kube/config --addr :8081

run-operator:
	go run ./cmd/operator

gen:
	go generate ./...

deploy:
	deploy/deploy.sh $(or $(NAMESPACE),software-factory)
