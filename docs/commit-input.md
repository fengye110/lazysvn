# 提交输入框：占位提示、命令展示与错误换行

## 问题 1：输入框莫名出现“提”字

按 `c` 进入提交状态、还没输入任何内容时，footer 只显示一个反色的“提”字：

```
提交（1 个路径）：> 提
```

### 根因

`github.com/charmbracelet/bubbles@v0.21.0/textinput` 的 `placeholderView()`：

```go
p := make([]rune, m.Width+1)
copy(p, []rune(m.Placeholder))
...
if m.Width < 1 && len(p) <= 1 {
    return m.PromptStyle.Render(m.Prompt) + v
}
```

`Width` 未设置时默认为 0，`make([]rune, 1)` 只分配 1 个 rune，`copy` 只拷贝了 Placeholder 的第一个字符（“提”），随后 `len(p) <= 1` 直接返回。因此占位文案只显示第一个 rune。

此前的英文占位 `Commit message` 同样只显示 `C`，只是中文字符少、更容易被察觉。

### 修复

不使用 `textinput.Placeholder`：

- `initialModel()` 中移除 `ti.Placeholder = "提交信息"`，只保留 `Prompt = "> "` 与 `CharLimit = 200`。
- `renderFooter()` 在 `commitInput.Value() == ""` 时自行追加暗色提示：
  `提交信息（输入后回车提交，Esc 取消）`。

这样既不依赖 bubbles 的占位实现，也不会限制输入框宽度。

## 问题 2：提交信息没有引号

提交失败时预览面板显示：

```
$ svn commit -m test design rw permission design/test.txt
```

消息参数被空格拆开，看起来像多个参数，容易误导。

实际执行使用 `exec.Command` 的数组参数，不存在 shell 分词问题；问题只出在展示。修复：

- 新增 `shellQuoteArg()`：参数含空格或 shell 特殊字符时用 `strconv.Quote` 加双引号，普通路径保持原样。
- `formatSVNResult()` 拼接 `$ svn ...` 时逐参数调用 `shellQuoteArg()`。

展示效果：

```
$ svn commit -m "test design rw permission" design/test.txt
```

## 问题 3：svn 错误消息被截断

预览面板的普通文本分支此前对每行调用 `truncate()`，长错误（例如 `is not under version control ...`）会被裁成 `…`，看不到完整原因。

### 修复

`renderPreviewPane()` 的普通文本分支改为软换行：

```go
lines = append(lines, strings.Split(ansi.WrapWc(line, innerWidth, "/"), "\n")...)
```

- `ansi.WrapWc` 按显示宽度（中文/emoji 计 2 列）换行，保留 ANSI 转义。
- 断点包含空格与 `/`，长路径优先在目录分隔处换行，超长单词硬切。
- diff 视图仍使用 `truncate`（左右对比需要固定列宽），不受影响。

换行后行数可能超过面板高度，超出部分仍被裁剪；这是面板高度的固有限制。

## 验证

```sh
# 用包装的 svn 拦截 commit，输出长错误，不真正提交
cat > /tmp/opencode/fakebin/svn <<'EOF'
#!/bin/sh
case "$*" in
  *commit*)
    printf "%s\n" \
      "svn: E200009: Commit failed (details follow):" \
      "svn: E200009: '/proj/N30/wa/yaoj/n30-svn/design/test.txt' is not under version control ..." >&2
    exit 1
    ;;
esac
exec /usr/bin/svn "$@"
EOF
```

`PATH=/tmp/opencode/fakebin:$PATH python3 drive_tui.py ./lazysvn 'cfix bug\r'`

预期：

```
提交
$ svn commit -m "fix bug" README.md

svn: E200009: Commit failed (details follow):
svn: E200009: '/proj/N30/wa/yaoj/n30-svn/design/test.txt' is not under
version control and is not part of the commit, yet its child '/proj/
N30/wa/yaoj/n30-svn/design/test.txt/child' is part of the commit

error: exit status 1
```

- 不再出现孤立的“提”字；空输入时显示完整占位提示。
- 单元测试 `TestShellQuoteArg`、`TestFormatSVNResultQuotesMessage` 覆盖引号逻辑。
- 验证提交使用包装 svn，不修改 `tmp/wc`（见 `docs/svn-demo.md` 保留约定）。

