package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type DiscordPayload struct {
	Op int             `json:"op"`
	S  int64           `json:"s"`
	T  string          `json:"t"`
	D  json.RawMessage `json:"d"`
}

type DispatchMessage struct {
	Type string
	Data []byte
}

var (
	ErrConnAlreadyOpen  = errors.New("connection already open")
	errReconnect        = errors.New("gateway requested reconnect")
	errInvalidSession   = errors.New("gateway invalidated session")
	errHeartbeatTimeout = errors.New("gateway did not acknowledge heartbeat")
)

func eventHandler(ctx context.Context, d *Discord) error {
	if d.Websocket.Conn != nil {
		return ErrConnAlreadyOpen
	}

	url := d.Metadata.Url
	ready := d.ready()
	resume := d.Connection.Resume && ready != nil
	if resume {
		url = ready.ResumeGatewayURL
	}
	url = strings.TrimRight(url, "/") + "/?v=" + d.ApiVersion + "&encoding=json"
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return err
	}
	// Initial guild snapshots routinely exceed the library's 32 KiB default.
	conn.SetReadLimit(16 << 20)
	d.SetConnection(conn)
	defer d.SetConnection(nil)

	// Keep all session state and writes in this loop. Only the blocking read
	// runs concurrently, and it must finish before another connection starts.
	ctx, cancel := context.WithCancelCause(ctx)
	events := make(chan DiscordPayload)
	var reader sync.WaitGroup
	reader.Go(func() {
		for {
			var event DiscordPayload
			if err := wsjson.Read(ctx, conn, &event); err != nil {
				cancel(err)
				return
			}
			select {
			case events <- event:
			case <-ctx.Done():
				return
			}
		}
	})
	defer func() {
		cancel(nil)
		conn.CloseNow()
		reader.Wait()
	}()

	var interval time.Duration
	timer := time.NewTimer(30 * time.Second) // Bound the wait for HELLO.
	defer timer.Stop()
	awaitingACK := false
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-timer.C:
			if interval == 0 {
				return errors.New("timed out waiting for gateway hello")
			}
			if awaitingACK {
				return errHeartbeatTimeout
			}
			if err := SendHeartbeat(ctx, conn, d.Connection.Seq); err != nil {
				return err
			}
			awaitingACK = true
			timer.Reset(interval)

		case event := <-events:
			TotalMessages.WithLabelValues(EventCodes[event.Op]).Inc()
			switch event.Op {
			case HELLO:
				var hello Interval
				if err := json.Unmarshal(event.D, &hello); err != nil {
					return err
				}
				interval = time.Duration(hello.Heartbeat) * time.Millisecond
				if interval <= 0 {
					return errors.New("invalid gateway heartbeat interval")
				}
				timer.Reset(rand.N(interval))
				if resume {
					err = SendResume(ctx, conn, d.Identity.Token, ready.SessionID, d.Connection.Seq)
				} else {
					err = d.Identity.Send(ctx, conn)
				}
				if err != nil {
					return err
				}

			case HEARTBEAT:
				if err := SendHeartbeat(ctx, conn, d.Connection.Seq); err != nil {
					return err
				}

			case HEARTBEAT_ACK:
				awaitingACK = false

			case DISPATCH:
				TotalDispatchMessages.WithLabelValues(event.T).Inc()
				if event.T == "READY" {
					var ready ReadyData
					if err := json.Unmarshal(event.D, &ready); err != nil {
						return err
					}
					d.SetReadyData(ready)
				} else {
					select {
					case d.DispatchChan <- DispatchMessage{Type: event.T, Data: event.D}:
					case <-ctx.Done():
						return context.Cause(ctx)
					}
				}
				d.Connection.SetSequence(event.S)

			case RECONNECT:
				return errReconnect

			case INVALID_SESSION:
				var resumable bool
				if err := json.Unmarshal(event.D, &resumable); err != nil {
					return fmt.Errorf("invalid session flag: %w", err)
				}
				if resumable {
					return errReconnect
				}
				return errInvalidSession
			}
		}
	}
}
