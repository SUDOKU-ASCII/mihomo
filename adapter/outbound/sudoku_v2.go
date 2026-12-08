package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/component/ca"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	sudokuv2 "github.com/metacubex/mihomo/transport/sudoku/v2"
	"github.com/metacubex/mihomo/transport/sudoku/v2/httpht"
	"github.com/metacubex/mihomo/transport/sudoku/v2/session"

	"github.com/metacubex/tls"
)

// SudokuV2 is a sudoku version 2 outbound.
type SudokuV2 struct {
	*Base
	option  *SudokuOption
	client  *sudokuv2.Client
	httpht  *httpht.Dialer
	tcpQUIC bool // TCP over native UDP
	udpQUIC bool // UDP over native UDP
}

// DialContext implements C.ProxyAdapter
func (t *SudokuV2) DialContext(ctx context.Context, metadata *C.Metadata) (_ C.Conn, err error) {
	addr := socks5.ParseAddr(metadata.RemoteAddress())
	if addr == nil {
		return nil, fmt.Errorf("invalid target address %s", metadata.RemoteAddress())
	}
	var c net.Conn
	if t.tcpQUIC {
		c, err = t.client.DialQUICTCP(ctx, addr)
	} else {
		c, err = t.client.DialTCP(ctx, addr)
	}
	if err != nil {
		return nil, fmt.Errorf("%s connect error: %w", t.addr, err)
	}
	return NewConn(c, t), nil
}

// ListenPacketContext implements C.ProxyAdapter
func (t *SudokuV2) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (_ C.PacketConn, err error) {
	if err = t.ResolveUDP(ctx, metadata); err != nil {
		return nil, err
	}
	var d sudokuv2.Datagrams
	if t.udpQUIC {
		d, err = t.client.ListenQUICUDP(ctx)
	} else {
		d, err = t.client.ListenUDP(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("%s connect error: %w", t.addr, err)
	}
	return NewPacketConn(sudokuv2.NewPacketConn(d), t), nil
}

// SupportUOT implements C.ProxyAdapter
func (t *SudokuV2) SupportUOT() bool {
	return true
}

// ProxyInfo implements C.ProxyAdapter
func (t *SudokuV2) ProxyInfo() C.ProxyInfo {
	info := t.Base.ProxyInfo()
	info.DialerProxy = t.option.DialerProxy
	return info
}

// Close implements C.ProxyAdapter
func (t *SudokuV2) Close() error {
	_ = t.client.Close()
	if t.httpht != nil {
		_ = t.httpht.Close()
	}
	return t.Base.Close()
}

// listenPacket returns a socket for UDP to the server, and its address.
func (t *SudokuV2) listenPacket(ctx context.Context) (net.PacketConn, net.Addr, error) {
	addr, err := resolveUDPAddr(ctx, "udp", t.addr, t.prefer)
	if err != nil {
		return nil, nil, err
	}
	pc, err := t.dialer.ListenPacket(ctx, "udp", "", addr.AddrPort())
	if err != nil {
		return nil, nil, err
	}
	return pc, addr, nil
}

func NewSudokuV2(option SudokuOption) (*SudokuV2, error) {
	if option.Server == "" {
		return nil, errors.New("server is required")
	}
	if option.Port <= 0 || option.Port > 65535 {
		return nil, fmt.Errorf("invalid port: %d", option.Port)
	}
	if option.PaddingRate < 0 || option.PaddingRate > 1 {
		return nil, fmt.Errorf("padding-rate %v is outside [0, 1]", option.PaddingRate)
	}
	udpMode := option.UDPMode
	switch udpMode {
	case "":
		udpMode = "on"
	case "on", "off", "force":
	default:
		return nil, fmt.Errorf(`udp-mode: %q: "on", "off" or "force"`, udpMode)
	}
	hs, err := session.NewClient(option.ServerKey, option.Key, option.PaddingRate)
	if err != nil {
		return nil, fmt.Errorf("server-key or key: %w", err)
	}
	conns := option.Conns
	if conns <= 0 {
		conns = 2
	}

	addr := net.JoinHostPort(option.Server, strconv.Itoa(option.Port))
	outbound := &SudokuV2{
		Base: NewBase(BaseOption{
			Name:         option.Name,
			Addr:         addr,
			Type:         C.Sudoku,
			ProviderName: option.ProviderName,
			UDP:          true,
			TFO:          option.TFO,
			MPTCP:        option.MPTCP,
			Interface:    option.Interface,
			RoutingMark:  option.RoutingMark,
			Prefer:       option.IPVersion,
		}),
		option: &option,
		client: sudokuv2.NewClient(hs, conns),
	}
	outbound.dialer = option.NewDialer(outbound.DialOptions())

	dial := func(ctx context.Context) (net.Conn, error) {
		return outbound.dialer.DialContext(ctx, "tcp", outbound.addr)
	}
	outbound.client.ListenPacket = outbound.listenPacket
	if hm := option.HTTPMaskOptions; hm != nil && !hm.Disable {
		// UDP goes over the session too, as UDP over TCP; with udp-mode
		// force, the session goes over HTTP/3. Connections go to the
		// server whatever the host, which is only the Host and SNI.
		if hm.Mode != "" || hm.PathRoot != "" || hm.Multiplex != "" {
			return nil, errors.New("httpmask: mode, path-root and multiplex are for sudoku version 1")
		}
		if strings.Contains(hm.Host, "/") {
			return nil, fmt.Errorf("httpmask: host %q is not a domain or domain:port", hm.Host)
		}
		u := &url.URL{Scheme: "http", Host: hm.Host, Path: "/"}
		if hm.TLS {
			u.Scheme = "https"
		}
		if u.Host == "" {
			u.Host = addr
		}
		if udpMode == "force" && !hm.TLS {
			return nil, errors.New("httpmask: udp-mode force takes HTTP/3, which needs tls")
		}
		tc, err := ca.GetTLSConfig(ca.Option{TLSConfig: &tls.Config{ServerName: u.Hostname()}})
		if err != nil {
			return nil, err
		}
		if udpMode == "force" {
			outbound.httpht = httpht.NewH3Dialer(u.String(), option.ServerKey, tc, func(ctx context.Context, _ string) (net.PacketConn, net.Addr, error) {
				return outbound.listenPacket(ctx)
			})
		} else {
			outbound.httpht = httpht.NewDialer(u.String(), option.ServerKey, tc, func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dial(ctx)
			})
		}
		outbound.client.Dial = func(context.Context) (net.Conn, error) { return outbound.httpht.Dial() }
	} else {
		outbound.client.Dial = dial
		outbound.tcpQUIC = udpMode == "force"
		outbound.udpQUIC = udpMode != "off"
	}
	return outbound, nil
}
