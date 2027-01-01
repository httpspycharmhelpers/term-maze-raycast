# term-maze-raycast 模组（补丁包）规范 v1.2

模组是**叠加在游戏本体之上的补丁包**：游戏二进制不修改，安装/启用后立刻改变画面、结构、命令与玩法；禁用/卸载后自动恢复。

## 三层补丁

| 层 | 能力 | 声明方式 |
|---|---|---|
| L1 声明式资源 | 主题/配色/字形、UI 边框、墙壁/地板/天花板/彩蛋图案、音乐、地图结构模板、存档 | `manifest` + `res/init.r` + `res/*` |
| L2 命令与可执行 | 新增命令、外部可执行文件、投影到墙、交互规则 | `command=`, `exec=`, `project=`, `interact_*` |
| L3 WASM 沙箱代码 | 剧情、命令、主题、结构、交互规则（wazero 沙箱，无法碰宿主文件） | `wasm=res/xxx.wasm` |

## 目录结构

```
my_patch/
  manifest            # type/name/version/author/game/api/patch
  res/
    init.r            # key=value 声明
    structures.txt    # 可选，结构模板
    *.wasm            # 可选，L3 插件
  src/                # 可选，可执行源码
```

`manifest` 必填：`game: term-maze-raycast`、`api: 1`；`type` 可为 `texture|asset|map|ui|story|structure|command|bundle|patch`。
`patch: instant`（默认，立即生效）或 `patch: restart`（下次启动生效）。

## 命令面板自动识别

- `command=x11,foo` 声明的命令自动进入内置命令表、Tab 补全、`help <command>` 与 `mod commands`。
- L3 WASM 通过 `command` 宿主函数注册的命令同样进入上述全部入口。
- 安装：`/mod install <file.zip>`；启用/禁用：`/mod enable <id>`、`/mod disable <id>`；检查评分：`/mod check <id>`。

## 按键 5 交互规则标准

`5` **不是命令**，是纯交互按键，不抬升视角。优先级数字越小越先执行；核心默认规则：

| 优先级 | 规则 | 行为 |
|---|---|---|
| 100 | `core:door` | 开关面前的门 |
| 110 | `core:media` | 面对图片/视频/投影时进入全屏（ESC 退出） |
| 200 | `core:egg` | 搜索遗迹彩蛋墙 |
| 300 | 模组 `custom` 默认 | 无触发条件的剧情/自定义动作（兜底，绝不拦截开门） |

规则按优先级从小到大依次执行，返回 `false` 时自动落到下一条；核心 `door/media/egg` 只在对应对象位于面前时返回 `true`。

模组可在 `init.r` 声明自己的规则覆盖默认：

```ini
interact_priority=10
interact_target=x11        # door | egg | media | x11 | custom
interact_when=             # door | egg | media | x11 | always；留空表示兜底
interact_fullscreen=1
interact_exit=ESC
interact_hint=Fullscreen X11 desktop (ESC to exit)
interact_action=src/fragment.sh   # 仅 custom 需要
interact_args=
```

**关键约定**：`interact_target=custom` 且未声明 `interact_when` 时，无论 `interact_priority` 写多小，都会自动降为 300（兜底执行）——这样剧情/UI 补丁永远不会抢走 `5` 的开门、全屏媒体、搜遗迹交互。若确实要在特定上下文优先触发，声明 `interact_when=door|egg|media|x11`；WASM 层对应 `interact` JSON 的 `when` 字段。

用 `/mod rules` 查看当前生效的优先级列表。

## L1 主题补丁键

```ini
theme=classic             # 基于哪套内置主题
theme_name=Royal Frost
theme_desc=...
theme_mono=1              # 强制纯 7-bit ASCII 零颜色
theme_wall_rgb=8ecae6     # 十六进制，设置后自动启用前景着色模式
theme_edge_rgb=219ebc
theme_floor_rgb=4d7c8a
theme_ceil_rgb=8ecae6
theme_accent_rgb=ffb703
theme_special_rgb=fb8500
theme_wall=|_\/+          # 5 个字符
theme_floor=.,:-
theme_ceiling=*
theme_effect=none|snow|fireworks|garland
style=bracket             # UI 边框：classic|bracket|hash
wall=... / floor=... / ceiling=... / egg=... / music=...
```

## L1 结构模板（`res/structures.txt`）

每行：`名称|类型|权重|最小尺寸|最大尺寸|图案`，图案行用 `/` 分隔：

```
Rune Cross|shrine|3|7|13|###.###/#.....#/#..#..#/...C.../#..#..#/#.....#/###.###
```

字符：`#` 墙、`.` 或空格 地板、`E` 遗迹彩蛋墙、`S`/`s` 楼梯、`C` 核心。结构会在 `/gen wonders` 生成时按权重注入，并自动开四向入口。

## L3 WASM 宿主 API

模块需 `//go:wasmexport register`，可选 `alloc(size)->ptr` 与 `run_command(ptr,size)`。
导入 `term_maze` 命名空间：

| 函数 | 载荷 |
|---|---|
| `log(ptr,size)` | 纯文本日志 |
| `npc(ptr,size)` | JSON `{name,x,y,dialogue}`（官方不推荐 NPC 模组） |
| `theme(ptr,size)` | JSON `{id,base,name,desc,mono,fg,wall,floor,ceiling,wall_rgb,edge_rgb,effect}` |
| `structure(ptr,size)` | JSON `{name,kind,weight,min_size,max_size,pattern:[...]}` |
| `interact(ptr,size)` | JSON `{priority,target,fullscreen,exit_key,hint,action,args}` |
| `command(ptr,size)` | JSON `{name,usage}`；调用时宿主传入 JSON `{"name":...,"args":[...]}` 到 `run_command` |
| `print(ptr,size)` | 在 `run_command` 内输出命令结果 |

参考实现：`examples/mods/story_patch/src/main.go`。

## 官方示例模组（可直接安装实测）

| 包 | 层 | 效果 |
|---|---|---|
| `examples/mods/ui_patch.zip` | L1 | 装上即换冰蓝单色 UI 主题与字形 |
| `examples/mods/story_patch.zip` | L3 | `chronicle` 剧情命令 + 主题 + 结构 + 按键 5 规则 |
| `examples/mods/structure_patch.zip` | L1+L2 | 4 个结构模板 + `stamp` 命令 |
| `examples/mods/x11ascii.zip` | L2 | X11 桌面/单窗口投影上墙，按键 5 全屏交互，ESC 退出 |
