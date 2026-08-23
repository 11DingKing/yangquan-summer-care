package audit

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Result string

const (
	ResultSucceeded Result = "succeeded"
	ResultRejected  Result = "rejected"
	ResultFailed    Result = "failed"
)

type Event struct {
	ID         string          `json:"id"`
	TenantID   string          `json:"tenant_id"`
	ActorID    string          `json:"actor_id"`
	Action     string          `json:"action"`
	ObjectType string          `json:"object_type"`
	ObjectID   string          `json:"object_id"`
	Result     Result          `json:"result"`
	RequestID  string          `json:"request_id"`
	Details    json.RawMessage `json:"details"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func NewEvent(id, tenantID, actorID, action, objectType, objectID, requestID string, result Result, details any, now time.Time) (Event, error) {
	action = strings.TrimSpace(action)
	objectType = strings.TrimSpace(objectType)
	if !common.ValidID(id) || !common.ValidID(tenantID) || !common.ValidID(actorID) || action == "" || objectType == "" || !common.ValidID(objectID) || strings.TrimSpace(requestID) == "" {
		return Event{}, common.ErrInvalid
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		return Event{}, err
	}
	return Event{ID: id, TenantID: tenantID, ActorID: actorID, Action: action,
		ObjectType: objectType, ObjectID: objectID, Result: result, RequestID: requestID,
		Details: encoded, OccurredAt: now.UTC()}, nil
}

func (e Event) Redacted() Event {
	copyEvent := e
	if len(copyEvent.Details) > 2048 {
		copyEvent.Details = json.RawMessage(`{"truncated":true}`)
	}
	return copyEvent
}
