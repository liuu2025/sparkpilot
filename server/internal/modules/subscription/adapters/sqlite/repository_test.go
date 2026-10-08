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

func TestDailyTargetQuotaIsPerDouyinAndAdminUnlimited(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	first, err := repository.ReserveDailyTargets("user", "a", 22, now)
	if err != nil || first.Selected != 22 || first.UsedAfter != 22 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := repository.ReserveDailyTargets("user", "a", 15, now)
	if err != nil || second.Selected != 8 || second.UsedBefore != 22 || second.UsedAfter != 30 {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	third, err := repository.ReserveDailyTargets("user", "a", 5, now)
	if err != nil || third.Selected != 0 {
		t.Fatalf("third=%+v err=%v", third, err)
	}
	other, err := repository.ReserveDailyTargets("user", "b", 30, now)
	if err != nil || other.Selected != 30 {
		t.Fatalf("other account=%+v err=%v", other, err)
	}
	tomorrow, err := repository.ReserveDailyTargets("user", "a", 30, now.Add(24*time.Hour))
	if err != nil || tomorrow.Selected != 30 {
		t.Fatalf("tomorrow=%+v err=%v", tomorrow, err)
	}
	admin, err := repository.ReserveDailyTargets("admin", "root", 100, now)
	if err != nil || !admin.Unlimited || admin.Selected != 100 {
		t.Fatalf("admin=%+v err=%v", admin, err)
	}
	used, limit, unlimited, err := repository.DailyTargetUsage("user", "a", now)
	if err != nil || used != 30 || limit != domain.DailyTargetLimit || unlimited {
		t.Fatalf("ordinary usage used=%d limit=%d unlimited=%v err=%v", used, limit, unlimited, err)
	}
	used, limit, unlimited, err = repository.DailyTargetUsage("admin", "root", now)
	if err != nil || used != 0 || limit != domain.DailyTargetLimit || !unlimited {
		t.Fatalf("admin usage used=%d limit=%d unlimited=%v err=%v", used, limit, unlimited, err)
	}
}

func TestDailyTargetQuotaFollowsDouyinOwnershipTransfer(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	first, err := repository.ReserveDailyTargets("user", "a", 22, now)
	if err != nil || first.Selected != 22 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	if _, err = repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('new-user','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.DB.Exec("UPDATE douyin_accounts SET owner_user_id='new-user',management_order=1 WHERE uid='a'"); err != nil {
		t.Fatal(err)
	}
	second, err := repository.ReserveDailyTargets("new-user", "a", 15, now)
	if err != nil || second.UsedBefore != 22 || second.Selected != 8 || second.UsedAfter != 30 {
		t.Fatalf("quota was reset by transfer: %+v err=%v", second, err)
	}
}

func TestRunningJobCanReserveQuotaAfterOwnershipTransfer(t *testing.T) {
	repository := testRepository(t)
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	if _, err := repository.DB.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash)
      VALUES('new-user','100002','user','s','h')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.DB.Exec("UPDATE douyin_accounts SET owner_user_id='new-user',management_order=1 WHERE uid='a'"); err != nil {
		t.Fatal(err)
	}
	allowance, err := repository.ReserveDailyTargets("user", "a", 5, now)
	if err != nil || allowance.Selected != 5 {
		t.Fatalf("running old-owner job was interrupted: %+v err=%v", allowance, err)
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
