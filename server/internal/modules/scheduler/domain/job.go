package domain

import "time"

type Job struct {
	ID                int64      `json:"id"`
	OwnerID           string     `json:"-"`
	OwnerAccount      string     `json:"owner_platform_account,omitempty"`
	DouyinUID         string     `json:"douyin_uid"`
	AccountNickname   string     `json:"account_nickname"`
	Source            string     `json:"source"`
	ReadyAt           time.Time  `json:"ready_at"`
	ScheduledFor      *time.Time `json:"scheduled_for,omitempty"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
	HeartbeatAt       *time.Time `json:"heartbeat_at,omitempty"`
	MessageText        string     `json:"-"`
	IncludeRealTime    bool       `json:"-"`
	MessageTimeFormat  string     `json:"-"`
	DefaultContentType string     `json:"-"`
	DefaultEmojiName   string     `json:"-"`
	Timezone           string     `json:"-"`
	RunID             string     `json:"run_id,omitempty"`
	RunStatus         string     `json:"run_status,omitempty"`
	RunPhase          string     `json:"run_phase,omitempty"`
	Failure           string     `json:"failure,omitempty"`
	QueuePosition     *int       `json:"queue_position,omitempty"`
}

type JobFilter struct {
	OwnerAccount string
	DouyinUID    string
	Status       string
	Source       string
	CreatedFrom  *time.Time
	CreatedTo    *time.Time
	Limit        int
	Offset       int
}

type JobPage struct {
	Jobs  []Job `json:"jobs"`
	Total int   `json:"total"`
}

type ScheduleConfig struct {
	DouyinUID               string
	AccountNickname         string
	AutomaticSendingEnabled bool
	Timezone                string
	ScheduleTimes           []string
}

type SchedulePreview struct {
	DouyinUID               string      `json:"douyin_uid"`
	AccountNickname         string      `json:"account_nickname"`
	AutomaticSendingEnabled bool        `json:"automatic_sending_enabled"`
	RealSendingEnabled      bool        `json:"real_sending_enabled"`
	Timezone                string      `json:"timezone"`
	ScheduleTimes           []string    `json:"schedule_times"`
	NextOccurrences         []time.Time `json:"next_occurrences"`
}
