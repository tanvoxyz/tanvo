// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"connectrpc.com/vanguard"

	"github.com/tanvoxyz/tanvo/ee/assistant/store"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1/assistantv1connect"
)

// restPrefix is where the REST transcoding is served.
const restPrefix = "/v1/assistant/"

// maxReadBytes bounds request bodies.
const maxReadBytes = 1 << 20

// Exports returns the files of the export links.
type Exports interface {
	Export(ctx context.Context, token string) (filename string, content []byte, err error)
}

// Handler returns the HTTP handler of svc: the Connect, gRPC and gRPC-Web
// protocols at the procedures' paths, the REST transcoding under
// /v1/assistant/, the export links of exports under [ExportPath], and
// /healthz. JSON uses the proto field names. REST carries the unary RPCs
// only: SendMessage streams messages, which an HTTP body cannot frame, so
// it is served by the other protocols. The interceptors run in
// order, the first outermost.
func Handler(svc assistantv1connect.AssistantServiceHandler, exports Exports, log *slog.Logger, interceptors ...connect.ServerInterceptor) (http.Handler, error) {
	server := connect.NewServer(interceptors...)
	assistantv1connect.RegisterAssistantServiceHandler(server, svc)

	mux := http.NewServeMux()
	json := connectproto.NewJSONCodec()
	json.MarshalOptions.UseProtoNames = true
	connecthttp.Mount(mux, server,
		connecthttp.WithCodecs(connectproto.NewBinaryCodec(), json),
		connecthttp.WithReadMaxBytes(maxReadBytes),
	)
	rest := http.NewServeMux()
	if err := vanguard.Mount(rest, unary(server),
		vanguard.WithCodec(func(res connectproto.TypeResolver) vanguard.RESTCodec {
			c := vanguard.NewJSONCodec(res)
			c.MarshalOptions.UseProtoNames = true
			return c
		}),
		vanguard.WithMaxReadBytes(maxReadBytes),
	); err != nil {
		return nil, fmt.Errorf("server: rest: %w", err)
	}
	mux.Handle(restPrefix, rest)
	mux.Handle("GET "+ExportPath+"{token}", ExportHandler(exports, log))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return mux, nil
}

// ExportHandler serves the export links: GET <ExportPath>{token} returns
// the CSV file until the link expires.
func ExportHandler(exports Exports, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		token := r.PathValue("token")
		if len(token) != 43 {
			http.Error(w, "no such export, or its link has expired", http.StatusNotFound)
			return
		}
		filename, content, err := exports.Export(r.Context(), token)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "no such export, or its link has expired", http.StatusNotFound)
			return
		}
		if err != nil {
			log.ErrorContext(r.Context(), "export download failed", "error", err)
			http.Error(w, "the export cannot be read; try again later", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = w.Write(content)
	})
}

// unary returns a server of the unary methods of server, which serve them.
func unary(server *connect.Server) *connect.Server {
	out := connect.NewServer()
	for spec := range server.Specs() {
		if spec.StreamType != connect.StreamTypeUnary {
			continue
		}
		out.Register(connect.Method{Spec: spec, Handler: func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, _ := connect.CallInfoForServerContext(ctx)
			return server.Call(ctx, spec.Procedure, info, stream)
		}})
	}
	return out
}
