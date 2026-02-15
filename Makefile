.PHONY: build test test-v lint vet check install-hooks

build:
	go build ./...

test:
	go test -count=1 -timeout=60s ./...

test-v:
	go test -v -count=1 -timeout=60s ./...

lint:
	golangci-lint run ./...

vet:
	go vet ./...

check: vet lint test

install-hooks:
	@mkdir -p .git/hooks
	cp scripts/pre-push .git/hooks/pre-push
	chmod +x .git/hooks/pre-push
	@echo "pre-push hook installed"
