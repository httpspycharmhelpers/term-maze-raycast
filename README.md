# TERM MAZE RAYCAST 3D

> **在终端里，用字符造一座真正能走进去的 3D 迷宫。**
> Pure Go · 零第三方图像库 · 纯 ASCII 到 24-bit 真彩可切换 · 模组系统 · 内置 x11ascii 实时投屏

```
                           +----------------------------------+
                          /   o      o      o      o         /|
                         +----------------------------------+ |
                         |\  ............................  /| |
                        | |  ____________________________  | | +
                        | | |                          | | | |/
                        | | |   T E R M   M A Z E      | | | |
                        | | |    R A Y C A S T 3D      | | | |
                        | | |__________________________| | | |
                         | |  ,  .  :  -  :  .  ,         | |
                         |  \____________________________/  |
                         +----------------------------------+
```

每一列字符都是一条真实的 DDA 射线；无尽模式则切换到真正的 3D SDF 光线步进，但输出仍严格保持同一套 ASCII 主题语言。往前走，墙会变大；抬头，天花板灯会移动；按 `5`（纯交互键，不是命令）按优先级推门、搜遗迹、进媒体/X11 全屏，ESC 退出。模组像补丁包一样叠加：装上一个 zip，游戏本体不动，画面、结构、命令、剧情立刻改变。

---

## 30 秒上手

```sh
./demo.sh                 # 构建 + 生成演示素材 + 进入游戏
# 或者只跑游戏：
go build -o term-maze-raycast . && ./term-maze-raycast
```

游戏内常用命令：

```
/theme christmas     # 圣诞主题（雪花 + 红绿金）
/theme newyear       # 跨年主题（烟花 + 灯笼金）
/theme mono          # 纯 7-bit ASCII，零 ANSI 颜色
/model corridor      # 看一张带标注的 3D ASCII 结构图
/map                 # 打印已探索区域的俯视 ASCII 地图
/seed 2026           # 用固定种子重建世界（方便录视频复现）
/x11 -c 0            # 启用官方 x11ascii 模组，把 X11 画面投到墙上
```

---

## 为什么它值得一看

| 特性 | 说明 |
| --- | --- |
| **一眼看懂的 3D 模型** | 默认单色线框 + 距离纵深 + 地板字符梯度，老终端也能看清「这是一条走廊」；`/model` 提供走廊 / 门 / 楼梯 / 核心 / 立方体五张带图例的 ASCII 结构图 |
| **7 套主题，含节日限定** | `mono`（纯黑白）、`classic`、`amber`、`green`（单色荧光）、`christmas`（雪花）、`newyear`（烟花）、`cyber`（霓虹）。不喜欢满屏彩色？默认就是纯 ASCII，随时切回 |
| **4 种地图生成器** | `wonders`（默认，环形大厅/柱阵/螺旋坡道/阶梯金字塔/洞穴/宝库/祭坛/门楼 + 玩法设施）、`level0` 分层空间、`maze` 经典回溯迷宫、`rooms` 开阔房间+回环；模组可注入自定义结构模板 |
| **真正可玩的循环** | 10 层 200×200 世界、上下楼梯、门、彩蛋墙（10 枚遗物碎片）、第 10 层世界核心、战争迷雾与 RAMAP 存档；官方不自带 NPC，NPC 可由模组提供但不推荐 |
| **混合双引擎** | `/engine dda` 迷宫 + `/engine sdf` 真 3D SDF 光线步进无尽模式（可切换 ASCII Clean / Shaded / Dense），两者共享主题、按键与模组 API；另有懒加载分块无限地图 |
| **三层补丁模组** | L1 声明式主题/UI/结构资源、L2 外部命令与投影、L3 wazero WASM 沙箱代码；装上即生效，禁用即还原；命令自动进入命令面板与 Tab 补全；`mod rules/patches/check/rate/reviews` 提供交互规则与可玩性评价 |
| **官方 x11ascii 模组** | 真机 X11 全链路实测：完整桌面/单窗口、方向键、鼠标光标、触摸虚拟键条、终端回显；投影上墙后按 `5` 全屏交互、ESC 退出 |
| **离线帧导出** | `--frame` / `--model` / `--frame=banner` 无需进入 raw 终端即可导出确定性 ASCII 帧，直接用于演示与视频素材 |

