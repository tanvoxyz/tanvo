// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package server_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"buf.build/go/protovalidate"
	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/MichaelKinsy/PiG/ai"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/ee/assistant/chat"
	"github.com/tanvoxyz/tanvo/ee/assistant/internal/pgtest"
	"github.com/tanvoxyz/tanvo/ee/assistant/server"
	"github.com/tanvoxyz/tanvo/ee/assistant/store"
	"github.com/tanvoxyz/tanvo/ee/assistant/tools"
	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/servicetoken"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
	assistantv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1/assistantv1connect"
)

var env pgtest.Env

func TestMain(m *testing.M) {
	os.Exit(env.Run(m, func(ctx context.Context, pool *pgxpool.Pool) error {
		return store.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	}))
}

var now = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// core is a fake core: list_invoices returns two pages of one invoice.
type core struct {
	mu    sync.Mutex
	calls []string
}

func (c *core) Call(_ context.Context, md protoreflect.MethodDescriptor, token string, args []byte) ([]byte, error) {
	c.mu.Lock()
	c.calls = append(c.calls, string(md.Name())+" "+token+" "+string(args))
	c.mu.Unlock()
	if md.Name() != "ListInvoices" {
		return nil, connect.NewError(connect.CodeUnimplemented, "not faked")
	}
	if strings.Contains(string(args), `"page_token":"p2"`) {
		return []byte(`{"invoices":[{"id":"inv_2","number":"=2"}]}`), nil
	}
	return []byte(`{"invoices":[{"id":"inv_1","number":"N1"}],"next_page_token":"p2"}`), nil
}

type licensed struct{}

func (licensed) Err() error { return nil }

