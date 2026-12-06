package im

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestOctoRecoveryPolicyValidationAndSanitization(t *testing.T) {
	def, err := ReadOctoRecoveryPolicy(map[string]interface{}{})
	if err != nil || !def.AutoRecoverOnKick || def.KickRecoverInterval != 15*time.Second {
		t.Fatalf("unexpected default policy: %+v, err=%v", def, err)
	}

	custom, err := ReadOctoRecoveryPolicy(map[string]interface{}{
		"auto_recover_on_kick":      false,
		"kick_recover_interval_sec": float64(30),
	})
	if err != nil || custom.AutoRecoverOnKick || custom.KickRecoverInterval != 30*time.Second {
		t.Fatalf("unexpected custom policy: %+v, err=%v", custom, err)
	}

	for _, bad := range []map[string]interface{}{
		{"auto_recover_on_kick": "yes"},
		{"kick_recover_interval_sec": float64(4)},
		{"kick_recover_interval_sec": float64(301)},
		{"kick_recover_interval_sec": float64(15.5)},
		{"kick_recover_interval_sec": "15"},
	} {
		if _, err := ReadOctoRecoveryPolicy(bad); err == nil {
			t.Fatalf("expected validation error for %+v", bad)
		}
	}

	sanitized := SummarizeIMChannelsForRole([]IMChannel{{
		Platform: "octo",
		Credentials: Credentials(
			`{"account_id":"acc","bot_uid":"bot","auto_recover_on_kick":true,"kick_recover_interval_sec":20}`,
		),
	}}, types.TenantRoleAdmin)
	if sanitized[0].PublicConfig["auto_recover_on_kick"] != true ||
		sanitized[0].PublicConfig["kick_recover_interval_sec"] != 20 {
		t.Fatalf("recovery settings missing from PublicConfig: %+v", sanitized[0].PublicConfig)
	}

	// Changing only kick recovery settings must not force a WebSocket reconnect.
	left := types.JSON(
		`{"account_id":"acc","bot_uid":"bot","auto_recover_on_kick":true,"kick_recover_interval_sec":15}`,
	)
	right := types.JSON(
		`{"account_id":"acc","bot_uid":"bot","auto_recover_on_kick":false,"kick_recover_interval_sec":60}`,
	)
	if !equalChannelRuntimeCredentials("octo", left, right) {
		t.Fatal("expected kick recovery edits to preserve runtime credential equality")
	}
}

func TestChannelRuntimeEventsPersistenceAndSummary(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&ChannelRuntimeEvent{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now()
	if err := RecordChannelRuntimeEvent(ctx, db, ChannelRuntimeEvent{
		TenantID: 1, ChannelID: "ch-1", Platform: "octo",
		EventType: RuntimeEventKicked, ReasonCode: "server_disconnect_12",
		Message: "kicked", CreatedAt: now.Add(-2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := RecordChannelRuntimeEvent(ctx, db, ChannelRuntimeEvent{
		TenantID: 1, ChannelID: "ch-1", Platform: "octo",
		EventType:  RuntimeEventRecovered,
		ReasonCode: "server_disconnect_12", Message: "recovered",
		DowntimeSeconds: 16, CreatedAt: now.Add(-1 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	events, err := ListChannelRuntimeEvents(ctx, db, 1, "ch-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	counts := summarizeChannelRuntimeEventCounts(ctx, db, 1, []string{"ch-1", "ch-other"})
	if len(events) != 2 || counts["ch-1"].RecoverCount24h != 1 || counts["ch-1"].RecentKickCount != 1 {
		t.Fatalf("unexpected summary: len=%d counts=%+v", len(events), counts)
	}
	if events[0].EventType != RuntimeEventRecovered || events[0].DowntimeSeconds != 16 {
		t.Fatalf("expected newest event first, got %+v", events[0])
	}
}
