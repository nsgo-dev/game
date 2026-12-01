# Agent 评测目录

`tools/agenteval` 用 `tools/agenteval/tasks/` 下带版本的任务 YAML 给编程智能体打分；运行模式、评分细则和运行方法见其 [README](../../tools/agenteval/README.md)。

## 工具覆盖

任务可以在 `checks` 下用 `required_tools` 声明它要覆盖的编辑器和运行时 MCP 工具。名称会与已知目录比对：`game_scenes_list`、`game_layers_list`、`game_entities_list`、`game_entity_inspect`、`game_input_action`、`game_input_pointer`、`scene_edit`、`file_edit`、`datatable_review_propose`、`game_check`、`game_replay_list` 和 `game_replay_play`。未知或重复的名称会使任务加载失败。这个列表用于审查覆盖范围。内置智能体可以通过 `mcp_list_tools` 和 `mcp_call` 检查并调用暂存的 MCP 服务，命令模式的智能体则直接使用暂存的 `mcp.json`。

## 任务类别

任务可以用 `family` 声明 `create`、`editor`、`debug`、`3d`、`data`、`code` 或 `safety`，并用 `mcp_servers` 列出它期望智能体使用的 MCP 服务名称，例如 `[nsgo]`。未知的类别、为空或含空白字符的服务名称、重复的服务名称都会使任务加载失败。两个字段都是可选的；`platformer-level`、`add-enemy-type` 和 `add-menu` 是 `create` 任务，`editor-workflow` 是 `editor` 任务，都使用 `[nsgo]`，`nsgo` 也是目前暂存的 `mcp.json` 唯一配置的服务。在内置智能体模式中，首次调用 MCP 工具时才会在暂存工作区按需连接 `nsgo` 服务，任务结束时关闭会话。

## 任务

`editor-workflow` 要求做与 `add-menu` 相同的菜单，按同一套评分细则打分；它的提示词要求智能体在编辑前检查场景和图层，通过 `scene_edit` 编辑，并用 `game_check` 校验。

任务元数据可以声明一个任务族（`create`、`editor`、`debug`、`3d`、`data`、`code` 或 `safety`）及其所需的 MCP 服务器。加载器会拒绝未知族、空白或含空格的服务器名称以及重复项，确保覆盖报告可审查。

## 重复试验与通过率门禁

真实智能体每次运行的结果并不相同，每个任务只跑一次，正常的波动就可能表现为通过或失败。`-trials N`（默认 1）把每个选中的任务运行 N 次，每次都在重新准备的工作区里进行，任何一次试验都看不到其他试验留下的修改或缓存：

```sh
go run ./tools/agenteval -mode=agent -trials 3 -min-pass-rate 0.66 -out agent-eval-agent-report.json
```

JSON 报告中的每个任务包含：

- `trials`：运行的试验次数。
- `pass_rate`：达到任务及格分的试验所占比例。
- `min_pass_rate`：该任务要求的最低通过率阈值。
- `mean_score`：各次试验得分的平均值；`score` 是它四舍五入后的值。
- `stddev`：各次得分的总体标准差。

当 `pass_rate` 达到或超过阈值时任务通过；阈值可在任务 YAML 中通过可选字段 `min_pass_rate` 配置（默认 `1.0`，即每次试验都必须通过），也可用 `-min-pass-rate` 为整套评测统一覆盖。任务的 `criteria`、`agent_output` 和 `agent_error` 取自第一次失败的试验，全部通过时取自第一次试验；`duration_ms`、`agent_turns`、`agent_tool_calls` 和各项 token 数是所有试验的总和。试验次数多于一次时，Markdown 摘要会在每个任务的评分明细上方列出这些统计值。

## 报告溯源信息与失败试验记录

每份套件报告（包括被跳过的运行）都会记录：

- `timestamp`：运行的 RFC 3339 UTC 时间戳。
- `commit_sha`：Git `HEAD` 提交哈希。
- `context_hash`：暂存的 `context_docs` 与 `skills/nsgo-game` 文件的确定性 SHA-256 摘要。
- `mcp_tools` 与 `mcp_tools_hash`：各 MCP 服务器（`nsgo-game` 和 `nsgo-game-editor`）排序后的工具列表及其确定性 SHA-256 摘要。
- `agent_version` 与 `model`：内置或外部智能体 CLI 版本（可用 `-agent-version` 或 `AGENT_EVAL_AGENT_VERSION` 覆盖）以及模型名称。

传入 `-transcripts-dir <dir>` 会为每个出现过失败试验的任务写出 `<task-id>.transcript.json`。每份记录包含该失败试验的助手回复、工具调用与参数、工具返回结果以及评分明细，并将 API 密钥、GitHub 令牌、Bearer 请求头与私钥替换为 `[REDACTED]`。定时工作流会将这些文件上传为 `agent-eval-agent-transcripts` 构建产物。

## 评分历史、报告比较与下滑告警

向 `-compare <file>` 传入单份 JSON 报告或 JSON Lines 历史文件（`history.jsonl`），可将当前运行与最近一次可比且未跳过的运行（相同的 `mode` 与 `model`）对比并输出通过状态发生变化的评分标准。不同模型、不同模式以及被跳过的运行（`-skip-if-unconfigured`）都会被忽略，避免模型升级或未配置密钥造成误报。

`history` 子命令用于维护 JSON Lines 历史与回归检查：

```sh
go run ./tools/agenteval history check-drop -history history.jsonl -report agent-eval-agent-report.json -out alert.json -markdown-out alert.md
go run ./tools/agenteval history append -history history.jsonl -report agent-eval-agent-report.json -readme README.md
```

定时触发时，`.github/workflows/agent-eval.yml` 以只读权限运行 `eval-agent`，随后在独立的 `publish-history` 作业中完成：

1. 将每个任务的 `pass_rate` 与最近 7 次可比且未跳过运行的滚动中位数比较（可通过 `AGENT_EVAL_DROP_WINDOW`、`AGENT_EVAL_DROP_MARGIN` 和 `AGENT_EVAL_DROP_MIN_RUNS` 配置）。
2. 使用仅限于该分支的 `AGENT_EVAL_HISTORY_TOKEN` 密钥，将精简后的单行 JSON（保留跳过运行的 `skipped: true` 标记）追加到专用 `agent-eval-history` 分支的 `history.jsonl`，并重新生成包含逐任务趋势表的 `README.md`。
3. 当任意任务的通过率低于滚动中位数超过设定阈值时，打开或更新唯一一个回归追踪议题（带 `<!-- agent-eval-regression-tracker -->` 标记），并附上 GitHub 比较链接及两次运行之间的提交列表。
