package sudoku

import (
	"context"
	"errors"
	"net"

	"github.com/metacubex/mihomo/adapter/inbound"
	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/pool"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/inner"
	"github.com/metacubex/mihomo/listener/sing"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/transport/tsudoku"
	"github.com/metacubex/mihomo/transport/tsudoku/httpht"
	"github.com/metacubex/mihomo/transport/tsudoku/session"

	"github.com/metacubex/http"
)

// TListener serves sudoku version 2, tsudoku: sessions on TCP, httpht on
// the same port if enabled, and native UDP on the same port unless off.
type TListener struct {
	listener net.Listener
	packet   net.PacketConn
	httpht   *httpht.Server
	server   *tsudoku.Server
	addr     string
}

// RawAddress implements C.Listener
func (l *TListener) RawAddress() string {
	return l.addr
}

// Address implements C.Listener
func (l *TListener) Address() string {
	if l.listener == nil {
		return ""
	}
	return l.listener.Addr().String()
}

// Close implements C.Listener
func (l *TListener) Close() error {
	var errs []error
	if l.listener != nil {
		errs = append(errs, l.listener.Close())
	}
	if l.packet != nil {
		errs = append(errs, l.packet.Close())
	}
	if l.httpht != nil {
		errs = append(errs, l.httpht.Close())
	}
	errs = append(errs, l.server.Close())
	return errors.Join(errs...)
}

func NewTSudoku(config LC.SudokuServer, lc C.InboundListenConfig, tunnel C.Tunnel, additions ...inbound.Addition) (*TListener, error) {
	if len(additions) == 0 {
		additions = []inbound.Addition{
			inbound.WithInName("DEFAULT-SUDOKU"),
			inbound.WithSpecialRules(""),
		}
	}
	if config.PaddingRate < 0 || config.PaddingRate > 1 {
		return nil, errors.New("sudoku: padding-rate is outside [0, 1]")
	}
	switch config.UDPMode {
	case "", "on", "off":
	default:
		return nil, errors.New(`sudoku: udp-mode of a server is "on" or "off"`)
	}

	h, err := sing.NewListenerHandler(sing.ListenerConfig{
		Tunnel:    tunnel,
		Type:      C.SUDOKU,
		Additions: additions,
		MuxOption: config.MuxOption,
	})
	if err != nil {
		return nil, err
	}

	users := make([]tsudoku.User, len(config.Users))
	for i, u := range config.Users {
		users[i] = tsudoku.User{Credential: u.Key, Name: u.Alias}
	}
	srv, err := tsudoku.NewServer(config.Key, users, config.PaddingRate)
	if err != nil {
		return nil, err
	}
	withUser := func(user string) []inbound.Addition {
		return append(append(make([]inbound.Addition, 0, len(additions)+1), additions...), inbound.WithInUser(user))
	}
	srv.HandleTCP = func(conn net.Conn, addr socks5.Addr, user string) {
		h.HandleSocket(addr, conn, withUser(user)...)
	}
	srv.HandleUDP = func(d tsudoku.Datagrams, user string) {
		handleDatagrams(d, tunnel, withUser(user)...)
	}
	var web http.Handler
	if config.Fallback != "" {
		addr, err := tsudoku.FallbackAddress(config.Fallback)
		if err != nil {
			return nil, err
		}
		srv.Fallback = func() (net.Conn, error) { return inner.HandleTcp(tunnel, addr, "") }
		if config.HTTPHT {
			if web, err = tsudoku.FallbackHandler(config.Fallback, srv.Fallback); err != nil {
				return nil, err
			}
		}
	}

	l, err := lc.Listen(context.Background(), "tcp", config.Listen)
	if err != nil {
		return nil, err
	}
	sl := &TListener{listener: l, server: srv, addr: config.Listen}
	if config.HTTPHT {
		pub, err := session.PublicKey(config.Key)
		if err != nil {
			_ = l.Close()
			return nil, err
		}
		sl.httpht = httpht.NewServer(pub, web)
		srv.ServeWeb(sl.httpht)
		go srv.Serve(sl.httpht)
	}
	if config.UDPMode != "off" { // on the same port
		pc, err := lc.ListenPacket(context.Background(), "udp", l.Addr().String())
		if err != nil {
			_ = sl.Close()
			return nil, err
		}
		sl.packet = pc
		go func() {
			if err := srv.ServeUDP(pc); err != nil && !errors.Is(err, net.ErrClosed) {
				log.Debugln("[Sudoku] native udp at %s ends: %v", pc.LocalAddr(), err)
			}
		}()
	}
	go srv.Serve(l)
	return sl, nil
}

// handleDatagrams hands the datagrams of an association to the tunnel
// until it fails.
func handleDatagrams(d tsudoku.Datagrams, tunnel C.Tunnel, additions ...inbound.Addition) {
	defer d.Close()
	var rAddr net.Addr = &net.UDPAddr{}
	if r, ok := d.(interface{ RemoteAddr() net.Addr }); ok {
		rAddr = r.RemoteAddr()
	}
	rAddr = N.NewCustomAddr(C.SUDOKU.String(), utils.NewUUIDV4().String(), rAddr) // a SNAT key per association
	for {
		msg, err := d.ReadDatagram()
		if err != nil {
			return
		}
		target := socks5.SplitAddr(msg)
		if target == nil {
			continue
		}
		payload := pool.Get(len(msg) - len(target)) // msg is reused by the next read
		copy(payload, msg[len(target):])
		tunnel.HandleUDPPacket(inbound.NewPacket(target, &tPacket{payload: payload, d: d, rAddr: rAddr}, C.SUDOKU, additions...))
	}
}

type tPacket struct {
	payload []byte
	d       tsudoku.Datagrams
	rAddr   net.Addr
}

func (p *tPacket) Data() []byte {
	return p.payload
}

func (p *tPacket) WriteBack(b []byte, addr net.Addr) (int, error) {
	return tsudoku.NewPacketConn(p.d).WriteTo(b, addr)
}

func (p *tPacket) Drop() {
	_ = pool.Put(p.payload)
	p.payload = nil
}

func (p *tPacket) LocalAddr() net.Addr {
	return p.rAddr
}