---

## 主题一览

| ID | 视觉 | 颜色 |
| --- | --- | --- |
| `mono` | 纯 7-bit ASCII 线框，零转义色 | 无 |
| `classic` | 前景着色的暖砂岩墙体 + 深度明暗 | 暖石 / 金 |
| `amber` | 琥珀单色荧光屏，单一色相 | 琥珀 |
| `green` | 绿色 CRT 磷光屏，单一色相 | 绿 |
| `christmas` | `*` 雪花天花板、红绿金彩灯、礼物墙角 | 松绿 / 冬青红 / 金 |
| `newyear` | `* + .` 烟花、灯笼金墙、`@` 门心 | 金 / 红 |
| `cyber` | 青紫霓虹墙与洋红边缘 | 青 / 洋红 |

切换方式：`/theme <id>`、`/theme next`、`/theme list`，或 Settings 菜单的 `Theme` 项，或启动参数 `TMR_THEME=christmas ./term-maze-raycast`。
彩色主题使用**前景色**给字符上色（而不是把整个格子填成色块），因此 ASCII 笔画始终清晰可辨；`mono` 会强制清除所有颜色，包括图片、视频和模组投屏。

---

## 操作

| 键 | 作用 |
| --- | --- |
| `2` / `8` | 前进 / 后退（方向键也可） |
| `4` / `6` | 左移 / 右移 |
| `1` / `3` | 左转 / 右转 |
| `5` | **纯交互键（非命令、不抬升视角）**：按 `mod rules` 优先级触发门 / 媒体全屏 / 遗迹 / 模组规则 |
| `7` / `9` | 抬头 / 低头 |
| `+` / `-` | 扩大 / 缩小 FOV |
| `%` | 开关小地图 |
| `Space` | 跳跃 |
| `E` | 拿世界核心 / 与 NPC 对话 / 搜查面前的墙 |
| `/` | 打开命令面板（**Tab 自动补全**，含模组命令） |
| `Esc` / `p` | 先退出全屏媒体，否则打开暂停菜单 |
| `q` | 退出确认 |

启动菜单新增 3D ASCII 走廊横幅；按 `Enter` 开始游戏，或在菜单里选 Settings → Theme。

### 无尽 3D 模式（`/engine sdf`）

使用 2D 可行走区域 SDF + 柱体拉伸成真实 3D 墙体的光线步进引擎（与 `level0-3d-demo` / `term-maze-raycast-sdf-cpp` 同源方案，避免周期性地标造成的阴影重合）。房间、走廊、柱厅、支路与顶灯由种子确定性生成，作为未来全局 3D 引擎的试验床。按键与迷宫一致且更全：

- `2`/`8`/`4`/`6` 或 `W`/`S`/`A`/`D` 移动，`↑`/`↓` 前进后退，`←`/`→` 转向
- `1`/`3` 转向，`7`/`9` 或 `PgUp`/`PgDn` 抬头低头，`+`/`-` 调 FOV
- `5` 靠近传送门进入下一扇区；`V` 切换 ASCII Clean / Shaded / Dense；`%` 开关俯视小地图
- `/` 命令面板、`Esc` 暂停、`q` 退出

---

## 命令面板 `/`

支持 `&&`、`||`、`;`、管道 `|`、引号、反斜杠转义、`↑`/`↓` 历史、`PgUp`/`PgDn` 或 `Ctrl+U/D` 滚屏、`Tab` 补全。
`help <命令>` 查看单条命令用法。

