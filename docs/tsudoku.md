# Sudoku v2 (tsudoku)

mihomo 内置 [tsudoku](https://github.com/SUDOKU-ASCII/tsudoku) 协议，即 sudoku 第二版。它和 sudoku v1 共用 `type: sudoku`，与 snell 一样用 `version` 字段区分：

| `version` | 协议 |
|---|---|
| 不填 / `1` | sudoku v1（原有实现，配置不变） |
| `2` | tsudoku |

实现与上游 tsudoku 线上兼容，可以和上游的 tsudoku 客户端或服务端互通。代码位于 `transport/tsudoku`，其中 `sudoku`、`session`、`mux`、`httpht` 四个子包从上游同步，改动只为兼容 Go 1.20 和 mihomo 的依赖。

## 密钥

tsudoku 使用 X25519 密钥，编码为 base64url：

```sh
mihomo generate tsudoku-keypair   # 服务端：PrivateKey 填入站 key，PublicKey 填出站 server-key
mihomo generate tsudoku-user      # 每个用户：PrivateKey 填出站 key，Credential 填入站 users[].key
```

与上游 `tsudoku keygen` 的输出通用。

## 出站（客户端）

```yaml
proxies:
  - name: sudoku-v2
    type: sudoku
    version: 2
    server: example.com
    port: 443
    key: "<用户私钥>"
    server-key: "<服务端公钥>"
    # padding-rate: 0       # 填充率，0-1
    # udp-mode: "on"        # on / off / force
    # conns: 2              # 会话池大小
    # httpht:
    #   enable: true
    #   host: "https://cdn.example.com/prefix"
    #   skip-cert-verify: false
    #   fingerprint: ""
```

| 字段 | 说明 |
|---|---|
| `key` | 用户私钥。v2 中 `key` 不再是共享密钥。 |
| `server-key` | 服务端公钥。 |
| `padding-rate` | 填充率，取值 0-1，默认 0。两端可以不同，各自控制自己发出的流量。 |
| `udp-mode` | `on`（默认）：TCP 走 TCP 会话，UDP 走原生 UDP（QUIC 跑在 sudoku 数据报之上）。`off`：UDP 也在 TCP 会话里传。`force`：TCP 和 UDP 都走原生 UDP。 |
| `conns` | 会话池大小，默认 2。连接分散在这些会话上，每个会话首次需要时才建立。 |
| `httpht` | 把会话装进 HTTP 请求：上行是一组 POST，下行是一条流式响应，可以经过 CDN。开启后 UDP 也走会话。`host` 是 URL 前缀，默认 `http://server:port`。`https` 前缀会走 TLS（SNI 和 Host 取自 URL），此时可用 `skip-cert-verify` 和 `fingerprint`。若同时设了 `udp-mode: force`，会改用 HTTP/3，前缀必须是 `https`。 |

`dialer-proxy`、`interface-name`、`routing-mark`、`ip-version`、`tfo`、`mptcp` 等通用字段都可用：TCP 会话和原生 UDP 都通过 mihomo 的 dialer 建立。

## 入站（服务端）

```yaml
listeners:
  - name: sudoku-v2-in
    type: sudoku
    version: 2
    port: 443
    listen: 0.0.0.0
    key: "<服务端私钥>"
    users:
      - key: "<用户凭据>"
        alias: alice
    # padding-rate: 0
    # udp-mode: "on"        # on / off
    # httpht:
    #   enable: true
    # fallback: "127.0.0.1:80"
```

| 字段 | 说明 |
|---|---|
| `key` | 服务端私钥。 |
| `users` | 用户列表，至少一个。`key` 为用户凭据。`alias` 可选，用作入站用户名，可在 `IN-USER` 规则中匹配；默认取 UID 的十六进制。 |
| `padding-rate` | 服务端发出流量的填充率，0-1。 |
| `udp-mode` | `on`（默认）：在同一端口监听原生 UDP。`off`：不监听。 |
| `httpht` | `enable: true` 时，同一端口也接受 httpht 请求（例如经 CDN 回源）。 |
| `fallback` | 握手失败的连接会连同已收到的字节，原样转发到这里，因此探测者只会看到回落服务。取值为 `host:port` 或 `http(s)` URL。开启 httpht 时，不属于 httpht 的 HTTP 请求会被反向代理到这里。不填则直接关闭连接。 |
| `mux-option` | 与 v1 相同，为 mihomo 私有的 sing-mux 扩展。 |

暂未实现上游服务端的以下功能：反向代理（expose）、SOCKS5 出站、用户限速与流量配额、API。如需要，可交给 mihomo 自身的规则和出站去处理。

## 与上游的同步

`transport/tsudoku/{sudoku,session,mux,httpht}` 跟随上游 tsudoku 更新，由 `.github/workflows/sync.yml` 自动同步（见 [docs/fork.md](fork.md)）。同步时做的兼容改动有：

- `crypto/hkdf`、`crypto/sha3` 换成 `golang.org/x/crypto`；
- `math/rand/v2` 换成 `github.com/metacubex/randv2`；
- `net/http`、`crypto/tls`、`sagernet/quic-go` 换成 `metacubex/http`、`metacubex/tls`、`metacubex/quic-go`；
- `min`/`max` 内建函数、`for range N`、`slices.Grow` 用 `compat.go` 里的等价实现替代。

协议常量由 `sudoku.TestCanonical` 锁定。同步后只要这个测试通过，线上格式就仍与上游一致。