## 待提交文件列表（右侧预览）

按 `c` 进入提交状态时，右侧预览面板显示本次将提交的文件，避免只看到 footer 的路径数量：

```
待提交文件（2 个）：

  M  README.md
  M  src/main.c
```

- 文件条目来自 `commitTargets()`（有标记用标记集合，否则当前文件）。
- 每行前缀为该文件在 `svn status` 中的状态码（`M`/`A`/`D`/`?` 等），便于发现未 `add` 的条目。
- 未选择具体文件（`commitTargets()` 返回 `.`）时显示
  `未选择具体文件，将提交当前工作副本。`
- 输入提交信息期间列表保持显示；`Esc` 取消后恢复进入提交前的预览内容
  （`commitPrevTitle` / `commitPrevBody` 快照）。
- 提交执行后预览被 `actionMsg`（命令与输出）覆盖。

### 验证

1. 标记两个文件按 `c`：右侧标题 `待提交文件`，列表显示两个路径及状态码。
2. 输入文字：列表不变，内容显示在左栏下半区的多行编辑区内。
3. `Esc`：恢复到按 `c` 之前的预览（如当前文件 diff）。
4. 激活「提交」按钮：预览切换为 `$ svn commit -m "..."` 与执行结果。

## 问题 4：提交信息改为左栏下半区的多行编辑区

标记多个文件按 `c` 后，footer 把完整路径列表和输入框拼在同一行：

```
提交 7 个文件：Makefile、README.md、docs/USAGE.md、examples/demo.c、include/util.h、src/main.c、tests/test_util.…：> ▮
```

路径列表占满整行，`truncate()` 把提交信息输入框和占位提示全部截掉，用户看不到
自己输入的内容；单行输入也不适合较长的提交说明。

### 方案

提交信息输入从 footer 内联单行改为**左栏（变化面板）下半区的多行编辑区**，
不再另开居中弹窗：

```
┌ 变化 ────────────────────────────── Esc 取消提交 ┐
│ * [M] Makefile                                   │
│ * [M] README.md                                  │
│ * [M] docs/USAGE.md                              │
│ ...                                              │
│                                                  │
│ 提交信息：7 个文件（完整列表见右侧）             │
│ ┌──────────────────────────────────────────────┐ │
│ │ 多行输入…                                    │ │
│ │                                              │ │
│ └──────────────────────────────────────────────┘ │
│            [ 提交 ]    [ 取消 ]                  │
│ Enter 换行   Tab 切换按钮   Esc 取消             │
└──────────────────────────────────────────────────┘
```

- 提交状态下左栏纵向分为两部分：上半为原有变化列表（仅展示，保持光标/标记
  状态；提交状态下按键均进入下方编辑区），下半为提交信息编辑区，
  位置对应设计稿红框。
- 列表区占面板高度约一半（列表行数下限保证标题 + 至少 1 个条目可见）；
  编辑区占据剩余行数，textarea 高度自适应，最小 1 行。
- 编辑区顶部摘要行：多文件 `提交信息：7 个文件（完整列表见右侧）`，
  单文件 `提交信息：<path>`，未选具体文件 `提交信息：当前工作副本`。
- 编辑区使用独立背景色（256 色 `236`）铺满左栏下半区，与上半区文件列表
  形成层级区分；按钮使用稍亮的 `238` 背景，聚焦时亮黄高亮。
- 输入框聚焦时光标按 bubbles 默认节奏（530ms）闪烁，提示用户输入。
- footer 不再承载输入框，也不再重复罗列文件列表（完整列表继续由右侧
  `待提交文件` 面板展示）；编辑区打开时帮助行切换为提交相关按键
  （`Enter 换行  Tab 切换按钮  Ctrl+S 直接提交  Esc 取消`），
  `statusLine` 显示 `输入提交信息，Tab 切换按钮，Esc 取消。`；
  宽度不足时优先保留状态行，帮助文字截断为 `…`。

### 交互（已确认）

- 按 `c`：右侧照旧显示 `待提交文件` 列表，左栏下半区出现编辑区；
  焦点初始在输入框；左栏标题右侧提示切换为 `Esc 取消提交`。
