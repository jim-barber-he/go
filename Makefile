.PHONY: all build clean fix install lint lintall run test update vet vulncheck

all: vet lint build install

build clean install run:
	$(MAKE) -C golock $@
	$(MAKE) -C kubectl-plugins/kubectl-n $@
	$(MAKE) -C kubectl-plugins/kubectl-p $@
	$(MAKE) -C ssm $@

fix:
	go fix --diff ./...

lint:
	golangci-lint run ./...

lintall:
	golangci-lint run --default all --disable depguard,exhaustruct,exhaustruct_v5,gomodguard,wsl ./... || true

test:
	go test ./...

vet:
	go vet ./...

update:
	go get go@latest
	go get -u ./...
	go mod tidy

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
