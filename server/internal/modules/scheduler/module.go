package scheduler

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sparkpilot/server/internal/modules/scheduler/adapters/httpapi"
	schedulersqlite "sparkpilot/server/internal/modules/scheduler/adapters/sqlite"
	"sparkpilot/server/internal/modules/scheduler/application"
	"sparkpilot/server/internal/modules/scheduler/domain"
	sendtaskapp "sparkpilot/server/internal/modules/sendtask/application"
	sendtaskdomain "sparkpilot/server/internal/modules/sendtask/domain"
)

type sendTaskExecutor struct{ service *sendtaskapp.Service }

func (e sendTaskExecutor) Execute(job domain.Job, started func(string) error) (string, error) {
	run, err := e.service.ExecuteWithStarted(sendtaskdomain.ExecutionRequest{
		OwnerID: job.OwnerID, DouyinUID: job.DouyinUID, Source: job.Source,
		MessageText: job.MessageText, IncludeRealTime: job.IncludeRealTime, MessageTimeFormat: job.MessageTimeFormat,
		DefaultContentType: job.DefaultContentType, DefaultEmojiName: job.DefaultEmojiName, Timezone: job.Timezone,
	}, started)
	if err == nil && run.Status == sendtaskdomain.RunAborted {
		err = errors.New("发送运行在初始化或恢复阶段中止")
	}
	return run.ID, err
}

func Register(
	ctx context.Context,
	mux *http.ServeMux,
	db *sql.DB,
	owner func(*http.Request) (string, bool),
	admin func(*http.Request) (string, bool),
	executor *sendtaskapp.Service,
	realSendingEnabled bool,
	entitlements application.AllowanceProvider,
) (*application.Scheduler, error) {
	service := application.NewScheduler(schedulersqlite.QueueRepository{DB: db}, sendTaskExecutor{service: executor}, realSendingEnabled, entitlements, entitlements)
	if err := service.Start(ctx); err != nil {
		return nil, err
	}
	httpapi.Handler{Scheduler: service, Owner: owner, Admin: admin}.Register(mux)
	return service, nil
}
