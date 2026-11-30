module github.com/tanvoxyz/tanvo/ee/servicetoken

go 1.27.1

require (
	github.com/tanvoxyz/tanvo/libs/proto v0.0.0
	google.golang.org/protobuf v1.36.12
)

require (
	buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go v1.36.12-20260825204119-511051f7f437.2 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261019180522-ce908d29299b // indirect
)

replace github.com/tanvoxyz/tanvo/libs/proto => ../../libs/proto
