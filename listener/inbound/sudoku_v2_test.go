package inbound_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/transport/sudoku/tsudoku/session"

	"github.com/stretchr/testify/assert"
)

var (
	sudokuV2ServerKey, sudokuV2ServerPub = session.GenerateKey()
	sudokuV2UserKey, _                   = session.GenerateKey()
	sudokuV2Credential, _                = session.Credential(sudokuV2UserKey)
)

func sudokuV2Options() (inbound.SudokuOption, outbound.SudokuOption) {
	return inbound.SudokuOption{
			Key:   sudokuV2ServerKey,
			Users: []inbound.SudokuUser{{Key: sudokuV2Credential, Alias: "test"}},
		}, outbound.SudokuOption{
			Key:       sudokuV2UserKey,
			ServerKey: sudokuV2ServerPub,
		}
}

// testInboundSudokuV2 runs the TCP tests through a version 2 inbound, and
// a UDP echo: the test tunnel reflects every datagram back to its source.
func testInboundSudokuV2(t *testing.T, inboundOptions inbound.SudokuOption, outboundOptions outbound.SudokuOption) {
	t.Parallel()

	inboundOptions.BaseOption = inbound.BaseOption{
		NameStr: "sudoku_v2_inbound",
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

	if !listenV2(t, in, tunnel) {
		return
	}
	defer in.Close()

	addrPort, err := netip.ParseAddrPort(in.Address())
	if !assert.NoError(t, err) {
		return
	}

	outboundOptions.Name = "sudoku_v2_outbound"
	outboundOptions.Server = addrPort.Addr().String()
	outboundOptions.Port = int(addrPort.Port())
	outboundOptions.DialerForAPI = tunnel.NewDialer()
	outboundOptions.TunnelForAPI = tunnel

	out, err := outbound.NewSudoku(outboundOptions)
	if !assert.NoError(t, err) {
		return
	}
	defer out.Close()

	tunnel.DoTest(t, out)
	testSudokuV2UDP(t, out)

	testSingMux(t, tunnel, out)
}

// listenV2 listens, retrying while the port just taken for TCP is still
// held by another test's UDP socket: an inbound serves both on one number.
func listenV2(t *testing.T, in *inbound.Sudoku, tunnel C.Tunnel) bool {
	t.Helper()
	var err error
	for i := 0; i < 10; i++ {
		if err = in.Listen(tunnel); err == nil {
			return true
		}
		if !strings.Contains(err.Error(), "address already in use") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return assert.NoError(t, err)
}

func testSudokuV2UDP(t *testing.T, out C.ProxyAdapter) {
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

func TestInboundSudokuV2_Basic(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

func TestInboundSudokuV2_Padding(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	inboundOptions.PaddingRate = 0.2
	outboundOptions.PaddingRate = 0.3
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

func TestInboundSudokuV2_UDPOff(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	inboundOptions.UDPMode = "off"
	outboundOptions.UDPMode = "off"
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

func TestInboundSudokuV2_UDPForce(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	outboundOptions.UDPMode = "force"
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

// TestInboundSudokuV2_ServerUDPForce runs a server that serves native UDP
// alone: its fallback is unused, and httpmask, over TCP, is refused.
func TestInboundSudokuV2_ServerUDPForce(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	inboundOptions.UDPMode = "force"
	inboundOptions.Fallback = "127.0.0.1:80"
	outboundOptions.UDPMode = "force"
	testInboundSudokuV2(t, inboundOptions, outboundOptions)

	inboundOptions, _ = sudokuV2Options()
	inboundOptions.UDPMode = "force"
	inboundOptions.HTTPMaskOptions = &inbound.SudokuHTTPMaskOptions{}
	inboundOptions.BaseOption = inbound.BaseOption{NameStr: "sudoku_v2_inbound", Listen: "127.0.0.1", Port: "0"}
	in, err := inbound.NewSudoku(&inboundOptions)
	if !assert.NoError(t, err) {
		return
	}
	tunnel := NewHttpTestTunnel()
	defer tunnel.Close()
	if !assert.Error(t, in.Listen(tunnel)) {
		in.Close()
	}
}

// TestInboundSudokuV2_EntropyTable runs the session in the low-entropy
// layout; the server takes either layout without configuration.
func TestInboundSudokuV2_EntropyTable(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	outboundOptions.TableType = "prefer_entropy"
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

// TestInboundSudokuV2_HTTPMask also checks that host only names the server.
func TestInboundSudokuV2_HTTPMask(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	inboundOptions.HTTPMaskOptions = &inbound.SudokuHTTPMaskOptions{}
	outboundOptions.HTTPMaskOptions = &outbound.SudokuHTTPMaskOptions{Host: "example.com"}
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

func TestInboundSudokuV2_Fallback(t *testing.T) {
	inboundOptions, outboundOptions := sudokuV2Options()
	inboundOptions.Fallback = "127.0.0.1:80"
	inboundOptions.HTTPMaskOptions = &inbound.SudokuHTTPMaskOptions{}
	testInboundSudokuV2(t, inboundOptions, outboundOptions)
}

// TestInboundSudokuV2_WrongKey checks that a client with an unknown key
// gets nowhere.
func TestInboundSudokuV2_WrongKey(t *testing.T) {
	t.Parallel()
	inboundOptions, outboundOptions := sudokuV2Options()
	outboundOptions.Key, _ = session.GenerateKey()
	inboundOptions.BaseOption = inbound.BaseOption{NameStr: "sudoku_v2_inbound", Listen: "127.0.0.1", Port: "0"}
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
	outboundOptions.Name = "sudoku_v2_outbound"
	outboundOptions.Server = addrPort.Addr().String()
	outboundOptions.Port = int(addrPort.Port())
	outboundOptions.UDPMode = "off"
	outboundOptions.DialerForAPI = tunnel.NewDialer()
	out, err := outbound.NewSudoku(outboundOptions)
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
