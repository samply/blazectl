lint:
	golangci-lint run

test:
	go test ./...

vuln:
	go tool govulncheck ./...

# the output of git describe is the base of the version of the build, see
# cmd/version.go
GIT_DESCRIBE := $(shell git describe --tags --long --match 'v[0-9]*' 2>/dev/null)

build:
	go build -ldflags "-X github.com/samply/blazectl/cmd.gitDescribe=$(GIT_DESCRIBE)" .

.PHONY: lint test vuln build
