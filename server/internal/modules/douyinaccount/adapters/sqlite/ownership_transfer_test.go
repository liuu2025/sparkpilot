package sqlite

import (
	"context"
	"errors"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"sparkpilot/server/internal/modules/scheduler"
	"sparkpilot/server/internal/platform/database"
	"testing"
)

func TestVerifiedLoginTransfersOwnershipAndPreservesAccountData(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('old','100001','user','s','h'),('new','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	repository := Repository{DB: db, SharedDir: t.TempDir(), TransferEffect: scheduler.ApplyOwnershipTransfer}
	oldContext := domain.WithLoginSession(domain.WithOwner(context.Background(), "old"), "login-old")
	identity := domain.Identity{UID: "douyin", DouyinID: "123456", Nickname: "旧昵称"}
	if err = repository.Save(oldContext, identity, []byte(`{"old":true}`)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE automation_settings SET message_text='保留这条消息',include_real_time=1,message_time_format='full',
      schedule_first_minute=600 WHERE douyin_uid='douyin'`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE douyin_accounts SET automatic_sending_enabled=1 WHERE uid='douyin'"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,status,message_text)
      VALUES('old','douyin','test',1,'queued','queued'),('old','douyin','test',2,'running','running')`); err != nil {
		t.Fatal(err)
	}

	newContext := domain.WithLoginSession(domain.WithOwner(context.Background(), "new"), "login-transfer")
	identity.Nickname = "新昵称"
	if err = repository.Save(newContext, identity, []byte(`{"new":true}`)); err != nil {
		t.Fatal(err)
	}

	var owner, nickname, credentialStatus, credentialMessage string
	var enabled bool
	var state []byte
	if err = db.QueryRow(`SELECT owner_user_id,nickname,automatic_sending_enabled,storage_state,
      credential_status,credential_message FROM douyin_accounts WHERE uid='douyin'`).Scan(
		&owner, &nickname, &enabled, &state, &credentialStatus, &credentialMessage); err != nil {
		t.Fatal(err)
	}
	if owner != "new" || nickname != "新昵称" || enabled || string(state) != `{"new":true}` || credentialStatus != "valid" || credentialMessage == "" {
		t.Fatalf("unexpected transferred account: owner=%s nickname=%s enabled=%v state=%s status=%s message=%q",
			owner, nickname, enabled, state, credentialStatus, credentialMessage)
	}
	settings, err := repository.GetAutomationSettings("new", "douyin")
	if err != nil || settings.MessageText != "保留这条消息" || !settings.IncludeRealTime || settings.MessageTimeFormat != "full" || len(settings.ScheduleTimes) != 1 || settings.ScheduleTimes[0] != "10:00" {
		t.Fatalf("settings were not preserved: %+v err=%v", settings, err)
	}
	var queuedStatus, queuedFailure, runningStatus string
	if err = db.QueryRow("SELECT status,failure_message FROM execution_queue WHERE message_text='queued'").Scan(&queuedStatus, &queuedFailure); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT status FROM execution_queue WHERE message_text='running'").Scan(&runningStatus); err != nil {
		t.Fatal(err)
	}
	if queuedStatus != "cancelled" || queuedFailure == "" || runningStatus != "running" {
		t.Fatalf("unexpected queue result: queued=%s failure=%q running=%s", queuedStatus, queuedFailure, runningStatus)
	}
	var previousOwner, newOwner, eventType, sessionID string
	if err = db.QueryRow(`SELECT previous_owner_user_id,new_owner_user_id,event_type,login_session_id
      FROM douyin_account_ownership_history WHERE event_type='transfer'`).Scan(
		&previousOwner, &newOwner, &eventType, &sessionID); err != nil {
		t.Fatal(err)
	}
	if previousOwner != "old" || newOwner != "new" || eventType != "transfer" || sessionID != "login-transfer" {
		t.Fatalf("unexpected ownership history: %s %s %s %s", previousOwner, newOwner, eventType, sessionID)
	}
}

func TestOwnershipTransferRollsBackWhenNewOwnerHasNoSlot(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('old','100001','user','s','h'),('new','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state) VALUES
      ('douyin','old','d','old',1,'old'),('new-1','new','n1','n1',1,'{}'),('new-2','new','n2','n2',2,'{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO execution_queue(owner_user_id,douyin_uid,source,ready_at,status,message_text)
      VALUES('old','douyin','test',1,'queued','queued')`); err != nil {
		t.Fatal(err)
	}
	repository := Repository{DB: db, SharedDir: t.TempDir(), TransferEffect: scheduler.ApplyOwnershipTransfer}
	ctx := domain.WithOwner(context.Background(), "new")
	err = repository.Save(ctx, domain.Identity{UID: "douyin", DouyinID: "d", Nickname: "new"}, []byte("new"))
	if !errors.Is(err, application.ErrAccountLimit) {
		t.Fatalf("transfer error=%v", err)
	}
	var owner, queueStatus string
	var state []byte
	if err = db.QueryRow("SELECT owner_user_id,storage_state FROM douyin_accounts WHERE uid='douyin'").Scan(&owner, &state); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT status FROM execution_queue WHERE douyin_uid='douyin'").Scan(&queueStatus); err != nil {
		t.Fatal(err)
	}
	if owner != "old" || string(state) != "old" || queueStatus != "queued" {
		t.Fatalf("failed transfer changed data: owner=%s state=%s queue=%s", owner, state, queueStatus)
	}
}
