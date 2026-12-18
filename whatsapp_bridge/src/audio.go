package main

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func isAudioCandidate(ext, baseMime, filename string) bool {
	ext = strings.ToLower(strings.TrimSpace(ext))
	baseMime = strings.ToLower(strings.TrimSpace(strings.Split(baseMime, ";")[0]))
	fname := strings.ToLower(strings.TrimSpace(filename))
	switch ext {
	case ".ogg", ".opus", ".webm", ".mp3", ".m4a", ".wav", ".aac", ".amr", ".flac":
		return true
	}
	if strings.HasPrefix(baseMime, "audio/") {
		return true
	}
	if baseMime == "video/webm" && strings.HasPrefix(fname, "voice") {
		return true
	}
	return false
}

func defaultExtForMime(mimeType string) string {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	switch base {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "audio/ogg":
		return ".ogg"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "audio/webm":
		return ".webm"
	case "application/pdf":
		return ".pdf"
	default:
		if exts, _ := mime.ExtensionsByType(base); len(exts) > 0 {
			return exts[0]
		}
		return ".bin"
	}
}

func effectiveMediaDir(cfg AppConfig, storeDir string) string {
	dl := strings.TrimSpace(cfg.MediaDownloadPath)
	if dl != "" && !hasPathPrefix(dl, "/config/www") {
		return dl
	}
	if strings.TrimSpace(storeDir) != "" {
		return filepath.Join(storeDir, "media")
	}
	return ""
}

func saveMediaToCache(dir, msgID, origFilename, mimeType, defaultExt string, data []byte) (string, string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" || hasPathPrefix(dir, "/config/www") {
		return "", "", fmt.Errorf("invalid media cache directory")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", fmt.Errorf("create media dir %s: %w", dir, err)
	}
	ext := filepath.Ext(origFilename)
	if ext == "" && mimeType != "" {
		base := strings.Split(mimeType, ";")[0]
		if exts, _ := mime.ExtensionsByType(base); len(exts) > 0 {
			ext = exts[0]
		}
	}
	if ext == "" {
		ext = defaultExt
	}
	if ext == "" {
		ext = ".bin"
	}
	cleanID := safeIDRe.ReplaceAllString(msgID, "_")
	if cleanID == "" {
		cleanID = fmt.Sprintf("msg_%d", time.Now().UnixNano())
	}
	outName := fmt.Sprintf("%d_%s%s", time.Now().Unix(), cleanID, ext)
	if origFilename != "" {
		base := safeIDRe.ReplaceAllString(strings.TrimSuffix(filepath.Base(origFilename), ext), "_")
		if len(base) > 40 {
			base = base[:40]
		}
		if base != "" {
			outName = fmt.Sprintf("%d_%s_%s%s", time.Now().Unix(), cleanID, base, ext)
		}
	}
	outPath := filepath.Join(dir, outName)
	if err := os.WriteFile(outPath, data, 0644); err != nil {
		return "", "", fmt.Errorf("write media file %s: %w", outPath, err)
	}
	return filepath.ToSlash(outPath), outName, nil
}

func pruneExpiredMedia(dir string, retentionDays int) int {
	dir = strings.TrimSpace(dir)
	if retentionDays <= 0 || dir == "" {
		return 0
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	cutoff := time.Now().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		low := strings.ToLower(name)
		if strings.HasSuffix(low, ".db") || strings.HasSuffix(low, ".json") {
			continue
		}
		info, ierr := entry.Info()
		if ierr != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if os.Remove(filepath.Join(dir, name)) == nil {
				removed++
			}
		}
	}
	return removed
}

