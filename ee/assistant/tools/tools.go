// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package tools gives the assistant's agent the API as three tools:
// find_tools searches the RPCs of the MCP catalog (and of the Data API
// when the caller has a Data API token), describe_tool returns one's
// description and input schema, and call_tool calls it with the caller's
// token. Hundreds of RPCs thus cost the model three tool declarations,
// and it reads the schemas of only those it uses.
package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"connectrpc.com/connect/v2"
	"github.com/MichaelKinsy/PiG/agent"
	"github.com/MichaelKinsy/PiG/ai"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/mcp/core"
)

// The names of the agent's tools.
const (
	FindTools    = "find_tools"
	DescribeTool = "describe_tool"
	CallTool     = "call_tool"
)

// DataAPIPrefix starts the names of the Data API's RPCs, which would
// otherwise collide with the core's (get_mrr).
const DataAPIPrefix = "data_api_"

// maxResultBytes bounds a result the model reads; a longer one is cut,
// and the member can export it in full.
const maxResultBytes = 48 << 10

// maxMatches bounds the RPCs find_tools returns.
const maxMatches = 15

// Caller calls an RPC with JSON arguments as the bearer of a token;
// [core.Client] implements it.
type Caller interface {
	Call(ctx context.Context, md protoreflect.MethodDescriptor, token string, args []byte) ([]byte, error)
}

// Source is a catalog of RPCs and how to call them.
type Source struct {
	// Catalog is the RPCs.
	Catalog *catalog.Catalog
	// Caller calls them.
	Caller Caller
	// Token is the caller's token for them.
	Token string
	// Prefix starts the names the agent knows them by.
	Prefix string
}

// RPC is an RPC the agent may call.
type RPC struct {
	// Name is the name the agent knows it by.
	Name string
	// Tool is the RPC in its catalog.
	Tool   *catalog.Tool
	source *Source
}

// Call calls the RPC with args, a JSON object of its request.
func (r *RPC) Call(ctx context.Context, args []byte) ([]byte, error) {
	return r.source.Caller.Call(ctx, r.Tool.Method, r.source.Token, args)
}

// Toolbox is the RPCs of one caller.
type Toolbox struct {
	writes bool
	rpcs   []*RPC
	byName map[string]*RPC
}

// New returns the toolbox of sources. Without writes it holds only the
// RPCs without side effects.
func New(writes bool, sources ...Source) *Toolbox {
	b := &Toolbox{writes: writes, byName: map[string]*RPC{}}
	for i := range sources {
		src := &sources[i]
		for _, t := range src.Catalog.Tools() {
			if !t.ReadOnly && !writes {
				continue
			}
			r := &RPC{Name: src.Prefix + t.Name, Tool: t, source: src}
			b.rpcs = append(b.rpcs, r)
			b.byName[r.Name] = r
		}
	}
	slices.SortFunc(b.rpcs, func(x, y *RPC) int { return strings.Compare(x.Name, y.Name) })
	return b
}

// Writes reports whether the toolbox holds the RPCs that write.
func (b *Toolbox) Writes() bool { return b.writes }

// RPC returns the RPC named name.
func (b *Toolbox) RPC(name string) (*RPC, bool) {
	r, ok := b.byName[name]
	return r, ok
}

// Domains returns the number of RPCs of each domain.
func (b *Toolbox) Domains() map[string]int {
	out := map[string]int{}
	for _, r := range b.rpcs {
		out[r.Tool.Domain]++
	}
	return out
}

// AgentTools returns the agent's tools.
func (b *Toolbox) AgentTools() []agent.AgentTool {
	return []agent.AgentTool{
		&tool{
			name: FindTools,
			description: "Searches the Tanvo API for the tools that do something, by keywords such as " +
				"\"list invoices\" or \"customer usage\", optionally within one domain. Returns their names and summaries.",
			params: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":  map[string]any{"type": "string", "description": "Keywords of what to do."},
					"domain": map[string]any{"type": "string", "description": "A domain to search only, such as invoice."},
				},
				"required":             []string{"query"},
				"additionalProperties": false,
			},
			run: b.find,
		},
		&tool{
			name:        DescribeTool,
			description: "Returns a Tanvo API tool's full description and the JSON Schema of its arguments. Call it before call_tool.",
			params: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "The tool's name, as find_tools returns it."},
				},
				"required":             []string{"name"},
				"additionalProperties": false,
			},
			run: b.describe,
		},
		&tool{
			name: CallTool,
			description: "Calls a Tanvo API tool with arguments that match its schema, as the member, and returns its JSON result. " +
				"A result longer than 48 KiB is cut: ask for smaller pages.",
			params: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":      map[string]any{"type": "string", "description": "The tool's name."},
					"arguments": map[string]any{"type": "object", "description": "The tool's arguments."},
				},
				"required":             []string{"name", "arguments"},
				"additionalProperties": false,
			},
			run: b.call,
		},
	}
}

// CallArguments are the arguments of call_tool.
type CallArguments struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Details are the details of a call_tool result, saved with it.
type Details struct {
	// RPC is the RPC called.
	RPC string `json:"rpc"`
	// Exportable reports a successful call of an RPC without side
	// effects, whose full result can be exported.
	Exportable bool `json:"exportable"`
}

