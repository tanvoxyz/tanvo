// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package chat runs the assistant's agent with PiG: one run per message
// of the member, over the conversation's history, with the tools of a
// [tools.Toolbox], on the configured model provider.
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MichaelKinsy/PiG/agent"
	"github.com/MichaelKinsy/PiG/ai"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/tanvoxyz/tanvo/ee/assistant/tools"
)

// The model providers.
const (
	ProviderAnthropic        = "anthropic"
	ProviderOpenAI           = "openai"
	ProviderMistral          = "mistral"
	ProviderOpenAICompatible = "openai-compatible"
)

// defaultModels are the models of each provider when none is set.
var defaultModels = map[string]string{
	ProviderAnthropic: "claude-sonnet-4-5",
	ProviderOpenAI:    "gpt-5",
	ProviderMistral:   "mistral-large-latest",
}

// apis and baseURLs are the API and URL of the models of each provider
// that PiG's catalog does not list.
var (
	apis = map[string]ai.API{
		ProviderAnthropic: ai.APIAnthropicMessages,
		ProviderOpenAI:    ai.APIOpenAIResponses,
		ProviderMistral:   ai.APIMistralConversations,
	}
	baseURLs = map[string]string{
		ProviderAnthropic: "https://api.anthropic.com",
		ProviderOpenAI:    "https://api.openai.com/v1",
		ProviderMistral:   "https://api.mistral.ai",
	}
)

// Config selects the model.
type Config struct {
	// Provider is anthropic, openai, mistral or openai-compatible.
	Provider string
	// Model is the provider's model ID; each provider but
	// openai-compatible has a default.
	Model string
	// BaseURL overrides the provider's API URL; openai-compatible needs it.
	BaseURL string
}

// NewModel returns the model of cfg.
func NewModel(cfg Config) (*ai.Model, error) {
	id := cfg.Model
	if id == "" {
		id = defaultModels[cfg.Provider]
	}
	var m *ai.Model
	switch cfg.Provider {
	case ProviderAnthropic, ProviderOpenAI, ProviderMistral:
		if m = ai.GetBuiltinModel(cfg.Provider, id); m == nil {
			m = custom(id, cfg.Provider, apis[cfg.Provider])
			m.ProviderMeta.BaseURL = baseURLs[cfg.Provider]
		}
	case ProviderOpenAICompatible:
		if id == "" || cfg.BaseURL == "" {
			return nil, errors.New("chat: an openai-compatible provider needs a model and a base URL")
		}
		m = custom(id, "openai-compatible", ai.APIOpenAICompletions)
	default:
		return nil, fmt.Errorf("chat: unknown provider %q (want anthropic, openai, mistral or openai-compatible)", cfg.Provider)
	}
	if cfg.BaseURL != "" {
		m.ProviderMeta.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")
	}
	// Anthropic's message threads keep state in the process, keyed by
	// session; replicas would not share it.
	if m.ProviderMeta.Compat == nil {
		m.ProviderMeta.Compat = &ai.ModelCompat{}
	}
	m.ProviderMeta.Compat.SupportsMessageThreads = new(false)
	return m, nil
}

// custom returns a model the catalog does not know.
func custom(id, provider string, api ai.API) *ai.Model {
	return &ai.Model{
		ID:          id,
		DisplayName: id,
		Input:       []ai.ModelInputModality{"text"},
		Capabilities: ai.ModelCapabilities{
			SupportsToolUse: true,
			ContextWindow:   128_000,
			MaxOutputTokens: 8_192,
		},
		ProviderMeta: ai.ProviderMetadata{ProviderID: provider, API: api},
	}
}

// scope is the instrumentation scope of the runs' telemetry.
const scope = "github.com/tanvoxyz/tanvo/ee/assistant/chat"

// Options configure a [Runner].
type Options struct {
	// Model is the model.
	Model *ai.Model
	// APIKey is the provider's API key.
	APIKey string
	// HTTPClient calls the provider; http.DefaultClient when nil.
	HTTPClient *http.Client
	// MaxTurns bounds the model's turns per message; 24 when zero.
	MaxTurns int
	// Now is the clock; time.Now when nil.
	Now func() time.Time
	// Meter is the meter provider; nil means none.
	Meter metric.MeterProvider
}

// Runner runs the agent.
type Runner struct {
	opts  Options
	usage metric.Int64Histogram
}

