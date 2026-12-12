package container

import (
	"slices"
	"testing"

	"go.uber.org/dig"

	"github.com/Tencent/WeKnora/internal/im"
	"github.com/Tencent/WeKnora/internal/octobusiness"
)

func TestOctoIMExtensionPhases(t *testing.T) {
	for _, count := range []int{0, 1, 2} {
		c := dig.New()
		var calls []string
		for i := range count {
			name := []string{"a", "b"}[i]
			err := c.Provide(func() imExtension {
				return imExtension{
					register: func(*im.Service) { calls = append(calls, "register "+name) },
					start:    func(*im.Service) { calls = append(calls, "start "+name) },
					stop:     func() { calls = append(calls, "stop "+name) },
				}
			}, dig.Group("imExtensions"))
			if err != nil {
				t.Fatal(err)
			}
		}
		err := c.Invoke(func(ext imExtensions) {
			ext.register(nil)
			calls = append(calls, "channels")
			ext.start(nil)
			ext.stop()
		})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"channels"}
		if count == 1 {
			want = []string{"register a", "channels", "start a", "stop a"}
		}
		if count == 2 {
			want = []string{"register a", "register b", "channels", "start a", "start b", "stop b", "stop a"}
			if len(calls) > 0 && calls[0] == "register b" {
				want = []string{"register b", "register a", "channels", "start b", "start a", "stop a", "stop b"}
			}
		}
		if !slices.Equal(calls, want) {
			t.Fatalf("modules=%d: got %v, want %v", count, calls, want)
		}
	}
}

func TestOctoReportTaskRegistration(t *testing.T) {
	task := newOctoReportTask(&octobusiness.Service{})
	if task.Name != octobusiness.TypeReportSend || task.Handle == nil {
		t.Fatal("Octo report task must retain its queue name and handler")
	}
}