- 输入框内 `Enter` 换行；`Ctrl+S` 可直接提交（快捷方式）。
- `Tab` / `Shift+Tab` 在 输入框 → 提交 → 取消 之间循环切换焦点；
  按钮获得焦点后 `←` / `→` 也可切换按钮，`Enter` 激活。
- ↑ / ↓ 逐行移动光标；内容超过可视行数时编辑窗口跟随光标滚动，
  编辑区右侧显示纵向滚动条（轨道 + 滑块）。
- `Esc` 任意时刻取消，恢复进入提交前的右侧预览（沿用
  `commitPrevTitle` / `commitPrevBody` 快照）。
- 提交信息 `TrimSpace` 后为空时，激活「提交」不执行，编辑区保留并给出
  `提交信息不能为空` 提示（红字状态）。
- `CharLimit` 由 200 提高到 2000；换行包含在 `-m` 参数中，
  预览里的引号展示由 `shellQuoteArg` 统一处理。
- 纯键盘操作，不支持鼠标点击按钮。

### 实现要点

- `commitInput` 由 `textinput.Model` 换成 `textarea.Model`
  （`bubbles/textarea`，已在现有依赖内）：关闭行号与默认左侧粗边框 Prompt，
  设置占位提示，`SetWidth/SetHeight` 随编辑区尺寸同步。
- 编辑区背景：`textarea` 的 `Base/Text/CursorLine/Placeholder/EndOfBuffer`
  样式统一设置背景色 `236`；摘要、按钮、提示、滚动条及补齐空白同样使用
  背景色渲染（`fillCommitBg` / `commitBgSpaces`），保证整块区域背景连续。
- 光标闪烁：`cursor.Focus()` 返回首个 `BlinkCmd`（`tea.Tick` → `BlinkMsg`），
  `Update` 需把后续每个 `cursor.BlinkMsg` 转发给 `textarea.Update`，
  才能维持闪烁命令链；否则光标收到首帧后不再切换。
- 新增 `commitFocus`（输入框 / 提交 / 取消）字段与 `renderCommitEditor()`。
- `renderChangesPane()` 在 `commitPrompt` 时拆分面板高度：列表区 + 编辑区；
  文件列表沿用 `windowStart()` 窗口逻辑，只渲染列表区内的行。
- `renderFooter()` 删除 `commitPrompt` 输入框分支。
- `WindowSizeMsg` 与进入提交时重新计算 textarea 宽高。
- 帮助文本 `c` 行改为 `提交标记文件（左栏下方编辑提交信息）`。

### 滚动条实现

- `textarea` 内置纵向滚动（↑/↓ 逐行移动光标，越过可视边界时窗口跟随），
  但 `bubbles` 未公开内部 viewport 偏移，滚动条在编辑区右侧单独绘制：
  textarea 宽度预留 2 列（1 列间隔 + 1 列滚动条）。
- 维护 `commitScroll` 偏移：每次按键/尺寸变化后按光标所在行调整
  （光标上移出窗口 → 窗口上滚到光标处；光标下移出窗口 → 窗口下滚）。
- 滚动条每行渲染：`█` 滑块 + `│` 轨道；滑块高度 `max(1, h*h/total)`，
  位置按 `commitScroll/(total-h)` 映射；总行数不超过可视高度时不显示。
- 行数按硬换行统计（提交信息通常一行一条）；超宽软换行时滚动条位置
  可能有 1~2 行偏差，属已知限制，不影响键盘滚动本身。

### 风险与边界

- 左栏较矮（如终端高度 < 16）时编辑区空间不足：优先保留 textarea 1 行 +
  按钮行，隐藏操作提示行；列表区最少保留标题与 1 个条目。
- `textarea` 自带换行/滚动逻辑，宽度需扣除面板边框与内边距，
  避免中文折行错位；窗口 resize 时重算并 `SetWidth/SetHeight`。
- 中文/emoji 宽度由 bubbles 内部 `uniseg` 处理；面板日期标题等既有渲染不变。
- 多行提交信息传给 `svn commit -m` 时仍是单个参数，不经过 shell，无注入风险。

