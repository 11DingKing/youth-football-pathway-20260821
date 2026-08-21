package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type DevelopmentPolicyService struct {
	store store.Store
	clock domain.Clock
}

func NewDevelopmentPolicyService(s store.Store, clock domain.Clock) *DevelopmentPolicyService {
	return &DevelopmentPolicyService{store: s, clock: clock}
}

type CreateDevelopmentPolicyRequest struct {
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	MatchKeywords    []string `json:"match_keywords"`
	MatchCategory    string   `json:"match_category"`
	LeadProgram      string   `json:"lead_program"`
	CoPrograms       []string `json:"co_programs"`
	Priority         int      `json:"priority"`
	IsDefault        bool     `json:"is_default"`
	CreatedBy        string   `json:"created_by"`
	SupersedeVersion int      `json:"supersede_version,omitempty"`
}

func (s *DevelopmentPolicyService) CreateDevelopmentPolicy(ctx context.Context, req CreateDevelopmentPolicyRequest) (*domain.DevelopmentPolicy, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("development_policy name empty: %w", domain.ErrValidation)
	}
	if req.LeadProgram == "" {
		return nil, fmt.Errorf("lead_program empty: %w", domain.ErrValidation)
	}
	if req.CreatedBy == "" {
		return nil, fmt.Errorf("created_by empty: %w", domain.ErrValidation)
	}

	currentVersion, err := s.store.GetCurrentDevelopmentPolicyVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("get current version: %w", err)
	}

	now := s.clock.Now()
	development_policy := &domain.DevelopmentPolicy{
		Version:       currentVersion + 1,
		Name:          req.Name,
		Description:   req.Description,
		MatchKeywords: req.MatchKeywords,
		MatchCategory: req.MatchCategory,
		LeadProgram:   req.LeadProgram,
		CoPrograms:    req.CoPrograms,
		Priority:      req.Priority,
		IsDefault:     req.IsDefault,
		EffectiveFrom: now,
		Status:        domain.DevelopmentPolicyStatusActive,
		CreatedAt:     now,
		CreatedBy:     req.CreatedBy,
		DataVersion:   domain.DataVersion,
	}

	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if req.SupersedeVersion > 0 {
			if err := tx.SupersedeDevelopmentPolicy(ctx, req.SupersedeVersion); err != nil {
				return fmt.Errorf("supersede development_policy v%d: %w", req.SupersedeVersion, err)
			}
			supAudit := auditlog.NewEntry(
				strconv.Itoa(req.SupersedeVersion), "development_policy", auditlog.ActionDevelopmentPolicySupersede,
				req.CreatedBy, now, fmt.Sprintf("superseded by v%d", development_policy.Version))
			if err := tx.SaveAudit(ctx, supAudit); err != nil {
				return fmt.Errorf("save supersede audit: %w", err)
			}
		}
		if err := tx.SaveDevelopmentPolicy(ctx, development_policy); err != nil {
			return fmt.Errorf("save development_policy: %w", err)
		}
		audit := auditlog.NewEntry(
			strconv.Itoa(development_policy.Version), "development_policy", auditlog.ActionDevelopmentPolicyCreate,
			req.CreatedBy, now, development_policy.Name)
		return tx.SaveAudit(ctx, audit)
	})
	if err != nil {
		return nil, err
	}
	return development_policy, nil
}

func (s *DevelopmentPolicyService) ListDevelopmentPolicies(ctx context.Context) ([]*domain.DevelopmentPolicy, error) {
	return s.store.ListDevelopmentPolicies(ctx)
}

func (s *DevelopmentPolicyService) GetDevelopmentPolicy(ctx context.Context, version int) (*domain.DevelopmentPolicy, error) {
	return s.store.GetDevelopmentPolicy(ctx, version)
}

func (s *DevelopmentPolicyService) GetActiveDevelopmentPolicies(ctx context.Context) ([]*domain.DevelopmentPolicy, error) {
	return s.store.GetActiveDevelopmentPolicies(ctx, s.clock.Now())
}