// fixture is a running assistant.
type fixture struct {
	t     *testing.T
	url   string
	priv  ed25519.PrivateKey
	faux  *ai.FauxProviderHandle
	core  *core
	store *store.Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	coreCat, err := catalog.New(files)
	if err != nil {
		t.Fatal(err)
	}
	faux := ai.NewFauxProvider(ai.FauxConfig{})
	runner, err := chat.NewRunner(chat.Options{Model: faux.GetModel(), Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, priv: priv, faux: faux, core: &core{}, store: store.New(env.Pool(t), func() time.Time { return now })}
	srv := httptest.NewUnstartedServer(nil)
	svc, err := server.New(server.Options{
		Store: f.store, Runner: runner, Core: coreCat, CoreCaller: f.core,
		PublicURL: "https://api.tanvo.test/", Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	validator, err := protovalidate.New()
	if err != nil {
		t.Fatal(err)
	}
	keys := servicetoken.Keys{"k1": pub}
	h, err := server.Handler(svc, f.store, nil,
		server.Licensed(licensed{}),
		server.Auth(servicetoken.NewVerifier(keys, servicetoken.AudienceMCP, func() time.Time { return now }),
			servicetoken.NewVerifier(keys, servicetoken.AudienceDataAPI, func() time.Time { return now })),
		server.Validate(validator))
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fixture) token(subject string, perms ...string) string {
	f.t.Helper()
	tok, err := servicetoken.Sign(f.priv, "k1", servicetoken.Claims{
		Audience: servicetoken.AudienceMCP, OrganizationID: "org_1", Subject: subject,
		Permissions: perms, ExpiresAt: now.Add(time.Hour),
	}, now)
	if err != nil {
		f.t.Fatal(err)
	}
	return tok
}

// bearer adds the Authorization header to each request.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (f *fixture) client(token string) assistantv1connect.AssistantServiceClient {
	hc := &http.Client{Transport: bearer{token}}
	return assistantv1connect.NewAssistantServiceClient(connect.NewClient(connecthttp.NewTransport(hc, f.url)))
}

// send sends text and returns the stream's events, each named by its kind.
func send(t *testing.T, c assistantv1connect.AssistantServiceClient, convID, text string) ([]*assistantv1.SendMessageResponse, error) {
	t.Helper()
	req := &assistantv1.SendMessageRequest{}
	req.SetText(text)
	if convID != "" {
		req.SetConversationId(convID)
	}
	stream, err := c.SendMessage(t.Context(), req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = stream.Close() }()
	var out []*assistantv1.SendMessageResponse
	for {
		res, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, res)
	}
}

func kinds(events []*assistantv1.SendMessageResponse) []string {
	var out []string
	for _, e := range events {
		k := e.WhichEvent().String()
		if e.HasMessage() {
			k += ":" + e.GetMessage().GetRole().String()
		}
		if len(out) > 0 && k == "text_delta" && out[len(out)-1] == k {
			continue
		}
		out = append(out, k)
	}
	return out
}

func TestConversation(t *testing.T) {
	f := newFixture(t)
	f.faux.SetResponses([]ai.FauxResponseStep{
		ai.FauxStaticStep(ai.FauxResponse{
			Content: []ai.FauxContentBlock{ai.FauxToolCall(tools.CallTool,
				map[string]any{"name": "list_invoices", "arguments": map[string]any{"page_size": 1}},
				&ai.FauxToolCallOptions{ID: "call_1"})},
			StopReason: "toolUse",
		}),
		ai.FauxStaticStep(ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText("One invoice: N1.")}}),
	})
	tok := f.token("user:alice", "mcp:read")
	c := f.client(tok)

	events, err := send(t, c, "", "  List my\ninvoices  ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"conversation", "message:ROLE_USER", "message:ROLE_ASSISTANT", "tool_call", "tool_result",
		"message:ROLE_TOOL", "text_delta", "message:ROLE_ASSISTANT",
	}
	if got := kinds(events); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want = %v", got, want)
	}
	conv := events[0].GetConversation()
	if conv.GetName() != "List my invoices" {
		t.Errorf("name = %q, want = %q", conv.GetName(), "List my invoices")
	}
	call := events[3].GetToolCall()
	if call.GetName() != "list_invoices" || call.GetArguments() != `{"page_size":1}` {
		t.Errorf("tool call = %s %s, want = list_invoices {\"page_size\":1}", call.GetName(), call.GetArguments())
	}
	if r := events[4].GetToolResult(); r.GetName() != "list_invoices" || !r.GetExportable() || r.GetIsError() {
		t.Errorf("tool result = %v, want = an exportable list_invoices result", r)
	}
	if got := f.core.calls; len(got) != 1 || got[0] != "ListInvoices "+tok+` {"page_size":1}` {
		t.Errorf("core calls = %q, want = one ListInvoices with the member's token", got)
	}

	// The conversation reads back as it streamed.
	get := &assistantv1.GetConversationRequest{}
	get.SetId(conv.GetId())
	res, err := c.GetConversation(t.Context(), get)
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	for _, m := range res.GetMessages() {
		roles = append(roles, m.GetRole().String())
	}
	if want := []string{"ROLE_USER", "ROLE_ASSISTANT", "ROLE_TOOL", "ROLE_ASSISTANT"}; !slices.Equal(roles, want) {
		t.Errorf("roles = %v, want = %v", roles, want)
	}
	msgs := res.GetMessages()
	if msgs[0].GetText() != "List my\ninvoices" || msgs[3].GetText() != "One invoice: N1." {
		t.Errorf("texts = %q, %q, want = the question and the answer", msgs[0].GetText(), msgs[3].GetText())
	}
	if tr := msgs[2].GetToolResult(); !tr.GetExportable() || tr.GetName() != "list_invoices" {
		t.Errorf("stored tool result = %v, want = exportable list_invoices", tr)
	}

	// Another member cannot read it.
	if _, err := f.client(f.token("user:bob", "mcp:read")).GetConversation(t.Context(), get); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("bob's GetConversation: got code = %v, want = %v", connect.CodeOf(err), connect.CodeNotFound)
	}

	// The REST transcoding lists it.
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, f.url+"/v1/assistant/conversations", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	hres, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(hres.Body)
	_ = hres.Body.Close()
	var list struct {
		Conversations []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"conversations"`
	}
	if err := json.Unmarshal(body, &list); err != nil || len(list.Conversations) != 1 || list.Conversations[0].ID != conv.GetId() {
		t.Errorf("REST list = %d %s, want = the conversation", hres.StatusCode, body)
	}

	// The result exports in full, every page.
	ex := &assistantv1.ExportResultRequest{}
	ex.SetConversationId(conv.GetId())
	ex.SetToolCallId("call_1")
	out, err := c.ExportResult(t.Context(), ex)
	if err != nil {
		t.Fatal(err)
	}
	if out.GetRowCount() != 2 || out.GetFilename() != "20261130120000_list_invoices.csv" || out.GetTruncated() {
		t.Errorf("export = %v, want = 2 rows in 20261130120000_list_invoices.csv", out)
	}
	if !out.GetExpiresAt().AsTime().Equal(now.Add(server.ExportValidity)) {
		t.Errorf("expires_at = %v, want = %v", out.GetExpiresAt().AsTime(), now.Add(server.ExportValidity))
	}
	prefix := "https://api.tanvo.test" + server.ExportPath
	if !strings.HasPrefix(out.GetFileUrl(), prefix) {
		t.Fatalf("file_url = %q, want = under %q", out.GetFileUrl(), prefix)
	}
	dl, err := http.Get(f.url + server.ExportPath + strings.TrimPrefix(out.GetFileUrl(), prefix))
	if err != nil {
		t.Fatal(err)
	}
	csv, _ := io.ReadAll(dl.Body)
	_ = dl.Body.Close()
	if dl.StatusCode != http.StatusOK || string(csv) != "id,number\ninv_1,N1\ninv_2,'=2\n" {
		t.Errorf("download = %d %q, want = 200 and the two rows", dl.StatusCode, csv)
	}
	if got := dl.Header.Get("Content-Disposition"); got != `attachment; filename=20261130120000_list_invoices.csv` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if dl, err := http.Get(f.url + server.ExportPath + strings.Repeat("A", 43)); err != nil || dl.StatusCode != http.StatusNotFound {
		t.Errorf("unknown link: got status = %v (%v), want = 404", dl.StatusCode, err)
	}

	// A busy conversation refuses another message.
	if _, err := f.store.Claim(t.Context(), store.Owner{OrganizationID: "org_1", Member: "user:alice"}, conv.GetId(), time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := send(t, c, conv.GetId(), "Again"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("busy: got code = %v, want = %v", connect.CodeOf(err), connect.CodeFailedPrecondition)
	}
}

func TestAuth(t *testing.T) {
	f := newFixture(t)
	tests := []struct {
		name  string
		token string
		want  connect.Code
	}{
		{"no token", "", connect.CodeUnauthenticated},
		{"garbage", "x.y.z", connect.CodeUnauthenticated},
		{"api key", f.token("api_key:k", "mcp:read"), connect.CodeUnauthenticated},
		{"no read", f.token("user:alice"), connect.CodePermissionDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.client(tt.token).ListConversations(t.Context(), &assistantv1.ListConversationsRequest{})
			if got := connect.CodeOf(err); got != tt.want {
				t.Errorf("got code = %v, want = %v", got, tt.want)
			}
		})
	}
}
