package server

import (
	"go.uber.org/fx"

	"github.com/webitel/webitel-go-kit/infra/discovery"
	"github.com/webitel/webitel-go-kit/infra/health"
	healthfx "github.com/webitel/webitel-go-kit/infra/health/fx"
	otelhealth "github.com/webitel/webitel-go-kit/infra/otel/instrumentation/health"

	"github.com/webitel/webitel-kb/config"
	"github.com/webitel/webitel-kb/infra/crypto"
	"github.com/webitel/webitel-kb/infra/pubsub"
	grpcsrv "github.com/webitel/webitel-kb/infra/server/grpc"
	"github.com/webitel/webitel-kb/infra/tls"
	grpchandler "github.com/webitel/webitel-kb/internal/handler/grpc"
	"github.com/webitel/webitel-kb/internal/relay"
	"github.com/webitel/webitel-kb/internal/service"
	"github.com/webitel/webitel-kb/internal/store/postgres"
)

func NewApp(cfg *config.Config) *fx.App {
	return fx.New(
		fx.Provide(
			func() *config.Config { return cfg },
			ProvideLogger,
			ProvideKitLogger,
			ProvideSD,
			ProvideAuthManager,
			ProvideEncryptor,
			ProvideEmbeddingRegistry,
			ProvideStorageFiles,
		),
		fx.Invoke(func(discovery.DiscoveryProvider) error { return nil }),
		fx.Invoke(func(crypto.Encryptor) {}),

		healthfx.Module(healthfx.Config{HTTPAddr: cfg.Health.Addr}, health.WithTransport(otelhealth.NewTransport())),
		pubsub.Module,
		tls.Module,
		postgres.Module,
		relay.Module,
		service.Module,
		grpcsrv.Module,
		grpchandler.Module,

		healthfx.Shutdown(),
	)
}
