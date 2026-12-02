// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/agent"
	"github.com/MichaelKinsy/PiG/ai"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/ee/assistant/chat"
	"github.com/tanvoxyz/tanvo/ee/assistant/tools"
	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

type caller struct{ calls int }

func (c *caller) Call(context.Context, protoreflect.MethodDescriptor, string, []byte) ([]byte, error) {
	c.calls++
	return []byte(`{"invoices":[{"id":"inv_1"}]}`), nil
}

func toolbox(t *testing.T, c *caller) *tools.Toolbox {
	t.Helper()
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.New(files)
	if err != nil {
		t.Fatal(err)
	}
	return tools.New(false, tools.Source{Catalog: cat, Caller: c, Token: "tok"})
}

func runner(t *testing.T, faux *ai.FauxProviderHandle, maxTurns int) *chat.Runner {
	t.Helper()
	r, err := chat.NewRunner(chat.Options{
		Model: faux.GetModel(), MaxTurns: maxTurns,
		Now: func() time.Time { return time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func callStep(id string) ai.FauxResponseStep {
	return ai.FauxStaticStep(ai.FauxResponse{
		Content: []ai.FauxContentBlock{ai.FauxToolCall(tools.CallTool,
			map[string]any{"name": "list_invoices", "arguments": map[string]any{"page_size": 1}},
			&ai.FauxToolCallOptions{ID: id})},
		StopReason: "toolUse",
	})
}

func TestRun(t *testing.T) {
	faux := ai.NewFauxProvider(ai.FauxConfig{})
	var seen []int
	faux.SetResponses([]ai.FauxResponseStep{
		callStep("call_1"),
		ai.FauxStaticStep(ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText("You have one invoice.")}}),
		ai.FauxFactoryStep(func(tc ai.TranscriptContext, _ ai.StreamOptions, _ *ai.FauxProviderState, _ *ai.Model) (ai.AssistantMessage, error) {
			seen = append(seen, tc.Len())
			return ai.FauxAssistantMessage(ai.FauxContentString("Still one."), ai.FauxAssistantMessageOptions{}), nil
		}),
	})
	c := &caller{}
	box := toolbox(t, c)
	r := runner(t, faux, 0)

	var roles []string
	var history []json.RawMessage
	var deltas strings.Builder
	turn := chat.Turn{
		Text:    "How many invoices?",
		Toolbox: box,
		OnEvent: func(_ context.Context, ev agent.AgentEvent) error {
			if u, ok := ev.(agent.MessageUpdateEvent); ok {
				if d, ok := u.AssistantMessageEvent.(ai.TextDeltaEvent); ok {
					deltas.WriteString(d.Delta)
				}
			}
			return nil
		},
		OnMessage: func(_ context.Context, m agent.AgentMessage, raw json.RawMessage) error {
			roles = append(roles, chat.Role(m))
			history = append(history, raw)
			return nil
		},
	}
	if err := r.Run(context.Background(), turn); err != nil {
		t.Fatal(err)
	}
	if want := []string{"user", "assistant", "toolResult", "assistant"}; !slices.Equal(roles, want) {
		t.Errorf("roles = %v, want = %v", roles, want)
	}
	if got, want := deltas.String(), "You have one invoice."; got != want {
		t.Errorf("deltas = %q, want = %q", got, want)
	}
	if c.calls != 1 {
		t.Errorf("RPC calls = %d, want = 1", c.calls)
	}
	var tr agent.AgentMessage
	if err := json.Unmarshal(history[2], &tr); err != nil || tr.ToolResult == nil {
		t.Fatalf("tool result = %s (%v), want = a tool result", history[2], err)
	}
	if tr.ToolResult.IsError || tr.ToolResult.ToolCallID != "call_1" {
		t.Errorf("tool result = %+v, want = a successful result of call_1", tr.ToolResult)
	}

	// The next message replays the stored history.
	roles = nil
	turn.History, turn.Text, turn.OnMessage = history, "And now?", func(_ context.Context, m agent.AgentMessage, _ json.RawMessage) error {
		roles = append(roles, chat.Role(m))
		return nil
	}
	if err := r.Run(context.Background(), turn); err != nil {
		t.Fatal(err)
	}
	if want := []string{"user", "assistant"}; !slices.Equal(roles, want) {
		t.Errorf("roles = %v, want = %v", roles, want)
	}
	// The system prompt, four stored messages and the new one.
	if len(seen) != 1 || seen[0] < 5 {
		t.Errorf("transcript lengths = %v, want = at least 5", seen)
	}
}

func TestRunMaxTurns(t *testing.T) {
	faux := ai.NewFauxProvider(ai.FauxConfig{})
	faux.SetResponses([]ai.FauxResponseStep{callStep("a"), callStep("b"), callStep("c")})
	err := runner(t, faux, 2).Run(context.Background(), chat.Turn{Text: "Loop", Toolbox: toolbox(t, &caller{})})
	if !errors.Is(err, chat.ErrMaxTurns) {
		t.Errorf("got error = %v, want = %v", err, chat.ErrMaxTurns)
	}
}

func TestRunModelError(t *testing.T) {
	faux := ai.NewFauxProvider(ai.FauxConfig{})
	faux.SetResponses([]ai.FauxResponseStep{ai.FauxStaticStep(ai.FauxResponse{StopReason: "error", ErrorMessage: "overloaded"})})
	var last agent.AgentMessage
	err := runner(t, faux, 0).Run(context.Background(), chat.Turn{
		Text: "Hi", Toolbox: toolbox(t, &caller{}),
		OnMessage: func(_ context.Context, m agent.AgentMessage, _ json.RawMessage) error { last = m; return nil },
	})
	if err != nil {
		t.Fatalf("got error = %v, want = nil", err)
	}
	if last.Assistant == nil || last.Assistant.StopReason != ai.StopReasonError || last.Assistant.ErrorMessage != "overloaded" {
		t.Errorf("last message = %+v, want = the assistant's error", last.Assistant)
	}
}

func TestNewModel(t *testing.T) {
	tests := []struct {
		cfg     chat.Config
		id, api string
		wantErr bool
	}{
		{chat.Config{Provider: "anthropic"}, "claude-sonnet-4-5", string(ai.APIAnthropicMessages), false},
		{chat.Config{Provider: "openai", Model: "gpt-unknown-9"}, "gpt-unknown-9", string(ai.APIOpenAIResponses), false},
		{chat.Config{Provider: "openai-compatible", Model: "llama", BaseURL: "http://localhost:11434/v1/"}, "llama", string(ai.APIOpenAICompletions), false},
		{chat.Config{Provider: "openai-compatible", Model: "llama"}, "", "", true},
		{chat.Config{Provider: "gemini"}, "", "", true},
	}
	for _, tt := range tests {
		m, err := chat.NewModel(tt.cfg)
		if (err != nil) != tt.wantErr {
			t.Errorf("NewModel(%+v) error = %v, want error = %v", tt.cfg, err, tt.wantErr)
			continue
		}
		if err != nil {
			continue
		}
		if m.ID != tt.id || string(m.ProviderMeta.API) != tt.api {
			t.Errorf("NewModel(%+v) = %s %s, want = %s %s", tt.cfg, m.ID, m.ProviderMeta.API, tt.id, tt.api)
		}
		if c := m.ProviderMeta.Compat; c == nil || c.SupportsMessageThreads == nil || *c.SupportsMessageThreads {
			t.Errorf("NewModel(%+v) message threads = on, want = off", tt.cfg)
		}
	}
}

func TestSystemPromptPage(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	box := toolbox(t, &caller{})
	tests := []struct {
		name, page string
		want       bool
	}{
		{"none", "", false},
		{"blank", "  ", false},
		{"customer", "/customers/c_1: customer Acme", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := chat.SystemPrompt(now, box, tt.page)
			has := strings.Contains(got, "console page")
			if has != tt.want {
				t.Errorf("mentions the page = %v, want = %v", has, tt.want)
			}
			if tt.want && !strings.Contains(got, `"/customers/c_1: customer Acme"`) {
				t.Errorf("got = %q, want the page quoted", got)
			}
		})
	}
}
