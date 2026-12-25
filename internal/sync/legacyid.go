package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/OpenTodoApp/opentodo/internal/store"
)

// Legacy IDs (OpenSpec change legacy-ids): the ID a task had in another tool.
// It names the task wherever a key does, after the keys, as long as one task has it.

const (
	// MaxLegacyID bounds a legacy ID; Microsoft To Do's have about 150 characters.
	MaxLegacyID = 200
	// ReasonLegacyIDSet refuses changing or removing a task's legacy ID (design D2).
	ReasonLegacyIDSet = "legacy_id_set"
	// maxLegacyHolders bounds how many tasks with one legacy ID a lookup reads.
	maxLegacyHolders = 100
)

// ValidLegacyID reports whether s can be a legacy ID: 1 to MaxLegacyID characters
// without spaces, control characters or any of " \\ < > & (design D1).
func ValidLegacyID(s string) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= MaxLegacyID && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || !unicode.IsPrint(r) || strings.ContainsRune(`"\<>&`, r)
	})
}

func checkLegacyIDValue(raw json.RawMessage) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || !ValidLegacyID(s) {
		return fmt.Errorf("must be null or 1 to %d characters without spaces or any of \" \\ < > &", MaxLegacyID)
	}
	return nil
}

// checkLegacyID refuses any value other than the one already stored.
func (r *resolver) checkLegacyID(op Op, scope string) (string, error) {
	stored, err := r.storedTaskField(scope, op.EntityID, "legacy_id")
	if err != nil || IsNull(stored) || StringOf(stored) == StringOf(op.Value) {
		return "", err
	}
	return ReasonLegacyIDSet, nil
}

// AmbiguousIDError means a legacy ID names several tasks the user can see.
type AmbiguousIDError struct {
	ID string
	// Tasks are the ids of the tasks, at most maxLegacyHolders.
	Tasks []string
}

func (e *AmbiguousIDError) Error() string {
	shown, more := e.Tasks, ""
	if len(shown) > 10 {
		shown, more = shown[:10], ", ..."
	}
	return fmt.Sprintf("%d tasks have the legacy ID %s; name one by its id or key: %s%s", len(e.Tasks), e.ID, strings.Join(shown, ", "), more)
}

// ResolveTaskRef finds the task a name other than its id stands for: a key, else
// a legacy ID (design D4). "" when s is a task's own id or names nothing the user
// can see, an *AmbiguousIDError when several tasks have it. A task that hidden
// says true for does not exist for the caller; nil hides none.
func (s *Service) ResolveTaskRef(ctx context.Context, userID, ref string, hidden func(Entity) bool) (string, error) {
	id, err := s.ResolveTaskKey(ctx, userID, ref)
	if err != nil {
		return "", err
	}
	if id != "" {
		if hidden == nil {
			return id, nil
		}
		if t, err := s.Get(ctx, userID, "task", id); err != nil || t != nil && !hidden(t) {
			return id, err
		}
	}
	tasks, err := s.TasksByLegacyID(ctx, userID, ref, hidden)
	if err != nil || len(tasks) == 0 {
		return "", err
	}
	if own, err := s.Get(ctx, userID, "task", ref); err != nil || own != nil {
		return "", err
	}
	if len(tasks) == 1 {
		return tasks[0].String("id"), nil
	}
	amb := &AmbiguousIDError{ID: ref}
	for _, t := range tasks {
		amb.Tasks = append(amb.Tasks, t.String("id"))
	}
	return "", amb
}

// TasksByLegacyID lists the live tasks with a legacy ID that the user can see, or
// the deleted ones when none is live, in the order of their ids.
func (s *Service) TasksByLegacyID(ctx context.Context, userID, legacy string, hidden func(Entity) bool) ([]Entity, error) {
	if !ValidLegacyID(legacy) {
		return nil, nil
	}
	const where = ` FROM scope_fields INDEXED BY scope_fields_legacy_id WHERE entity = 'task' AND field = 'legacy_id' AND lower(json_extract(value, '$')) = lower(?)`
	// Most names are ids: they end at the index, before the user's scopes are read.
	var known bool
	if err := s.reader().QueryRowContext(ctx, `SELECT EXISTS(SELECT 1`+where+`)`, legacy).Scan(&known); err != nil || !known {
		return nil, err
	}
	acc, err := loadAccess(ctx, s.reader(), userID)
	if err != nil {
		return nil, err
	}
	scopes := acc.scopes()
	holders, err := store.AppendRows(ctx, s.reader(), nil, store.ScanString, `SELECT DISTINCT entity_id`+where+
		` AND scope_id IN (`+placeholders(len(scopes))+`) ORDER BY entity_id LIMIT ?`, append(append([]any{legacy}, anys(scopes)...), maxLegacyHolders)...)
	if err != nil {
		return nil, err
	}
	var live, deleted []Entity
	for _, id := range holders {
		t, err := s.Get(ctx, userID, "task", id)
		if err != nil {
			return nil, err
		}
		switch {
		case t == nil || hidden != nil && hidden(t):
		case t.deleted():
			deleted = append(deleted, t)
		default:
			live = append(live, t)
		}
	}
	if len(live) > 0 {
		return live, nil
	}
	return deleted, nil
}

// IsAmbiguousID reports an *AmbiguousIDError.
func IsAmbiguousID(err error) bool {
	_, ok := errors.AsType[*AmbiguousIDError](err)
	return ok
}
