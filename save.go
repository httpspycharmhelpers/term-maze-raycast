package main

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---- RAMAP 存档格式 ----
// 魔数 "RAMAP"(5) + 版本(1) + 种子 int64(8) + 宽 int32(4) + 高 int32(4) + 楼层 int32(4)
// + 玩家 x/y/角/俯仰/视高 float64(8*5) + 门数量 int32(4)
// + 门 x,y,open(8*n) + grid w*h 字节
// 版本 1 = 早期格式（22 字节头 + grid），版本 2 = 完整游戏数据（头 + grid），
// 版本 4 = 完整游戏数据 + grid 后的 TLV 扩展块（玩家进度/探索/媒体等）。

const rmapMagic = "RAMAP"
const rmapVersion = 0x04

const (
	chunkEggClaimed = 1
	chunkExplored   = 2
	chunkShards     = 3
	chunkFOV        = 4
	chunkWallStyle  = 5
	chunkMinimap    = 6
	chunkEggIndices = 7
	chunkMedia      = 8
)

type savedImage struct {
	X, Y, W, H int
	Lines      []string
	Colors     [][]uint32
}

type savedVideo struct {
	X, Y    int
	Frames  []savedImage
	SpeedMS int64
	FPS     int
}

type savedMedia struct {
	Images []savedImage
	Videos []savedVideo
}

func appendChunk(buf []byte, typ byte, payload []byte) []byte {
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(payload)))
	buf = append(buf, typ)
	buf = append(buf, size[:]...)
	return append(buf, payload...)
}

func linesToRunes(lines []string) [][]rune {
	out := make([][]rune, len(lines))
	for i, line := range lines {
		out[i] = []rune(line)
	}
	return out
}

func snapshotMedia() []byte {
	snap := savedMedia{}
	for _, im := range wallImages {
		snap.Images = append(snap.Images, savedImage{X: im.X, Y: im.Y, W: im.W, H: im.H, Lines: im.Lines, Colors: im.Colors})
	}
	for _, v := range videos {
		sv := savedVideo{X: v.X, Y: v.Y, SpeedMS: v.Speed.Milliseconds(), FPS: v.FPS}
		for _, f := range v.Frames {
			sv.Frames = append(sv.Frames, savedImage{X: f.X, Y: f.Y, W: f.W, H: f.H, Lines: f.Lines, Colors: f.Colors})
		}
		snap.Videos = append(snap.Videos, sv)
	}
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(snap); err != nil {
		return nil
	}
	return b.Bytes()
}

func restoreMedia(data []byte) {
	var snap savedMedia
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&snap); err != nil {
		return
	}
	wallImages = nil
	videos = nil
	for _, im := range snap.Images {
		wallImages = append(wallImages, WallImage{X: im.X, Y: im.Y, W: im.W, H: im.H, Lines: im.Lines, Runes: linesToRunes(im.Lines), Colors: im.Colors})
	}
	for _, sv := range snap.Videos {
		v := Video{X: sv.X, Y: sv.Y, Speed: time.Duration(sv.SpeedMS) * time.Millisecond, FPS: sv.FPS, Start: time.Now()}
		for _, f := range sv.Frames {
			v.Frames = append(v.Frames, WallImage{X: f.X, Y: f.Y, W: f.W, H: f.H, Lines: f.Lines, Runes: linesToRunes(f.Lines), Colors: f.Colors})
		}
		videos = append(videos, v)
	}
}

// saveBodySize 完整头（含门区）之后接 grid；每扇门 9 字节：x,y(4+4) + open(1)
func saveHeaderSize(doorCount int) int {
	return 70 + 9*doorCount
}

func writeFloat64(b []byte, off int, v float64) {
	binary.LittleEndian.PutUint64(b[off:], math.Float64bits(v))
}

func readFloat64(b []byte, off int) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(b[off:]))
}

