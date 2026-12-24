package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func analyzeOggOpus(oggData []byte) (uint32, []byte) {
	waveform := make([]byte, 64)
	for i := range waveform {
		pos := float64(i) / 64.0
		val := 35.0*math.Sin(pos*math.Pi*8) + 30.0 + float64((i*17)%30)
		if val > 100 {
			val = 100
		}
		waveform[i] = byte(val)
	}

	// Parse OggS container pages sequentially to extract highest granule_position (@ 48 kHz Opus clock).
	var maxGranule uint64
	offset := 0
	for offset+27 <= len(oggData) {
		if string(oggData[offset:offset+4]) != "OggS" {
			break
		}
		granule := binary.LittleEndian.Uint64(oggData[offset+6 : offset+14])
		if granule != math.MaxUint64 && granule > maxGranule {
			maxGranule = granule
		}
		numSeg := int(oggData[offset+26])
		headerLen := 27 + numSeg
		if offset+headerLen > len(oggData) {
			break
		}
		bodyLen := 0
		for i := 0; i < numSeg; i++ {
			bodyLen += int(oggData[offset+27+i])
		}
		if offset+headerLen+bodyLen > len(oggData) {
			break
		}
		offset += headerLen + bodyLen
	}

	if maxGranule > 0 {
		sec := uint32(math.Round(float64(maxGranule) / 48000.0))
		if sec < 1 {
			sec = 1
		}
		if sec > 3600 {
			sec = 3600
		}
		return sec, waveform
	}

	if len(oggData) > 4 && string(oggData[:4]) == "OggS" {
		sec := uint32(len(oggData) / 2000)
		if sec < 1 {
			sec = 5
		}
		return sec, waveform
	}
	return 15, waveform
}

func maybeSimulateTyping(ctx context.Context, cli *whatsmeow.Client, jid types.JID, isAudio, enabled bool) {
	if !enabled || cli == nil || jid.Server == types.NewsletterServer {
		return
	}
	mediaType := types.ChatPresenceMediaText
	if isAudio {
		mediaType = types.ChatPresenceMediaAudio
	}
	_ = cli.SendChatPresence(ctx, jid, types.ChatPresenceComposing, mediaType)
	delay := 900 + rand.Intn(900)
	timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
	select {
	case <-ctx.Done():
		timer.Stop()
	case <-timer.C:
	}
	_ = cli.SendChatPresence(ctx, jid, types.ChatPresencePaused, mediaType)
}

type BroadcastTargetResult struct {
	Target    string `json:"target"`
	OK        bool   `json:"ok"`
	MessageID string `json:"message_id,omitempty"`
	ChatJID   string `json:"chat_jid,omitempty"`
	Error     string `json:"error,omitempty"`
}

type BroadcastJob struct {
	ID         string                  `json:"job_id"`
	AccountID  string                  `json:"account_id"`
	Status     string                  `json:"status"` // queued | running | completed | failed
	Total      int                     `json:"total"`
	Sent       int                     `json:"sent"`
	Failed     int                     `json:"failed"`
	Results    []BroadcastTargetResult `json:"results"`
	CreatedAt  string                  `json:"created_at"`
	FinishedAt string                  `json:"finished_at,omitempty"`
}

type queuedBroadcast struct {
	jobID     string
	targets   []string
	message   string
	filename  string
	mimeType  string
	mediaData []byte
	opts      SendOptions
	delayMs   int
}

type BroadcastQueue struct {
	mu      sync.RWMutex
	mgr     *BridgeManager
	jobs    map[string]*BroadcastJob
	order   []string
	ch      chan queuedBroadcast
	stopCh  chan struct{}
	stopped bool
}

func NewBroadcastQueue(mgr *BridgeManager) *BroadcastQueue {
	q := &BroadcastQueue{
		mgr:    mgr,
		jobs:   make(map[string]*BroadcastJob),
		order:  make([]string, 0, 64),
		ch:     make(chan queuedBroadcast, 32),
		stopCh: make(chan struct{}),
	}
	go q.worker()
	return q
}

func (q *BroadcastQueue) Close() {
	q.mu.Lock()
	if q.stopped {
		q.mu.Unlock()
		return
	}
	q.stopped = true
	close(q.stopCh)
	q.mu.Unlock()
}

func (q *BroadcastQueue) saveJob(job *BroadcastJob) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, exists := q.jobs[job.ID]; !exists {
		q.order = append(q.order, job.ID)
		for len(q.order) > 50 {
			oldest := q.order[0]
			q.order = q.order[1:]
			delete(q.jobs, oldest)
		}
	}
	q.jobs[job.ID] = job
}

func (q *BroadcastQueue) GetJob(id string) (*BroadcastJob, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	j, ok := q.jobs[id]
	if !ok {
		return nil, false
	}
	cp := *j
	cp.Results = append([]BroadcastTargetResult(nil), j.Results...)
	return &cp, true
}

func (q *BroadcastQueue) ListJobs() []*BroadcastJob {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]*BroadcastJob, 0, len(q.order))
	for i := len(q.order) - 1; i >= 0; i-- {
		if j, ok := q.jobs[q.order[i]]; ok {
			cp := *j
			cp.Results = append([]BroadcastTargetResult(nil), j.Results...)
			out = append(out, &cp)
		}
	}
	return out
}

