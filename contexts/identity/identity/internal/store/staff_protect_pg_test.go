package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestTwoGroupsThatShareMembersChangeTogether(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	a := staffGroup(t, repo, "a", "voucher.view")
	b := staffGroup(t, repo, "b", "campaign.view")
	var members []string
	for _, name := range []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12", "13", "14", "15", "16", "17", "18", "19", "20"} {
		members = append(members, staffMember(t, repo, "shared-"+name).ID)
	}
	for i := range members {
		execAll(t, pool, `INSERT INTO staff_group_members (group_id, user_id, added_by, added_at) VALUES ($1, $2, 'owner', now())`, a.ID, members[i])
		execAll(t, pool, `INSERT INTO staff_group_members (group_id, user_id, added_by, added_at) VALUES ($1, $2, 'owner', now())`, b.ID, members[len(members)-1-i])
	}

	for i := range 40 {
		var wg sync.WaitGroup
		for _, g := range []store.StaffGroup{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				next := g
				if i%2 == 0 {
					next.Permissions = append([]string{"listing.view"}, g.Permissions...)
				}
				if _, _, err := repo.UpdateStaffGroup(ctx, next, "owner", revokeRow, noGroupAudit); err != nil {
					t.Errorf("round %d, group %s: %v", i, g.Name, err)
				}
			}()
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
}

func TestAWorkAccountIsNotScheduledForDeletion(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	for id, roles := range map[string]string{"u-staff": `ARRAY['staff']`, "u-admin": `ARRAY['admin']`} {
		seedUser(t, pool, id, roles)
		openSession(t, pool, id)
		_, err := repo.ScheduleDeletion(context.Background(), id, "hash", "", time.Now(), time.Hour, revokeRow)
		if !errors.Is(err, store.ErrWorkAccount) {
			t.Errorf("%s: err = %v, want ErrWorkAccount", id, err)
		}
		if n := countWhere(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND erase_after IS NOT NULL`, id); n != 0 {
			t.Errorf("%s is due for erasure", id)
		}
		if n := liveSessions(t, pool, id); n != 1 {
			t.Errorf("%s: live sessions = %d, want 1", id, n)
		}
	}
}
