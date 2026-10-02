package sqlite

import (
	"errors"
	"sparkpilot/server/internal/modules/scheduler/application"
	"sparkpilot/server/internal/modules/scheduler/domain"
	"testing"
	"time"
)

func TestQueueHistoryDoesNotReturnAfterReregistration(t *testing.T) {
	repo := openQueueTestDB(t)
	now := time.Now().Add(time.Second).UnixMilli()
	for _, created := range []int64{now - 1, now, now + 1} {
		if _, err := repo.DB.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,message_text,status,created_at) VALUES('u1','a1','test',?,'hello','cancelled',?)`, created, created); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.DB.Exec(`UPDATE platform_account_lifecycles SET ended_at=?,end_reason='cancelled' WHERE user_id='u1';
 UPDATE platform_users SET account_lifecycle_no=2 WHERE id='u1';
 INSERT INTO platform_account_lifecycles(user_id,lifecycle_no,started_at) VALUES('u1',2,?)`, now, now); err != nil {
		t.Fatal(err)
	}
	page, err := repo.ListJobs("u1", domain.JobFilter{Limit: 20})
	if err != nil || page.Total != 1 || len(page.Jobs) != 1 || page.Jobs[0].CreatedAt.UnixMilli() != now+1 {
		t.Fatalf("lifecycle queue: %+v %v", page, err)
	}
	var oldID int64
	if err = repo.DB.QueryRow("SELECT MIN(id) FROM execution_queue").Scan(&oldID); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.GetJob("u1", oldID); !errors.Is(err, application.ErrRunNotFound) {
		t.Fatalf("old queue detail leaked: %v", err)
	}
	all, err := repo.ListAllJobs("admin", domain.JobFilter{Limit: 20})
	if err != nil || all.Total != 3 {
		t.Fatalf("admin history: %+v %v", all, err)
	}
	if _, err = repo.GetAllJob("admin", oldID); err != nil {
		t.Fatal(err)
	}
}
