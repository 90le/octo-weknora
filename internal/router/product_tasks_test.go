package router

import (
	"context"
	"errors"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/require"
)

func TestProductTaskRegistration(t *testing.T) {
	want := errors.New("handled")
	task := ProductTask{Name: "sample:report", Handle: func(context.Context, *asynq.Task) error {
		return want
	}}
	mux := asynq.NewServeMux()
	registerProductTasks(nil, mux.HandleFunc)
	registerProductTasks([]ProductTask{task}, mux.HandleFunc)
	require.ErrorIs(t, mux.ProcessTask(context.Background(), asynq.NewTask(task.Name, nil)), want)

	lite := NewSyncTaskExecutor()
	registerProductTasks([]ProductTask{task}, lite.RegisterHandler)
	require.NotNil(t, lite.handlers[task.Name])
	require.ErrorIs(t, lite.handlers[task.Name](context.Background(), asynq.NewTask(task.Name, nil)), want)

	var calls int
	register := func(name string, handler func(context.Context, *asynq.Task) error) {
		calls++
		require.Equal(t, task.Name, name)
		require.ErrorIs(t, handler(context.Background(), asynq.NewTask(name, nil)), want)
	}
	registerProductTasks([]ProductTask{task}, register)
	for _, invalid := range []ProductTask{task, {Name: "missing:handler"}, {Handle: task.Handle}} {
		require.Panics(t, func() { registerProductTasks([]ProductTask{task, invalid}, register) })
	}
	require.Equal(t, 1, calls)
}
