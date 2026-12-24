.PHONY: proto wasm run test smoke

proto:
	go build -o .bin/protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go
	protoc --plugin=protoc-gen-go=.bin/protoc-gen-go --go_out=. --go_opt=module=arrowio --proto_path=. internal/protocol/arrowio.proto

wasm:
	GOOS=js GOARCH=wasm go build -o web/game.wasm ./cmd/client
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/

run: wasm
	go run ./cmd/server

test:
	go test -race ./...
	GOOS=js GOARCH=wasm go vet ./cmd/client ./internal/client

smoke: wasm
	go test -tags smoke -count=1 ./internal/smoketest/
