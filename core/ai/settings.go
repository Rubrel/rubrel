package ai

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/permission"
)

// Settings say what AI may do on the site and what it may use: one document, saved whole.
type Settings struct {
	// Currency labels the amounts. Nothing is converted: the prices are entered in it.
	Currency string `json:"currency"`
	// Limit is the monthly limit of the whole site.
	Limit Limit `json:"limit"`
	// Prices are per model. A provider does not tell its prices, so the administrator does.
	Prices map[string]Price `json:"prices"`
	// Tasks hold the profile of each task that was set up. A task without a provider is off.
	Tasks map[string]Profile `json:"tasks"`
}

// Limit stops the calls of a calendar month (UTC) before they go over. A nil bound does not limit.
type Limit struct {
	Tokens *int64   `json:"tokens"`
	Amount *float64 `json:"amount"`
}

// Price is what a million tokens cost, in the site's currency.
type Price struct {
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
}

// Profile is how a task is run.
type Profile struct {
	// Provider is a provider's identifier, or empty: the task is off.
	Provider string `json:"provider"`
	// Model replaces the provider's own when set.
	Model string `json:"model"`
	// MaxTokens replaces the task's own bound when set.
	MaxTokens   int      `json:"max_tokens"`
	Temperature *float64 `json:"temperature"`
	Effort      string   `json:"effort"`
	Limit       Limit    `json:"limit"`
}

// monthlyTokens is the limit of a site until an administrator sets another: some two hundred
// suggestions with a small model. A site never starts without one.
const monthlyTokens = 1_000_000

func defaults() Settings {
	tokens := int64(monthlyTokens)
	return Settings{Currency: "EUR", Limit: Limit{Tokens: &tokens}, Prices: map[string]Price{}, Tasks: map[string]Profile{}}
}

const (
	maxPrices     = 100
	maxAmount     = 1e9
	minTaskTokens = 100
	maxTaskTokens = 32_000
)

var (
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	efforts      = []string{"", "low", "medium", "high"}
)

func amount(v float64) bool { return v >= 0 && v <= maxAmount } // false for NaN

func (l Limit) check() error {
	if (l.Tokens != nil && *l.Tokens < 0) || (l.Amount != nil && !amount(*l.Amount)) {
		return invalid("a limit is a positive number")
	}
	return nil
}

func (p Profile) check() error {
	switch {
	case len(p.Model) > maxModel || strings.ContainsFunc(p.Model, unprintable):
		return invalid("the model must be a name of at most %d characters", maxModel)
	case p.MaxTokens != 0 && (p.MaxTokens < minTaskTokens || p.MaxTokens > maxTaskTokens):
		return invalid("the length of an answer is %d to %d tokens", minTaskTokens, maxTaskTokens)
	case p.Temperature != nil && (*p.Temperature < 0 || *p.Temperature > 2):
		return invalid("the temperature is 0 to 2")
	case !slices.Contains(efforts, p.Effort):
		return invalid("%q is not a level of effort", p.Effort)
	}
	return p.Limit.check()
}

func (s Settings) check() error {
	if !currencyCode.MatchString(s.Currency) {
		return invalid("the currency is a code of three letters, such as EUR")
	}
	if len(s.Prices) > maxPrices {
		return invalid("there are more than %d prices", maxPrices)
	}
	for model, price := range s.Prices {
		if model == "" || len(model) > maxModel || !amount(price.Input) || !amount(price.Output) {
			return invalid("a price is a positive number, for a model")
		}
	}
	for name, profile := range s.Tasks {
		if _, ok := TaskNamed(name); !ok {
			return invalid("%q is not a task", name)
		}
		if err := profile.check(); err != nil {
			return err
		}
	}
	return s.Limit.check()
}

// Totals are what calls used.
type Totals struct {
	Tokens int64
	// Micros is an amount in millionths of the site's currency.
	Micros int64
}

// Allows reports whether asked fits under the limit once used was.
func (l Limit) Allows(used, asked Totals) bool {
	return (l.Tokens == nil || used.Tokens+asked.Tokens <= *l.Tokens) &&
		(l.Amount == nil || float64(used.Micros+asked.Micros) <= *l.Amount*1e6)
}

// cost is what a use costs, rounded up. A price per million tokens is the price of one in millionths.
func (s Settings) cost(model string, u Usage) (micros int64, known bool) {
	price, known := s.Prices[model]
	return int64(math.Ceil(float64(u.Input)*price.Input + float64(u.Output)*price.Output)), known
}

// ErrNoPrice keeps a limit in money from being passed unseen.
var ErrNoPrice = errors.New("a monthly amount is set, but not the price of this model")

func (s *Service) settings(ctx context.Context) (Settings, int, error) {
	raw, version, err := s.Store.Settings(ctx)
	out := defaults()
	if err == nil && version > 0 {
		err = json.Unmarshal(raw, &out)
	}
	return out, version, err
}

// SaveSettings replaces the settings, if they are still the version the person read.
func (s *Service) SaveSettings(ctx context.Context, by auth.Session, next Settings, version int) error {
	const action = "ai.settings.update"
	return s.run(ctx, by, action, "", func() error {
		if err := next.check(); err != nil {
			return err
		}
		for _, profile := range next.Tasks {
			if profile.Provider == "" {
				continue
			}
			if _, _, err := s.Store.Provider(ctx, profile.Provider); errors.Is(err, permission.ErrNotFound) {
				return invalid("the provider of a task does not exist any more")
			} else if err != nil {
				return err
			}
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		return s.Store.SaveSettings(ctx, raw, version, line(ctx, by, action, "", map[string]any{"settings": next}))
	})
}
