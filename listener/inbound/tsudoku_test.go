package inbound_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/transport/tsudoku/session"

	"github.com/stretchr/testify/assert"
)

var (
	tsudokuServerKey, tsudokuServerPub = session.GenerateKey()
	tsudokuUserKey, _                  = session.GenerateKey()
	tsudokuCredential, _               = session.Credential(tsudokuUserKey)
)

func tsudokuOptions() (inbound.SudokuOption, outbound.SudokuOption) {
	return inbound.SudokuOption{
			Key:     tsudokuServerKey,
			Version: 2,
			Users:   []inbound.SudokuUser{{Key: tsudokuCredential, Alias: "test"}},
		}, outbound.SudokuOption{
			Key:       tsudokuUserKey,
			Version:   2,
			ServerKey: tsudokuServerPub,
		}
}

// testInboundTSudoku runs the TCP tests through a version 2 inbound, and
// a UDP echo: the test tunnel reflects every datagram back to its source.
func testInboundTSudoku(t *testing.T, inboundOptions inbound.SudokuOption, outboundOptions outbound.SudokuOption) {
	t.Parallel()

	inboundOptions.BaseOption = inbound.BaseOption{
		NameStr: "tsudoku_inbound",
		Listen:  "127.0.0.1",
		Port:    "0",
	}
	in, err := inbound.NewSudoku(&inboundOptions)
	if !assert.NoError(t, err) {
		return
	}

	tunnel := NewHttpTestTunnel()
	defer tunnel.Close()
	tunnel.HandleUDPPacketFn = func(packet C.UDPPacket, metadata *C.Metadata) {
		defer packet.Drop()
		if !assert.Equal(t, C.SUDOKU, metadata.Type) {
			return
		}
		_, err := packet.WriteBack(packet.Data(), metadata.UDPAddr())
		assert.NoError(t, err)
	}

	err = in.Listen(tunnel)
	if !assert.NoError(t, err) {
		return
	}
	defer in.Close()

	addrPort, err := netip.ParseAddrPort(in.Address())
	if !assert.NoError(t, err) {
		return
	}

	outboundOptions.Name = "tsudoku_outbound"
	outboundOptions.Server = addrPort.Addr().String()
	outboundOptions.Port = int(addrPort.Port())
	outboundOptions.DialerForAPI = tunnel.NewDialer()
	outboundOptions.TunnelForAPI = tunnel

	out, err := outbound.NewTSudoku(outboundOptions)
	if !assert.NoError(t, err) {
		return
	}
	defer out.Close()

	tunnel.DoTest(t, out)
	testTSudokuUDP(t, out)

	testSingMux(t, tunnel, out)
}

func testTSudokuUDP(t *testing.T, out C.ProxyAdapter) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	target := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 53}
	pc, err := out.ListenPacketContext(ctx, &C.Metadata{
		NetWork: C.UDP,
		DstIP:   netip.MustParseAddr("127.0.0.1"),
		DstPort: 53,
	})
	if !assert.NoError(t, err) {
		return
	}
	defer pc.Close()

	for round := 0; round < 5; round++ {
		message := make([]byte, 1200)
		_, err = rand.Read(message)
		if !assert.NoError(t, err) {
			return
		}
		_, err = pc.WriteTo(message, target)
		if !assert.NoError(t, err) {
			return
		}

		received := make([]byte, 2048)
		if !assert.NoError(t, pc.SetReadDeadline(time.Now().Add(10*time.Second))) {
			return
		}
		n, from, err := pc.ReadFrom(received)
		if !assert.NoError(t, err, "round %d", round) {
			return
		}
		assert.Equal(t, target.String(), from.String())
		assert.True(t, bytes.Equal(message, received[:n]), "round %d payload mismatch", round)
	}
}

func TestInboundTSudoku_Basic(t *testing.T) {
	inboundOptions, outboundOptions := tsudokuOptions()
	testInboundTSudoku(t, inboundOptions, outboundOptions)
}

func TestInboundTSudoku_Padding(t *testing.T) {
	inboundOptions, outboundOptions := tsudokuOptions()
	inboundOptions.PaddingRate = 0.2
	outboundOptions.PaddingRate = 0.3
	testInboundTSudoku(t, inboundOptions, outboundOptions)
}

func TestInboundTSudoku_UDPOff(t *testing.T) {
	inboundOptions, outboundOptions := tsudokuOptions()
	inboundOptions.UDPMode = "off"
	outboundOptions.UDPMode = "off"
	testInboundTSudoku(t, inboundOptions, outboundOptions)
}

func TestInboundTSudoku_UDPForce(t *testing.T) {
	inboundOptions, outboundOptions := tsudokuOptions()
	outboundOptions.UDPMode = "force"
	testInboundTSudoku(t, inboundOptions, outboundOptions)
}

func TestInboundTSudoku_HTTPHT(t *testing.T) {
	inboundOptions, outboundOptions := tsudokuOptions()
	inboundOptions.HTTPHT = &inbound.SudokuHTTPHTOptions{Enable: true}
	outboundOptions.HTTPHT = &outbound.SudokuHTTPHTOptions{Enable: true}
	testInboundTSudoku(t, inboundOptions, outboundOptions)
}

func TestInboundTSudoku_Fallback(t *testing.T) {
	inboundOptions, outboundOptions := tsudokuOptions()
	inboundOptions.Fallback = "127.0.0.1:80"
	inboundOptions.HTTPHT = &inbound.SudokuHTTPHTOptions{Enable: true}
	testInboundTSudoku(t, inboundOptions, outboundOptions)
}

// TestInboundTSudoku_WrongKey checks that a client with an unknown key
// gets nowhere.
func TestInboundTSudoku_WrongKey(t *testing.T) {
	t.Parallel()
	inboundOptions, outboundOptions := tsudokuOptions()
	outboundOptions.Key, _ = session.GenerateKey()
	inboundOptions.BaseOption = inbound.BaseOption{NameStr: "tsudoku_inbound", Listen: "127.0.0.1", Port: "0"}
	in, err := inbound.NewSudoku(&inboundOptions)
	if !assert.NoError(t, err) {
		return
	}
	tunnel := NewHttpTestTunnel()
	defer tunnel.Close()
	if !assert.NoError(t, in.Listen(tunnel)) {
		return
	}
	defer in.Close()
	addrPort, _ := netip.ParseAddrPort(in.Address())
	outboundOptions.Name = "tsudoku_outbound"
	outboundOptions.Server = addrPort.Addr().String()
	outboundOptions.Port = int(addrPort.Port())
	outboundOptions.UDPMode = "off"
	outboundOptions.DialerForAPI = tunnel.NewDialer()
	out, err := outbound.NewTSudoku(outboundOptions)
	if !assert.NoError(t, err) {
		return
	}
	defer out.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := out.DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: 80})
	if !assert.NoError(t, err) { // the session does not wait for the server
		return
	}
	defer c.Close()
	c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err = c.Read(make([]byte, 1))
	assert.Error(t, err)
}
