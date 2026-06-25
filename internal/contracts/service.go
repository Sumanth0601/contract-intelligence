package contracts

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sumanth/contract-intelligence/internal/llm"
)

const systemPrompt = `You are a healthcare contract parser. Extract all procedure reimbursement rules from the contract text provided.
Return ONLY a valid JSON array. No explanation. No markdown. No code fences.

Each object must have:
- "procedure_code": string (e.g. "99213")
- "network_type": "in_network" or "out_of_network"
- "rate": number (dollar amount)

If out-of-network is expressed as a percentage of in-network, calculate the actual dollar amount.
If a rule is ambiguous, omit it.`

// Rule is a single extracted reimbursement rule.
type Rule struct {
	ProcedureCode string  `json:"procedure_code"`
	NetworkType   string  `json:"network_type"`
	Rate          float64 `json:"rate"`
}

// ParseResult is what the handler returns to the caller.
type ParseResult struct {
	ContractID     string `json:"contract_id"`
	Name           string `json:"name"`
	RulesExtracted int    `json:"rules_extracted"`
	Rules          []Rule `json:"rules"`
}

// LLMParseError is returned when the LLM response cannot be unmarshalled.
type LLMParseError struct{}

func (e *LLMParseError) Error() string { return "LLM returned unparseable output" }

type Service struct {
	repo      *Repository
	llmClient *llm.Client
}

func NewService(repo *Repository, llmClient *llm.Client) *Service {
	return &Service{repo: repo, llmClient: llmClient}
}

func (s *Service) ParseContract(ctx context.Context, name, text string) (*ParseResult, error) {
	raw, err := s.llmClient.Complete(ctx, systemPrompt, text)
	if err != nil {
		return nil, fmt.Errorf("llm: %w", err)
	}

	var rules []Rule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return nil, &LLMParseError{}
	}

	contractID, err := s.repo.CreateContract(ctx, name, text)
	if err != nil {
		return nil, fmt.Errorf("db: %w", err)
	}

	if err := s.repo.CreateRules(ctx, contractID, rules); err != nil {
		return nil, fmt.Errorf("db rules: %w", err)
	}

	return &ParseResult{
		ContractID:     contractID,
		Name:           name,
		RulesExtracted: len(rules),
		Rules:          rules,
	}, nil
}
