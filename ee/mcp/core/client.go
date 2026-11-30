// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package core calls the core's Connect API on behalf of an MCP client:
// any RPC of the descriptors, with JSON arguments in the protobuf JSON
// mapping, as the caller of an MCP token.
package core

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// maxResponseBytes bounds a response of the core.
const maxResponseBytes = 16 << 20

// ErrArguments reports arguments that do not match the request message.
var ErrArguments = errors.New("core: invalid arguments")

// Client calls the core.
type Client struct {
	client *connect.Client
	types  *dynamicpb.Types
}

// New returns a client of the core at baseURL (its API origin, such as
// https://api.tanvo.example) over httpClient, whose messages are
// described by files.
func New(baseURL string, httpClient connecthttp.HTTPClient, files *protoregistry.Files) *Client {
	return &Client{
		client: connect.NewClient(connecthttp.NewTransport(httpClient, baseURL, connecthttp.WithReadMaxBytes(maxResponseBytes))),
		types:  dynamicpb.NewTypes(files),
	}
}

// Call calls md with the arguments args (a JSON object of the request
// message, proto or JSON field names) as the bearer of token, and returns
// the response in JSON with the proto field names. An error from the
// core is a *connect.Error.
func (c *Client) Call(ctx context.Context, md protoreflect.MethodDescriptor, token string, args []byte) ([]byte, error) {
	req := dynamicpb.NewMessage(md.Input())
	if len(args) > 0 {
		if err := (protojson.UnmarshalOptions{Resolver: c.types}).Unmarshal(args, req); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrArguments, err)
		}
	}
	res := dynamicpb.NewMessage(md.Output())
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Authorization", "Bearer "+token)
	spec := connect.Spec{
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: idempotency(md),
		Schema:           md,
		Procedure:        "/" + string(md.Parent().FullName()) + "/" + string(md.Name()),
	}
	if err := c.client.CallUnary(ctx, spec, req, res); err != nil {
		return nil, fmt.Errorf("core: %s: %w", spec.Procedure, err)
	}
	out, err := protojson.MarshalOptions{UseProtoNames: true, Resolver: c.types}.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("core: %s: encode the response: %w", spec.Procedure, err)
	}
	return out, nil
}

func idempotency(md protoreflect.MethodDescriptor) connect.IdempotencyLevel {
	opts, _ := md.Options().(*descriptorpb.MethodOptions)
	switch opts.GetIdempotencyLevel() {
	case descriptorpb.MethodOptions_NO_SIDE_EFFECTS:
		return connect.IdempotencyNoSideEffects
	case descriptorpb.MethodOptions_IDEMPOTENT:
		return connect.IdempotencyIdempotent
	}
	return connect.IdempotencyUnknown
}
