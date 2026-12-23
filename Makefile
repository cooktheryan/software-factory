.PHONY: fetch-schemas build vet run-api run-operator gen deploy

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

run-api:
	go run ./cmd/api --kubeconfig ~/.kube/config --addr :8081

run-operator:
	go run ./cmd/operator

gen:
	go generate ./...

deploy:
	deploy/deploy.sh $(or $(NAMESPACE),software-factory)
