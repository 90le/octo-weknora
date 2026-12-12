package router

import (
	"context"

	"github.com/hibiken/asynq"
)

// ProductTask binds the same task name and handler in both worker modes.
type ProductTask struct {
	Name   string
	Handle func(context.Context, *asynq.Task) error
}

func registerProductTasks(tasks []ProductTask, register func(string, func(context.Context, *asynq.Task) error)) {
	// Dig groups have no defined order. Lite would otherwise silently
	// overwrite a duplicate while the Asynq mux rejects it.
	seen := make(map[string]bool, len(tasks))
	for _, task := range tasks {
		if task.Name == "" || task.Handle == nil || seen[task.Name] {
			panic("invalid or duplicate product task: " + task.Name)
		}
		seen[task.Name] = true
	}
	for _, task := range tasks {
		register(task.Name, task.Handle)
	}
}
