package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store/db"
)

type requestIDKey struct{}

// WithRequestID records the id of the HTTP request being served, so that an audit entry
// written while serving it can be matched to the access log.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// roleSystem is the actor_role of a change made by configuration rather than by a person.
const roleSystem = "system"

// auditEntry is one line of the audit log. Role is the role that allowed the action.
type auditEntry struct {
	Actor      *uuid.UUID
	Role       string
	Action     string
	EntityType string
	EntityID   string
	Before     any
	After      any
}

// audit appends to the audit log. It is always called with the transaction that makes the
// change, so the record and the change are saved together or not at all.
func audit(ctx context.Context, q db.Querier, e auditEntry) error {
	arg := db.InsertAuditEntryParams{
		ActorID: e.Actor, ActorRole: e.Role, Action: e.Action, EntityType: e.EntityType, EntityID: e.EntityID,
		RequestID: requestID(ctx),
	}
	var err error
	if e.Before != nil {
		if arg.Before, err = json.Marshal(e.Before); err != nil {
			return fmt.Errorf("encode audit entry: %w", err)
		}
	}
	if e.After != nil {
		if arg.After, err = json.Marshal(e.After); err != nil {
			return fmt.Errorf("encode audit entry: %w", err)
		}
	}
	if err := q.InsertAuditEntry(ctx, arg); err != nil {
		return fmt.Errorf("write audit entry %s: %w", e.Action, err)
	}
	return nil
}