// savePath 把用户给的存档名解析为 ~/ 目录下的绝对路径（只允许访问 Home）
func savePath(name string) (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", fmt.Errorf("无法确定 HOME 目录")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "world"
	}
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.Contains(name, "/") || strings.Contains(name, "..") {
		return "", fmt.Errorf("存档名不能包含路径或 ..，只能保存在 ~/ 目录")
	}
	if !strings.HasSuffix(name, ".rmap") {
		name += ".rmap"
	}
	return filepath.Join(home, name), nil
}

func cmdSave(args []string) (string, int) {
	p, err := savePath(joinArgs(args))
	if err != nil {
		return err.Error(), 1
	}
	grid := append([]byte{}, gameMap.grid...)
	hs := saveHeaderSize(len(doors))
	buf := make([]byte, hs+len(grid))
	copy(buf, rmapMagic)
	buf[5] = rmapVersion
	binary.LittleEndian.PutUint64(buf[6:], uint64(gameMap.seed))
	binary.LittleEndian.PutUint32(buf[14:], uint32(gameMap.width))
	binary.LittleEndian.PutUint32(buf[18:], uint32(gameMap.height))
	binary.LittleEndian.PutUint32(buf[22:], uint32(currentFloor))
	writeFloat64(buf, 26, player.x)
	writeFloat64(buf, 34, player.y)
	writeFloat64(buf, 42, player.angle)
	writeFloat64(buf, 50, player.pitch)
	writeFloat64(buf, 58, player.camHeight)
	binary.LittleEndian.PutUint32(buf[66:], uint32(len(doors)))
	for i, d := range doors {
		off := 70 + i*9
		binary.LittleEndian.PutUint32(buf[off:], uint32(d.X))
		binary.LittleEndian.PutUint32(buf[off+4:], uint32(d.Y))
		if d.Open {
			buf[off+8] = 1
		}
	}
	copy(buf[hs:], grid)
	if len(gameMap.eggClaimed) == len(grid) {
		buf = appendChunk(buf, chunkEggClaimed, gameMap.eggClaimed)
	}
	if len(gameMap.explored) == len(grid) {
		buf = appendChunk(buf, chunkExplored, gameMap.explored)
	}
	shardBytes := make([]byte, len(shards))
	for i, got := range shards {
		if got {
			shardBytes[i] = 1
		}
	}
	buf = appendChunk(buf, chunkShards, shardBytes)
	fov := make([]byte, 8)
	writeFloat64(fov, 0, settings.FOV)
	buf = appendChunk(buf, chunkFOV, fov)
	style := make([]byte, 4)
	binary.LittleEndian.PutUint32(style, uint32(wallStyle))
	buf = appendChunk(buf, chunkWallStyle, style)
	mini := []byte{0}
	if settings.showMinimap {
		mini[0] = 1
	}
	buf = appendChunk(buf, chunkMinimap, mini)
	if len(gameMap.egg) == len(grid) {
		eggs := make([]byte, 4*len(grid))
		for i, v := range gameMap.egg {
			binary.LittleEndian.PutUint32(eggs[i*4:], uint32(v))
		}
		buf = appendChunk(buf, chunkEggIndices, eggs)
	}
	if media := snapshotMedia(); len(media) > 0 {
		buf = appendChunk(buf, chunkMedia, media)
	}
	if err := os.WriteFile(p, buf, 0644); err != nil {
		return "保存失败: " + err.Error(), 1
	}
	return fmt.Sprintf("已保存 %s (%.2f MB, RAMAP %dx%d 楼层%d 种子%d 门%d 碎片%d/%d)",
		p, float64(len(buf))/1024/1024, gameMap.width, gameMap.height, currentFloor, gameMap.seed, len(doors), shardProgress(), shardCount), 0
}

func cmdLoad(args []string) (string, int) {
	p, err := savePath(joinArgs(args))
	if err != nil {
		return err.Error(), 1
	}
	return loadSaveFromPath(p)
}

