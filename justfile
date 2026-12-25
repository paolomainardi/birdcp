golangci_lint := "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0"
goreleaser := "github.com/goreleaser/goreleaser/v2@v2.20.7"
actionlint := "github.com/rhysd/actionlint/cmd/actionlint@v1.7.12"
govulncheck := "golang.org/x/vuln/cmd/govulncheck@latest"

# List the recipes
default:
    @just --list

# Build ./birdcp
build:
    go build -trimpath -o birdcp ./cmd/birdcp

# Install birdcp into the Go bin directory
install:
    go install ./cmd/birdcp

# Run the tests
test:
    go test -race ./...

# Format the code
fmt:
    go run {{ golangci_lint }} fmt

# Run the linters
lint:
    go run {{ golangci_lint }} run
    go run {{ actionlint }}

# Look for known vulnerabilities
vuln:
    go run {{ govulncheck }} ./...

# Run the tests, the linters and the other checks
check: lint test vuln
    sh scripts/changelog_test.sh
    go mod tidy -diff

# Build the release archives into dist/ without publishing
snapshot:
    go run {{ goreleaser }} release --snapshot --clean --skip=sbom

# Record the README animation again (needs Docker)
demo:
    sh demo/record.sh

# Open the pull request for a release, for example: just release-pr 0.1.0
release-pr version:
    sh scripts/release-pr.sh {{ quote(version) }}

# Tag a merged release, which publishes it, for example: just release-tag 0.1.0
release-tag version:
    sh scripts/release-tag.sh {{ quote(version) }}
