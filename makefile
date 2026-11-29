.PHONY: generate build test
generate:
	go mod download
	go run goa.design/goa/v3/cmd/goa gen github.com/eclipse-xfsc/cloud-wallet-account-service/design
	go mod tidy
build: generate
	go build ./...
test: generate
	go test ./...
