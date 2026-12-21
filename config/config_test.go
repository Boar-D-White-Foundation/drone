package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigHideSecrets(t *testing.T) {
	t.Parallel()

	cfg, err := Default()
	require.NoError(t, err)

	cfg.Tg.Key = "secret"
	s := cfg.String()
	require.NotContains(t, s, "apiKey")
	require.NotContains(t, s, cfg.Tg.Key)
}

func TestDefault(t *testing.T) {
	t.Parallel()

	_, err := Default()
	require.NoError(t, err)
}

func TestConfigOverride(t *testing.T) {
	t.Parallel()

	cfg, err := Default()
	require.NoError(t, err)

	tgKey := cfg.Tg.Key
	assert.NotEmpty(t, cfg.Tg.LongPollerTimeout)
	lcSession := cfg.Leetcode.Session
	lcCSRF := cfg.Leetcode.CSRF

	cfg, err = Load("testdata/override.yaml")
	require.NoError(t, err)

	assert.NotEqual(t, tgKey, cfg.Tg.Key)
	assert.NotEmpty(t, cfg.Tg.LongPollerTimeout)
	assert.NotEqual(t, lcSession, cfg.Leetcode.Session)
	assert.NotEqual(t, lcCSRF, cfg.Leetcode.CSRF)
}

func TestConfigUnknownKey(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	err := os.WriteFile(path, []byte("boardwhite:\n  chat_id: 1\n"), 0600)
	require.NoError(t, err)

	_, err = Load(path)
	require.ErrorContains(t, err, "chat_id")

	err = os.WriteFile(path, nil, 0600)
	require.NoError(t, err)

	_, err = Load(path)
	require.NoError(t, err)
}
