package notifier

import "context"

// Notifier sends real-time operational alerts (clicks, contact messages, CV downloads).
type Notifier interface {
	Send(ctx context.Context, message string) error
}

// NoopNotifier is used when notification credentials are not configured (e.g. local dev).
type NoopNotifier struct{}

func (NoopNotifier) Send(_ context.Context, _ string) error {
	return nil
}
