package claims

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

type rule struct {
	ProcedureCode string
	NetworkType   string
	Rate          float64
}

func (r *Repository) GetRules(ctx context.Context, contractID string) ([]rule, error) {
	rows, err := r.db.Query(ctx,
		`SELECT procedure_code, network_type, rate FROM contract_rules WHERE contract_id = $1`,
		contractID,
	)
	if err != nil {
		return nil, fmt.Errorf("query rules: %w", err)
	}
	defer rows.Close()

	var rules []rule
	for rows.Next() {
		var rl rule
		if err := rows.Scan(&rl.ProcedureCode, &rl.NetworkType, &rl.Rate); err != nil {
			return nil, fmt.Errorf("scan rule: %w", err)
		}
		rules = append(rules, rl)
	}
	return rules, rows.Err()
}

type claimInsert struct {
	ExternalID     string
	ContractID     string
	ProcedureCode  string
	NetworkType    string
	PaidAmount     float64
	ExpectedAmount *float64
	Variance       *float64
	Status         string
}

func (r *Repository) BatchInsertClaims(ctx context.Context, claims []claimInsert) error {
	for _, c := range claims {
		_, err := r.db.Exec(ctx,
			`INSERT INTO claims (external_id, contract_id, procedure_code, network_type, paid_amount, expected_amount, variance, status)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 ON CONFLICT (external_id) DO NOTHING`,
			c.ExternalID, c.ContractID, c.ProcedureCode, c.NetworkType,
			c.PaidAmount, c.ExpectedAmount, c.Variance, c.Status,
		)
		if err != nil {
			return fmt.Errorf("insert claim %s: %w", c.ExternalID, err)
		}
	}
	return nil
}

func (r *Repository) ContractExists(ctx context.Context, contractID string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM contracts WHERE id = $1)`,
		contractID,
	).Scan(&exists)
	return exists, err
}
