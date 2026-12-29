package siq

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

const (
	maxConversionSize  = 256 << 20
	maxConversionCache = 1 << 30
	conversionTimeout  = 45 * time.Second

	// No playlists, manifests, scripts, image sequences or device inputs.
	containers = "wav,mp3,flac,ogg,aac,ac3,aiff,ape,wv,opus,amr,mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,asf,avi,mpeg,mpegts,flv,rm"
)

var (
	// Release builds set this path relative to the running server. Only
	// development builds use the machine's PATH.
	bundledFFmpeg string
	conversions   = make(chan struct{}, 2)
	errConversion = errors.New("FFmpeg не смог преобразовать этот файл")
	errCache      = errors.New("Не удалось сохранить совместимую версию медиафайла")
)

func ffmpegPath() (string, error) {
	if bundledFFmpeg == "" {
		return exec.LookPath("ffmpeg")
	}
	server, err := os.Executable()
	if err != nil {
		return "", err
	}
	return exec.LookPath(filepath.Join(filepath.Dir(server), bundledFFmpeg))
}

// Compatible converts one local asset on demand. The original remains
// available to other players throughout conversion. Never call this for a
// remote URL: only random IDs assigned by the importer are accepted.
func (a *Archive) Compatible(id, kind string) (io.ReadSeekCloser, string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.z == nil {
		return nil, "", os.ErrClosed
	}
	m := a.media[id]
	if m == nil || m.kind != kind || (kind != "audio" && kind != "video") {
		return nil, "", os.ErrNotExist
	}
	ext := ".m4a"
	if kind == "video" {
		ext = ".mp4"
	}
	source := filepath.Join(a.dir, id)
	target := source + ext
	m.convertMu.Lock()
	defer m.convertMu.Unlock()
	if m.convertErr != nil {
		return nil, "", m.convertErr
	}
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		if err := a.convert(m, source, target); err != nil {
			return nil, "", err
		}
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, "", errCache
	}
	return f, "compatible" + ext, nil
}

func (a *Archive) convert(m *asset, source, target string) error {
	program, err := ffmpegPath()
	if err != nil {
		return errors.New("На компьютере ведущего не найден FFmpeg")
	}
	select {
	case conversions <- struct{}{}:
		defer func() { <-conversions }()
	default:
		return errors.New("FFmpeg занят другими файлами. Повторите через минуту")
	}

	// Reserve the full output allowance before starting a parallel job.
	var stored int64
	reserved := a.convertedBytes.Add(maxConversionSize)
	defer func() { a.convertedBytes.Add(stored - maxConversionSize) }()
	if reserved > maxConversionCache {
		return errors.New("Недостаточно места в кеше конвертации этого пака")
	}
	input, err := m.open(source)
	if err != nil {
		return errors.New("Не удалось извлечь медиафайл из пака")
	}
	defer input.Close()
	ctx, cancel := context.WithTimeout(context.Background(), conversionTimeout)
	defer cancel()

	args := ffmpegArgs(ctx, program, m.kind, target)
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin = input
	cmd.Env = []string{"LC_ALL=C"}
	if err := cmd.Run(); err != nil {
		os.Remove(target)
		// Avoid repeating a failed decode for every waiting client.
		m.convertErr = errConversion
		if ctx.Err() != nil {
			m.convertErr = errors.New("FFmpeg не успел обработать файл за 45 секунд")
		}
		return m.convertErr
	}
	info, err := os.Stat(target)
	if err != nil || info.Size() == 0 || info.Size() >= maxConversionSize {
		// FFmpeg can signal success when -fs truncated the output.
		os.Remove(target)
		m.convertErr = errors.New("Результат конвертации пуст или достиг лимита в 256 МиБ")
		return m.convertErr
	}
	stored = info.Size()
	return nil
}

func ffmpegArgs(ctx context.Context, program, kind, target string) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-n",
		"-max_alloc", "67108864", "-max_pixels", "16777216", "-threads", "2", "-filter_threads", "1",
		"-format_whitelist", containers,
	}
	// The fd protocol keeps stdin seekable for MP4s with a trailing index.
	// Older FFmpeg builds can still read sequential media via pipe:0.
	probe := exec.CommandContext(ctx, program, "-hide_banner", "-protocols")
	probe.Env = []string{"LC_ALL=C"}
	protocols, _ := probe.Output()
	if bytes.Contains(bytes.ReplaceAll(protocols, []byte("\r\n"), []byte("\n")), []byte("\n  fd\n")) {
		args = append(args, "-protocol_whitelist", "fd", "-fd", "0", "-i", "fd:")
	} else {
		args = append(args, "-protocol_whitelist", "pipe", "-i", "pipe:0")
	}
	args = append(args, "-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn")
	if kind == "video" {
		args = append(args, "-map", "0:V:0", "-map", "0:a:0?", "-c:v", "libx264",
			"-threads:v", "2", "-preset", "ultrafast", "-crf", "26", "-pix_fmt", "yuv420p",
			"-vf", "scale=w='min(1280,iw)':h='min(720,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2",
			"-f", "mp4")
	} else {
		args = append(args, "-map", "0:a:0", "-vn", "-f", "ipod")
	}
	return append(args, "-ac", "2", "-ar", "44100", "-c:a", "aac", "-b:a", "160k",
		"-movflags", "+faststart", "-fs", strconv.Itoa(maxConversionSize), target)
}
