package auditlog

import (
	"time"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func NewEntry(entityID, entityType, action, actor string, timestamp time.Time, details string) *domain.AuditEntry {
	return &domain.AuditEntry{
		ID:          uuid.NewString(),
		EntityID:    entityID,
		EntityType:  entityType,
		Action:      action,
		Actor:       actor,
		Timestamp:   timestamp,
		Details:     details,
		DataVersion: domain.DataVersion,
	}
}

const (
	ActionRegister                     = "register"
	ActionPlace                        = "place"
	ActionModify                       = "modify"
	ActionReturn                       = "return_for_correction"
	ActionResubmit                     = "resubmit"
	ActionCancel                       = "cancel"
	ActionComplete                     = "complete"
	ActionStartProcessing              = "start_processing"
	ActionEscalate                     = "escalate"
	ActionDevelopmentPolicyCreate      = "development_policy_create"
	ActionDevelopmentPolicySupersede   = "supersede_development_policy"
	ActionBatchImport                  = "batch_import"
	ActionBatchExport                  = "batch_export"
	ActionFailureRetry                 = "failure_retry"
	ActionFailureResolve               = "failure_resolve"
	ActionDevelopmentPolicyReevaluated = "development_policy_reevaluated"
)
