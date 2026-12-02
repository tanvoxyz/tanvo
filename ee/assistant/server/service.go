// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package server serves tanvo.assistant.v1.AssistantService: it runs the
// agent for each message of a member, streams its answer, keeps the
// conversations in the store, and exports tool results as CSV files
// behind links that expire.
package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"github.com/MichaelKinsy/PiG/agent"
	"github.com/MichaelKinsy/PiG/ai"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/ee/assistant/chat"
	"github.com/tanvoxyz/tanvo/ee/assistant/export"
	"github.com/tanvoxyz/tanvo/ee/assistant/store"
	"github.com/tanvoxyz/tanvo/ee/assistant/tools"
	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	assistantv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1/assistantv1connect"
)

const (
	// runTimeout bounds one answer; the conversation's claim lasts as long.
	runTimeout = 15 * time.Minute
	// exportTimeout bounds one export.
	exportTimeout = 5 * time.Minute
	// ExportValidity is how long an export's link works, as in lago.
	ExportValidity = 7 * 24 * time.Hour
	// maxMessages bounds the messages of a conversation.
	maxMessages = 600
	// nameRunes bounds a conversation's name.
	nameRunes = 80
	// storeTimeout bounds a write that outlives the request.
	storeTimeout = 10 * time.Second
)

// ExportPath is where the export links are served.
const ExportPath = "/v1/assistant/exports/"

// Options configure a [Service].
type Options struct {
	// Store keeps the conversations and the exports.
	Store *store.Store
	// Runner runs the agent.
	Runner *chat.Runner
	// Core is the core's RPCs and how to call them.
	Core *catalog.Catalog
	// CoreCaller calls the core.
	CoreCaller tools.Caller
	// DataAPI is the Data API's RPCs; nil when the assistant does not use
	// the Data API.
	DataAPI *catalog.Catalog
	// DataAPICaller calls tanvo-analytics.
	DataAPICaller tools.Caller
	// PublicURL is the origin the export links start with, such as
	// https://api.tanvo.example.
	PublicURL string
	// Log is the logger; nil discards.
	Log *slog.Logger
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// Service implements tanvo.assistant.v1.AssistantService.
type Service struct {
	assistantv1connect.UnimplementedAssistantServiceHandler
	opts Options
}

// New returns the service of opts.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Runner == nil || opts.Core == nil || opts.CoreCaller == nil {
		return nil, errors.New("server: a store, a runner and the core are required")
	}
	if opts.DataAPI != nil && opts.DataAPICaller == nil {
		return nil, errors.New("server: the Data API needs a caller")
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	opts.PublicURL = strings.TrimSuffix(opts.PublicURL, "/")
	return &Service{opts: opts}, nil
}

// toolbox returns the RPCs of the caller: the core's, and the Data API's
// when they sent a Data API token. Without writes it holds the reads only.
func (s *Service) toolbox(c Credentials, writes bool) *tools.Toolbox {
	sources := []tools.Source{{Catalog: s.opts.Core, Caller: s.opts.CoreCaller, Token: c.Token}}
	if s.opts.DataAPI != nil && c.DataAPIToken != "" {
		sources = append(sources, tools.Source{
			Catalog: s.opts.DataAPI, Caller: s.opts.DataAPICaller, Token: c.DataAPIToken, Prefix: tools.DataAPIPrefix,
		})
	}
	return tools.New(writes, sources...)
}

// SendMessage implements AssistantService.SendMessage.
func (s *Service) SendMessage(ctx context.Context, req *assistantv1.SendMessageRequest, stream assistantv1connect.AssistantServiceSendMessageServerStream) error {
	c, ok := credentialsOf(ctx)
	if !ok {
		return connect.NewError(connect.CodeUnauthenticated, "no credentials")
	}
	text := strings.TrimSpace(req.GetText())
	if text == "" {
		return connect.NewError(connect.CodeInvalidArgument, "text: empty")
	}
	owner := c.Owner()
	var conv store.Conversation
	var err error
	if id := req.GetConversationId(); id == "" {
		conv, err = s.opts.Store.CreateConversation(ctx, owner, name(text), runTimeout)
	} else {
		conv, err = s.opts.Store.Claim(ctx, owner, id, runTimeout)
	}
	if err != nil {
		return storeError(err)
	}
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
		defer cancel()
		if err := s.opts.Store.Release(rctx, conv.ID); err != nil {
			s.opts.Log.WarnContext(ctx, "release conversation", "error", err, organizationKey, owner.OrganizationID)
		}
	}()
	history, err := s.opts.Store.Messages(ctx, owner, conv.ID)
	if err != nil {
		return storeError(err)
	}
	if len(history) >= maxMessages {
		return connect.NewError(connect.CodeResourceExhausted, "the conversation is too long: start a new one")
	}
	bodies := make([]json.RawMessage, len(history))
	for i, m := range history {
		bodies[i] = m.Body
	}
	first := &assistantv1.SendMessageResponse{}
	first.SetConversation(conversationOf(conv))
	if err := stream.Send(first); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	err = s.opts.Runner.Run(ctx, chat.Turn{
		History: bodies,
		Text:    text,
		Toolbox: s.toolbox(c, c.Writes()),
		Page:    req.GetPage(),
		OnEvent: func(_ context.Context, ev agent.AgentEvent) error {
			res := eventOf(ev)
			if res == nil {
				return nil
			}
			return stream.Send(res)
		},
		OnMessage: func(ctx context.Context, am agent.AgentMessage, body json.RawMessage) error {
			// The message is saved even when the member closed the stream.
			wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
			defer cancel()
			m, err := s.opts.Store.AppendMessage(wctx, conv.ID, chat.Role(am), body)
			if err != nil {
				return err
			}
			res := &assistantv1.SendMessageResponse{}
			res.SetMessage(messageOfAgent(m.ID, m.CreatedAt, am))
			if err := stream.Send(res); err != nil && ctx.Err() == nil {
				return err
			}
			return nil
		},
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, chat.ErrMaxTurns):
		return connect.NewError(connect.CodeResourceExhausted, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, "the assistant took too long to answer")
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, "stopped")
	}
	return connect.NewError(connect.CodeInternal, "the assistant failed").WithCause(err)
}

