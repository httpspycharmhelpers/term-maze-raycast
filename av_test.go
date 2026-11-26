package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func ffmpegOrSkip(t *testing.T) {
	t.Helper()
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skipf("%s not found; skipping mp4 integration test", b)
		}
	}
}

func TestMp4Ffmpeg(t *testing.T) {
	ffmpegOrSkip(t)
	dir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", dir)
	defer os.Setenv("HOME", oldHome)
	defer func() { videos = nil; wallImages = nil }()

	mp4 := filepath.Join(dir, "sample.mp4")
	// Generate a 1-second sample with ffmpeg: short video source + sine audio, H.264 (software encoder) + AAC
	cmd := exec.Command("ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=64x48:rate=12:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-y", mp4)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg sample generation failed (%v): %s", err, out)
	}

	// probe directly
	ffprobe, _ := exec.LookPath("ffprobe")
	info, err := probeVideo(ffprobe, mp4)
	if err != nil {
		t.Fatalf("probeVideo failed: %v", err)
	}
	if info.Width <= 0 || info.Height <= 0 {
		t.Fatalf("could not detect dimensions: %+v", info)
	}
	if !info.HasAudioStream {
		t.Fatalf("sample should contain an audio track")
	}

	frames, fps, hasAudio, err := mp4ToFrames(mp4)
	if err != nil {
		t.Fatalf("mp4ToFrames failed: %v", err)
	}
	if fps < 1 || fps > 12 {
		t.Fatalf("fps should be in 1..12, got %d", fps)
	}
	if len(frames) < 5 {
		t.Fatalf("1s/12fps should extract at least 5 frames, got %d", len(frames))
	}
	if !hasAudio {
		t.Fatalf("audio track should be detected")
	}
	for i, fr := range frames {
		if fr.H == 0 || fr.W == 0 {
			t.Fatalf("frame %d has invalid dimensions", i)
		}
		if fr.Colors == nil || len(fr.Colors) != fr.H {
			t.Fatalf("frame %d has no color data", i)
		}
		for r := 0; r < fr.H; r++ {
			if len(fr.Colors[r]) != fr.W {
				t.Fatalf("frame %d row %d has wrong color width", i, r)
			}
		}
	}

	// Place and play through the command pipeline (audio is started by startAudio; no player should still be fine)
	msg, code := cmdVideo([]string{"play", "sample.mp4", "2", "2"})
	if code != 0 {
		t.Fatalf("video play mp4 failed: %s", msg)
	}
	if len(videos) != 1 || videos[0].FPS == 0 || len(videos[0].Frames) < 5 {
		t.Fatalf("mp4 playback registration is invalid: %+v", videos)
	}
	_, code = cmdVideo([]string{"stop", "1"})
	if code != 0 {
		t.Fatalf("stop failed")
	}
}
