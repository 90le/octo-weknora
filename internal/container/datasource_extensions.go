package container

import (
	"errors"
	"fmt"

	"go.uber.org/dig"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/datasource"
	githubConnector "github.com/Tencent/WeKnora/internal/datasource/connector/github"
	"github.com/Tencent/WeKnora/internal/datasource/connector/localfolder"
	"github.com/Tencent/WeKnora/internal/handler"
)

// Register these providers before the first scheduler or sweeper invocation.
// The local grant registry is required. Configuration errors must propagate
// through the decorated registry to every consumer.
func registerDataSourceExtensions(c *dig.Container) {
	must(c.Provide(localfolder.NewRegistry))
	must(c.Provide(handler.NewLocalRootHandler))
	must(c.Decorate(registerOctoConnectors))
	// Keep plan recovery on its narrow interface, separate from connector capabilities.
	must(c.Provide(repository.NewGitHubPlanRecoverer))
}

func registerOctoConnectors(
	registry *datasource.ConnectorRegistry, roots *localfolder.Registry,
) (*datasource.ConnectorRegistry, error) {
	var errs error
	if err := registry.Register(githubConnector.NewConnector()); err != nil {
		errs = errors.Join(errs, fmt.Errorf("register github connector: %w", err))
	}
	if err := registry.Register(localfolder.NewConnector(roots)); err != nil {
		errs = errors.Join(errs, fmt.Errorf("register local_folder connector: %w", err))
	}
	if errs != nil {
		return nil, errs
	}
	return registry, nil
}