// eventOf returns the stream event of an agent event, nil for those the
// stream does not carry.
func eventOf(ev agent.AgentEvent) *assistantv1.SendMessageResponse {
	res := &assistantv1.SendMessageResponse{}
	switch e := ev.(type) {
	case agent.MessageUpdateEvent:
		d, ok := e.AssistantMessageEvent.(ai.TextDeltaEvent)
		if !ok || d.Delta == "" {
			return nil
		}
		res.SetTextDelta(d.Delta)
	case agent.ToolExecutionStartEvent:
		var args any = map[string]any{}
		if len(e.Args) > 0 {
			args = e.Args
		}
		res.SetToolCall(toolCallOf(e.ToolCallID, e.ToolName, args))
	case agent.ToolExecutionEndEvent:
		res.SetToolResult(toolResultOf(e.ToolCallID, e.ToolName, e.Result.Content, e.IsError, e.Result.Details))
	default:
		return nil
	}
	return res
}

// name returns a conversation's name: the start of its first message on
// one line.
func name(text string) string {
	text = strings.Join(strings.FieldsFunc(text, unicode.IsSpace), " ")
	if utf8.RuneCountInString(text) <= nameRunes {
		return text
	}
	r := []rune(text)
	return strings.TrimSpace(string(r[:nameRunes-1])) + "…"
}

// ListConversations implements AssistantService.ListConversations.
func (s *Service) ListConversations(ctx context.Context, req *assistantv1.ListConversationsRequest) (*assistantv1.ListConversationsResponse, error) {
	c, ok := credentialsOf(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "no credentials")
	}
	size := int(req.GetPageSize())
	if size == 0 {
		size = 20
	}
	var after *store.Cursor
	if t := req.GetPageToken(); t != "" {
		cur, err := decodeCursor(t)
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "page_token: invalid")
		}
		after = &cur
	}
	convs, err := s.opts.Store.Conversations(ctx, c.Owner(), size+1, after)
	if err != nil {
		return nil, storeError(err)
	}
	out := &assistantv1.ListConversationsResponse{}
	if len(convs) > size {
		convs = convs[:size]
		last := convs[size-1]
		out.SetNextPageToken(encodeCursor(store.Cursor{UpdatedAt: last.UpdatedAt, ID: last.ID}))
	}
	list := make([]*assistantv1.Conversation, 0, len(convs))
	for _, conv := range convs {
		list = append(list, conversationOf(conv))
	}
	out.SetConversations(list)
	return out, nil
}

// cursor is the JSON of a page token.
type cursor struct {
	UpdatedAt time.Time `json:"u"`
	ID        string    `json:"i"`
}

func encodeCursor(c store.Cursor) string {
	b, _ := json.Marshal(cursor{UpdatedAt: c.UpdatedAt, ID: c.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(t string) (store.Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(t)
	if err != nil {
		return store.Cursor{}, err
	}
	var c cursor
	if err := json.Unmarshal(b, &c); err != nil {
		return store.Cursor{}, err
	}
	if len(c.ID) != 36 {
		return store.Cursor{}, errors.New("invalid cursor")
	}
	return store.Cursor{UpdatedAt: c.UpdatedAt, ID: c.ID}, nil
}

// GetConversation implements AssistantService.GetConversation.
func (s *Service) GetConversation(ctx context.Context, req *assistantv1.GetConversationRequest) (*assistantv1.GetConversationResponse, error) {
	c, ok := credentialsOf(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "no credentials")
	}
	conv, err := s.opts.Store.Conversation(ctx, c.Owner(), req.GetId())
	if err != nil {
		return nil, storeError(err)
	}
	msgs, err := s.opts.Store.Messages(ctx, c.Owner(), conv.ID)
	if err != nil {
		return nil, storeError(err)
	}
	list := make([]*assistantv1.Message, 0, len(msgs))
	for _, m := range msgs {
		pm, err := messageOf(m)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, "a message cannot be read").WithCause(err)
		}
		list = append(list, pm)
	}
	out := &assistantv1.GetConversationResponse{}
	out.SetConversation(conversationOf(conv))
	out.SetMessages(list)
	return out, nil
}

