package listener

import (
	"testing"

	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/transport/tsudoku/session"

	"github.com/stretchr/testify/assert"
)

func TestParseSudokuVersion(t *testing.T) {
	priv, _ := session.GenerateKey()
	user, _ := session.GenerateKey()
	cred, _ := session.Credential(user)
	l, err := ParseListener(map[string]any{
		"name": "v2", "type": "sudoku", "port": 0, "listen": "127.0.0.1",
		"version": 2, "key": priv, "padding-rate": 0.1, "udp-mode": "off",
		"users":  []any{map[string]any{"key": cred, "alias": "alice"}},
		"httpht": map[string]any{"enable": true},
	})
	if !assert.NoError(t, err) {
		return
	}
	o := l.Config().(*inbound.SudokuOption)
	assert.Equal(t, 2, o.Version)
	assert.Equal(t, 0.1, o.PaddingRate)
	assert.Equal(t, []inbound.SudokuUser{{Key: cred, Alias: "alice"}}, o.Users)
	assert.True(t, o.HTTPHT.Enable)

	_, err = ParseListener(map[string]any{
		"name": "v2", "type": "sudoku", "port": 0, "version": 2, "key": priv,
	})
	assert.Error(t, err, "version 2 requires users")
}
