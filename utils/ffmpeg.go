package utils

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ffmpegInput 校验传给 ffmpeg/ffprobe 的输入：
//   - 不得以 "-" 开头（防被解析成命令行选项，即选项注入）；
//   - URL 只允许 http/https（防 file:// 等协议读取本地文件——
//     输入来自接口返回的媒体地址，属于不可完全信任的外部数据）。
//     本地路径（ merged 分片、已下载文件）经 filepath.Clean 规整。
//
// exec.Command 不经 shell，此处防御的是 ffmpeg 自身的协议/选项语义。
func ffmpegInput(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("ffmpeg 输入为空")
	}
	if strings.HasPrefix(s, "-") {
		return "", fmt.Errorf("非法的 ffmpeg 输入参数: %q", s)
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return "", fmt.Errorf("不支持的输入协议: %q", s)
		}
		return s, nil
	}
	return filepath.Clean(s), nil
}

func runMergeCmd(cmd *exec.Cmd, paths []string, mergeFilePath string) error {
	return runMergeCmdContext(context.Background(), cmd, paths, mergeFilePath)
}

func runMergeCmdContext(ctx context.Context, cmd *exec.Cmd, paths []string, mergeFilePath string) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("%w\n%s", ctxErr, stderr.String())
		}
		return fmt.Errorf("%s\n%s", err, stderr.String())
	}

	if mergeFilePath != "" {
		os.Remove(mergeFilePath) // nolint
	}
	// remove parts
	for _, path := range paths {
		os.Remove(path) // nolint
	}
	return nil
}

// MergeAudio merge audio
func MergeAudio(paths []string, mergedFilePath string) error {
	return MergeAudioContext(context.Background(), paths, mergedFilePath)
}

// MergeAudioContext merge audio with a deadline/cancellation.
// ffmpeg 读 m3u8 时可能长时间卡在某个分片，调用方应传入带超时的 context。
func MergeAudioContext(ctx context.Context, paths []string, mergedFilePath string) error {
	cmds := []string{
		"-y",
	}
	for _, path := range paths {
		cmds = append(cmds, "-i", path)
	}
	cmds = append(cmds, "-c:v", "copy", mergedFilePath)
	return runMergeCmdContext(ctx, exec.CommandContext(ctx, "ffmpeg", cmds...), paths, "")
}

// MergeAudioAndVideo merge audio and video
func MergeAudioAndVideo(paths []string, mergedFilePath string) error {
	cmds := []string{
		"-y",
	}
	for _, path := range paths {
		in, err := ffmpegInput(path)
		if err != nil {
			return err
		}
		cmds = append(cmds, "-i", in)
	}
	out, err := ffmpegInput(mergedFilePath)
	if err != nil {
		return err
	}
	cmds = append(cmds, "-c:v", "copy", "-c:a", "copy", out)
	return runMergeCmd(exec.Command("ffmpeg", cmds...), paths, "")
}

// MergeToMP4 merges video parts to an MP4 file.
func MergeToMP4(paths []string, mergedFilePath string, filename string) error {
	mergeFilePath := filename + ".txt" // merge list file should be in the current directory
	// write ffmpeg input file list
	mergeFile, _ := os.Create(mergeFilePath)
	for _, path := range paths {
		_, _ = mergeFile.Write([]byte(fmt.Sprintf("file '%s'\n", path))) // nolint
	}
	err := mergeFile.Close() // nolint
	if err != nil {
		return err
	}

	cmd := exec.Command(
		"ffmpeg", "-y", "-f", "concat", "-safe", "-1",
		"-i", mergeFilePath, "-c", "copy", "-bsf:a", "aac_adtstoasc", mergedFilePath,
	)
	return runMergeCmd(cmd, paths, mergeFilePath)
}

// ProbeDuration returns the media duration in seconds using ffprobe.
func ProbeDuration(filePath string) (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	out, err := exec.CommandContext(
		ctx,
		"ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		filePath,
	).Output()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, fmt.Errorf("ffprobe timed out: %w", ctxErr)
		}
		return 0, err
	}

	raw := strings.TrimSpace(string(out))
	if raw == "" || raw == "N/A" {
		return 0, fmt.Errorf("ffprobe returned no duration")
	}
	duration, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ffprobe duration %q: %w", raw, err)
	}
	return duration, nil
}
