package store

import (
	"context"
	"fmt"
)

const staffPermissionsQuery = `SELECT DISTINCT p.permission FROM staff_group_members m
	JOIN staff_groups g ON g.id = m.group_id AND g.archived_at IS NULL
	JOIN staff_group_permissions p ON p.group_id = m.group_id
	WHERE m.user_id = $1 ORDER BY p.permission`

// StaffPermissions returns the union of the permissions of the groups in use of the user.
func (r *PostgresUserRepository) StaffPermissions(ctx context.Context, userID string) ([]string, error) {
	var permissions []string
	if err := r.pool.QueryRow(ctx, `SELECT ARRAY(`+staffPermissionsQuery+`)`, userID).Scan(&permissions); err != nil {
		return nil, fmt.Errorf("staff permissions: %w", err)
	}
	return permissions, nil
}