func (b *Toolbox) find(_ context.Context, raw json.RawMessage) (agent.AgentToolResult, error) {
	var args struct {
		Query  string `json:"query"`
		Domain string `json:"domain"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return failure("Invalid arguments: " + err.Error()), nil
	}
	words := keywords(args.Query)
	type match struct {
		rpc   *RPC
		score int
	}
	var matches []match
	for _, r := range b.rpcs {
		if args.Domain != "" && r.Tool.Domain != args.Domain {
			continue
		}
		name, text := strings.ToLower(r.Name), strings.ToLower(r.Tool.Description)
		score := 0
		for _, w := range words {
			switch {
			case strings.Contains(name, w):
				score += 3
			case strings.Contains(text, w):
				score++
			}
		}
		if score > 0 || len(words) == 0 {
			matches = append(matches, match{r, score})
		}
	}
	// Higher scores first; among equals the shorter name, the closer match.
	slices.SortStableFunc(matches, func(x, y match) int {
		return cmp.Or(cmp.Compare(y.score, x.score), cmp.Compare(len(x.rpc.Name), len(y.rpc.Name)))
	})
	if len(matches) == 0 {
		domains := b.Domains()
		names := make([]string, 0, len(domains))
		for d := range domains {
			names = append(names, d)
		}
		slices.Sort(names)
		return text(fmt.Sprintf("No tool matches %q. The domains are: %s.", args.Query, strings.Join(names, ", "))), nil
	}
	var out strings.Builder
	for i, m := range matches {
		if i == maxMatches {
			fmt.Fprintf(&out, "… and %d more; refine the query.\n", len(matches)-maxMatches)
			break
		}
		mode := "read-only"
		if !m.rpc.Tool.ReadOnly {
			mode = "changes data"
		}
		fmt.Fprintf(&out, "%s (%s, %s): %s\n", m.rpc.Name, m.rpc.Tool.Domain, mode, summary(m.rpc.Tool.Description))
	}
	return text(out.String()), nil
}

func (b *Toolbox) describe(_ context.Context, raw json.RawMessage) (agent.AgentToolResult, error) {
	var args struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return failure("Invalid arguments: " + err.Error()), nil
	}
	r, ok := b.byName[args.Name]
	if !ok {
		return b.unknown(args.Name), nil
	}
	schema, err := json.Marshal(r.Tool.InputSchema)
	if err != nil {
		return agent.AgentToolResult{}, fmt.Errorf("tools: schema of %s: %w", r.Name, err)
	}
	return text(fmt.Sprintf("%s\n\n%s\n\nArguments (JSON Schema):\n%s", r.Name, r.Tool.Description, schema)), nil
}

func (b *Toolbox) call(ctx context.Context, raw json.RawMessage) (agent.AgentToolResult, error) {
	var args CallArguments
	if err := json.Unmarshal(raw, &args); err != nil {
		return failure("Invalid arguments: " + err.Error()), nil
	}
	r, ok := b.byName[args.Name]
	if !ok {
		return b.unknown(args.Name), nil
	}
	out, err := r.Call(ctx, args.Arguments)
	if err != nil {
		res := failure(callError(err, r.Name))
		res.Details = Details{RPC: r.Name}
		return res, nil
	}
	s := string(out)
	if len(s) > maxResultBytes {
		cut := maxResultBytes
		for cut > 0 && !utf8Start(s[cut]) {
			cut--
		}
		s = s[:cut] + fmt.Sprintf("\n[cut: the result has %d bytes; ask for a smaller page, or tell the member they can export it in full]", len(out))
	}
	res := text(s)
	res.Details = Details{RPC: r.Name, Exportable: r.Tool.ReadOnly}
	return res, nil
}

// unknown returns the result of a call of an unknown RPC.
func (b *Toolbox) unknown(name string) agent.AgentToolResult {
	msg := fmt.Sprintf("There is no tool %q; find it with find_tools.", name)
	if !b.writes {
		msg += " Tools that change data are not available in this conversation: the member enabled read-only access."
	}
	return failure(msg)
}

// callError returns what the model reads of a failed call.
func callError(err error, name string) string {
	if errors.Is(err, core.ErrArguments) {
		return strings.TrimPrefix(err.Error(), "core: ") + ". Check the tool's schema with describe_tool."
	}
	var cerr *connect.Error
	if errors.As(err, &cerr) {
		if cerr.Code() == connect.CodePermissionDenied {
			return fmt.Sprintf("%s: %s. The member's role does not allow %s.", cerr.Code(), cerr.Message(), name)
		}
		return fmt.Sprintf("%s: %s", cerr.Code(), cerr.Message())
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "The call was cancelled."
	}
	return "The call to Tanvo failed; try again later."
}

// keywords returns the lowercase words of q, plurals singular.
func keywords(q string) []string {
	var out []string
	for w := range strings.FieldsFuncSeq(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) < 2 {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		out = append(out, w)
	}
	return out
}

// summary returns the first sentence of a description.
func summary(desc string) string {
	first, _, _ := strings.Cut(desc, "\n")
	if i := strings.Index(first, ". "); i >= 0 {
		first = first[:i+1]
	}
	return first
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

func text(s string) agent.AgentToolResult {
	return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: s}}}
}

func failure(s string) agent.AgentToolResult {
	r := text(s)
	r.IsError = true
	return r
}

// tool is an agent tool run by a function.
type tool struct {
	name, description string
	params            map[string]any
	run               func(context.Context, json.RawMessage) (agent.AgentToolResult, error)
}

func (t *tool) Name() string  { return t.name }
func (t *tool) Label() string { return t.name }
func (t *tool) Schema() ai.ToolSchema {
	return ai.ToolSchema{Name: t.name, Description: t.description, Parameters: t.params}
}
func (t *tool) ExecutionMode() agent.ToolExecutionMode { return agent.ToolModeParallel }
func (t *tool) Execute(ctx context.Context, _ string, params json.RawMessage, _ agent.ToolUpdateCallback) (agent.AgentToolResult, error) {
	return t.run(ctx, params)
}
