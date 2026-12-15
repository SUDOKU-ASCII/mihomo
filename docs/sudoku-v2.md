# Sudoku v2

mihomo 内置 sudoku 第二版，即 [tsudoku](https://github.com/SUDOKU-ASCII/tsudoku) 协议，与 sudoku v1 线上兼容地共存。两版共用 `type: sudoku`，**没有 `version` 字段**，靠各自独有的字段区分：

| 版本 | 出站（`proxies`） | 入站（`listeners`） |
|---|---|---|
| v1 | 不写 `server-key` | 不写 `users` |
| v2 | 写了 `server-key` | 写了 `users` |

也就是说，看到 `server-key` 或 `users`，这一项就是 v2。只有 v2 认的字段（`udp-mode`、`conns`）写在 v1 上会直接报错，不会悄悄忽略；`padding-rate` 两版通用。

三个同名字段在两版里语义不同，写配置时注意：

| 字段 | v1 | v2 |
|---|---|---|
| `key` | 双方共享的密钥 | 出站填用户私钥，入站填服务端私钥 |
| `table-type` | 可选 `prefer_ascii`、`prefer_entropy`，还可分方向 | 只能 `prefer_ascii`（默认）或 `prefer_entropy`，整条会话统一 |
| `httpmask` | 默认开启，字段齐全 | 默认关闭，只有少数几个字段，见 [httpmask](#httpmask) |

## 密钥

v2 使用 X25519 密钥，编码为 base64url，与上游 tsudoku 通用：

```sh
mihomo generate sudoku-v2-keypair   # 服务端：PrivateKey 填入站 key，PublicKey 填出站 server-key
mihomo generate sudoku-v2-user      # 每个用户：PrivateKey 填出站 key，Credential 填入站 users[].key
```

## 出站（客户端）

```yaml
proxies:
  - name: sudoku-v2
    type: sudoku
    server: example.com
    port: 443
    key: "<用户私钥>"
    server-key: "<服务端公钥>"   # 写了它就是 v2
    # padding-rate: 0            # 填充率，0-1
    # udp-mode: "on"             # on / off / force
    # conns: 2                   # 会话池大小
    # table-type: prefer_ascii   # prefer_ascii（默认）或 prefer_entropy
    # httpmask:
    #   tls: true
    #   host: "cdn.example.com"
```

| 字段 | 说明 |
|---|---|
| `key` | 用户私钥。 |
| `server-key` | 服务端公钥；写了这一项即为 v2。 |
| `padding-rate` | 填充率，取值 0-1，默认 0，v1 与 v2 通用。每次写入在 0 到该值之间随机取一个填充概率，两端可以不同，各自控制自己发出的流量。 |
| `udp-mode` | `on`（默认）：TCP 走 TCP 会话，UDP 走原生 UDP（QUIC 跑在 sudoku 数据报之上）。`off`：UDP 也在 TCP 会话里传。`force`：TCP 和 UDP 都走原生 UDP。 |
| `conns` | 会话池大小，默认 2。连接分散在这些会话上，每个会话首次需要时才建立。 |
| `table-type` | `prefer_ascii`（默认）为普通布局；`prefer_entropy` 让整个会话（含握手）改用低熵布局，每个字节平均约 3 位为 1，数据面开销仍为 1.25x。服务端无需配置，两种布局都接受。分方向的值属于 v1，这里会报错。 |
| `httpmask` | 用 HTTP(S) 承载会话，可以经过 CDN。见下文 [httpmask](#httpmask)。 |

`dialer-proxy`、`interface-name`、`routing-mark`、`ip-version`、`tfo`、`mptcp` 等通用字段都可用：TCP 会话和原生 UDP 都通过 mihomo 的 dialer 建立。

## 入站（服务端）

```yaml
listeners:
  - name: sudoku-v2-in
    type: sudoku
    port: 443
    listen: 0.0.0.0
    key: "<服务端私钥>"
    users:                    # 写了它就是 v2，至少一个
      - key: "<用户凭据>"
        alias: alice
    # padding-rate: 0
    # udp-mode: "on"          # on / off / force
    # httpmask: {}
    # fallback: "127.0.0.1:80"
```

| 字段 | 说明 |
|---|---|
| `key` | 服务端私钥。 |
| `users` | 用户列表，写了这一项即为 v2，至少一个。`key` 为用户凭据。`alias` 可选，用作入站用户名，可在 `IN-USER` 规则中匹配；默认取 UID 的十六进制。 |
| `padding-rate` | 服务端发出流量的填充率，0-1，默认 0，v1 与 v2 通用。 |
| `udp-mode` | `on`（默认）：在同一端口监听原生 UDP。`off`：不监听。`force`：只监听原生 UDP，不开 TCP，仅供 `udp-mode: force` 的客户端；不能开启 `httpmask`，`fallback` 不起作用（填了只告警），对无效数据报不作回应。 |
| `httpmask` | 写出这一项，同一端口就也接受经 HTTP(S) 承载的会话（例如 CDN 回源）。 |
| `fallback` | 握手失败的连接会连同已收到的字节，原样转发到这里，因此探测者只会看到回落服务。取值为 `host:port` 或 `http(s)` URL。开启 httpmask 时，不属于会话的 HTTP 请求会被反向代理到这里。不填则直接关闭连接。 |
| `mux-option` | 与 v1 相同，为 mihomo 私有的 sing-mux 扩展。 |

暂未实现上游服务端的以下功能：反向代理（expose）、SOCKS5 出站、用户限速与流量配额、API。如需要，可交给 mihomo 自身的规则和出站去处理。

## httpmask

v2 沿用 v1 的 `httpmask`，但有三点不同：

- **默认关闭。** 写出 `httpmask` 才开启（v1 默认开启）。
- **开启后 UDP 也走这条会话**，不再走原生 UDP。
- **只有 `disable`、`tls`、`host`**（入站只有 `disable`），其他字段填写会报错。

| 字段 | 说明 |
|---|---|
| `disable` | `true` 时关闭。 |
| `tls` | 使用 HTTPS。 |
| `host` | 覆盖 Host 和 SNI，如 `cdn.example.com`。实际仍连 `server:port`。 |

`udp-mode` 与 `httpmask` 是两件事，互不要求。`udp-mode: force` 让 TCP 和 UDP 都走原生 UDP/QUIC（QUIC 跑在 sudoku 数据报之上），不开启 `httpmask` 就是这样工作。如果同时开启了 `httpmask`，会话改走 HTTP/3，此时必须设 `tls: true`。

## 代码与上游同步

代码位于 `transport/sudoku/tsudoku`，v1 仍在 `transport/sudoku`，两版共用 `transport/sudoku/internal/grid` 里的 288 个数独盘面。

`transport/sudoku/tsudoku/{sudoku,session,mux,httpht}` 跟随上游 tsudoku 更新，由 `.github/scripts/sync-tsudoku.sh` 自动同步（见 [docs/fork.md](fork.md)）。同步时做的兼容改动有：

- `crypto/hkdf`、`crypto/sha3` 换成 `golang.org/x/crypto`；
- `math/rand/v2` 换成 `github.com/metacubex/randv2`；
- `net/http`、`crypto/tls`、`sagernet/quic-go` 换成 `metacubex/http`、`metacubex/tls`、`metacubex/quic-go`；
- `slices` 换成 `golang.org/x/exp/slices`，`for range N` 改写为 Go 1.20 的循环；
- `min`/`max` 内建函数用各包 `compat.go` 里的等价实现替代；
- `sudoku.Grids` 取自两版共用的 `internal/grid`。

协议常量由 `sudoku.TestCanonical` 锁定。同步后只要这个测试通过，线上格式就仍与上游一致。
