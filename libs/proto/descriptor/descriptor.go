// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Apache-2.0

// Package descriptor embeds the descriptor set of the Tanvo API with the
// doc comments of its sources, for the services that describe the API
// from it, such as the MCP server. `pnpm nx run proto:generate` writes
// tanvo.binpb (buf build) beside the generated code.
package descriptor

import (
	_ "embed"
	"fmt"

	// The options the API's methods and fields carry, resolved when the
	// set is decoded.
	_ "buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	_ "google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	_ "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/common/v1"
)

//go:embed tanvo.binpb
var image string

// Set returns the descriptor set: the API's files and their imports,
// with source info.
func Set() (*descriptorpb.FileDescriptorSet, error) {
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal([]byte(image), &set); err != nil {
		return nil, fmt.Errorf("descriptor: decode the set: %w", err)
	}
	return &set, nil
}

// Files returns the files of [Set] as a registry, independent of the
// global one.
func Files() (*protoregistry.Files, error) {
	set, err := Set()
	if err != nil {
		return nil, err
	}
	files, err := protodesc.NewFiles(set)
	if err != nil {
		return nil, fmt.Errorf("descriptor: %w", err)
	}
	return files, nil
}
