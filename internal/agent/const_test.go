package agent

import (
	"testing"
	"time"

	webfetch "github.com/Tencent/WeKnora/internal/infrastructure/web_fetch"
	"github.com/stretchr/testify/assert"
)

func TestToolExecutionTimeout(t *testing.T) {
	assert.Equal(t, 10*time.Minute+5*time.Second, toolExecutionTimeout("shell_exec"))
	// web_fetch waits one slack longer than the page budget it shares with the
	// fetcher, so the tool can return its own timeout result instead of being
	// cancelled by the generic wrapper first.
	assert.Equal(t, webfetch.PageFetchTimeout()+5*time.Second, toolExecutionTimeout("web_fetch"))
	for _, method := range []string{"request_help", "tab_borrow"} {
		assert.Equal(t, 5*time.Minute+15*time.Second,
			toolExecutionTimeout("local_browser", `{"method":"`+method+`"}`))
	}
	for _, args := range []string{`{"method":"click"}`, `{"method":"observe"}`, `{`} {
		assert.Equal(t, 60*time.Second, toolExecutionTimeout("local_browser", args))
	}
}

func TestWorkWaitToolTimeoutCoversTheWait(t *testing.T) {
	assert.Equal(t, 90*time.Second, toolExecutionTimeout("work_wait", `{"work_ids":["a"]}`))
	assert.Equal(t, 30*time.Second, toolExecutionTimeout("work_wait", `{"wait_sec":0}`))
	assert.Equal(t, 330*time.Second, toolExecutionTimeout("work_wait", `{"wait_sec":999}`))
	assert.Equal(t, 90*time.Second, toolExecutionTimeout("work_wait"))
}