// DeleteConversation implements AssistantService.DeleteConversation.
func (s *Service) DeleteConversation(ctx context.Context, req *assistantv1.DeleteConversationRequest) (*assistantv1.DeleteConversationResponse, error) {
	c, ok := credentialsOf(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "no credentials")
	}
	if err := s.opts.Store.DeleteConversation(ctx, c.Owner(), req.GetId()); err != nil {
		return nil, storeError(err)
	}
	return &assistantv1.DeleteConversationResponse{}, nil
}

// ExportResult implements AssistantService.ExportResult.
func (s *Service) ExportResult(ctx context.Context, req *assistantv1.ExportResultRequest) (*assistantv1.ExportResultResponse, error) {
	c, ok := credentialsOf(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "no credentials")
	}
	msgs, err := s.opts.Store.Messages(ctx, c.Owner(), req.GetConversationId())
	if err != nil {
		return nil, storeError(err)
	}
	call, exportable, err := findCall(msgs, req.GetToolCallId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "a message cannot be read").WithCause(err)
	}
	if call == nil {
		return nil, connect.NewError(connect.CodeNotFound, "no such tool call in the conversation")
	}
	if !exportable {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "this tool call's result cannot be exported")
	}
	rpc, ok := s.toolbox(c, false).RPC(call.Name)
	if !ok {
		if strings.HasPrefix(call.Name, tools.DataAPIPrefix) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "exporting a Data API result needs a Data API token")
		}
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the tool "+call.Name+" no longer exists")
	}
	ectx, cancel := context.WithTimeout(ctx, exportTimeout)
	defer cancel()
	res, err := export.CSV(ectx, rpc.Tool.Method, call.Arguments, rpc.Call)
	if err != nil {
		var cerr *connect.Error
		if errors.As(err, &cerr) {
			return nil, connect.NewError(cerr.Code(), "export: "+cerr.Message())
		}
		return nil, connect.NewError(connect.CodeInternal, "the export failed").WithCause(err)
	}
	now := s.opts.Now().UTC()
	filename := fmt.Sprintf("%s_%s.csv", now.Format("20060102150405"), rpc.Name)
	expires := now.Add(ExportValidity)
	token, err := s.opts.Store.CreateExport(ctx, c.Claims.OrganizationID, filename, res.CSV, expires)
	if err != nil {
		return nil, storeError(err)
	}
	out := &assistantv1.ExportResultResponse{}
	out.SetFileUrl(s.opts.PublicURL + ExportPath + token)
	out.SetFilename(filename)
	out.SetExpiresAt(timestamppb.New(expires))
	out.SetRowCount(int64(res.Rows))
	out.SetTruncated(res.Truncated)
	return out, nil
}

// exportCall is a call_tool call of a conversation.
type exportCall struct {
	Name      string
	Arguments json.RawMessage
}

// findCall returns the RPC call of tool call id among msgs, and whether
// its result can be exported.
func findCall(msgs []store.Message, id string) (*exportCall, bool, error) {
	var call *exportCall
	exportable := false
	for _, m := range msgs {
		if m.Role != "assistant" && m.Role != "toolResult" {
			continue
		}
		var am agent.AgentMessage
		if err := json.Unmarshal(m.Body, &am); err != nil {
			return nil, false, err
		}
		if am.Assistant != nil {
			for _, block := range am.Assistant.Content {
				tc, ok := block.(ai.ToolCall)
				if !ok || tc.ID != id || tc.Name != tools.CallTool {
					continue
				}
				pc := toolCallOf(tc.ID, tc.Name, tc.Arguments)
				call = &exportCall{Name: pc.GetName(), Arguments: json.RawMessage(pc.GetArguments())}
			}
		}
		if tr := am.ToolResult; tr != nil && tr.ToolCallID == id {
			if d, ok := detailsOf(tr.Details); ok {
				exportable = d.Exportable && !tr.IsError
			}
		}
	}
	return call, exportable && call != nil, nil
}

// storeError returns the API's error of a store error.
func storeError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, "no such conversation")
	case errors.Is(err, store.ErrBusy):
		return connect.NewError(connect.CodeFailedPrecondition, "the assistant is still answering this conversation")
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, "cancelled")
	}
	return connect.NewError(connect.CodeInternal, "storage failed").WithCause(err)
}