func cmdRename(args []string) (string, int) {
	if len(args) < 2 {
		return "用法: rename <旧存档名> <新存档名>", 1
	}
	oldPath, err := savePath(args[0])
	if err != nil {
		return err.Error(), 1
	}
	newPath, err := savePath(args[1])
	if err != nil {
		return err.Error(), 1
	}
	if oldPath == newPath {
		return "新旧存档名相同", 1
	}
	if _, err := os.Stat(oldPath); err != nil {
		return "存档不存在: " + args[0], 1
	}
	if _, err := os.Stat(newPath); err == nil {
		return "目标存档已存在: " + args[1], 1
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "重命名失败: " + err.Error(), 1
	}
	return fmt.Sprintf("已重命名为 %s", filepath.Base(newPath)), 0
}

// resolveStartupSavePath 解析 -s/--save 的启动存档路径（支持 ~/ 与省略 .rmap）
func resolveStartupSavePath(arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", fmt.Errorf("-s 需要一个存档路径")
	}
	home := os.Getenv("HOME")
	if strings.HasPrefix(arg, "~/") {
		arg = filepath.Join(home, arg[2:])
	}
	if filepath.IsAbs(arg) {
		if _, err := os.Stat(arg); err == nil {
			return arg, nil
		}
		if !strings.HasSuffix(arg, ".rmap") {
			if _, err := os.Stat(arg + ".rmap"); err == nil {
				return arg + ".rmap", nil
			}
		}
		return "", fmt.Errorf("存档不存在: %s", arg)
	}
	cands := []string{arg}
	if !strings.HasSuffix(arg, ".rmap") {
		cands = append(cands, arg+".rmap")
	}
	if home != "" && !strings.Contains(arg, "/") {
		cands = append(cands, filepath.Join(home, arg))
		if !strings.HasSuffix(arg, ".rmap") {
			cands = append(cands, filepath.Join(home, arg+".rmap"))
		}
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			abs, _ := filepath.Abs(c)
			return abs, nil
		}
	}
	return "", fmt.Errorf("存档不存在: %s", arg)
}

