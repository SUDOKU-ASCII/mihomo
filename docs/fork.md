# 本 fork 的分支与自动化

本仓库是 [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) 的 fork，在上游之上增加了 sudoku v2（[tsudoku](https://github.com/SUDOKU-ASCII/tsudoku)），协议与配置见 [sudoku-v2.md](sudoku-v2.md)。

除了修 bug，其余工作（同步上游、测试、发版）都由 `.github/workflows/fork.yml` 自动完成。

## 分支

| 分支 | 用途 |
|---|---|
| `Alpha`（默认分支） | 开发分支，即上游 Alpha 加上本 fork 的改动。工作流每天把上游 mihomo Alpha 和 tsudoku 的最新发版合并进来，所以随时可以从这里向上游提 PR。修 bug 也提交到这里。 |
| `Meta` | 稳定分支，等于上游 mihomo 最新 release 加上本 fork 的改动（其中 tsudoku 为其最新发版），由工作流在发版时生成，不要手动提交。 |

## 工作流 `fork.yml`

工作流每天运行一次（UTC 03:23），也可以在 Actions 页面手动触发。手动触发时勾选 *force*，会把当前版本重新发布一次。

**alpha 任务**

1. 把上游 `MetaCubeX/mihomo` 的 Alpha 合并进 `Alpha`，然后运行 sudoku 测试（`.github/scripts/test-sudoku.sh quick`）。
2. 运行 `.github/scripts/sync-tsudoku.sh latest-tag`，把 tsudoku 最新发版（版本号最高的 tag，含 rc；正式版高于同号 rc）三方合并进 `transport/sudoku/tsudoku/{sudoku,session,mux,httpht}`。合并基准是 `transport/sudoku/tsudoku/UPSTREAM` 里记录的上游 commit，同一文件里还记录了对应的 tag。
3. 推送 `Alpha`。下列情况不会推送对应的改动，而是开一个 issue（已有同名 issue 时追加评论），附上冲突文件或测试日志：
   - 与上游 mihomo 合并冲突；
   - 与上游 tsudoku 合并冲突；
   - tsudoku 更新后 sudoku 测试失败。

   上游 mihomo 合并后如果 sudoku 测试失败，合并照样推送，同时开 issue 提醒修复。

**release 任务**

1. 读取上游 mihomo 最新 release `vX.Y.Z`，以及 `Alpha` 上 `transport/sudoku/tsudoku/UPSTREAM` 记录的 tsudoku 版本 `vA.B.C`，发版 tag 为 `vX.Y.Z-tsudoku-A.B.C`（如 `v1.19.34-tsudoku-2.0.0-rc04`）。如果本仓库已有这个 tag，就结束。所以 mihomo 或 tsudoku 任一方发了新版，都会自动发版。
2. 从上游 tag `vX.Y.Z` 出发，套用本 fork 的改动。改动的范围是 `Alpha` 相对于它最后一次合并的上游 commit 的 diff，用 `git apply --3way` 应用。结果作为一个合并提交（父提交为 `Meta` 和上游 tag）写入 `Meta`。
3. 运行全部测试（`test-sudoku.sh full`）。只有 sudoku 相关的失败会阻止发版：
   - 包路径或测试名含 sudoku 的测试失败；
   - 含 sudoku 测试的包整体失败，例如编译失败或 panic；
   - sudoku 代码无法用 go.mod 中的 Go 版本（1.20）编译。

   其他失败属于上游问题，只在摘要中列出。sudoku 失败时，测试日志摘要会写进 issue。
4. 推送 `Meta` 和 tag `vX.Y.Z-tsudoku-A.B.C`，构建以下平台并发布 release，附 SHA256SUMS 和测试摘要：

   linux amd64 / arm64 / armv7，darwin amd64 / arm64，windows amd64 / arm64，freebsd amd64，openbsd amd64，android arm64

上游自带的工作流（Build、Test、Trigger CMFA Update）在本仓库中会被自动禁用。

## 设置

- 在仓库的 *Settings → Secrets and variables → Actions* 中添加 secret `SYNC_TOKEN`：一个仅限本仓库的 fine-grained personal access token，需要以下权限的读写：Contents、Workflows、Issues、Actions。它还需要私有仓库 SUDOKU-ASCII/tsudoku 的 Contents 读权限，用于同步 sudoku v2。上游修改它自己的工作流文件时，推送这些改动必须用带 Workflows 权限的 token，`GITHUB_TOKEN` 做不到。没有这个 secret 时，工作流在第一步就报错停止。
- 在 *Actions* 页面启用工作流。fork 仓库默认不运行定时工作流。

## 修 bug

1. 在 `Alpha` 上修复并推送。
2. 关闭对应的 issue。
3. 下一次运行时，alpha 任务会验证修复。下一个上游 release 发布时，修复会随 release 任务进入 `Meta`。如果想立即重新发版，手动触发工作流并勾选 *force*。

## 向上游提 PR

`Alpha` 上有两类改动：一类是 tsudoku 功能本身，另一类是本 fork 自用的文件，即 `.github/workflows/fork.yml`、`.github/scripts/`、`docs/fork.md` 和 `docs/sudoku-v2.md`（sudoku 的配置文档在上游仓库里写进 `docs/config.yaml`，不提 PR 之外的文件）。向上游提 PR 时应去掉后一类。
