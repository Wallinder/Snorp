package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type Discord struct {
	Identity     Identity
	Api          string
	ApiVersion   string
	Websocket    *Websocket
	HttpClient   *http.Client
	readyMu      sync.RWMutex
	ReadyData    *ReadyData
	Metadata     Metadata
	Connection   *DiscordConnection
	DispatchChan chan DispatchMessage
	ErrorChan    chan error
}

type Websocket struct {
	Conn              *websocket.Conn
	MaxRetries        int
	ResetAfter        time.Duration
	ReconnectAttempts int
	LastAttempt       time.Time
}

type DiscordConnection struct {
	Mu     sync.RWMutex
	Seq    int64
	Resume bool
}

var (
	ErrMissingIdentity       = errors.New("missing identity")
	ErrBadMetadataStatusCode = errors.New("received bad statuscode when fetching metadata")
	ErrReadingMetadataBody   = errors.New("unable to read discord metadata body")
	ErrUnmarshalMetadata     = errors.New("unable to unmarshal metadata")
	ErrUnableToSendRequest   = errors.New("unable to send discord request")
)

func NewDiscord(client *http.Client, identity Identity, api string, apiVersion string) (*Discord, error) {
	return NewDiscordWithContext(context.Background(), client, identity, api, apiVersion)
}

func NewDiscordWithContext(ctx context.Context, client *http.Client, identity Identity, api string, apiVersion string) (*Discord, error) {
	if client == nil {
		client = http.DefaultClient
	}

	if api == "" || apiVersion == "" {
		return nil, fmt.Errorf("missing api or apiversion")
	}

	discord := &Discord{
		Api:        api,
		ApiVersion: apiVersion,
		Identity:   identity,
		HttpClient: client,
		ErrorChan:  make(chan error, 1),
		Connection: &DiscordConnection{
			Resume: false,
		},
		Websocket: &Websocket{
			MaxRetries: 3,
			ResetAfter: 30 * time.Second,
		},
		DispatchChan: make(chan DispatchMessage, 64),
	}

	if err := discord.setMetadata(ctx); err != nil {
		return nil, err
	}

	if len(discord.Identity.Shards) == 0 {
		discord.Identity.Shards = []int{0, 1}
	}
	return discord, nil
}

func (d *Discord) NewDiscordRequest(method string, uri string, body io.Reader) (*http.Response, error) {
	return d.NewDiscordRequestWithContext(context.Background(), method, uri, body)
}

func (d *Discord) NewDiscordRequestWithContext(ctx context.Context, method string, uri string, body io.Reader) (*http.Response, error) {
	url := d.Api + "/v" + d.ApiVersion + uri

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bot %s", d.Identity.Token))
	req.Header.Set("User-Agent", "DiscordBot (https://github.com/Wallinder/Snorp)")

	return d.HttpClient.Do(req)
}

func (d *Discord) setMetadata(ctx context.Context) error {
	response, err := d.NewDiscordRequestWithContext(ctx, http.MethodGet, "/gateway/bot", nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnableToSendRequest, err)
	}
	defer response.Body.Close()

	statusCode := response.StatusCode
	if statusCode < 200 || statusCode >= 300 {
		return fmt.Errorf("%w: HTTP %d", ErrBadMetadataStatusCode, statusCode)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return ErrReadingMetadataBody
	}

	if err = json.Unmarshal(body, &d.Metadata); err != nil {
		return fmt.Errorf("%w: %w", ErrUnmarshalMetadata, err)
	}
	if d.Metadata.Url == "" {
		return fmt.Errorf("%w: missing gateway URL", ErrUnmarshalMetadata)
	}
	return nil
}

func (dc *DiscordConnection) SetResume(resume bool) {
	dc.Mu.Lock()
	dc.Resume = resume
	dc.Mu.Unlock()
}

func (dc *DiscordConnection) SetSequence(seq int64) {
	dc.Mu.Lock()
	dc.Seq = seq
	dc.Mu.Unlock()
}

func (d *Discord) SetReadyData(readyData ReadyData) {
	d.setReady(&readyData)
}

func (d *Discord) setReady(ready *ReadyData) {
	d.readyMu.Lock()
	d.ReadyData = ready
	d.readyMu.Unlock()
}

func (d *Discord) ready() *ReadyData {
	d.readyMu.RLock()
	defer d.readyMu.RUnlock()
	return d.ReadyData
}

func (d *Discord) SetConnection(conn *websocket.Conn) {
	d.Websocket.Conn = conn
}
