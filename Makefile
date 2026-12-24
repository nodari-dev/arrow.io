.PHONY: proto

proto:
	go build -o .bin/protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go
	protoc --plugin=protoc-gen-go=.bin/protoc-gen-go --go_out=. --go_opt=module=arrowio --proto_path=. internal/protocol/arrowio.proto