### 验证

1. `tmp/wc` 标记 7 个文件按 `c`：左栏上半仍是变化列表，下半出现编辑区
   （位于设计稿红框位置），右侧 `待提交文件` 列表不变。
2. 输入两行（中间 `Enter` 换行）；`Tab` 切到「提交」，`Enter` 触发提交：
   预览显示 `$ svn commit -m "第一行\n第二行" ...`（用包装 svn 拦截，不真正提交）。
3. `Esc` 取消：编辑区消失，左栏恢复纯列表，右侧恢复按 `c` 前的 diff。
4. 空信息激活「提交」：不执行，编辑区保留并提示 `提交信息不能为空`。
5. 文件很多时列表仍可滚动到末尾（列表区行数变小后 `windowStart()` 正常）。
6. 输入超过可视行数（如 12 行）后：↑/↓ 可逐行移动，窗口跟随滚动，
   右侧滚动条滑块随位置变化；内容减少后滚动条消失。
7. 窄终端（80×24）与宽终端（140×40）下编辑区不越界，按钮行可见。
8. `gofmt` / `go vet` / `go test ./...` / `./build.sh` 通过。

### 验证记录（2026-12-05）

- 140×40、标记 7 个文件按 `c`：左栏上半为 7 个文件列表，下半出现
  `提交信息：7 个文件（完整列表见右侧）`、多行输入框、`提交`/`取消` 按钮，
  右侧 `待提交文件` 列表完整。
- 140×40、仅 1~2 个文件（或工作副本干净）按 `c`：文件列表只占上半区，
  编辑区仍固定从面板下半部分开始，未被列表挤到上方。
- 编辑区背景整块连续（摘要、输入、按钮、提示、滚动条区域均为 236 背景，
  与上半区默认背景分界清晰）；按钮非聚焦为 238 背景、聚焦为亮黄。
- 输入框聚焦后光标按 530ms 闪烁（伪终端连续采集 6 秒检测到多次反色切换）。
- 20 行矮窗口（textarea 3 行）输入 12 行：右侧出现 `█`/`│` 滚动条，
  ↑ 5 次后可视窗口上滚到 line7~line9，滑块停在中间。
- 输入 `first` + Enter + `second`，Tab 到「提交」后 Enter：
  包装 svn 收到单个参数 `first<换行>second`，预览显示
  `$ svn commit -m "first\nsecond" ...`。
- 空信息 Tab 到「提交」+ Enter：不执行提交，摘要行显示 `提交信息不能为空`。
- `Esc` 与「取消」按钮均恢复进入提交前的右侧 diff。
- 80×24 堆叠布局：变化面板在上、编辑区位于其下半部分，
  `待提交文件` 面板在下，无越界。

### 踩坑记录

- 快捷提交最初绑定 `Ctrl+D`，与 textarea 默认 `DeleteCharacterForward`
  （`ctrl+d`）冲突，会删掉光标后的字符；改为 `Ctrl+S`。
  bubbletea 运行在 raw mode，`Ctrl+S` 不会被终端 XON/XOFF 流控吞掉
  （已用伪终端实际验证）。
- `bubbles/textarea` 未公开内部 viewport 偏移，滚动条按硬换行近似计算；
  常规逐行输入精确，超宽软换行时可能有 1~2 行偏差（已写入已知限制）。
- 光标只闪烁一次即静止：
  - 现象：进入提交后 textarea 光标短暂切换一次后不再闪烁。
  - 根因：`cursor.Focus()` 只返回首个 `BlinkCmd`；后续闪烁依赖
    bubbletea 投递的 `cursor.BlinkMsg`，`Update` 未将其转发给
    `textarea.Update`，闪烁命令链在首帧后中断。
  - 修复：`Update` 在提交状态且焦点在输入框时，把 `cursor.BlinkMsg`
    （以及其他非按键消息）转发给 `textarea.Update` 并返回其命令。
  - 影响边界：仅提交编辑区光标；列表/日志等状态不转发。
  - 复现/回归：伪终端进入提交后连续采集 6 秒，统计 `\x1b[7m`
    （光标反色）出现次数；修复前不超过 2 次，修复后 6~8 次。