func loadSaveFromPath(p string) (string, int) {
	data, err := os.ReadFile(p)
	if err != nil {
		return fmt.Sprintf("无法读取 %s", p), 1
	}
	if len(data) < 22 || string(data[:5]) != rmapMagic {
		return fmt.Sprintf("%s 不是有效存档（缺少 RAMAP 头）", filepath.Base(p)), 1
	}
	ver := data[5]
	m := &Map{}
	m.seed = int64(binary.LittleEndian.Uint64(data[6:14]))
	m.width = int(binary.LittleEndian.Uint32(data[14:18]))
	m.height = int(binary.LittleEndian.Uint32(data[18:22]))
	if m.width < 7 || m.height < 7 || m.width > 20000 || m.height > 20000 {
		return "存档尺寸异常，拒绝载入", 1
	}
	want := m.width * m.height
	var loadedDoors []Door
	var loadedFloor = 1
	shards = [shardCount]bool{}
	wallImages, videos = nil, nil
	switch ver {
	case rmapVersion, 0x02:
		doorCount := int(binary.LittleEndian.Uint32(data[66:70]))
		hs := saveHeaderSize(doorCount)
		if hs+want > len(data) {
			return fmt.Sprintf("存档数据不完整（预期至少 %d 字节，实际 %d）", hs+want, len(data)), 1
		}
		if ver == 0x02 && hs+want != len(data) {
			return fmt.Sprintf("存档数据不完整（预期 %d 字节，实际 %d）", hs+want, len(data)), 1
		}
		loadedFloor = int(binary.LittleEndian.Uint32(data[22:26]))
		loadedDoors = make([]Door, 0, doorCount)
		for i := 0; i < doorCount; i++ {
			off := 70 + i*9
			d := Door{
				X:    int(binary.LittleEndian.Uint32(data[off:])),
				Y:    int(binary.LittleEndian.Uint32(data[off+4:])),
				Open: data[off+8] != 0,
			}
			loadedDoors = append(loadedDoors, d)
		}
		m.grid = append([]byte{}, data[hs:hs+want]...)
		player.x = readFloat64(data, 26)
		player.y = readFloat64(data, 34)
		player.angle = readFloat64(data, 42)
		player.pitch = readFloat64(data, 50)
		player.camHeight = readFloat64(data, 58)
		m.fillEggs(rand.New(rand.NewSource(m.seed)))
		if ver == rmapVersion {
			off := hs + want
			for off+5 <= len(data) {
				typ := data[off]
				n := int(binary.LittleEndian.Uint32(data[off+1 : off+5]))
				off += 5
				if n < 0 || off+n > len(data) {
					break
				}
				payload := data[off : off+n]
				off += n
				switch typ {
				case chunkEggClaimed:
					if len(payload) == want {
						m.eggClaimed = append([]byte{}, payload...)
					}
				case chunkExplored:
					if len(payload) == want {
						m.explored = append([]byte{}, payload...)
					}
				case chunkShards:
					for i, b := range payload {
						if i < len(shards) {
							shards[i] = b != 0
						}
					}
				case chunkFOV:
					if len(payload) >= 8 {
						settings.FOV = readFloat64(payload, 0)
					}
				case chunkWallStyle:
					if len(payload) >= 4 {
						style := int(binary.LittleEndian.Uint32(payload))
						if style >= 0 && style < len(wallPalettes) {
							wallStyle = style
						}
					}
				case chunkMinimap:
					if len(payload) > 0 {
						settings.showMinimap = payload[0] != 0
					}
				case chunkEggIndices:
					if len(payload) == 4*want {
						m.egg = make([]int, want)
						for i := range m.egg {
							m.egg[i] = int(binary.LittleEndian.Uint32(payload[i*4:]))
						}
					}
				case chunkMedia:
					restoreMedia(payload)
				}
			}
		}
	case 0x01:
		if 22+want != len(data) {
			return fmt.Sprintf("存档数据不完整（预期 %d 字节，实际 %d）", 22+want, len(data)), 1
		}
		m.grid = append([]byte{}, data[22:]...)
		player.x = 1.5
		player.y = 1.5
		m.fillEggs(rand.New(rand.NewSource(m.seed)))
	default:
		return "存档版本不支持", 1
	}
	m.stairX, m.stairY = -1, -1
	for i, c := range m.grid {
		if c == 'S' {
			m.stairX, m.stairY = i%m.width, i/m.width
			break
		}
	}
	if len(m.explored) != len(m.grid) {
		m.explored = make([]byte, len(m.grid))
	}
	if len(m.eggClaimed) != len(m.grid) {
		m.eggClaimed = make([]byte, len(m.grid))
	}
	m.startX, m.startY = int(player.x), int(player.y)
	gameMap = *m
	doors = loadedDoors
	currentFloor = loadedFloor
	openMode = false
	doorBlock = nil
	fmtStr := "已载入 %s (%dx%d 楼层%d, 种子 %d)"
	if m.width == 200 {
		fmtStr = "已载入 %s (平地 %dx%d)"
	}
	return fmt.Sprintf(fmtStr, filepath.Base(p), m.width, m.height, currentFloor, m.seed), 0
}

func joinArgs(args []string) string {
	return strings.Join(args, " ")
}

func cmdFile(args []string) (string, int) {
	if len(args) < 1 {
		return "用法: file <路径>", 1
	}
	p := strings.Join(args, " ")
	f, err := os.Open(p)
	if err != nil {
		return "文件不存在: " + p, 1
	}
	defer f.Close()
	head := make([]byte, 22)
	n, _ := f.Read(head)
	if n >= 5 && string(head[:5]) == rmapMagic {
		if n >= 22 {
			w := binary.LittleEndian.Uint32(head[14:18])
			h := binary.LittleEndian.Uint32(head[18:22])
			return fmt.Sprintf("本游戏存档 (RAMAP)：%dx%d", w, h), 0
		}
		return "本游戏存档 (RAMAP)", 0
	}
	if n >= 4 && head[0] == 0x7f && string(head[1:4]) == "ELF" {
		return "ELF 可执行文件（不是游戏存档）", 0
	}
	return "未知文件（不是本游戏存档）", 0
}
