package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// SignInRemover deletes a person's sign-in (email address and password) at the auth service.
// Deleting one that is already gone succeeds.
type SignInRemover interface {
	DeleteUser(ctx context.Context, id uuid.UUID) error
}

// WithSignInRemover lets students delete their accounts. Without it Delete is refused: an
// account that left its email address behind would not really be deleted.
func WithSignInRemover(r SignInRemover) ProfileOption {
	return func(s *Profiles) { s.signIns = r }
}

var (
	errAccountDeleted = &Error{Code: CodeUnauthenticated, Message: "This account has been deleted."}
	errDeletionOff    = &Error{Code: CodeDeletionUnavailable, Message: "Accounts cannot be deleted in the app yet. Nothing was deleted."}
	errDeletionDown   = &Error{Code: CodeDeletionUnavailable, Message: "We could not delete your account just now. Nothing was deleted. Try again in a moment."}
	errStaffDeletion  = &Error{Code: CodeForbidden, Message: "This account has a staff role. Ask an admin to remove the role first, then delete the account."}
)

// Delete removes the caller's account at once and for good. pointsLost is the balance they
// were warned about: if it has changed, nothing is deleted and they are told the new one.
//
// The sign-in is deleted last, while the transaction is still open, so a failure there leaves
// everything as it was. Should the commit itself then fail, the caller's token is still good
// and asking again finishes the work.
func (s *Profiles) Delete(ctx context.Context, who auth.Identity, pointsLost int64) error {
	if _, err := s.Current(ctx, who); err != nil {
		return err
	}
	if s.signIns == nil {
		return errDeletionOff
	}
	id := who.UserID
	return s.store.InTx(ctx, func(q db.Querier) error {
		if err := q.LockAccount(ctx, id); err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		gone, err := q.IsAccountDeleted(ctx, id)
		if err != nil {
			return fmt.Errorf("check deleted accounts: %w", err)
		}
		if gone {
			return errAccountDeleted
		}
		roles, err := q.ListRoles(ctx, id)
		if err != nil {
			return fmt.Errorf("list roles: %w", err)
		}
		if len(roles) > 0 {
			return errStaffDeletion
		}
		balance, err := q.LockWallet(ctx, id)
		if err != nil {
			return fmt.Errorf("lock wallet: %w", err)
		}
		if balance != pointsLost {
			return &Error{Code: CodeConflict, Message: fmt.Sprintf("Your points have changed. You now have %d. Check, then try again.", balance)}
		}
		if err := q.RecordAccountDeleted(ctx, id); err != nil {
			return fmt.Errorf("record deletion: %w", err)
		}
		if err := audit(ctx, q, auditEntry{
			Role: RoleStudent, Action: "account.delete", EntityType: "profile", EntityID: id.String(),
			After: map[string]any{"pointsLost": balance},
		}); err != nil {
			return err
		}
		if err := q.DeleteClaimedGuestSessions(ctx, id); err != nil {
			return fmt.Errorf("delete guest sessions: %w", err)
		}
		if _, err := q.DeleteProfile(ctx, id); err != nil {
			return fmt.Errorf("delete profile: %w", err)
		}
		if err := s.signIns.DeleteUser(ctx, id); err != nil {
			return fmt.Errorf("%w (%w)", errDeletionDown, err)
		}
		return nil
	})
}
