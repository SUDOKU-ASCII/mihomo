package adapter

import (
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/sudoku/v2/session"

	"github.com/stretchr/testify/assert"
)

func TestParseSudokuVersion(t *testing.T) {
	_, pub := session.GenerateKey()
	priv, _ := session.GenerateKey()
	proxy, err := ParseProxy(map[string]any{
		"name": "v2", "type": "sudoku", "server": "127.0.0.1", "port": 443,
		"version": 2, "key": priv, "server-key": pub, "padding-rate": 0.1, "udp-mode": "force",
		"httpmask": map[string]any{"disable": true},
	})
	if assert.NoError(t, err) {
		_, ok := unwrap(proxy.Adapter()).(*outbound.SudokuV2)
		assert.True(t, ok)
		proxy.Close()
	}

	proxy, err = ParseProxy(map[string]any{
		"name": "v1", "type": "sudoku", "server": "127.0.0.1", "port": 443, "key": "k",
	})
	if assert.NoError(t, err) {
		_, ok := unwrap(proxy.Adapter()).(*outbound.Sudoku)
		assert.True(t, ok)
		proxy.Close()
	}

	for _, hm := range []map[string]any{{"mode": "stream"}, {"path-root": "p"}, {"multiplex": "on"}, {"host": "https://example.com"}, {"tls": false}} {
		_, err = ParseProxy(map[string]any{
			"name": "v2", "type": "sudoku", "server": "127.0.0.1", "port": 443,
			"version": 2, "key": priv, "server-key": pub, "udp-mode": "force", "httpmask": hm,
		})
		assert.Error(t, err, "httpmask %v", hm)
	}

	_, err = ParseProxy(map[string]any{
		"name": "v3", "type": "sudoku", "server": "127.0.0.1", "port": 443, "key": "k", "version": 3,
	})
	assert.Error(t, err)
}

// unwrap returns the adapter inside the auto-closing wrapper of ParseProxy.
func unwrap(a C.ProxyAdapter) any {
	v := reflect.ValueOf(a)
	if v.Kind() == reflect.Pointer && v.Elem().Kind() == reflect.Struct && v.Elem().NumField() > 0 {
		if f := v.Elem().Field(0); f.Kind() == reflect.Interface && !f.IsNil() {
			return f.Elem().Interface()
		}
	}
	return a
}
