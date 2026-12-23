package llm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/param"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"
)

// DefaultModel is OpenAI's least expensive current model with strict
// structured outputs (checked in December 2026).
const DefaultModel = "gpt-6-luna"

const defaultBaseURL = "https://api.openai.com/v1/"

// Price is in millionths of a US dollar per million tokens.
type Price struct{ Input, Output int64 }

var prices = map[string]Price{
	"gpt-6-luna":    {100_000, 500_000},
	"gpt-5.6-luna":  {200_000, 1_200_000},
	"gpt-5.4-nano":  {200_000, 1_250_000},
	"gpt-5.4-mini":  {750_000, 4_500_000},
	"gpt-6.1-terra": {1_000_000, 5_000_000},
	"gpt-6.2-sol":   {2_000_000, 10_000_000},
	"gpt-6.3-astra": {8_000_000, 40_000_000},
}

// unknownPrice is deliberately high, so an unlisted model stops early instead
// of overspending.
var unknownPrice = Price{10_000_000, 50_000_000}

// Options configures the OpenAI engine. Zero values take the defaults.
type Options struct {
	APIKey        string
	Model         string
	BaseURL       string
	Price         *Price        // overrides the built-in price for Model
	AttemptLimit  time.Duration // per attempt, default 12 s
	TotalLimit    time.Duration // including the retry, default 20 s
	MemberDaily   int64         // millionths of a dollar, default 50,000 ($0.05)
	GlobalMonthly int64         // millionths of a dollar, default 50,000,000 ($50)

	allowHTTP bool // tests only
}

// Diagnostic describes a call without any content. It is safe to log.
type Diagnostic struct {
	Purpose      string
	Model        string
	Outcome      string // ok, budget, breaker_open, timeout, rate_limited, server_error, auth, bad_request, network, refused, incomplete, malformed, invalid, usage_store
	Status       int
	RequestID    string
	Latency      time.Duration
	InputTokens  int64
	OutputTokens int64
	CostMicro    int64
}

// OpenAI calls the Responses API and hands over to Rules on any failure.
type OpenAI struct {
	c       *Catalog
	rules   *Rules
	client  openai.Client
	opts    Options
	price   Price
	usage   UsageStore
	breaker *breaker
	clock   func() time.Time
	log     *slog.Logger
	observe func(Diagnostic)
}

const maxResponseBytes = 256 << 10

