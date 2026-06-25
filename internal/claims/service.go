package claims

import (
	"context"
	"fmt"
)

// ClaimInput is a single claim from the caller.
type ClaimInput struct {
	ExternalID    string  `json:"external_id"`
	ProcedureCode string  `json:"procedure_code"`
	NetworkType   string  `json:"network_type"`
	PaidAmount    float64 `json:"paid_amount"`
}

// ClaimResult is the per-claim output returned to the caller.
type ClaimResult struct {
	ExternalID string   `json:"external_id"`
	Status     string   `json:"status"`
	Expected   *float64 `json:"expected"`
	Actual     float64  `json:"actual"`
	Variance   *float64 `json:"variance"`
}

// ValidateResult is the full response body for POST /claims/validate.
type ValidateResult struct {
	Total     int           `json:"total"`
	Validated int           `json:"validated"`
	NoRule    int           `json:"no_rule"`
	Results   []ClaimResult `json:"results"`
}

// NotFoundError is returned when the requested contract does not exist.
type NotFoundError struct{ ContractID string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("contract %s not found", e.ContractID)
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ValidateClaims(ctx context.Context, contractID string, inputs []ClaimInput) (*ValidateResult, error) {
	exists, err := s.repo.ContractExists(ctx, contractID)
	if err != nil {
		return nil, fmt.Errorf("check contract: %w", err)
	}
	if !exists {
		return nil, &NotFoundError{ContractID: contractID}
	}

	rules, err := s.repo.GetRules(ctx, contractID)
	if err != nil {
		return nil, fmt.Errorf("get rules: %w", err)
	}

	// Build an in-memory lookup: "procedureCode|networkType" → rate
	ruleMap := make(map[string]float64, len(rules))
	for _, r := range rules {
		ruleMap[r.ProcedureCode+"|"+r.NetworkType] = r.Rate
	}

	var inserts []claimInsert
	var results []ClaimResult
	validated, noRule := 0, 0

	for _, input := range inputs {
		key := input.ProcedureCode + "|" + input.NetworkType
		rate, found := ruleMap[key]

		result := ClaimResult{ExternalID: input.ExternalID, Actual: input.PaidAmount}
		insert := claimInsert{
			ExternalID:    input.ExternalID,
			ContractID:    contractID,
			ProcedureCode: input.ProcedureCode,
			NetworkType:   input.NetworkType,
			PaidAmount:    input.PaidAmount,
		}

		if found {
			expected := rate
			variance := rate - input.PaidAmount
			result.Status = "validated"
			result.Expected = &expected
			result.Variance = &variance
			insert.Status = "validated"
			insert.ExpectedAmount = &expected
			insert.Variance = &variance
			validated++
		} else {
			result.Status = "no_rule"
			insert.Status = "no_rule"
			noRule++
		}

		results = append(results, result)
		inserts = append(inserts, insert)
	}

	if err := s.repo.BatchInsertClaims(ctx, inserts); err != nil {
		return nil, fmt.Errorf("insert claims: %w", err)
	}

	return &ValidateResult{
		Total:     len(inputs),
		Validated: validated,
		NoRule:    noRule,
		Results:   results,
	}, nil
}
