package llm

import (
	"context"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils/guardrail"
)

type Service struct {
	banlistEnabled bool
	banlist        *guardrail.Banlist
	newProvider    func(ctx context.Context) (Provider, error)
}

// ChatTarget gives the Chat model as Admin Settings has it now (PRD P-4,
// D-027). It is read on every call, so a save applies to the next reply.
type ChatTarget func(ctx context.Context) (Target, error)

func NewService(cfg *utils.Config, chat ChatTarget) *Service {
	opts := OptionsFromConfig(cfg)
	return &Service{
		banlistEnabled: cfg.EnableBanlistFilter,
		banlist:        guardrail.NewBanlist(cfg.BannedKeywords),
		newProvider: func(ctx context.Context) (Provider, error) {
			t, err := chat(ctx)
			if err != nil {
				return nil, err
			}
			return NewTargetProvider(t, opts)
		},
	}
}

// NewServiceWithProvider is for tests.
func NewServiceWithProvider(banlistEnabled bool, keywords []string, p Provider) *Service {
	return &Service{
		banlistEnabled: banlistEnabled,
		banlist:        guardrail.NewBanlist(keywords),
		newProvider:    func(context.Context) (Provider, error) { return p, nil },
	}
}

// checkBanlist looks at the user turns only, joined with spaces.
func (s *Service) checkBanlist(msgs []Message) error {
	if !s.banlistEnabled {
		return nil
	}
	var parts []string
	for _, m := range msgs {
		if m.Role == "user" {
			parts = append(parts, m.Content)
		}
	}
	if matched := s.banlist.Check(strings.Join(parts, " ")); len(matched) > 0 {
		log.Warn().Strs("keywords", matched).Msg("llm.guardrail_blocked")
		return &BannedError{Keywords: matched}
	}
	return nil
}

func (s *Service) Generate(ctx context.Context, msgs []Message, p Params) (*Response, error) {
	if err := s.checkBanlist(msgs); err != nil {
		return nil, err
	}
	prov, err := s.newProvider(ctx)
	if err != nil {
		return nil, err
	}
	return prov.Generate(ctx, msgs, p)
}

func (s *Service) OpenStream(ctx context.Context, msgs []Message, p Params) (Stream, error) {
	if err := s.checkBanlist(msgs); err != nil {
		return nil, err
	}
	prov, err := s.newProvider(ctx)
	if err != nil {
		return nil, err
	}
	return prov.OpenStream(ctx, msgs, p)
}
