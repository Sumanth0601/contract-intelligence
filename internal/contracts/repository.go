package contracts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateContract(ctx context.Context, name, rawText string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx,
		`INSERT INTO contracts (name, raw_text) VALUES ($1, $2) RETURNING id`,
		name, rawText,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert contract: %w", err)
	}
	return id, nil
}

func (r *Repository) CreateRules(ctx context.Context, contractID string, rules []Rule) error {
	for _, rule := range rules {
		_, err := r.db.Exec(ctx,
			`INSERT INTO contract_rules (contract_id, procedure_code, network_type, rate)
			 VALUES ($1, $2, $3, $4)
			 ON CONFLICT (contract_id, procedure_code, network_type) DO UPDATE SET rate = EXCLUDED.rate`,
			contractID, rule.ProcedureCode, rule.NetworkType, rule.Rate,
		)
		if err != nil {
			return fmt.Errorf("insert rule %s/%s: %w", rule.ProcedureCode, rule.NetworkType, err)
		}
	}
	return nil
}
