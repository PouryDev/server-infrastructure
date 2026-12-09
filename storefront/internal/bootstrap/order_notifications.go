package bootstrap

import (
	"context"
	"log/slog"

	"github.com/PouryDev/storefront/internal/adapter/ordernotify"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/config"
	"github.com/PouryDev/storefront/internal/usecase/commerce"
	"github.com/PouryDev/storefront/internal/usecase/notifications"
)

// StartOrderNotifications resumes durable deliveries and wakes on order commits.
// Telegram's sender is always routed through the shared infrastructure VPN.
func StartOrderNotifications(ctx context.Context, c config.Config, repo *store.Store, app *commerce.Service, log *slog.Logger) (func(), error) {
	sender, err := ordernotify.New(c.SharedVPNProxyURL, c.Origin)
	if err != nil {
		return nil, err
	}
	app.NotificationTester = sender
	worker := notifications.NewWorker(repo, sender, log)
	previous := repo.AfterOrderNotificationCommit
	repo.AfterOrderNotificationCommit = func() {
		if previous != nil {
			previous()
		}
		worker.Notify()
	}
	work, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(work)
	}()
	return func() { cancel(); <-done }, nil
}
