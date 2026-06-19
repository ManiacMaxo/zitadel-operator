package zitadel

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	zclient "github.com/zitadel/zitadel-go/v3/pkg/client"
	zpkg "github.com/zitadel/zitadel-go/v3/pkg/zitadel"
)

// InstanceConfig is the connection information a controller extracts from a
// ZitadelInstance and its referenced key Secret.
type InstanceConfig struct {
	Host               string
	Port               int32
	Insecure           bool
	InsecureSkipVerify bool
	// KeyData is the raw service-account key JSON.
	KeyData []byte
	// CacheKey must change whenever Host/Port/flags or the key Secret change,
	// so a stale client is rebuilt. Controllers set it from the instance
	// generation and the Secret's resourceVersion.
	CacheKey string
}

// Factory builds and caches Zitadel clients, one per instance name. A cached
// client is reused until the instance's CacheKey changes.
type Factory struct {
	mu    sync.Mutex
	cache map[string]cacheEntry
	// build is overridable in tests to return a fake Client.
	build func(ctx context.Context, cfg InstanceConfig) (Client, error)
}

type cacheEntry struct {
	cacheKey string
	client   Client
}

// NewFactory returns a Factory that builds real SDK-backed clients.
func NewFactory() *Factory {
	f := &Factory{cache: map[string]cacheEntry{}}
	f.build = buildRealClient
	return f
}

// NewFactoryWithBuilder returns a Factory using a custom client builder (tests).
func NewFactoryWithBuilder(build func(ctx context.Context, cfg InstanceConfig) (Client, error)) *Factory {
	return &Factory{cache: map[string]cacheEntry{}, build: build}
}

// ClientFor returns a (possibly cached) client for the named instance.
func (f *Factory) ClientFor(ctx context.Context, instanceName string, cfg InstanceConfig) (Client, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e, ok := f.cache[instanceName]; ok && e.cacheKey == cfg.CacheKey {
		return e.client, nil
	}
	c, err := f.build(ctx, cfg)
	if err != nil {
		return nil, err
	}
	f.cache[instanceName] = cacheEntry{cacheKey: cfg.CacheKey, client: c}
	return c, nil
}

// Invalidate drops any cached client for the named instance.
func (f *Factory) Invalidate(instanceName string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.cache, instanceName)
}

// buildRealClient constructs an SDK-backed Client from the given config.
func buildRealClient(ctx context.Context, cfg InstanceConfig) (Client, error) {
	var opts []zpkg.Option
	switch {
	case cfg.Insecure:
		port := cfg.Port
		if port == 0 {
			port = 80
		}
		opts = append(opts, zpkg.WithInsecure(strconv.Itoa(int(port))))
	default:
		if cfg.Port != 0 && cfg.Port != 443 {
			opts = append(opts, zpkg.WithPort(uint16(cfg.Port)))
		}
		if cfg.InsecureSkipVerify {
			opts = append(opts, zpkg.WithInsecureSkipVerifyTLS())
		}
	}

	keyFile, err := zclient.ConfigFromKeyFileData(cfg.KeyData)
	if err != nil {
		return nil, fmt.Errorf("parse service-account key: %w", err)
	}
	auth := zclient.AuthenticationJWTProfile(keyFile, oidc.ScopeOpenID, zclient.ScopeZitadelAPI())

	api, err := zclient.New(ctx, zpkg.New(cfg.Host, opts...), zclient.WithAuth(auth))
	if err != nil {
		return nil, fmt.Errorf("create zitadel client: %w", err)
	}
	return newRealClient(api), nil
}
