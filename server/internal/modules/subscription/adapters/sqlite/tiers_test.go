package sqlite

import (
	"errors"
	"sparkpilot/server/internal/modules/subscription/application"
	"sparkpilot/server/internal/modules/subscription/domain"
	"sparkpilot/server/internal/platform/database"
	"testing"
	"time"
)

func TestDynamicPlanTiersCRUDStackingAndMaxLimits(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
	  ('u1','100001','user','s','h'),('admin','100000','admin','s','h')`); err != nil {
		t.Fatal(err)
	}
	repo := Repository{DB: db}
	now := time.Now().UTC().Truncate(time.Millisecond)

	// Default user is on free tier (daily_target_limit=5 -> active).
	st, err := repo.Status("u1", now)
	if err != nil || st.TierCode != domain.TierFree || st.Quota.DailyLimit != 5 {
		t.Fatalf("unexpected free status: %+v err=%v", st, err)
	}
	if active, err := repo.HasActive("u1", now); err != nil || !active {
		t.Fatalf("expected free tier active when daily_target_limit=5: active=%v err=%v", active, err)
	}

	// Admin creates a custom tier dynamically.
	enabledTrue := true
	enabledFalse := false
	studio, err := repo.CreatePlanTier("admin", domain.PlanTierCreate{
		DisplayName: "工作室版", DailyTargetLimit: 120, DailyScheduledRuns: 3, MaxDouyinAccounts: 6, QueuePriority: 95,
	}, now)
	if err != nil || studio.DisplayName != "工作室版" || studio.TierCode == "" {
		t.Fatalf("create custom tier failed: %+v err=%v", studio, err)
	}
	// Unused custom tier can be deleted cleanly; default free cannot.
	temp, err := repo.CreatePlanTier("admin", domain.PlanTierCreate{
		DisplayName: "临时测试档", DailyTargetLimit: 10, DailyScheduledRuns: 1, MaxDouyinAccounts: 1, QueuePriority: 20,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.DeletePlanTier("admin", temp.TierCode, now); err != nil {
		t.Fatalf("delete unused tier failed: %v", err)
	}
	if err = repo.DeletePlanTier("admin", domain.TierFree, now); err == nil {
		t.Fatal("default free tier must not be deletable")
	}

	// Admin sets free daily limit to 0 immediately -> free users lose automatic access.
	if _, err = repo.UpdatePlanTier("admin", domain.TierFree, domain.PlanTierUpdate{
		DisplayName: "免费体验", DailyTargetLimit: 0, DailyScheduledRuns: 1, MaxDouyinAccounts: 1, QueuePriority: 10, EffectiveMode: "immediate",
	}, now); err != nil {
		t.Fatal(err)
	}
	if active, err := repo.HasActive("u1", now); err != nil || active {
		t.Fatalf("expected free tier inactive when daily_target_limit=0: active=%v err=%v", active, err)
	}

	// Grant 20d member + 10d studio + 10d member -> member stacks to 30d independently, studio stays 10d.
	d20, d10 := 20, 10
	m1, err := repo.Grant("admin", domain.DirectGrant{TargetAccount: "100001", TierCode: domain.TierMember, ValidityType: "duration", DurationDays: &d20}, now)
	if err != nil {
		t.Fatal(err)
	}
	s1, err := repo.Grant("admin", domain.DirectGrant{TargetAccount: "100001", TierCode: studio.TierCode, ValidityType: "duration", DurationDays: &d10}, now)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := repo.Grant("admin", domain.DirectGrant{TargetAccount: "100001", TierCode: domain.TierMember, ValidityType: "duration", DurationDays: &d10}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !m2.StartsAt.Equal(m1.ExpiresAt) || !m2.ExpiresAt.Equal(now.AddDate(0, 0, 30)) {
		t.Fatalf("expected member to stack to 30d independently: m1=%v m2=%v", m1.ExpiresAt, m2.ExpiresAt)
	}
	if !s1.ExpiresAt.Equal(now.AddDate(0, 0, 10)) {
		t.Fatalf("expected custom tier to remain 10d: s1=%v", s1.ExpiresAt)
	}

	// Referenced tier cannot be deleted, only disabled; existing holders keep benefits until expiry.
	if err = repo.DeletePlanTier("admin", studio.TierCode, now); !errors.Is(err, application.ErrTierInUse) {
		t.Fatalf("expected ErrTierInUse deleting referenced tier, got %v", err)
	}
	if _, err = repo.UpdatePlanTier("admin", studio.TierCode, domain.PlanTierUpdate{
		DisplayName: "工作室版", DailyTargetLimit: 120, DailyScheduledRuns: 3, MaxDouyinAccounts: 6, QueuePriority: 95, Enabled: &enabledFalse, EffectiveMode: "immediate",
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Grant("admin", domain.DirectGrant{TargetAccount: "100001", TierCode: studio.TierCode, ValidityType: "duration", DurationDays: &d10}, now); err == nil {
		t.Fatal("disabled tier must not allow new grants")
	}

	// Re-enable and verify per-field MAX across free + member + custom tier!
	if _, err = repo.UpdatePlanTier("admin", studio.TierCode, domain.PlanTierUpdate{
		DisplayName: "工作室版", DailyTargetLimit: 30, DailyScheduledRuns: 2, MaxDouyinAccounts: 6, QueuePriority: 95, Enabled: &enabledTrue, EffectiveMode: "immediate",
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.UpdatePlanTier("admin", domain.TierFree, domain.PlanTierUpdate{
		DisplayName: "假日免费", DailyTargetLimit: 50, DailyScheduledRuns: 4, MaxDouyinAccounts: 2, QueuePriority: 10, EffectiveMode: "immediate",
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.UpdatePlanTier("admin", domain.TierMember, domain.PlanTierUpdate{
		DisplayName: "标准会员", DailyTargetLimit: 20, DailyScheduledRuns: 2, MaxDouyinAccounts: 3, QueuePriority: 50, EffectiveMode: "immediate",
	}, now); err != nil {
		t.Fatal(err)
	}
	maxStatus, err := repo.Status("u1", now)
	if err != nil {
		t.Fatal(err)
	}
	if maxStatus.Quota.DailyLimit != 50 || maxStatus.TierLimits.DailyScheduledRuns != 4 || maxStatus.TierLimits.MaxDouyinAccounts != 6 || maxStatus.TierLimits.QueuePriority != 95 {
		t.Fatalf("expected per-field MAX (50,4,6,95), got limit=%d runs=%d accts=%d prio=%d",
			maxStatus.Quota.DailyLimit, maxStatus.TierLimits.DailyScheduledRuns, maxStatus.TierLimits.MaxDouyinAccounts, maxStatus.TierLimits.QueuePriority)
	}
	if maxStatus.TierName != "工作室版" {
		t.Fatalf("expected highest priority tier display name 工作室版, got %s", maxStatus.TierName)
	}
}

func TestPlanTierNextDayEffectiveByDefault(t *testing.T) {
	db, err := database.Open(t.TempDir() + "/app.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO platform_users(id,account,role,password_salt,password_hash) VALUES
	  ('u1','100001','user','s','h'),('admin','100000','admin','s','h')`); err != nil {
		t.Fatal(err)
	}
	repo := Repository{DB: db}
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, shanghai).UTC()
	nextMidnight := nextShanghaiMidnight(now)

	// Stale legacy daily_quota_settings future row must NOT surface on user QuotaStatus.
	if _, err = db.Exec(`DELETE FROM daily_quota_settings`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO daily_quota_settings(daily_limit,effective_at,created_at) VALUES(10,?,?)`, nextMidnight.UnixMilli(), now.UnixMilli()); err != nil {
		t.Fatal(err)
	}

	// Default UpdatePlanTier (no EffectiveMode) must schedule for next Beijing midnight.
	updated, err := repo.UpdatePlanTier("admin", domain.TierFree, domain.PlanTierUpdate{
		DisplayName: "假日免费", DailyTargetLimit: 50, DailyScheduledRuns: 3, MaxDouyinAccounts: 2, QueuePriority: 20,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DailyTargetLimit != 5 {
		t.Fatalf("expected live limit to remain 5 before midnight, got %d", updated.DailyTargetLimit)
	}
	if updated.PendingChange == nil || updated.PendingChange.DailyTargetLimit != 50 || !updated.PendingChange.EffectiveAt.Equal(nextMidnight) {
		t.Fatalf("expected pending change 50 at %v, got %+v", nextMidnight, updated.PendingChange)
	}

	beforeStatus, err := repo.Status("u1", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if beforeStatus.Quota.DailyLimit != 5 {
		t.Fatalf("expected user live limit 5 before midnight, got %d", beforeStatus.Quota.DailyLimit)
	}
	if beforeStatus.Quota.NextDailyLimit != nil || beforeStatus.Quota.NextEffectiveAt != nil {
		t.Fatalf("legacy daily_quota_settings future row must not leak to user status: %+v", beforeStatus.Quota)
	}

	// At next Beijing midnight, scheduled change takes effect automatically without writes.
	afterStatus, err := repo.Status("u1", nextMidnight)
	if err != nil {
		t.Fatal(err)
	}
	if afterStatus.Quota.DailyLimit != 50 || afterStatus.TierLimits.DailyScheduledRuns != 3 || afterStatus.TierLimits.MaxDouyinAccounts != 2 {
		t.Fatalf("expected scheduled tier to take effect at midnight: %+v", afterStatus.TierLimits)
	}
}
