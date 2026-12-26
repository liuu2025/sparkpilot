package sqlite

import (
	"database/sql"
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"sparkpilot/server/internal/platform/database"
	"strconv"
	"testing"
	"time"
)

func testRepository(t *testing.T) Repository {
	t.Helper()
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('user','100001','user','s','h'),('admin','100000','admin','s','h')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO douyin_accounts(uid,owner_user_id,douyin_id,nickname,management_order,storage_state)
	  VALUES('a','user','a','a',1,'{}'),('b','user','b','b',2,'{}'),('root','admin','root','root',1,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	return Repository{DB: db}
}

func TestDurationClaimsStackAndOfferIsIdempotent(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	days := 7
	offer, err := repository.CreateOffer("admin", domain.CreateOffer{Name: "周卡", ValidityType: "duration",
		DurationDays: &days, ClaimStartAt: now.Add(-time.Hour), ClaimEndAt: now.Add(time.Hour)}, now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := repository.Claim("user", offer.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Claim("user", offer.ID, now); !errors.Is(err, application.ErrAlreadyClaimed) {
		t.Fatalf("duplicate claim error=%v", err)
	}
	secondOffer, err := repository.CreateOffer("admin", domain.CreateOffer{Name: "另一张周卡", ValidityType: "duration",
		DurationDays: &days, ClaimStartAt: now.Add(-time.Hour), ClaimEndAt: now.Add(time.Hour)}, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repository.Claim("user", secondOffer.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if !second.StartsAt.Equal(first.ExpiresAt) || !second.ExpiresAt.Equal(first.ExpiresAt.AddDate(0, 0, 7)) {
		t.Fatalf("duration did not stack: first=%+v second=%+v", first, second)
	}
}

func TestWithdrawOfferPreservesClaimsAndBlocksNewClaims(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 10, 8, 10, 0, 0, 0, time.UTC)
	if _, err := repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('second','100002','user','s','h'),('alpha','ALPHA','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	days := 30
	offer, err := repository.CreateOffer("admin", domain.CreateOffer{Name: "月度活动", ValidityType: "duration",
		DurationDays: &days, ClaimStartAt: now.Add(-time.Hour), ClaimEndAt: now.Add(time.Hour)}, now)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := repository.Claim("user", offer.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := repository.Grant("admin", domain.DirectGrant{TargetAccount: "ALPHA", ValidityType: "duration", DurationDays: &days}, now)
	if err != nil {
		t.Fatal(err)
	}
	withdrawn, err := repository.WithdrawOffer("admin", offer.ID, "活动提前结束", now.Add(time.Minute))
	if err != nil || withdrawn.State != "withdrawn" || withdrawn.ClaimCount != 1 || withdrawn.WithdrawalReason != "活动提前结束" {
		t.Fatalf("withdrawn=%+v err=%v", withdrawn, err)
	}
	if _, err = repository.Claim("second", offer.ID, now.Add(2*time.Minute)); !errors.Is(err, application.ErrOfferNotFound) {
		t.Fatalf("new claim after withdrawal error=%v", err)
	}
	var terminated sql.NullInt64
	if err = repository.DB.QueryRow("SELECT terminated_at FROM package_entitlements WHERE id=?", claimed.ID).Scan(&terminated); err != nil || terminated.Valid {
		t.Fatalf("earlier claim changed: terminated=%+v err=%v", terminated, err)
	}
	claims, err := repository.ListOfferClaims("admin", offer.ID, domain.OfferClaimFilter{Limit: 20}, now.Add(2*time.Minute))
	if err != nil || claims.Total != 1 || len(claims.Claims) != 1 || claims.Claims[0].PlatformAccount != "100001" {
		t.Fatalf("claims=%+v err=%v", claims, err)
	}
	page, err := repository.ListAdminOffers("admin", domain.AdminOfferFilter{Status: "withdrawn", Limit: 20}, now.Add(2*time.Minute))
	if err != nil || page.Total != 1 || len(page.Offers) != 1 || page.Offers[0].ID != offer.ID {
		t.Fatalf("offers=%+v err=%v", page, err)
	}
	page, err = repository.ListAdminOffers("admin", domain.AdminOfferFilter{Query: offer.ID, Limit: 20}, now.Add(2*time.Minute))
	if err != nil || page.Total != 0 {
		t.Fatalf("internal offer id unexpectedly matched search: offers=%+v err=%v", page, err)
	}
	page, err = repository.ListAdminOffers("admin", domain.AdminOfferFilter{Query: "月度", Limit: 20}, now.Add(2*time.Minute))
	if err != nil || page.Total != 1 {
		t.Fatalf("offer name search failed: offers=%+v err=%v", page, err)
	}
	history, err := repository.ListAdminEntitlements("admin", domain.AdminEntitlementFilter{Source: "offer_claim", Query: "0001", Limit: 20}, now.Add(2*time.Minute))
	if err != nil || history.Total != 1 || len(history.Entitlements) != 1 || history.Entitlements[0].OfferName != "月度活动" {
		t.Fatalf("history=%+v err=%v", history, err)
	}
	history, err = repository.ListAdminEntitlements("admin", domain.AdminEntitlementFilter{Query: strconv.FormatInt(direct.ID, 10), Limit: 20}, now.Add(2*time.Minute))
	if err != nil || history.Total != 0 {
		t.Fatalf("record id unexpectedly matched platform account search: history=%+v err=%v", history, err)
	}
}

func grantMemberEntitlement(t *testing.T, repo Repository, ownerID string) {
	t.Helper()
	if _, err := repo.DB.Exec(`INSERT INTO package_entitlements(owner_user_id,source,tier_code,validity_type,duration_days,starts_at,expires_at,created_at)
	  VALUES(?,'admin_grant','member','duration',30,0,4102444800000,0)`, ownerID); err != nil {
		t.Fatal(err)
	}
}

func TestDailyTargetQuotaIsPerDouyinAndAdminUnlimited(t *testing.T) {
	repository := testRepository(t)
	grantMemberEntitlement(t, repository, "user")
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	for _, item := range []struct{ id, uid string }{{"test-run-1", "a"}, {"test-run-2", "a"}, {"test-run-3", "a"}, {"test-run-4", "b"}, {"test-run-5", "a"}} {
		insertQuotaTestRun(t, repository, item.id, "user", item.uid, now)
	}
	first, err := repository.ReserveDailyTargets("user", "a", "test-run-1", 22, now)
	if err != nil || first.Selected != 22 || first.UsedAfter != 22 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	retry, err := repository.ReserveDailyTargets("user", "a", "test-run-1", 30, now)
	if err != nil || retry.Selected != 22 || retry.UsedAfter != 22 {
		t.Fatalf("legacy reservation was not idempotent: retry=%+v err=%v", retry, err)
	}
	second, err := repository.ReserveDailyTargets("user", "a", "test-run-2", 15, now)
	if err != nil || second.Selected != 8 || second.UsedBefore != 22 || second.UsedAfter != 30 {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	third, err := repository.ReserveDailyTargets("user", "a", "test-run-3", 5, now)
	if err != nil || third.Selected != 0 {
		t.Fatalf("third=%+v err=%v", third, err)
	}
	other, err := repository.ReserveDailyTargets("user", "b", "test-run-4", 30, now)
	if err != nil || other.Selected != 30 {
		t.Fatalf("other account=%+v err=%v", other, err)
	}
	tomorrow, err := repository.ReserveDailyTargets("user", "a", "test-run-5", 30, now.Add(24*time.Hour))
	if err != nil || tomorrow.Selected != 30 {
		t.Fatalf("tomorrow=%+v err=%v", tomorrow, err)
	}
	admin, err := repository.ReserveDailyTargets("admin", "root", "test-run-6", 100, now)
	if err != nil || !admin.Unlimited || admin.Selected != 100 {
		t.Fatalf("admin=%+v err=%v", admin, err)
	}
	used, limit, unlimited, err := repository.DailyTargetUsage("user", "a", now)
	if err != nil || used != 30 || limit != domain.LegacyDailyTargetLimit || unlimited {
		t.Fatalf("ordinary usage used=%d limit=%d unlimited=%v err=%v", used, limit, unlimited, err)
	}
	used, limit, unlimited, err = repository.DailyTargetUsage("admin", "root", now)
	if err != nil || used != 0 || limit != 0 || !unlimited {
		t.Fatalf("admin usage used=%d limit=%d unlimited=%v err=%v", used, limit, unlimited, err)
	}
}

func TestAccountWideQuotaUsesPermanentBalanceAndRunReservationIsIdempotent(t *testing.T) {
	repository := testRepository(t)
	grantMemberEntitlement(t, repository, "user")
	now := time.Date(2026, 10, 12, 10, 0, 0, 0, time.UTC)
	if _, err := repository.DB.Exec(`DELETE FROM daily_quota_settings`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`INSERT INTO daily_quota_settings(daily_limit,effective_at,created_at) VALUES(10,?,?)`, now.Add(-time.Hour).UnixMilli(), now.Add(-time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`UPDATE plan_tier_configs SET daily_target_limit=10 WHERE tier_code='member'`); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ id, uid string }{{"modern-1", "a"}, {"modern-2", "b"}, {"modern-3", "b"}} {
		if _, err := repository.DB.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at) VALUES(?,'user',?,'send','test','created','{}',?)`, item.id, item.uid, now.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	first, err := repository.ReserveDailyTargets("user", "a", "modern-1", 7, now)
	if err != nil || first.Selected != 7 || first.FreeUsed != 7 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := repository.ReserveDailyTargets("user", "b", "modern-2", 6, now)
	if err != nil || second.Selected != 3 || second.UsedBefore != 7 || second.UsedAfter != 10 {
		t.Fatalf("shared=%+v err=%v", second, err)
	}
	status, err := repository.GrantPermanentQuota("admin", domain.QuotaGrant{TargetAccount: "100001", Amount: 5, Note: "test"}, now)
	if err != nil || status.PermanentRemaining != 5 {
		t.Fatalf("grant=%+v err=%v", status, err)
	}
	third, err := repository.ReserveDailyTargets("user", "b", "modern-3", 6, now)
	if err != nil || third.Selected != 5 || third.PermanentUsed != 5 || third.FreeUsed != 0 {
		t.Fatalf("permanent=%+v err=%v", third, err)
	}
	retry, err := repository.ReserveDailyTargets("user", "b", "modern-3", 99, now)
	if err != nil || retry.Selected != 5 || retry.PermanentUsed != 5 {
		t.Fatalf("retry=%+v err=%v", retry, err)
	}
	status, err = repository.quotaStatus("user", now)
	if err != nil || status.DailyUsed != 10 || status.PermanentRemaining != 0 {
		t.Fatalf("status=%+v err=%v", status, err)
	}
}

func TestBulkPermanentQuotaGrantUsesActiveUserSnapshotAndIsIdempotent(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 10, 12, 10, 0, 0, 0, time.UTC)
	if _, err := repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
      ('second','100002','user','s','h'),('disabled','100003','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec(`UPDATE platform_users SET status='disabled' WHERE id='disabled'`); err != nil {
		t.Fatal(err)
	}
	count, err := repository.BulkQuotaGrantEstimate("admin")
	if err != nil || count != 2 {
		t.Fatalf("estimate=%d err=%v", count, err)
	}
	input := domain.BulkQuotaGrant{RequestID: "quota-batch-test", Amount: 25, Note: "全体赠送"}
	result, err := repository.BulkGrantPermanentQuota("admin", input, now)
	if err != nil || result.BatchID != input.RequestID || result.RecipientCount != 2 || result.SuccessCount != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for _, ownerID := range []string{"user", "second"} {
		var balance int
		if err = repository.DB.QueryRow(`SELECT balance FROM permanent_quota_wallets WHERE owner_user_id=?`, ownerID).Scan(&balance); err != nil || balance != 25 {
			t.Fatalf("owner=%s balance=%d err=%v", ownerID, balance, err)
		}
	}
	var disabledWallets int
	if err = repository.DB.QueryRow(`SELECT COUNT(*) FROM permanent_quota_wallets WHERE owner_user_id='disabled'`).Scan(&disabledWallets); err != nil || disabledWallets != 0 {
		t.Fatalf("disabled wallets=%d err=%v", disabledWallets, err)
	}
	if _, err = repository.BulkGrantPermanentQuota("admin", input, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var totalBalance int
	if err = repository.DB.QueryRow(`SELECT SUM(balance) FROM permanent_quota_wallets`).Scan(&totalBalance); err != nil || totalBalance != 50 {
		t.Fatalf("idempotent total balance=%d err=%v", totalBalance, err)
	}
	page, err := repository.ListAdminQuotaLedger("admin", domain.AdminQuotaLedgerFilter{GrantScope: "bulk", Limit: 20})
	if err != nil || page.Total != 2 || len(page.Entries) != 2 || page.Entries[0].GrantBatchID != input.RequestID {
		t.Fatalf("bulk ledger=%+v err=%v", page, err)
	}
}

func TestDailyQuotaChangeSupportsNextDayAndImmediateModes(t *testing.T) {
	now := time.Date(2026, 10, 12, 10, 30, 0, 0, time.UTC)

	production := testRepository(t)
	setting, err := production.ScheduleDailyQuota("admin", 12, "next_day", now)
	if err != nil {
		t.Fatal(err)
	}
	if !setting.EffectiveAt.Equal(nextShanghaiMidnight(now)) {
		t.Fatalf("production effective_at=%s", setting.EffectiveAt)
	}

	local := testRepository(t)
	grantMemberEntitlement(t, local, "user")
	setting, err = local.ScheduleDailyQuota("admin", 7, "immediate", now)
	if err != nil {
		t.Fatal(err)
	}
	if !setting.EffectiveAt.Equal(now.UTC()) {
		t.Fatalf("local effective_at=%s", setting.EffectiveAt)
	}
	status, err := local.quotaStatus("user", now.Add(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if status.DailyLimit != 7 {
		t.Fatalf("local daily limit=%d", status.DailyLimit)
	}
}

func TestLongTermAuthorizationActivatesWithoutChangingTimedPackages(t *testing.T) {
	repository := testRepository(t)
	if _, err := repository.DB.Exec(`UPDATE plan_tier_configs SET daily_target_limit=0 WHERE tier_code='free'`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 12, 10, 0, 0, 0, time.UTC)
	active, err := repository.HasActive("user", now)
	if err != nil || active {
		t.Fatalf("initial active=%v err=%v", active, err)
	}
	if _, err = repository.GrantLongTerm("admin", "100001", "manual", now); err != nil {
		t.Fatal(err)
	}
	page, err := repository.ListLongTerm("admin", domain.LongTermAuthorizationFilter{State: "active", Limit: 20})
	if err != nil || page.Total != 1 || len(page.Authorizations) != 1 || page.Authorizations[0].PlatformAccount != "100001" || page.Authorizations[0].State != "active" {
		t.Fatalf("active authorizations=%+v err=%v", page, err)
	}
	active, err = repository.HasActive("user", now)
	if err != nil || !active {
		t.Fatalf("authorized active=%v err=%v", active, err)
	}
	if err = repository.RevokeLongTerm("admin", "100001", "done", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	active, err = repository.HasActive("user", now.Add(2*time.Minute))
	if err != nil || active {
		t.Fatalf("revoked active=%v err=%v", active, err)
	}
	page, err = repository.ListLongTerm("admin", domain.LongTermAuthorizationFilter{Query: "0001", State: "revoked", Limit: 20})
	if err != nil || page.Total != 1 || len(page.Authorizations) != 1 || page.Authorizations[0].State != "revoked" || page.Authorizations[0].RevokedAt == nil {
		t.Fatalf("revoked authorizations=%+v err=%v", page, err)
	}
}

func TestPermanentQuotaCodeRedeemsOnceAndAddsLedgerBalance(t *testing.T) {
	repository := testRepository(t)
	repository.CodeKey = make([]byte, 32)
	now := time.Date(2026, 10, 12, 10, 0, 0, 0, time.UTC)
	code := "SPQ-ABCD-EFGH-JKMP-2345"
	created, err := repository.GenerateQuotaCodes("admin", 25, 1, []string{code}, now)
	if err != nil || len(created) != 1 {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	result, err := repository.RedeemQuotaCode("user", code, now.Add(time.Minute))
	if err != nil || result.Amount != 25 || result.Balance != 25 || result.AlreadyRedeemed {
		t.Fatalf("redeem=%+v err=%v", result, err)
	}
	again, err := repository.RedeemQuotaCode("user", code, now.Add(2*time.Minute))
	if err != nil || !again.AlreadyRedeemed || again.Balance != 25 {
		t.Fatalf("again=%+v err=%v", again, err)
	}
	page, err := repository.ListQuotaLedger("user", 20, 0)
	if err != nil || page.Total != 1 || page.Entries[0].ChangeType != "code_redemption" {
		t.Fatalf("ledger=%+v err=%v", page, err)
	}
}

func TestDailyTargetQuotaFollowsDouyinOwnershipTransfer(t *testing.T) {
	repository := testRepository(t)
	grantMemberEntitlement(t, repository, "user")
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	insertQuotaTestRun(t, repository, "test-run-7", "user", "a", now)
	first, err := repository.ReserveDailyTargets("user", "a", "test-run-7", 22, now)
	if err != nil || first.Selected != 22 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	if _, err = repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('new-user','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	grantMemberEntitlement(t, repository, "new-user")
	if _, err = repository.DB.Exec("UPDATE douyin_accounts SET owner_user_id='new-user',management_order=1 WHERE uid='a'"); err != nil {
		t.Fatal(err)
	}
	insertQuotaTestRun(t, repository, "test-run-8", "new-user", "a", now)
	second, err := repository.ReserveDailyTargets("new-user", "a", "test-run-8", 15, now)
	if err != nil || second.UsedBefore != 22 || second.Selected != 8 || second.UsedAfter != 30 {
		t.Fatalf("quota was reset by transfer: %+v err=%v", second, err)
	}
}

func TestRunningJobCanReserveQuotaAfterOwnershipTransfer(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	insertQuotaTestRun(t, repository, "test-run-9", "user", "a", now)
	if _, err := repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('new-user','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET owner_user_id='new-user',management_order=1 WHERE uid='a'"); err != nil {
		t.Fatal(err)
	}
	allowance, err := repository.ReserveDailyTargets("user", "a", "test-run-9", 5, now)
	if err != nil || allowance.Selected != 5 {
		t.Fatalf("running old-owner job was interrupted: %+v err=%v", allowance, err)
	}
}

func insertQuotaTestRun(t *testing.T, repository Repository, id, owner, uid string, now time.Time) {
	t.Helper()
	if _, err := repository.DB.Exec(`INSERT INTO automation_runs(id,owner_user_id,douyin_uid,mode,source,status,payload_json,created_at) VALUES(?,?,?,'send','test','created','{}',?)`, id, owner, uid, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func TestSubscriptionSummaryDistinguishesAdministratorActiveAndScheduled(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 10, 4, 10, 0, 0, 0, time.UTC)

	admin, err := repository.Summary("admin", now)
	if err != nil || admin.State != "unlimited" {
		t.Fatalf("admin summary=%+v err=%v", admin, err)
	}
	ordinary, err := repository.Summary("user", now)
	if err != nil || ordinary.State != "none" {
		t.Fatalf("empty summary=%+v err=%v", ordinary, err)
	}
	if _, err = repository.DB.Exec(`INSERT INTO package_entitlements(
	  owner_user_id,source,validity_type,starts_at,expires_at,created_at)
	  VALUES('user','admin_grant','duration',?,?,?)`,
		now.Add(time.Hour).UnixMilli(), now.AddDate(0, 0, 7).UnixMilli(), now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	scheduled, err := repository.Summary("user", now)
	if err != nil || scheduled.State != "scheduled" || scheduled.NextStartsAt == nil || !scheduled.NextStartsAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("scheduled summary=%+v err=%v", scheduled, err)
	}
}

func TestEntitlementHistoryIncludesExpiredAndPaginatesByState(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 10, 8, 10, 0, 0, 0, time.UTC)
	rows := []struct {
		start, end time.Time
		terminated *time.Time
	}{
		{now.Add(-24 * time.Hour), now.Add(24 * time.Hour), nil},
		{now.Add(24 * time.Hour), now.Add(48 * time.Hour), nil},
		{now.Add(-48 * time.Hour), now.Add(-24 * time.Hour), nil},
		{now.Add(-72 * time.Hour), now.Add(-48 * time.Hour), pointerTime(now.Add(-60 * time.Hour))},
	}
	for _, row := range rows {
		if _, err := repository.DB.Exec(`INSERT INTO package_entitlements(
		  owner_user_id,source,validity_type,duration_days,starts_at,expires_at,created_at,terminated_at,termination_reason)
		  VALUES('user','admin_grant','duration',1,?,?,?,?,?)`, row.start.UnixMilli(), row.end.UnixMilli(),
			now.Add(-96*time.Hour).UnixMilli(), nullableTime(row.terminated), "account_cancelled"); err != nil {
			t.Fatal(err)
		}
	}
	page, err := repository.ListEntitlements("user", domain.EntitlementFilter{Limit: 2}, now)
	if err != nil || page.Total != 4 || len(page.Entitlements) != 2 || page.Entitlements[0].State != "active" || page.Entitlements[1].State != "scheduled" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if page.Counts.All != 4 || page.Counts.Active != 1 || page.Counts.Scheduled != 1 || page.Counts.Expired != 1 || page.Counts.Terminated != 1 {
		t.Fatalf("counts=%+v", page.Counts)
	}
	expired, err := repository.ListEntitlements("user", domain.EntitlementFilter{State: "expired", Limit: 10}, now)
	if err != nil || expired.Total != 1 || len(expired.Entitlements) != 1 || expired.Entitlements[0].State != "expired" {
		t.Fatalf("expired=%+v err=%v", expired, err)
	}
}

func pointerTime(value time.Time) *time.Time { return &value }
