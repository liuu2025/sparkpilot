package application

import (
	"errors"
	automationapp "sparkpilot/server/internal/modules/automation/application"
	automationdomain "sparkpilot/server/internal/modules/automation/domain"
	runsqlite "sparkpilot/server/internal/modules/sendtask/adapters/sqlite"
	"sparkpilot/server/internal/modules/sendtask/domain"
	subscriptionsqlite "sparkpilot/server/internal/modules/subscription/adapters/sqlite"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

type failingSendJournal struct {
	subscriptionsqlite.Repository
	beginFails, finishFails bool
}

func (r failingSendJournal) BeginTargetSend(run, target string, at time.Time) error {
	if r.beginFails {
		return errors.New("storage unavailable before send")
	}
	return r.Repository.BeginTargetSend(run, target, at)
}
func (r failingSendJournal) FinishTargetSend(run, target, outcome string, at time.Time) error {
	if r.finishFails {
		return errors.New("storage unavailable after send")
	}
	return r.Repository.FinishTargetSend(run, target, outcome, at)
}

func TestSenderPersistsIntentAndSettlesActualOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name                                          string
		beginFails, finishFails                       bool
		wantSent, wantUnknown, wantFailed, wantWallet int
		admin                                         bool
	}{
		{"mixed", false, false, 2, 1, 1, 4, false},
		{"intent_failure_prevents_send", true, false, 0, 0, 4, 5, false},
		{"outcome_failure_retains_charge", false, true, 0, 4, 0, 3, false},
		{"administrator_follows_normal_quota", false, false, 2, 1, 1, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := database.Open(t.TempDir() + "/app.sqlite")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES('owner','100001','user','s','h');
			 INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES('uid','owner','123','test',1,'{}');
			 DELETE FROM daily_quota_settings;
			 INSERT INTO daily_quota_settings(daily_limit,effective_at,created_at) VALUES(2,0,0);
			 UPDATE plan_tier_configs SET daily_target_limit=2 WHERE tier_code='free';
			 INSERT INTO permanent_quota_wallets(owner_user_id,owner_lifecycle_no,balance,updated_at) VALUES('owner',1,5,0)`)
			if err != nil {
				t.Fatal(err)
			}
			state := automationdomain.PageState{AccountUID: "uid", Conversations: []automationdomain.Conversation{conversation("a", true), conversation("b", true), conversation("c", true), conversation("d", true)}, SortedIDs: []string{"a", "b", "c", "d"}}
			if tc.admin {
				if _, err = db.Exec(`UPDATE platform_users SET role='admin' WHERE id='owner'`); err != nil {
					t.Fatal(err)
				}
			}
			browser := &fakeBrowser{snapshot: state, runtime: state, fail: map[string]bool{}, sendFail: map[string]error{"b": errors.New("failed before submit"), "c": automationapp.ErrSendUnknown}}
			quota := subscriptionsqlite.Repository{DB: db}
			repo := runsqlite.RunRepository{DB: db}
			service := New(func() Browser { return browser }, automationapp.NewCoordinator(), fakeCredentials{}, repo, nil, nil, failingSendJournal{Repository: quota, beginFails: tc.beginFails, finishFails: tc.finishFails})
			run, err := service.Execute(domain.ExecutionRequest{OwnerID: "owner", DouyinUID: "uid", Source: "test", MessageText: "hello", Timezone: "Asia/Shanghai"})
			if err != nil {
				t.Fatal(err)
			}
			stored, err := repo.Get("owner", run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.VerifiedCount != tc.wantSent || stored.UnknownCount != tc.wantUnknown || stored.FailedCount != tc.wantFailed {
				t.Fatalf("counts sent=%d unknown=%d failed=%d", stored.VerifiedCount, stored.UnknownCount, stored.FailedCount)
			}
			var wallet int
			if err = db.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id='owner'`).Scan(&wallet); err != nil {
				t.Fatal(err)
			}
			if wallet != tc.wantWallet {
				t.Fatalf("wallet=%d want=%d", wallet, tc.wantWallet)
			}
			if tc.beginFails && len(browser.sent) != 0 {
				t.Fatal("sent despite failed durable intent")
			}
			count, err := quota.DailyDouyinTargetUsage("owner", "uid", time.Now())
			if err != nil || count != tc.wantSent {
				t.Fatalf("daily success=%d err=%v", count, err)
			}
		})
	}
}