| 命令 | 说明 |
| --- | --- |
| `theme [id\|list\|next\|prev]` | 7 套主题切换 |
| `model [corridor\|door\|stairs\|core\|cube]` | 带标注的 3D ASCII 模型图 |
| `map [all]` | 俯视 ASCII 地图（`P` 玩家、`#` 墙、`%` 蛋墙、`D` 门、`>`/`<` 楼梯、`@` 核心） |
| `seed [n]` | 显示或用固定种子重建世界 |
| `gen [level0\|maze\|rooms\|wonders]` | 切换有限层生成器（默认 wonders） |
| `engine [dda\|sdf [clean\|shaded\|dense]\|view]` | 切换 DDA 迷宫与 3D SDF 无尽引擎 |
| `new <size\|infinite> [floors]` | 生成新世界（默认 10 层 200×200） |
| `where` / `floorinfo` / `home` / `tp x y` | 状态 / 楼层 / 回出生点 / 传送 |
| `fov` / `height` / `reset` / `spin` / `flip` / `party` | 视角与风格 |
| `door` / `stairs` / `level` / `elevator` / `edit` | 门、楼梯、楼层与地图编辑 |
| `img` / `video` / `music` | PNG/JPG/GIF/文本贴图、视频帧、RAMAP 音乐 |
| `mod ...` / `mode ...` | 补丁包安装、启用、检查、命令、交互规则、评价（`rules`/`patches`/`commands`/`rate`/`reviews`） |
| `save [name]` / `load [name]` / `rename` / `file` | RAMAP 存档管理 |
| `version` / `help [cmd]` / `clear` | 版本 / 帮助 / 清屏 |

---

## 模组系统（含可玩性评价）

ZIP 模组解压在 `~/mods/<id>/`，必须包含 `manifest` 与 `res/init.r`，并声明 `game: term-maze-raycast`、`api: 1`。

| 子命令 | 说明 |
| --- | --- |
| `mod install <file.zip>` | 安装并启用（可选 `auto_build=1` 自动构建） |
| `mod list` / `mod info <id>` / `mod check <id>` | 列表、详情、兼容性 + **0–100 可玩性评分** |
| `mod commands [enabled]` | 列出模组声明的命令、用法与可执行文件状态 |
| `mod rules` / `mod patches` | 查看按键 `5` 交互优先级规则与已生效补丁层（模组自定义剧情动作默认 300 兜底，绝不拦截开门） |
| `mod rate <id> 1-5 [comment]` | 给模组打非官方玩家评分与评语 |
| `mod reviews [id]` | 查看玩家评价 |
| `mod enable/disable/remove <id>` | 启停与卸载；禁用后 `/x11` 等模组命令自动消失 |
| `mod use <id>` / `mod exit` | 进入地图包并原样恢复原世界 |
| `mod build <id> --yes` | 执行 `init.r` 声明的构建命令 |

`mod check` 的评分由兼容性(25)、资源完整性(15)、地图资源(10)、命令可执行性(20)、构建配置(10)、玩家评分(20)组成，给玩家和模组作者一个直观的「好不好玩 / 能不能跑」参考。评语只是纯文本，不会被执行。

### 三层补丁包与官方示例

模组是叠加在游戏本体上的补丁包：三层能力（L1 声明式主题/UI/结构资源、L2 外部命令与投影、L3 wazero WASM 沙箱代码），详情见 [`docs/MOD_SPEC.md`](docs/MOD_SPEC.md)。四个官方示例已打包并在真机安装实测：

| 补丁包 | 层 | 装上后发生什么 |
| --- | --- | --- |
| `examples/mods/ui_patch.zip` | L1 | 立刻切换冰蓝单色 UI 主题与自定义字形；禁用自动还原 |
| `examples/mods/story_patch.zip` | L3 | 新增 `chronicle [1\|2\|3]` 剧情命令、主题、结构、按键 5 规则 |
| `examples/mods/structure_patch.zip` | L1+L2 | 注入 4 个结构模板，新增 `stamp` 命令 |
| `examples/mods/x11ascii.zip` | L2 | X11 桌面/单窗口投影上墙，按 `5` 全屏交互，ESC 退出 |