func transcodeWithFFmpeg(ctx context.Context, input []byte, inputExt string, outputExt string, argsFn func(inPath, outPath string) []string) ([]byte, error) {
	if len(input) == 0 {
		return nil, fmt.Errorf("empty audio input")
	}
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("ffmpeg unavailable: %w", err)
	}
	safeInExt := strings.ToLower(strings.TrimSpace(inputExt))
	if safeInExt == "" || !strings.HasPrefix(safeInExt, ".") || len(safeInExt) > 8 {
		safeInExt = ".bin"
	}
	inFile, err := os.CreateTemp("", "wa-in-*"+safeInExt)
	if err != nil {
		return nil, fmt.Errorf("temp input file: %w", err)
	}
	inPath := inFile.Name()
	defer os.Remove(inPath)

	if _, err := inFile.Write(input); err != nil {
		_ = inFile.Close()
		return nil, fmt.Errorf("write temp input: %w", err)
	}
	if err := inFile.Close(); err != nil {
		return nil, err
	}

	outFile, err := os.CreateTemp("", "wa-out-*"+outputExt)
	if err != nil {
		return nil, fmt.Errorf("temp output file: %w", err)
	}
	outPath := outFile.Name()
	_ = outFile.Close()
	defer os.Remove(outPath)

	tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(tctx, ffmpegPath, argsFn(inPath, outPath)...)
	outLog, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return nil, fmt.Errorf("ffmpeg failed: %v (%s)", runErr, strings.TrimSpace(string(outLog)))
	}
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("read transcoded output: %w", err)
	}
	if len(outBytes) == 0 {
		return nil, fmt.Errorf("ffmpeg produced empty output")
	}
	return outBytes, nil
}

func transcodeToOggOpus(ctx context.Context, input []byte, inputExt string) ([]byte, error) {
	return transcodeWithFFmpeg(ctx, input, inputExt, ".ogg", func(inPath, outPath string) []string {
		return []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-i", inPath,
			"-vn", "-c:a", "libopus", "-b:a", "48k", "-ac", "1", "-ar", "48000",
			"-application", "voip", "-f", "ogg", outPath,
		}
	})
}

func transcodeToMP3(ctx context.Context, input []byte, inputExt string) ([]byte, error) {
	return transcodeWithFFmpeg(ctx, input, inputExt, ".mp3", func(inPath, outPath string) []string {
		return []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-i", inPath,
			"-vn", "-c:a", "libmp3lame", "-b:a", "64k", "-ac", "1",
			"-f", "mp3", outPath,
		}
	})
}

type MediaDownloadMeta struct {
	Kind          string `json:"kind"`
	URL           string `json:"url,omitempty"`
	DirectPath    string `json:"direct_path,omitempty"`
	MediaKey      []byte `json:"media_key,omitempty"`
	FileEncSHA256 []byte `json:"file_enc_sha256,omitempty"`
	FileSHA256    []byte `json:"file_sha256,omitempty"`
	FileLength    uint64 `json:"file_length,omitempty"`
	Mimetype      string `json:"mimetype,omitempty"`
	Filename      string `json:"filename,omitempty"`
	PTT           bool   `json:"ptt,omitempty"`
	Seconds       uint32 `json:"seconds,omitempty"`
}

func extractMediaDownloadMeta(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	var meta MediaDownloadMeta
	switch {
	case msg.GetImageMessage() != nil:
		m := msg.GetImageMessage()
		meta = MediaDownloadMeta{
			Kind: "image", URL: m.GetURL(), DirectPath: m.GetDirectPath(),
			MediaKey: m.GetMediaKey(), FileEncSHA256: m.GetFileEncSHA256(),
			FileSHA256: m.GetFileSHA256(), FileLength: m.GetFileLength(),
			Mimetype: m.GetMimetype(),
		}
	case msg.GetVideoMessage() != nil:
		m := msg.GetVideoMessage()
		meta = MediaDownloadMeta{
			Kind: "video", URL: m.GetURL(), DirectPath: m.GetDirectPath(),
			MediaKey: m.GetMediaKey(), FileEncSHA256: m.GetFileEncSHA256(),
			FileSHA256: m.GetFileSHA256(), FileLength: m.GetFileLength(),
			Mimetype: m.GetMimetype(), Seconds: m.GetSeconds(),
		}
	case msg.GetAudioMessage() != nil:
		m := msg.GetAudioMessage()
		meta = MediaDownloadMeta{
			Kind: "audio", URL: m.GetURL(), DirectPath: m.GetDirectPath(),
			MediaKey: m.GetMediaKey(), FileEncSHA256: m.GetFileEncSHA256(),
			FileSHA256: m.GetFileSHA256(), FileLength: m.GetFileLength(),
			Mimetype: m.GetMimetype(), PTT: m.GetPTT(), Seconds: m.GetSeconds(),
		}
	case msg.GetDocumentMessage() != nil:
		m := msg.GetDocumentMessage()
		meta = MediaDownloadMeta{
			Kind: "document", URL: m.GetURL(), DirectPath: m.GetDirectPath(),
			MediaKey: m.GetMediaKey(), FileEncSHA256: m.GetFileEncSHA256(),
			FileSHA256: m.GetFileSHA256(), FileLength: m.GetFileLength(),
			Mimetype: m.GetMimetype(), Filename: m.GetFileName(),
		}
	case msg.GetStickerMessage() != nil:
		m := msg.GetStickerMessage()
		meta = MediaDownloadMeta{
			Kind: "sticker", URL: m.GetURL(), DirectPath: m.GetDirectPath(),
			MediaKey: m.GetMediaKey(), FileEncSHA256: m.GetFileEncSHA256(),
			FileSHA256: m.GetFileSHA256(), FileLength: m.GetFileLength(),
			Mimetype: m.GetMimetype(),
		}
	default:
		return ""
	}
	if len(meta.MediaKey) == 0 && strings.TrimSpace(meta.DirectPath) == "" && strings.TrimSpace(meta.URL) == "" {
		return ""
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return ""
	}
	return string(b)
}

