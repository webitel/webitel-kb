package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.38.0"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/webitel/crypto/cryptobox"
	"github.com/webitel/crypto/cryptostore"
	"github.com/webitel/webitel-go-kit/infra/discovery"
	"github.com/webitel/webitel-go-kit/infra/discovery/consul"
	"github.com/webitel/webitel-go-kit/infra/health"
	otelsdk "github.com/webitel/webitel-go-kit/infra/otel/sdk"
	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
	"github.com/webitel/webitel-go-kit/pkg/logging"

	"github.com/webitel/webitel-kb/config"
	"github.com/webitel/webitel-kb/infra/crypto"
	"github.com/webitel/webitel-kb/infra/embedding"
	"github.com/webitel/webitel-kb/infra/storage"
	"github.com/webitel/webitel-kb/internal/auth"
	"github.com/webitel/webitel-kb/internal/auth/manager/webitel_app"
	"github.com/webitel/webitel-kb/internal/model"

	// Register the consul:// gRPC resolver used by ProvideAuthManager.
	_ "github.com/mbobakov/grpc-consul-resolver"
	// Register the OTel exporters selected by OTEL_*_EXPORTER.
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/log/otlp"
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/log/stdout"
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/metric/otlp"
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/metric/prometheus"
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/metric/stdout"
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/trace/otlp"
	_ "github.com/webitel/webitel-go-kit/infra/otel/sdk/trace/stdout"
)

func ProvideLogger(cfg *config.Config, lc fx.Lifecycle) (*slog.Logger, error) {
	logSettings := cfg.Log

	if !logSettings.Console && !logSettings.Otel && logSettings.File == "" {
		logSettings.Console = true
	}

	level := parseLevel(logSettings.Level)
	opts := &slog.HandlerOptions{
		Level: level,
	}

	var handlers []slog.Handler

	if logSettings.Console {
		var h slog.Handler
		if logSettings.JSON {
			h = slog.NewJSONHandler(os.Stdout, opts)
		} else {
			h = slog.NewTextHandler(os.Stdout, opts)
		}

		handlers = append(handlers, h)
	}

	// File Handler
	if logSettings.File != "" {
		f, err := os.OpenFile(logSettings.File, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, err
		}

		lc.Append(fx.Hook{
			OnStop: func(_ context.Context) error {
				return f.Close()
			},
		})

		var h slog.Handler
		if logSettings.JSON {
			h = slog.NewJSONHandler(f, opts)
		} else {
			h = slog.NewTextHandler(f, opts)
		}

		handlers = append(handlers, h)
	}

	if logSettings.Otel {
		service := resource.NewSchemaless(
			semconv.ServiceName(model.ServiceName),
			semconv.ServiceVersion(model.Version),
			semconv.ServiceInstanceID(discovery.GenerateInstanceID(model.ServiceName)),
			semconv.ServiceNamespace(model.ServiceNamespace),
		)
		otelHandler := otelslog.NewHandler("slog")

		shutdown, err := otelsdk.Configure(context.Background(), otelsdk.WithResource(service),
			otelsdk.WithLogBridge(
				func() {
					handlers = append(handlers, otelHandler)
				},
			),
		)
		if err != nil {
			return nil, err
		}

		lc.Append(fx.Hook{
			OnStop: func(ctx context.Context) error {
				return shutdown(ctx)
			},
		})
	}

	var finalHandler slog.Handler

	switch len(handlers) {
	case 0:
		finalHandler = slog.NewTextHandler(os.Stdout, opts)
	case 1:
		finalHandler = handlers[0]
	default:
		finalHandler = MultiHandler(handlers...)
	}

	logger := slog.New(finalHandler)
	slog.SetDefault(logger)

	return logger, nil
}

// ProvideKitLogger is the logger of the go-kit clients. logging.New writes to
// the OpenTelemetry provider only, without it the records would be dropped.
func ProvideKitLogger(cfg *config.Config) *logging.Logger {
	if cfg.Log.Otel {
		return logging.New()
	}

	return logging.Bootstrap()
}

