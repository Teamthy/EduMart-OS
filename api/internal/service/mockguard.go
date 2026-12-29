package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// refuseDuringMock turns away anything that shows answers while the student has a mock exam
// running: a mock draws on the same questions as practice, so a practice set would mark the
// exam's own questions on request. The exam counts as running until the last moment a save is
// still accepted. Guests have no mock exams.
func refuseDuringMock(ctx context.Context, q db.Querier, profileID *uuid.UUID, now time.Time) error {
	if profileID == nil {
		return nil
	}
	open, err := q.GetOpenMockForProfile(ctx, profileID)
	switch {
	case store.NotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("look up open mock: %w", err)
	case open.DeadlineAt != nil && !now.After(open.DeadlineAt.Add(mockGrace)):
		return errMockRunning
	}
	return nil
}
