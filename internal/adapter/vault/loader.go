package vault

import (
	"context"
	"fmt"
	"strings"

	vault "github.com/hashicorp/vault/api"

	"tweet-archive/internal/usecase"
)

type Loader struct {
	client    *vault.Client
	mount     string
	secretKey string
}

func NewLoader(addr, token, secretPath string) (*Loader, error) {
	cfg := vault.DefaultConfig()
	if addr != "" {
		cfg.Address = addr
	}
	client, err := vault.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("create vault client: %w", err)
	}
	if token != "" {
		client.SetToken(token)
	}
	mount, key := parseSecretPath(secretPath)
	return &Loader{client: client, mount: mount, secretKey: key}, nil
}

func (l *Loader) LoadCredentials(ctx context.Context) (*usecase.TwitterCredentials, error) {
	path := fmt.Sprintf("%s/data/%s", l.mount, l.secretKey)
	secret, err := l.client.Logical().Read(path)
	if err != nil {
		return nil, fmt.Errorf("read vault secret at %q: %w", path, err)
	}
	if secret == nil || secret.Data == nil {
		return nil, fmt.Errorf("no secret found at vault path %q", path)
	}
	dataRaw, ok := secret.Data["data"]
	if !ok {
		return nil, fmt.Errorf("vault KV v2 response missing 'data' key at %q", path)
	}
	data, ok := dataRaw.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("vault 'data' field is not a map at %q", path)
	}

	getString := func(key string) (string, error) {
		v, ok := data[key]
		if !ok {
			return "", fmt.Errorf("missing key %q in vault secret", key)
		}
		s, ok := v.(string)
		if !ok {
			return "", fmt.Errorf("vault key %q is not a string", key)
		}
		if s == "" {
			return "", fmt.Errorf("vault key %q is empty", key)
		}
		return s, nil
	}

	apiKey, err := getString("api_key")
	if err != nil {
		return nil, err
	}
	apiSecret, err := getString("api_secret")
	if err != nil {
		return nil, err
	}
	accessToken, err := getString("access_token")
	if err != nil {
		return nil, err
	}
	accessTokenSecret, err := getString("access_token_secret")
	if err != nil {
		return nil, err
	}

	return &usecase.TwitterCredentials{
		APIKey:            apiKey,
		APISecret:         apiSecret,
		AccessToken:       accessToken,
		AccessTokenSecret: accessTokenSecret,
	}, nil
}

func parseSecretPath(path string) (mount, key string) {
	idx := strings.Index(path, "/")
	if idx == -1 {
		return path, ""
	}
	mount = path[:idx]
	rest := strings.TrimPrefix(path[idx+1:], "data/")
	return mount, rest
}

var _ usecase.VaultLoader = (*Loader)(nil)