// NewRunner returns the runner of opts.
func NewRunner(opts Options) (*Runner, error) {
	if opts.Model == nil {
		return nil, errors.New("chat: a model is required")
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = http.DefaultClient
	}
	if opts.MaxTurns == 0 {
		opts.MaxTurns = 24
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	r := &Runner{opts: opts}
	if opts.Meter != nil {
		var err error
		r.usage, err = opts.Meter.Meter(scope).Int64Histogram("gen_ai.client.token.usage",
			metric.WithUnit("{token}"), metric.WithDescription("Tokens used by the assistant's model calls."),
			metric.WithExplicitBucketBoundaries(1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304))
		if err != nil {
			return nil, fmt.Errorf("chat: telemetry: %w", err)
		}
	}
	return r, nil
}

// Model returns the runner's model.
func (r *Runner) Model() *ai.Model { return r.opts.Model }

// Turn is one message of the member and how to answer it.
type Turn struct {
	// History is the conversation's messages so far, each the JSON of an
	// agent message.
	History []json.RawMessage
	// Text is the member's message.
	Text string
	// Toolbox is the RPCs the agent may call.
	Toolbox *tools.Toolbox
	// Page is the console page the member is on, empty when unknown.
	Page string
	// OnEvent receives the agent's events as they happen.
	OnEvent func(context.Context, agent.AgentEvent) error
	// OnMessage receives each new message, in order, to be saved: the
	// member's, the assistant's (also when it failed or was stopped) and
	// the tool results. An error stops the run.
	OnMessage func(context.Context, agent.AgentMessage, json.RawMessage) error
}

// ErrMaxTurns reports a run stopped at its bound of turns.
var ErrMaxTurns = errors.New("chat: the assistant stopped after its maximum number of steps")

// Run answers t. It returns when the answer is complete; a provider's
// failure is not an error but the error of the assistant's last message.
func (r *Runner) Run(ctx context.Context, t Turn) error {
	prior := make([]agent.AgentMessage, 0, len(t.History))
	for i, raw := range t.History {
		var m agent.AgentMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("chat: history message %d: %w", i+1, err)
		}
		prior = append(prior, m)
	}
	a, err := agent.NewAgent(agent.AgentOptions{
		InitialState: &agent.AgentInitialState{Messages: prior},
		Model:        r.opts.Model,
		Tools:        t.Toolbox.AgentTools(),
		MaxTurns:     r.opts.MaxTurns,
		SystemPrompt: SystemPrompt(r.opts.Now(), t.Toolbox, t.Page),
		StreamFn:     r.stream,
		GetAPIKey:    func(string) (string, error) { return r.opts.APIKey, nil },
		Identity:     &ai.ClientIdentity{AttributionNull: true},
		OnMessagePersist: func(m agent.AgentMessage) error {
			if m.System != nil || t.OnMessage == nil {
				return nil
			}
			b, err := json.Marshal(m)
			if err != nil {
				return fmt.Errorf("chat: encode message: %w", err)
			}
			return t.OnMessage(ctx, m, b)
		},
	})
	if err != nil {
		return fmt.Errorf("chat: %w", err)
	}
	unsubscribe := a.Subscribe(func(ctx context.Context, ev agent.AgentEvent) error {
		if end, ok := ev.(agent.MessageEndEvent); ok && end.Message.Assistant != nil {
			r.record(ctx, end.Message.Assistant)
		}
		if t.OnEvent != nil {
			return t.OnEvent(ctx, ev)
		}
		return nil
	})
	defer unsubscribe()
	if _, err := a.Send(ctx, t.Text); err != nil {
		if errors.Is(err, agent.ErrMaxTurnsReached) {
			return ErrMaxTurns
		}
		return fmt.Errorf("chat: %w", err)
	}
	return nil
}

// stream streams one model call: with the runner's HTTP client, short
// prompt caching and no server-side continuation, whatever the
// environment says; the faux provider of tests streams itself.
func (r *Runner) stream(ctx context.Context, m *ai.Model, t ai.TranscriptContext, o ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
	o.Fetch = r.opts.HTTPClient
	o.CacheRetention = ai.CacheRetentionShort
	o.DisableContinuation = true
	if m.Provider != nil {
		return m.Provider.Stream(ctx, t, o)
	}
	return ai.StreamSimple(ctx, m, t, o)
}

// record records the tokens of a model call.
func (r *Runner) record(ctx context.Context, m *agent.AssistantMessage) {
	if r.usage == nil || m.Usage == nil {
		return
	}
	base := []attribute.KeyValue{
		attribute.String("gen_ai.operation.name", "chat"),
		attribute.String("gen_ai.provider.name", r.opts.Model.ProviderMeta.ProviderID),
		attribute.String("gen_ai.request.model", r.opts.Model.ID),
	}
	for typ, n := range map[string]int{"input": m.Usage.Input + m.Usage.CacheRead + m.Usage.CacheWrite, "output": m.Usage.Output} {
		r.usage.Record(ctx, int64(n), metric.WithAttributes(append(slices.Clone(base), attribute.String("gen_ai.token.type", typ))...))
	}
}

// Role returns the role of m as the store names it.
func Role(m agent.AgentMessage) string {
	switch {
	case m.User != nil:
		return "user"
	case m.Assistant != nil:
		return "assistant"
	case m.ToolResult != nil:
		return "toolResult"
	}
	return "custom"
}