func buildDownloadableFromMeta(rawJSON string) (whatsmeow.DownloadableMessage, MediaDownloadMeta, error) {
	var meta MediaDownloadMeta
	if err := json.Unmarshal([]byte(rawJSON), &meta); err != nil {
		return nil, meta, fmt.Errorf("invalid media_meta_json: %w", err)
	}
	var urlPtr, directPtr, mimePtr *string
	if meta.URL != "" {
		urlPtr = proto.String(meta.URL)
	}
	if meta.DirectPath != "" {
		directPtr = proto.String(meta.DirectPath)
	}
	if meta.Mimetype != "" {
		mimePtr = proto.String(meta.Mimetype)
	}
	var lenPtr *uint64
	if meta.FileLength > 0 {
		lenPtr = proto.Uint64(meta.FileLength)
	}

	switch meta.Kind {
	case "image":
		return &waE2E.ImageMessage{
			URL: urlPtr, DirectPath: directPtr, MediaKey: meta.MediaKey,
			FileEncSHA256: meta.FileEncSHA256, FileSHA256: meta.FileSHA256,
			FileLength: lenPtr, Mimetype: mimePtr,
		}, meta, nil
	case "video":
		return &waE2E.VideoMessage{
			URL: urlPtr, DirectPath: directPtr, MediaKey: meta.MediaKey,
			FileEncSHA256: meta.FileEncSHA256, FileSHA256: meta.FileSHA256,
			FileLength: lenPtr, Mimetype: mimePtr, Seconds: proto.Uint32(meta.Seconds),
		}, meta, nil
	case "audio":
		return &waE2E.AudioMessage{
			URL: urlPtr, DirectPath: directPtr, MediaKey: meta.MediaKey,
			FileEncSHA256: meta.FileEncSHA256, FileSHA256: meta.FileSHA256,
			FileLength: lenPtr, Mimetype: mimePtr, PTT: proto.Bool(meta.PTT),
			Seconds: proto.Uint32(meta.Seconds),
		}, meta, nil
	case "document":
		var fnPtr *string
		if meta.Filename != "" {
			fnPtr = proto.String(meta.Filename)
		}
		return &waE2E.DocumentMessage{
			URL: urlPtr, DirectPath: directPtr, MediaKey: meta.MediaKey,
			FileEncSHA256: meta.FileEncSHA256, FileSHA256: meta.FileSHA256,
			FileLength: lenPtr, Mimetype: mimePtr, FileName: fnPtr,
		}, meta, nil
	case "sticker":
		return &waE2E.StickerMessage{
			URL: urlPtr, DirectPath: directPtr, MediaKey: meta.MediaKey,
			FileEncSHA256: meta.FileEncSHA256, FileSHA256: meta.FileSHA256,
			FileLength: lenPtr, Mimetype: mimePtr,
		}, meta, nil
	default:
		return nil, meta, fmt.Errorf("unsupported media kind %q", meta.Kind)
	}
}
