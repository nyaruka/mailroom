package goflow

import (
	"context"
	"strings"
	"sync"
	"text/template"

	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/excellent"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/engine"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/shopspring/decimal"
)

const (
	// MaxContactNameLength is the maximum length of a contact name (matches the database column)
	MaxContactNameLength = 128

	maxStepsPerSprint    = 250 // the maximum number of steps allowed per engine sprint
	maxSprintsPerSession = 250 // the maximum number of sprints allowed per engine session
	maxRunsPerSession    = 250 // the maximum number of runs allowed per engine session
	maxValueLength       = 640 // the maximum size in characters for contact field values and run result values
)

var eng, simulator flows.Engine
var engInit, simulatorInit sync.Once

var checkSendable func(*runtime.Runtime) flows.CheckSendableCallback
var claimURN func(*runtime.Runtime) flows.ClaimURNCallback
var emailFactory func(*runtime.Runtime, bool) engine.EmailServiceFactory
var modelFactory func(*runtime.Runtime) engine.ModelServiceFactory
var airtimeFactory func(*runtime.Runtime) engine.AirtimeServiceFactory
var webhookFactory func(*runtime.Runtime, map[string]string) engine.WebhookServiceFactory
var serviceRequestDoer func(*runtime.Runtime) engine.ServiceRequestDoer
var llmPrompts map[string]*template.Template

func Reset() {
	engInit, eng = sync.Once{}, nil
	simulatorInit, simulator = sync.Once{}, nil
}

func RegisterCheckSendable(f func(*runtime.Runtime) flows.CheckSendableCallback) {
	checkSendable = f
}

func RegisterClaimURN(f func(*runtime.Runtime) flows.ClaimURNCallback) {
	claimURN = f
}

// RegisterEmailServiceFactory can be used by outside callers to register a email service factory
// for use by the engine. It takes whether the engine is the simulator as simulated sessions only fake sending.
func RegisterEmailServiceFactory(f func(*runtime.Runtime, bool) engine.EmailServiceFactory) {
	emailFactory = f
}

// RegisterModelServiceFactory can be used by outside callers to register a model service factory
// for use by the engine
func RegisterModelServiceFactory(f func(*runtime.Runtime) engine.ModelServiceFactory) {
	modelFactory = f
}

// RegisterAirtimeServiceFactory can be used by outside callers to register a airtime serivce factory
// for use by the engine
func RegisterAirtimeServiceFactory(f func(*runtime.Runtime) engine.AirtimeServiceFactory) {
	airtimeFactory = f
}

// RegisterWebhookServiceFactory can be used by outside callers to register a webhook service factory
// for use by the engine. It takes the default headers as these vary between the real and simulator engines.
func RegisterWebhookServiceFactory(f func(*runtime.Runtime, map[string]string) engine.WebhookServiceFactory) {
	webhookFactory = f
}

// RegisterServiceRequestDoer can be used by outside callers to register what does service requests for real sessions
func RegisterServiceRequestDoer(f func(*runtime.Runtime) engine.ServiceRequestDoer) {
	serviceRequestDoer = f
}

// RegisterAirtimeServiceFactory can be used by outside callers to register a airtime serivce factory
// for use by the engine
func RegisterLLMPrompts(p map[string]*template.Template) {
	llmPrompts = p
}

// userAgent returns the User-Agent header value for webhook calls. Only the major.minor
// portion of the version is included to avoid leaking specific build details.
func userAgent(version string) string {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) >= 2 {
		return "Mailroom/" + parts[0] + "." + parts[1]
	}
	return "Mailroom/" + version
}

// Engine returns the global engine instance for use with real sessions
func Engine(rt *runtime.Runtime) flows.Engine {
	engInit.Do(func() {
		webhookHeaders := map[string]string{
			"User-Agent":      userAgent(rt.Config.Version),
			"X-Mailroom-Mode": "normal",
		}

		b := engine.NewBuilder().
			WithHTTPClient(rt.HTTP.Engine).
			WithWebhookServiceFactory(webhookFactory(rt, webhookHeaders)).
			WithModelServiceFactory(modelFactory(rt)).
			WithEmailServiceFactory(emailFactory(rt, false)).
			WithAirtimeServiceFactory(airtimeFactory(rt)).
			WithEvaluationBudget(excellent.DefaultEvaluationBudget).
			WithMaxStepsPerSprint(maxStepsPerSprint).
			WithMaxSprintsPerSession(maxSprintsPerSession).
			WithMaxRunsPerSession(maxRunsPerSession).
			WithMaxNameChars(MaxContactNameLength).
			WithMaxFieldChars(maxValueLength).
			WithMaxResultChars(maxValueLength).
			WithWebhookLimits(256*1024, rt.Config.WebhooksMaxBodyBytes).
			WithLLMPrompts(llmPrompts).
			WithCheckSendable(checkSendable(rt)).
			WithClaimURN(claimURN(rt))

		if serviceRequestDoer != nil {
			b.WithServiceRequestDoer(serviceRequestDoer(rt))
		}

		eng = b.Build()
	})

	return eng
}

// Simulator returns the global engine instance for use with simulated sessions
func Simulator(ctx context.Context, rt *runtime.Runtime) flows.Engine {
	simulatorInit.Do(func() {
		webhookHeaders := map[string]string{
			"User-Agent":      userAgent(rt.Config.Version),
			"X-Mailroom-Mode": "simulation",
		}

		simulator = engine.NewBuilder().
			WithHTTPClient(rt.HTTP.Simulator).
			WithWebhookServiceFactory(webhookFactory(rt, webhookHeaders)).
			WithModelServiceFactory(modelFactory(rt)).                 // simulated sessions do real LLM calls
			WithEmailServiceFactory(emailFactory(rt, true)).           // but faked emails
			WithAirtimeServiceFactory(simulatorAirtimeServiceFactory). // and faked airtime transfers
			WithEvaluationBudget(excellent.DefaultEvaluationBudget).
			WithMaxStepsPerSprint(maxStepsPerSprint).
			WithMaxSprintsPerSession(maxSprintsPerSession).
			WithMaxRunsPerSession(maxRunsPerSession).
			WithMaxNameChars(MaxContactNameLength).
			WithMaxFieldChars(maxValueLength).
			WithMaxResultChars(maxValueLength).
			WithWebhookLimits(256*1024, rt.Config.WebhooksMaxBodyBytes).
			WithLLMPrompts(llmPrompts).
			Build()
	})

	return simulator
}

func simulatorAirtimeServiceFactory(flows.SessionAssets) (flows.AirtimeService, error) {
	return &simulatorAirtimeService{}, nil
}

type simulatorAirtimeService struct{}

func (s *simulatorAirtimeService) Create(ctx context.Context, transferUUID events.EventUUID, sender urns.URN, recipient urns.URN, amounts map[string]decimal.Decimal, logHTTP core.HTTPLogCallback) (*core.AirtimeTransfer, error) {
	transfer := &core.AirtimeTransfer{
		// fake but non-empty so simulated flows that branch on @results.airtime.external_id behave as
		// they would in production (where the real DT One service always populates this)
		ExternalID: "123456789",
		Sender:     sender,
		Recipient:  recipient,
		Amount:     decimal.Zero,
	}

	// pick arbitrary currency/amount pair in map
	for currency, amount := range amounts {
		transfer.Currency = currency
		transfer.Amount = amount
		break
	}

	return transfer, nil
}

func (s *simulatorAirtimeService) Confirm(ctx context.Context, transfer *core.AirtimeTransfer, logHTTP core.HTTPLogCallback) error {
	return nil
}
