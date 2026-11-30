// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/MichaelKinsy/PiG/agent"
	"github.com/MichaelKinsy/PiG/ai"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/ee/assistant/store"
	"github.com/tanvoxyz/tanvo/ee/assistant/tools"
	assistantv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/assistant/v1"
)

// conversationOf returns the API's conversation of c.
func conversationOf(c store.Conversation) *assistantv1.Conversation {
	out := &assistantv1.Conversation{}
	out.SetId(c.ID)
	out.SetName(c.Name)
	out.SetCreatedAt(timestamppb.New(c.CreatedAt))
	out.SetUpdatedAt(timestamppb.New(c.UpdatedAt))
	return out
}

// messageOf returns the API's message of a stored message.
func messageOf(m store.Message) (*assistantv1.Message, error) {
	var am agent.AgentMessage
	if err := json.Unmarshal(m.Body, &am); err != nil {
		return nil, fmt.Errorf("server: message %s: %w", m.ID, err)
	}
	return messageOfAgent(m.ID, m.CreatedAt, am), nil
}

// messageOfAgent returns the API's message of an agent message.
func messageOfAgent(id string, at time.Time, am agent.AgentMessage) *assistantv1.Message {
	out := &assistantv1.Message{}
	out.SetId(id)
	out.SetCreatedAt(timestamppb.New(at))
	switch {
	case am.User != nil:
		out.SetRole(assistantv1.Role_ROLE_USER)
		out.SetText(userText(am.User.Content))
	case am.Assistant != nil:
		out.SetRole(assistantv1.Role_ROLE_ASSISTANT)
		var text []string
		var calls []*assistantv1.ToolCall
		for _, block := range am.Assistant.Content {
			switch c := block.(type) {
			case ai.TextContent:
				text = append(text, c.Text)
			case ai.ToolCall:
				calls = append(calls, toolCallOf(c.ID, c.Name, c.Arguments))
			}
		}
		out.SetText(strings.Join(text, "\n\n"))
		out.SetToolCalls(calls)
		switch am.Assistant.StopReason {
		case ai.StopReasonError:
			msg := am.Assistant.ErrorMessage
			if msg == "" {
				msg = "The model failed to answer."
			}
			out.SetError(msg)
		case ai.StopReasonAborted:
			out.SetError("Stopped.")
		}
	case am.ToolResult != nil:
		out.SetRole(assistantv1.Role_ROLE_TOOL)
		out.SetToolResult(toolResultOf(am.ToolResult.ToolCallID, am.ToolResult.ToolName, am.ToolResult.Content,
			am.ToolResult.IsError, am.ToolResult.Details))
	}
	return out
}

// userText returns the text of a member's message.
func userText(c ai.UserContent) string {
	switch c := c.(type) {
	case ai.UserText:
		return string(c)
	case ai.UserContentBlocks:
		var parts []string
		for _, block := range c {
			if t, ok := block.(ai.TextContent); ok {
				parts = append(parts, t.Text)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

// toolCallOf returns the API's tool call: a call_tool call is shown as
// the call of the RPC it names.
func toolCallOf(id, name string, args any) *assistantv1.ToolCall {
	raw, _ := json.Marshal(args)
	if name == tools.CallTool {
		var inner tools.CallArguments
		if err := json.Unmarshal(raw, &inner); err == nil && inner.Name != "" {
			name = inner.Name
			raw = inner.Arguments
			if len(raw) == 0 {
				raw = []byte("{}")
			}
		}
	}
	out := &assistantv1.ToolCall{}
	out.SetId(id)
	out.SetName(name)
	out.SetArguments(string(raw))
	return out
}

// toolResultOf returns the API's tool result: a call_tool result names
// the RPC called and whether it can be exported.
func toolResultOf(id, name string, content []ai.ToolResultMessageContent, isError bool, details any) *assistantv1.ToolResult {
	var text []string
	for _, c := range content {
		if t, ok := c.(ai.TextContent); ok {
			text = append(text, t.Text)
		}
	}
	out := &assistantv1.ToolResult{}
	out.SetToolCallId(id)
	out.SetName(name)
	out.SetContent(strings.Join(text, "\n"))
	out.SetIsError(isError)
	if d, ok := detailsOf(details); ok && d.RPC != "" {
		out.SetName(d.RPC)
		out.SetExportable(d.Exportable && !isError)
	}
	return out
}

// detailsOf decodes the details of a call_tool result: a [tools.Details]
// when the tool just ran, a map when read back from the store.
func detailsOf(details any) (tools.Details, bool) {
	switch d := details.(type) {
	case nil:
		return tools.Details{}, false
	case tools.Details:
		return d, true
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return tools.Details{}, false
	}
	var d tools.Details
	if err := json.Unmarshal(raw, &d); err != nil {
		return tools.Details{}, false
	}
	return d, true
}
