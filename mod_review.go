package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Unofficial player/developer playability reviews for mods. Stored as plain
// pipe-delimited lines under ~/mods/reviews.txt, never executed or evaluated.
type modReview struct {
	ID      string
	Score   int
	Comment string
	Date    string
	Author  string
}

func reviewsPath() string {
	root, err := modsRoot()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "reviews.txt")
}

func loadModReviews() []modReview {
	p := reviewsPath()
	if p == "" {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []modReview
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "|", 5)
		if len(parts) < 4 {
			continue
		}
		score, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || score < 1 || score > 5 {
			continue
		}
		author := ""
		if len(parts) == 5 {
			author = strings.TrimSpace(parts[4])
		}
		out = append(out, modReview{
			ID: strings.TrimSpace(parts[0]), Score: score,
			Comment: strings.TrimSpace(parts[2]), Date: strings.TrimSpace(parts[3]),
			Author: author,
		})
	}
	return out
}

func saveModReview(r modReview) error {
	p := reviewsPath()
	if p == "" {
		return fmt.Errorf("cannot resolve mods directory")
	}
	comment := strings.NewReplacer("|", "/", "\n", " ", "\r", " ").Replace(r.Comment)
	line := fmt.Sprintf("%s|%d|%s|%s|%s\n", r.ID, r.Score, comment, r.Date, r.Author)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line)
	return err
}

func cmdModRate(args []string) (string, int) {
	// args are the tail of `mod rate <id> <1-5> [comment]`
	if len(args) < 2 {
		return "Usage: mod rate <id> <1-5> [comment]", 1
	}
	id := args[0]
	if _, err := loadModInfo(id); err != nil {
		return err.Error(), 1
	}
	score, err := strconv.Atoi(args[1])
	if err != nil || score < 1 || score > 5 {
		return "Score must be an integer from 1 to 5", 1
	}
	comment := strings.Join(args[2:], " ")
	author := os.Getenv("USER")
	if author == "" {
		author = "player"
	}
	r := modReview{ID: id, Score: score, Comment: comment, Date: time.Now().Format("2006-01-02"), Author: author}
	if err := saveModReview(r); err != nil {
		return "Cannot save review: " + err.Error(), 1
	}
	return fmt.Sprintf("Rated %s %d/5 (unofficial player review saved)", id, score), 0
}

func cmdModReviews(args []string) (string, int) {
	reviews := loadModReviews()
	filter := ""
	if len(args) > 0 {
		filter = args[0]
	}
	var lines []string
	for _, r := range reviews {
		if filter != "" && r.ID != filter {
			continue
		}
		s := fmt.Sprintf("%s  %d/5  %s  %s", r.ID, r.Score, r.Date, r.Author)
		if r.Comment != "" {
			s += "  \"" + r.Comment + "\""
		}
		lines = append(lines, s)
	}
	if len(lines) == 0 {
		return "No mod reviews yet (use 'mod rate <id> <1-5> [comment]')", 0
	}
	return strings.Join(lines, "\n"), 0
}

func cmdModCommands(args []string) (string, int) {
	onlyEnabled := len(args) > 0 && args[0] == "enabled"
	var lines []string
	for _, m := range installedMods {
		if onlyEnabled && !m.Enabled {
			continue
		}
		names := modCommandNames(m)
		if len(names) == 0 {
			continue
		}
		execPath := modExecutablePath(m)
		state := "off"
		if m.Enabled {
			state = "on"
		}
		for _, name := range names {
			usage := firstNonEmpty(m.Init["usage"], m.Manifest["usage"])
			if usage == "" {
				usage = "[args]"
			}
			ready := "ready"
			if execPath == "" {
				ready = "executable missing: run 'mod build " + m.ID + " --yes'"
			}
			lines = append(lines, fmt.Sprintf("%-16s [%s/mod] %s %s  (%s)", name, state, name, usage, ready))
		}
	}
	// Layer-3 WASM commands registered by enabled plugins.
	for _, p := range loadedWasmPlugins {
		enabled := false
		for _, m := range installedMods {
			if m.ID == p.id && m.Enabled {
				enabled = true
				break
			}
		}
		if onlyEnabled && !enabled {
			continue
		}
		for name, wc := range p.commands {
			state := "off"
			if enabled {
				state = "on"
			}
			usage := firstNonEmpty(wc.Usage, "[args]")
			lines = append(lines, fmt.Sprintf("%-16s [%s/wasm] %s %s  (ready)", name, state, name, usage))
		}
	}
	// Also report runtime discoverability of enabled mod commands.
	if len(lines) == 0 {
		return "No mods declare commands", 0
	}
	sort.Strings(lines)
	return "Mod-declared commands (recognized by the command panel):\n" + strings.Join(lines, "\n"), 0
}

// modPlayabilityScore gives players and mod developers an objective, unofficial
// 0-100 quality indicator based on contract, assets, executable and reviews.
func modPlayabilityScore(m ModInfo) (int, []string) {
	score := 0
	var notes []string
	if err := modCompatibilityError(m); err != nil {
		notes = append(notes, "incompatible: "+err.Error())
	} else {
		score += 25
	}
	missing := 0
	for _, key := range []string{"wall", "floor", "ceiling", "egg", "music", "npcs", "wasm", "structures"} {
		if strings.TrimSpace(m.Init[key]) != "" && modResourcePath(m, key) == "" {
			missing++
		}
	}
	if missing == 0 {
		score += 15
	} else {
		notes = append(notes, fmt.Sprintf("%d resource(s) missing", missing))
	}
	if strings.EqualFold(m.Type, "map") {
		world := firstNonEmpty(m.Init["world"], m.Init["save"], m.Manifest["world"], m.Manifest["save"])
		if world != "" && (modRootAssetPath(m, world) != "" || modResourcePath(m, world) != "") {
			score += 10
		} else {
			notes = append(notes, "map save missing")
		}
	} else {
		score += 10
	}
	names := modCommandNames(m)
	if len(names) == 0 {
		score += 20
	} else if modExecutablePath(m) != "" {
		score += 20
	} else {
		notes = append(notes, "declared command has no executable; run mod build")
	}
	build := firstNonEmpty(m.Init["build"], m.Manifest["build"])
	if build != "" {
		score += 10
	} else {
		score += 5
	}
	avg, count := 0.0, 0
	for _, r := range loadModReviews() {
		if r.ID == m.ID {
			avg += float64(r.Score)
			count++
		}
	}
	if count > 0 {
		avg /= float64(count)
		score += int(avg / 5.0 * 20.0)
		notes = append(notes, fmt.Sprintf("player rating %.1f/5 (%d reviews)", avg, count))
	} else {
		score += 10
		notes = append(notes, "no player reviews yet")
	}
	if score > 100 {
		score = 100
	}
	return score, notes
}
