package adapter

import (
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/tsudoku/session"

	"github.com/stretchr/testify/assert"
)

func TestParseSudokuVersion(t *testing.T) {
	_, pub := session.GenerateKey()
	priv, _ := session.GenerateKey()
	proxy, err := ParseProxy(map[string]any{
		"name": "v2", "type": "sudoku", "server": "127.0.0.1", "port": 443,
		"version": 2, "key": priv, "server-key": pub, "padding-rate": 0.1, "udp-mode": "force",
		"httpht": map[string]any{"enable": false},
	})
	if assert.NoError(t, err) {
		_, ok := unwrap(proxy.Adapter()).(*outbound.TSudoku)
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