func (q *BroadcastQueue) runJob(ctx context.Context, item queuedBroadcast) *BroadcastJob {
	q.mu.Lock()
	job := q.jobs[item.jobID]
	if job != nil {
		job.Status = "running"
	}
	q.mu.Unlock()

	results := make([]BroadcastTargetResult, 0, len(item.targets))
	sentCount := 0
	failedCount := 0

	for idx, target := range item.targets {
		if idx > 0 {
			base := float64(item.delayMs)
			if base < 250 {
				base = 250
			}
			// +-40% randomized jitter
			factor := 0.6 + rand.Float64()*0.8
			wait := time.Duration(base*factor) * time.Millisecond
			select {
			case <-ctx.Done():
				break
			case <-time.After(wait):
			}
		}

		jid, _, err := q.mgr.ResolveTarget(ctx, target, "", "", "")
		if err != nil {
			failedCount++
			results = append(results, BroadcastTargetResult{
				Target: target,
				OK:     false,
				Error:  err.Error(),
			})
			continue
		}

		res := q.mgr.sendMediaBytes(ctx, jid, item.message, item.filename, item.mimeType, item.mediaData, item.opts)
		if res.OK {
			sentCount++
			results = append(results, BroadcastTargetResult{
				Target:    target,
				OK:        true,
				MessageID: res.MessageID,
				ChatJID:   res.ChatJID,
			})
		} else {
			failedCount++
			results = append(results, BroadcastTargetResult{
				Target: target,
				OK:     false,
				Error:  res.Details,
			})
		}
	}

	status := "completed"
	if sentCount == 0 && failedCount > 0 {
		status = "failed"
	}
	finished := time.Now().UTC().Format(time.RFC3339)

	q.mu.Lock()
	job = q.jobs[item.jobID]
	if job != nil {
		job.Status = status
		job.Sent = sentCount
		job.Failed = failedCount
		job.Results = results
		job.FinishedAt = finished
	}
	cp := *job
	cp.Results = append([]BroadcastTargetResult(nil), results...)
	q.mu.Unlock()

	if q.mgr.hub != nil {
		q.mgr.hub.Broadcast("broadcast_done", q.mgr.AccountID(), &cp)
	}
	if q.mgr.meta != nil {
		_ = q.mgr.meta.RecordEvent(q.mgr.AccountID(), "broadcast_done", &cp)
	}
	return &cp
}

func (q *BroadcastQueue) worker() {
	for {
		select {
		case <-q.stopCh:
			return
		case item := <-q.ch:
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			q.runJob(ctx, item)
			cancel()
		}
	}
}

func (m *BridgeManager) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	var req struct {
		Targets       []string `json:"targets"`
		Message       string   `json:"message"`
		MediaURL      string   `json:"media_url"`
		MediaPath     string   `json:"media_path"`
		MediaBase64   string   `json:"media_base64"`
		Filename      string   `json:"filename"`
		Mentions      []string `json:"mentions"`
		GifPlayback   bool     `json:"gif_playback"`
		ViewOnce      bool     `json:"view_once"`
		Typing        *bool    `json:"typing"`
		Expiration    uint32   `json:"expiration"`
		BroadcastDelay int     `json:"broadcast_delay_ms"`
		Sync          bool     `json:"sync"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
		return
	}

	var cleanTargets []string
	for _, t := range req.Targets {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			cleanTargets = append(cleanTargets, trimmed)
		}
	}
	if len(cleanTargets) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "targets list must not be empty"})
		return
	}
	if strings.TrimSpace(req.Message) == "" && strings.TrimSpace(req.MediaURL) == "" && strings.TrimSpace(req.MediaPath) == "" && strings.TrimSpace(req.MediaBase64) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "message, media_url, media_path, or media_base64 is required"})
		return
	}

	mediaData, mimeType, filename, err := m.loadOutboundMediaWithBase64(req.MediaURL, req.MediaPath, req.MediaBase64, req.Filename)
	if err != nil {
		code := http.StatusBadGateway
		if strings.Contains(err.Error(), "media_base64") || strings.Contains(err.Error(), "Invalid media_url") || strings.Contains(err.Error(), "allowed directories") || strings.Contains(err.Error(), "limit") {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	m.mu.RLock()
	delayMs := m.cfg.BroadcastDelayMs
	m.mu.RUnlock()
	if req.BroadcastDelay >= 250 && req.BroadcastDelay <= 15000 {
		delayMs = req.BroadcastDelay
	}

	jobID := fmt.Sprintf("bc_%d_%04d", time.Now().UnixMilli(), rand.Intn(10000))
	job := &BroadcastJob{
		ID:        jobID,
		AccountID: m.AccountID(),
		Status:    "queued",
		Total:     len(cleanTargets),
		Results:   []BroadcastTargetResult{},
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	m.bcast.saveJob(job)

	item := queuedBroadcast{
		jobID:     jobID,
		targets:   cleanTargets,
		message:   req.Message,
		filename:  filename,
		mimeType:  mimeType,
		mediaData: mediaData,
		opts: SendOptions{
			Mentions:    req.Mentions,
			GifPlayback: req.GifPlayback,
			ViewOnce:    req.ViewOnce,
			Typing:      req.Typing,
			Expiration:  req.Expiration,
		},
		delayMs: delayMs,
	}

	if req.Sync && len(cleanTargets) <= 5 {
		resJob := m.bcast.runJob(r.Context(), item)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":     resJob.Sent > 0 || resJob.Failed == 0,
			"job_id": resJob.ID,
			"job":    resJob,
		})
		return
	}

	select {
	case m.bcast.ch <- item:
		writeJSON(w, http.StatusAccepted, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"job_id":     jobID,
			"queued":     len(cleanTargets),
		})
	default:
		writeJSON(w, http.StatusTooManyRequests, map[string]interface{}{"ok": false, "details": "broadcast queue is full"})
	}
}

func (m *BridgeManager) handleJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
	if id != "" && r.URL.Path != "/api/jobs" && r.URL.Path != "/api/jobs/" {
		job, ok := m.bcast.GetJob(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "job not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "job": job})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "jobs": m.bcast.ListJobs()})
}
