package parsers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type usageMetaStruct struct {
	PromptTokenCount        int64 `json:"promptTokenCount"`
	CandidatesTokenCount    int64 `json:"candidatesTokenCount"`
	CachedContentTokenCount int64 `json:"cachedContentTokenCount"`
	ThoughtsTokenCount      int64 `json:"thoughtsTokenCount"`
}

// ParseQwenAndGemini reads Qwen Code (~/.qwen/usage/*.jsonl & ~/.qwen/projects/*/chats/*.jsonl)
// and Gemini CLI (~/.gemini/tmp/*/chats/session-*.json).
func ParseQwenAndGemini(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	var events []model.UsageEvent
	detected := false

	// 1. Qwen Code
	qwenRoot := strings.TrimSpace(os.Getenv("QWEN_HOME"))
	if qwenRoot == "" {
		qwenRoot = filepath.Join(home, ".qwen")
	}
	if st, err := os.Stat(qwenRoot); err == nil && st.IsDir() {
		detected = true
		usageFiles, _ := filepath.Glob(filepath.Join(qwenRoot, "usage", "token-usage-*.jsonl"))
		chatFiles, _ := filepath.Glob(filepath.Join(qwenRoot, "projects", "*", "chats", "*.jsonl"))
		for _, fpath := range append(usageFiles, chatFiles...) {
			fst, err := os.Stat(fpath)
			if err != nil {
				continue
			}
			key := "qwen:" + fpath
			if cur, ok := cs.Get(key); ok && cur.Size == fst.Size() && cur.ModTimeNS == fst.ModTime().UnixNano() {
				continue
			}
			events = append(events, parseQwenJSONL(fpath, fst.ModTime().Unix())...)
			cs.Set(key, collector.FileCursor{Size: fst.Size(), ModTimeNS: fst.ModTime().UnixNano()})
		}
	}

	// 2. Gemini CLI
	gemRoot := filepath.Join(home, ".gemini", "tmp")
	if st, err := os.Stat(gemRoot); err == nil && st.IsDir() {
		detected = true
		sessFiles, _ := filepath.Glob(filepath.Join(gemRoot, "*", "chats", "session-*.json"))
		for _, fpath := range sessFiles {
			fst, err := os.Stat(fpath)
			if err != nil {
				continue
			}
			key := "gemini-cli:" + fpath
			if cur, ok := cs.Get(key); ok && cur.Size == fst.Size() && cur.ModTimeNS == fst.ModTime().UnixNano() {
				continue
			}
			events = append(events, parseGeminiSessionJSON(fpath, fst.ModTime().Unix())...)
			cs.Set(key, collector.FileCursor{Size: fst.Size(), ModTimeNS: fst.ModTime().UnixNano()})
		}
	}

	return events, nil, detected
}

func parseQwenJSONL(fpath string, fallbackTS int64) []model.UsageEvent {
	f, err := os.Open(fpath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var events []model.UsageEvent
	br := bufio.NewReaderSize(f, 128*1024)
	lineNo := 0
	for {
		lineBytes, err := br.ReadBytes('\n')
		if len(lineBytes) > 0 {
			lineNo++
			var rec struct {
				ID            string           `json:"id"`
				SessionID     string           `json:"sessionId"`
				Timestamp     any              `json:"timestamp"`
				Model         string           `json:"model"`
				UsageMetadata *usageMetaStruct `json:"usageMetadata"`
			}
			if json.Unmarshal(lineBytes, &rec) == nil && rec.UsageMetadata != nil {
				u := rec.UsageMetadata
				if u.PromptTokenCount+u.CandidatesTokenCount+u.ThoughtsTokenCount <= 0 {
					if err != nil {
						break
					}
					continue
				}
				ts := parseFlexibleTime(rec.Timestamp)
				if ts == 0 {
					ts = fallbackTS
				}
				mName := rec.Model
				if mName == "" {
					mName = "qwen3-coder-plus"
				}
				dispModel, prov := model.NormalizeModelAndProvider(mName, "alibaba")
				cr := clampZero(u.CachedContentTokenCount)
				dedup := rec.ID
				if dedup == "" {
					dedup = fmt.Sprintf("%s:%d", filepath.Base(fpath), lineNo)
				}
				events = append(events, model.UsageEvent{
					EventID:             model.HashEventID("qwen-code", dedup),
					Timestamp:           ts,
					Harness:             "qwen-code",
					Provider:            prov,
					Model:               dispModel,
					RawModel:            mName,
					UncachedInputTokens: clampZero(u.PromptTokenCount - cr),
					CacheReadTokens:     cr,
					OutputTokens:        clampZero(u.CandidatesTokenCount),
					ReasoningTokens:     clampZero(u.ThoughtsTokenCount),
					RequestCount:        1,
				})
			}
		}
		if err != nil {
			break
		}
	}
	return events
}

func parseGeminiSessionJSON(fpath string, fallbackTS int64) []model.UsageEvent {
	b, err := os.ReadFile(fpath)
	if err != nil {
		return nil
	}
	var sess struct {
		SessionID string `json:"sessionId"`
		Messages  []struct {
			ID        string `json:"id"`
			Timestamp any    `json:"timestamp"`
			Model     string `json:"model"`
			Tokens    *struct {
				Input    int64 `json:"input"`
				Output   int64 `json:"output"`
				Cached   int64 `json:"cached"`
				Thoughts int64 `json:"thoughts"`
			} `json:"tokens"`
			UsageMetadata *usageMetaStruct `json:"usageMetadata"`
		} `json:"messages"`
	}
	if json.Unmarshal(b, &sess) != nil {
		return nil
	}
	var events []model.UsageEvent
	for idx, m := range sess.Messages {
		var inTot, cr, out, reas int64
		if m.Tokens != nil {
			inTot = m.Tokens.Input
			cr = m.Tokens.Cached
			out = m.Tokens.Output
			reas = m.Tokens.Thoughts
		} else if m.UsageMetadata != nil {
			inTot = m.UsageMetadata.PromptTokenCount
			cr = m.UsageMetadata.CachedContentTokenCount
			out = m.UsageMetadata.CandidatesTokenCount
			reas = m.UsageMetadata.ThoughtsTokenCount
		} else {
			continue
		}
		if inTot+out+reas <= 0 {
			continue
		}
		ts := parseFlexibleTime(m.Timestamp)
		if ts == 0 {
			ts = fallbackTS
		}
		mName := m.Model
		if mName == "" {
			mName = "gemini-2.5-pro"
		}
		dispModel, prov := model.NormalizeModelAndProvider(mName, "google")
		dedup := m.ID
		if dedup == "" {
			dedup = fmt.Sprintf("%s:%d", filepath.Base(fpath), idx)
		}
		events = append(events, model.UsageEvent{
			EventID:             model.HashEventID("gemini-cli", dedup),
			Timestamp:           ts,
			Harness:             "gemini-cli",
			Provider:            prov,
			Model:               dispModel,
			RawModel:            mName,
			UncachedInputTokens: clampZero(inTot - cr),
			CacheReadTokens:     clampZero(cr),
			OutputTokens:        clampZero(out),
			ReasoningTokens:     clampZero(reas),
			RequestCount:        1,
		})
	}
	return events
}