func parseLevel(lvl string) slog.Level {
	switch lvl {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

type multiHandler struct {
	handlers []slog.Handler
}

func MultiHandler(handlers ...slog.Handler) slog.Handler {
	return &multiHandler{handlers: handlers}
}

func (h *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, hh := range h.handlers {
		if hh.Enabled(ctx, level) {
			return true
		}
	}

	return false
}

func (h *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, hh := range h.handlers {
		if hh.Enabled(ctx, r.Level) {
			_ = hh.Handle(ctx, r)
		}
	}

	return nil
}

func (h *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newHandlers := make([]slog.Handler, len(h.handlers))
	for i, hh := range h.handlers {
		newHandlers[i] = hh.WithAttrs(attrs)
	}

	return &multiHandler{handlers: newHandlers}
}

func (h *multiHandler) WithGroup(name string) slog.Handler {
	newHandlers := make([]slog.Handler, len(h.handlers))
	for i, hh := range h.handlers {
		newHandlers[i] = hh.WithGroup(name)
	}

	return &multiHandler{handlers: newHandlers}
}

// ProvideEncryptor builds the credential Encryptor over the shared Webitel
// crypto keyring. Keys are resolved by the library from the environment
// (WBTL_CRYPTO_CIPHER_KEYRING / WBTL_CRYPTO_CIPHER_KEYFILE, or the well-known
// system keyring file), outside the service config. A missing or invalid
// keyring fails startup. The codec is built over the
// cipher keyring alone: the optional search keyring serves the blind index,
// which this service does not use, and must not gate startup.
func ProvideEncryptor() (crypto.Encryptor, error) {
	cipher, err := cryptobox.Default()
	if err != nil {
		return nil, err
	}

	codec, err := cryptostore.NewCodec(cipher, nil)
	if err != nil {
		return nil, err
	}

	return crypto.New(codec), nil
}

// ProvideEmbeddingRegistry exposes the embedding/reranker provider clients the
// model registry validates against.
func ProvideEmbeddingRegistry(cfg *config.Config) (*embedding.Registry, error) {
	allow, err := egress.ParseAllow(cfg.Egress.Allow)
	if err != nil {
		return nil, fmt.Errorf("egress.allow: %w", err)
	}

	client, err := embedding.NewHTTPClient(egress.Policy{Allow: allow}, httpclient.FromEnvironment())
	if err != nil {
		return nil, err
	}

	return embedding.NewRegistry(client), nil
}

// ProvideAuthManager connects to the webitel-go auth service through Consul
// and provides the session manager used by the gRPC auth interceptor.
func ProvideAuthManager(cfg *config.Config, lc fx.Lifecycle) (auth.Manager, error) {
	conn, err := grpc.NewClient(
		fmt.Sprintf("consul://%s/go.webitel.app?wait=14s", cfg.Consul.Addr),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy": "round_robin"}`),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, err
	}

	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			return conn.Close()
		},
	})

	return webitel_app.New(conn, cfg.Service.TrustedClients)
}

// ProvideStorageFiles connects to the Storage service through service
// discovery; article attachments live there.
func ProvideStorageFiles(dp discovery.DiscoveryProvider, log *logging.Logger, lc fx.Lifecycle) (storage.Files, error) {
	client, err := storage.New(dp, log)
	if err != nil {
		return nil, err
	}

	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			return client.Close()
		},
	})

	return client, nil
}

func ProvideSD(
	cfg *config.Config, log *slog.Logger, h *health.Registry, lc fx.Lifecycle,
) (discovery.DiscoveryProvider, error) {
	provider, err := discovery.DefaultFactory.CreateProvider(
		discovery.ProviderConsul,
		log,
		cfg.Consul.Addr,
		discovery.WithHeartbeat[discovery.DiscoveryProvider](true),
		discovery.WithTimeout[discovery.DiscoveryProvider](time.Second*30),
		consul.WithReadiness(h.ReadyFunc()),
	)
	if err != nil {
		return nil, err
	}

	si := new(discovery.ServiceInstance)
	{
		si.Id = discovery.GenerateInstanceID(model.ServiceName)
		si.Name = model.ServiceName
		si.Version = model.Version
		si.Metadata = map[string]string{
			"commit":         model.Commit,
			"commitDate":     model.CommitDate,
			"branch":         model.Branch,
			"buildTimestamp": model.BuildTimestamp,
		}
		si.Endpoints = []string{(&url.URL{Scheme: "grpc", Host: cfg.Service.Addr}).String()}
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := provider.Register(ctx, si); err != nil {
				return err
			}

			return nil
		},
		OnStop: func(ctx context.Context) error {
			if err := provider.Deregister(ctx, si); err != nil {
				return err
			}

			return nil
		},
	})

	return provider, nil
}