// NewOpenAI builds the engine. Share one instance per process, because it holds
// the circuit breaker.
func NewOpenAI(c *Catalog, o Options, usage UsageStore, clock func() time.Time, log *slog.Logger) (*OpenAI, error) {
	if o.APIKey == "" {
		return nil, errors.New("llm: an OpenAI key is required")
	}
	if usage == nil || clock == nil {
		return nil, errors.New("llm: a usage store and a clock are required")
	}
	if o.Model == "" {
		o.Model = DefaultModel
	}
	if o.BaseURL == "" {
		o.BaseURL = defaultBaseURL
	}
	if o.AttemptLimit <= 0 {
		o.AttemptLimit = 12 * time.Second
	}
	if o.TotalLimit <= 0 {
		o.TotalLimit = 20 * time.Second
	}
	if o.MemberDaily <= 0 {
		o.MemberDaily = 50_000
	}
	if o.GlobalMonthly <= 0 {
		o.GlobalMonthly = 50_000_000
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	price, ok := prices[o.Model]
	if !ok {
		price = unknownPrice
	}
	if o.Price != nil {
		price = *o.Price
	}
	ro := []option.RequestOption{
		option.WithAPIKey(o.APIKey),
		option.WithBaseURL(o.BaseURL),
		option.WithMaxRetries(1),
		option.WithMaxRetryDelay(2 * time.Second),
		option.WithRequestTimeout(o.AttemptLimit),
		option.WithMiddleware(capResponse),
	}
	if o.allowHTTP {
		ro = append(ro, option.WithUnsafeAllowHTTP())
	}
	return &OpenAI{
		c: c, rules: NewRules(c), client: openai.NewClient(ro...), opts: o, price: price, usage: usage,
		breaker: &breaker{threshold: 5, cooldown: 30 * time.Second}, clock: clock, log: log,
	}, nil
}

// Name implements Engine.
func (o *OpenAI) Name() string { return "openai" }

// capResponse refuses to read an unreasonably large response. It is middleware
// because the SDK replaces the caller's transport for local addresses.
func capResponse(r *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	res, err := next(r)
	if err == nil && res.Body != nil {
		res.Body = &cappedBody{res.Body, maxResponseBytes}
	}
	return res, err
}

var errTooLarge = errors.New("llm: response too large")

type cappedBody struct {
	io.ReadCloser
	left int64
}

func (b *cappedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, errTooLarge
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.ReadCloser.Read(p)
	b.left -= int64(n)
	return n, err
}

// errFallback means "use the rules engine". It carries no provider detail.
var errFallback = errors.New("llm: fall back to rules")

// call makes one budgeted request and decodes a strictly shaped answer into
// out. Any error is errFallback or the caller's own context error.
func (o *OpenAI) call(ctx context.Context, purpose, profileID, instructions string, data any, name string, sch schema, maxOutput int64, out any) error {
	d := Diagnostic{Purpose: purpose, Model: o.opts.Model}
	start := o.clock()
	defer func() {
		d.Latency = o.clock().Sub(start)
		o.report(ctx, d)
	}()

	// Go's encoder also escapes <, > and &, so data cannot imitate markup.
	body, err := json.Marshal(data)
	if err != nil {
		d.Outcome = "malformed"
		return errFallback
	}
	if !o.breaker.allow(start) {
		d.Outcome = "breaker_open"
		return errFallback
	}
	schemaBytes, _ := json.Marshal(sch)
	// Three bytes per token overestimates English. The retry may be billed too.
	inputMax := int64(len(body)+len(instructions)+len(schemaBytes))/3 + 200
	estimate := 2 * o.cost(inputMax, maxOutput)
	id, err := o.usage.Reserve(ctx, Spend{ProfileID: profileID, Purpose: purpose, Model: o.opts.Model, EstimateMicro: estimate,
		Now: start, MemberDaily: o.opts.MemberDaily, GlobalMonthly: o.opts.GlobalMonthly})
	if err != nil {
		o.breaker.release()
		if ctx.Err() != nil {
			d.Outcome = "canceled"
			return ctx.Err()
		}
		d.Outcome = "usage_store"
		if errors.Is(err, ErrBudget) {
			d.Outcome = "budget"
		}
		return errFallback
	}
	settled := Outcome{CostMicro: estimate} // keep the worst case unless we learn better
	defer func() {
		d.InputTokens, d.OutputTokens, d.CostMicro = settled.InputTokens, settled.OutputTokens, settled.CostMicro
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := o.usage.Settle(sctx, id, settled); err != nil {
			o.log.WarnContext(ctx, "llm usage not settled", "purpose", purpose)
		}
	}()

	cctx, cancel := context.WithTimeout(ctx, o.opts.TotalLimit)
	defer cancel()
	sum := sha256.Sum256([]byte("alter/safety/v1:" + profileID))
	params := responses.ResponseNewParams{
		Model:           o.opts.Model,
		Instructions:    param.NewOpt(instructions),
		Input:           responses.ResponseNewParamsInputUnion{OfString: param.NewOpt(string(body))},
		Store:           param.NewOpt(false),
		MaxOutputTokens: param.NewOpt(maxOutput),
		Text: responses.ResponseTextConfigParam{Format: responses.ResponseFormatTextConfigUnionParam{
			OfJSONSchema: &responses.ResponseFormatTextJSONSchemaConfigParam{Name: name, Schema: sch, Strict: param.NewOpt(true)},
		}},
	}
	if profileID != "" {
		params.SafetyIdentifier = param.NewOpt(hex.EncodeToString(sum[:]))
	}
	if reasoningOff[o.opts.Model] {
		params.Reasoning = shared.ReasoningParam{Effort: shared.ReasoningEffortNone}
	}
	res, err := o.client.Responses.New(cctx, params)
	if err != nil {
		if ctx.Err() != nil {
			d.Outcome = "canceled"
			o.breaker.release()
			return ctx.Err()
		}
		d.Outcome, d.Status, d.RequestID = classify(cctx, err)
		if d.Status != 0 {
			settled.CostMicro = 0 // the provider answered with an error, which is not billed
		}
		o.breaker.record(o.clock(), false)
		return errFallback
	}
	settled.InputTokens, settled.OutputTokens = res.Usage.InputTokens, res.Usage.OutputTokens
	settled.CostMicro = o.cost(res.Usage.InputTokens, res.Usage.OutputTokens)
	o.breaker.record(o.clock(), true)

	if res.Status != responses.ResponseStatusCompleted {
		d.Outcome = "incomplete"
		return errFallback
	}
	for _, item := range res.Output {
		for _, part := range item.Content {
			if part.Type == "refusal" {
				d.Outcome = "refused"
				return errFallback
			}
		}
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(res.OutputText())))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		d.Outcome = "malformed"
		return errFallback
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		d.Outcome = "malformed"
		return errFallback
	}
	d.Outcome = "ok"
	settled.OK = true
	return nil
}

// reasoningOff lists models that accept effort "none". These tasks are short
// extractions, so reasoning tokens would only add cost and delay.
var reasoningOff = map[string]bool{"gpt-6-luna": true, "gpt-6.1-terra": true}

func (o *OpenAI) cost(in, out int64) int64 {
	return (in*o.price.Input + out*o.price.Output + 999_999) / 1_000_000
}

// classify names a failure. It never keeps the error text, which can quote the
// request.
func classify(ctx context.Context, err error) (string, int, string) {
	var api *openai.Error
	if errors.As(err, &api) {
		id := ""
		if api.Response != nil {
			id = api.Response.Header.Get("x-request-id")
		}
		switch {
		case api.StatusCode == http.StatusTooManyRequests:
			return "rate_limited", api.StatusCode, id
		case api.StatusCode == http.StatusUnauthorized || api.StatusCode == http.StatusForbidden:
			return "auth", api.StatusCode, id
		case api.StatusCode >= 500:
			return "server_error", api.StatusCode, id
		}
		return "bad_request", api.StatusCode, id
	}
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return "timeout", 0, ""
	}
	if errors.Is(err, errTooLarge) {
		return "too_large", 0, ""
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) || strings.Contains(err.Error(), "decoding") {
		return "malformed", 0, ""
	}
	return "network", 0, ""
}

func (o *OpenAI) report(ctx context.Context, d Diagnostic) {
	if o.observe != nil {
		o.observe(d)
	}
	level := slog.LevelInfo
	if d.Outcome != "ok" {
		level = slog.LevelWarn
	}
	o.log.Log(ctx, level, "llm call", "purpose", d.Purpose, "model", d.Model, "outcome", d.Outcome, "status", d.Status,
		"request_id", d.RequestID, "ms", d.Latency.Milliseconds(), "input_tokens", d.InputTokens, "output_tokens", d.OutputTokens, "cost_micros", d.CostMicro)
}

// invalid notes output that was well formed but failed Go's checks.
func (o *OpenAI) invalid(ctx context.Context, purpose string) {
	o.report(ctx, Diagnostic{Purpose: purpose, Model: o.opts.Model, Outcome: "invalid"})
}
