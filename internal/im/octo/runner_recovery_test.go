package octo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/im"
	"github.com/Tencent/WeKnora/internal/im/octo/wire"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestKickAutoRecoverUsesConfiguredIntervalStableDeviceAndPersistsEvents(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&im.ChannelRuntimeEvent{}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"robot_id":"bot-1","im_token":"tok","ws_url":"wss://im.deepminer.com.cn/ws"}`))
	}))
	defer srv.Close()

	a := &Adapter{
		uid:       "bot-1",
		channelID: "ch-1",
		tenantID:  7,
		db:        db,
		api:       &apiClient{http: srv.Client(), base: srv.URL},
		recoveryPolicy: func(context.Context) im.OctoRecoveryPolicy {
			return im.OctoRecoveryPolicy{AutoRecoverOnKick: true, KickRecoverInterval: 15 * time.Second}
		},
	}

	var calls int
	var seenDeviceIDs []string
	var waited []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	connect := func(_ context.Context, creds wire.Credentials,
		_ func(context.Context, *wire.Message) error, onReady ...func(),
	) error {
		calls++
		seenDeviceIDs = append(seenDeviceIDs, creds.DeviceID)
		onReady[0]()
		if calls <= 2 {
			return &wire.DisconnectError{Reason: 12}
		}
		cancel()
		return context.Canceled
	}
	wait := func(_ context.Context, d time.Duration) error {
		waited = append(waited, d)
		if a.RuntimeStatus().State != "reconnecting" || a.RuntimeStatus().ErrorCode != "server_disconnect_12" {
			t.Fatalf("expected reconnecting kick status, got %+v", a.RuntimeStatus())
		}
		return nil
	}

	_ = a.run(ctx, func(context.Context, *im.IncomingMessage) error { return nil }, connect, wait)

	if calls != 3 {
		t.Fatalf("expected 3 connect attempts (2 kicks + recovery), got %d", calls)
	}
	if len(waited) != 2 || waited[0] != 15*time.Second || waited[1] != 15*time.Second {
		t.Fatalf("expected two 15s waits, got %v", waited)
	}
	if seenDeviceIDs[0] == "" || seenDeviceIDs[0] != seenDeviceIDs[1] || seenDeviceIDs[1] != seenDeviceIDs[2] {
		t.Fatalf("expected stable non-empty device ID across reconnects, got %v", seenDeviceIDs)
	}

	events, err := im.ListChannelRuntimeEvents(context.Background(), db, 7, "ch-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	// Expect: kicked, recovered, kicked, recovered (in reverse chronological order)
	if len(events) != 4 {
		t.Fatalf("expected 4 persisted runtime events, got %d: %+v", len(events), events)
	}
	if events[0].EventType != im.RuntimeEventRecovered || events[0].DowntimeSeconds < 1 {
		t.Fatalf("expected latest event to be recovered with downtime >= 1, got %+v", events[0])
	}
	if events[1].EventType != im.RuntimeEventKicked || events[1].ReasonCode != "server_disconnect_12" {
		t.Fatalf("expected kicked event, got %+v", events[1])
	}
}

func TestKickStopsWhenAutoRecoverDisabled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"robot_id":"bot-1","im_token":"tok","ws_url":"wss://im.deepminer.com.cn/ws"}`))
	}))
	defer srv.Close()

	a := &Adapter{
		uid: "bot-1",
		api: &apiClient{http: srv.Client(), base: srv.URL},
		recoveryPolicy: func(context.Context) im.OctoRecoveryPolicy {
			return im.OctoRecoveryPolicy{AutoRecoverOnKick: false, KickRecoverInterval: 15 * time.Second}
		},
	}
	calls := 0
	err := a.run(
		context.Background(),
		func(context.Context, *im.IncomingMessage) error { return nil },
		func(_ context.Context, _ wire.Credentials,
			_ func(context.Context, *wire.Message) error, onReady ...func(),
		) error {
			calls++
			onReady[0]()
			return &wire.DisconnectError{Reason: 12}
		},
		func(context.Context, time.Duration) error {
			t.Fatal("wait should not be called when auto recover is disabled")
			return nil
		},
	)
	if err == nil || calls != 1 || a.RuntimeStatus().State != "stopped" {
		t.Fatalf("expected stop after 1 kick, got calls=%d err=%v status=%+v", calls, err, a.RuntimeStatus())
	}
}
