package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"sparkpilot/server/internal/modules/douyinaccount/application"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"time"
)

func (r Repository) GetAutomationSettings(ownerID, uid string) (domain.AutomationSettings, error) {
	var settings domain.AutomationSettings
	var first, second sql.NullInt64
	var updated int64
	err := r.DB.QueryRow(`SELECT s.douyin_uid,s.message_text,s.include_real_time,s.message_time_format,
      s.default_content_type,s.default_emoji_name,
      s.schedule_first_minute,s.schedule_second_minute,s.timezone,s.updated_at
      FROM automation_settings s JOIN douyin_accounts a ON a.uid=s.douyin_uid
	  WHERE s.douyin_uid=? AND a.owner_user_id=? AND a.active=1`, uid, ownerID).Scan(
		&settings.DouyinUID, &settings.MessageText, &settings.IncludeRealTime, &settings.MessageTimeFormat,
		&settings.DefaultContentType, &settings.DefaultEmojiName,
		&first, &second, &settings.Timezone, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AutomationSettings{}, application.ErrAccountNotFound
	}
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	settings.ScheduleTimes = scheduleTimes(first, second)
	settings.UpdatedAt = time.UnixMilli(updated).UTC()
	return settings, nil
}

func (r Repository) SaveAutomationSettings(ownerID string, settings domain.AutomationSettings) (domain.AutomationSettings, error) {
	var first, second any
	if len(settings.ScheduleTimes) > 0 {
		first = parseMinute(settings.ScheduleTimes[0])
	}
	if len(settings.ScheduleTimes) > 1 {
		second = parseMinute(settings.ScheduleTimes[1])
	}
	contentType := settings.DefaultContentType
	if contentType == "" {
		contentType = "text"
	}
	result, err := r.DB.Exec(`UPDATE automation_settings SET message_text=?,include_real_time=?,message_time_format=?,
      default_content_type=?,default_emoji_name=?,
      schedule_first_minute=?,schedule_second_minute=?,timezone=?,updated_at=?
	  WHERE douyin_uid=? AND EXISTS(SELECT 1 FROM douyin_accounts a WHERE a.uid=douyin_uid AND a.owner_user_id=? AND a.active=1)`,
		settings.MessageText, settings.IncludeRealTime, settings.MessageTimeFormat,
		contentType, settings.DefaultEmojiName,
		first, second, "Asia/Shanghai", settings.UpdatedAt.UnixMilli(),
		settings.DouyinUID, ownerID)
	if err != nil {
		return domain.AutomationSettings{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return domain.AutomationSettings{}, application.ErrAccountNotFound
	}
	return r.GetAutomationSettings(ownerID, settings.DouyinUID)
}

func parseMinute(value string) int {
	parsed, _ := time.Parse("15:04", value)
	return parsed.Hour()*60 + parsed.Minute()
}

func scheduleTimes(values ...sql.NullInt64) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value.Valid {
			result = append(result, fmt.Sprintf("%02d:%02d", value.Int64/60, value.Int64%60))
		}
	}
	return result
}
