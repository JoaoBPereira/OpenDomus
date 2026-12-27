package managers

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"time"

	"od/internal/config"
	"od/internal/httpclient"
	"od/internal/postgres"
	"od/internal/schedule"
)

// TasksManager runs the daily cleanup of the database at 01:00
type TasksManager struct {
	db   *postgres.DB
	tags *TagsManager
	job  *schedule.Job
}

// NewTasksManager builds the manager
func NewTasksManager(db *postgres.DB, tags *TagsManager) *TasksManager {
	return &TasksManager{db: db, tags: tags}
}

// jobTimeout bounds one action of an automation, maintenanceTimeout the whole cleanup
const (
	jobTimeout         = time.Minute
	maintenanceTimeout = 30 * time.Minute
)

// Start schedules the cleanup
func (manager *TasksManager) Start() error {
	job, err := schedule.New("0 1 * * *", manager.maintenance)
	if err != nil {
		return err
	}
	manager.job = job
	return nil
}

// Stop ends the cleanups, also the one that is running
func (manager *TasksManager) Stop() {
	manager.job.Stop()
	manager.job = nil
}

func (manager *TasksManager) maintenance(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, maintenanceTimeout)
	defer cancel()
	slog.Info("maintenance job started")
	manager.cleanLogTable(ctx)
	if err := manager.tags.DeleteExpiredTagValues(ctx); err != nil {
		slog.Error("deleting expired tag values failed", "err", err)
	}
	slog.Info("maintenance job finished")
}

// cleanLogTable removes the rows of the public.log table older than 24 hours
func (manager *TasksManager) cleanLogTable(ctx context.Context) {
	deleted, err := manager.db.Exec(ctx, "DELETE FROM public.log WHERE date < NOW() - INTERVAL '24 hours'")
	if err != nil {
		slog.Error("cleaning the log table failed", "err", err)
		return
	}
	slog.Info("log table cleaned", "rows", deleted)
}

// sendWhatsApp sends the text through callmebot
func sendWhatsApp(ctx context.Context, cfg *config.Config, client *httpclient.Client, text string) error {
	whatsApp := cfg.WhatsApp
	if whatsApp.Phone == "" || whatsApp.APIKey == "" {
		return errors.New("WHATSAPP_PHONE and WHATSAPP_API_KEY are required")
	}
	query := url.Values{"phone": {whatsApp.Phone}, "text": {text}, "apikey": {whatsApp.APIKey}}
	_, _, err := client.Get(ctx, "https://api.callmebot.com/whatsapp.php?"+query.Encode())
	return err
}
