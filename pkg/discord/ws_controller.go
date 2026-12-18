package discord

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/coder/websocket"
)

var (
	ErrBackoffExceeded  = errors.New("gateway retry limit exceeded")
	ErrContextCancelled = errors.New("context cancelled")
)

func (d *Discord) Start(ctx context.Context, wg *sync.WaitGroup) {
	wg.Go(func() {
		if err := d.Run(ctx); err != nil {
			sendErr(d.ErrorChan, err)
		}
	})
}

// Run maintains the Gateway connection until cancellation or a terminal error.
// Transient errors are also reported through ErrorChan.
func (d *Discord) Run(ctx context.Context) error {
	ws := d.Websocket
	for ctx.Err() == nil {
		ws.LastAttempt = time.Now()
		err := eventHandler(ctx, d)
		if ctx.Err() != nil {
			return nil
		}
		TotalDisconnects.Inc()
		code := int(websocket.CloseStatus(err))
		if retry, known := SocketErrors[code]; code >= 4000 && known && !retry {
			return fmt.Errorf("gateway rejected connection: %w", err)
		}
		if errors.Is(err, errInvalidSession) || code == INVALID_SEQ || code == SESSION_TIMEOUT {
			d.setReady(nil)
			d.Connection.SetSequence(0)
		}
		ready := d.ready()
		d.Connection.SetResume(ready != nil && ready.SessionID != "" && ready.ResumeGatewayURL != "")

		if time.Since(ws.LastAttempt) >= ws.ResetAfter {
			ws.ReconnectAttempts = 0
		}
		if ws.ReconnectAttempts >= ws.MaxRetries {
			return fmt.Errorf("%w: %w", ErrBackoffExceeded, err)
		}
		ws.ReconnectAttempts++
		if errors.Is(err, errReconnect) && d.Connection.Resume {
			continue
		}
		sendErr(d.ErrorChan, err)
		delay := time.Second << min(ws.ReconnectAttempts-1, 5)
		if !d.Connection.Resume {
			// Avoid identifying the same shard twice within five seconds.
			delay = max(delay, 5*time.Second)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}

func sendErr(errChan chan error, err error) {
	select {
	case errChan <- err:
	default:
	}
}