```sh
/mod install examples/mods/ui_patch.zip      # 或 /mod install <任意绝对路径>
/mod rules                                   # 查看按键 5 的优先级规则
```

### 官方 x11ascii 模组

`./demo.sh install` 会把 `examples/mods/x11ascii` 装到 `~/mods/x11ascii` 并编译。启用后在游戏里输入：

```
/x11 -c 0 -w auto -s 1280x720 5 5
```

`/x11` 由模组的 `res/init.r` 声明，游戏核心不认识任何特定模组程序；禁用或删除该模组，`/x11` 与其投屏一并消失。按 `5` 全屏观看投屏，投屏内可交互（键盘回传），`Esc` 返回迷宫。

独立版 `~/x11ascii` 支持 `-mono`、`-charset block|ascii|dense|shade`、`-theme christmas|newyear|cyber|amber|green`、`-window`、`-input`、`-mouse`、`-map`、`-keybar`、`-typekey`、`-session`，已真机拉起 `startx11`（termux-x11 + XFCE）实测：

```sh
startx11                                                       # 启动 X11 + XFCE
../x11ascii/x11ascii -source x11 -display :0 -probe            # 连接自检
../x11ascii/x11ascii -source x11 -display :0 -mono -frames=1   # 全桌面纯 ASCII
../x11ascii/x11ascii -source x11 -display :0 -window auto -frames=1  # 单窗口回显
../x11ascii/x11ascii -source x11 -display :0 -input -mouse -keybar=2 # 键盘/方向键/鼠标/触摸
```

---

## 离线演示素材

```sh
./demo.sh frames
```

生成 `demo_frames/`：

| 文件 | 内容 |
| --- | --- |
| `banner.txt` | 启动 3D 走廊横幅（纯 ASCII） |
| `model_corridor.txt` / `model_door.txt` | 带标注的 3D 结构图 |
| `scene_mono.txt` | 纯 ASCII 单色第三人称可读场景 |
| `scene_classic.ans` / `scene_amber.ans` | 经典与琥珀单色主题 |
| `scene_christmas.ans` / `scene_newyear.ans` | 圣诞与跨年主题 |

也可单条导出任意视角与种子：

```sh
./term-maze-raycast --frame --theme=mono --cols=76 --rows=20 --seed=2026 --angle=0.78
./term-maze-raycast --frame --theme=newyear --cols=100 --rows=30 --plain
./term-maze-raycast --model=core --cols=80 --rows=24
```

---

## 构建与运行

Go 1.22+；`ffmpeg` 仅 mp4 需要；构建 x11ascii 源码模组需要 Go 1.27+。

```sh
./build.sh                                   # 重建主程序与 dist/ 跨平台产物
go build -o term-maze-raycast .              # 仅本机
TMR_THEME=christmas ./term-maze-raycast      # 节日主题启动
./term-maze-raycast 41 6                     # 6 层 41x41
./term-maze-raycast 1000000                  # 无限分块世界
./term-maze-raycast -s world                 # 启动加载 ~/world.rmap
```

存档为 `RAMAP v0x04`（单层）/ `v0x05`（多层），含种子、网格、门、楼梯、雾、彩蛋、媒体与音乐；无限世界需先切回有限世界才能保存。

## 渲染与性能

- 列扫描 DDA + 边缘线框 + 距离明暗 + 地板字符梯度；彩色主题量化为 8 级亮度，减少 ANSI 切换
- 增量重绘：只写变化的行；静止帧零输出
- 蛋墙使用 1024 个种子派生 8×8 图案池；大于 600² 的地图并行雕刻
- 无 KVM / 无 root 的 Android Termux 上同样可运行；`-tags termux` 降低帧率与并行度

## 许可证

GPL-3.0（见 `LICENSE`）。致谢：raycast-game、termi-maze-3d 与 x11ascii。
