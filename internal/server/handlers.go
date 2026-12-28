package server

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/template"

	"loom_trace/internal/model"
)

//go:embed templates/*
var templateFS embed.FS

type Config struct {
	ListenAddr    string
	DataDir       string
	AgentBinDir   string
	PublicBaseURL string
	AdminPasscode string
	WebFS         fs.FS
}

type Server struct {
	cfg   Config
	store *Store
	auth  *AuthManager
	mux   *http.ServeMux
}

func NewServer(cfg Config, store *Store) *Server {
	s := &Server{
		cfg:   cfg,
		store: store,
		auth:  NewAuthManager(cfg.AdminPasscode),
		mux:   http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// CORS headers for Web & Mini Program & local dev
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Content-Encoding")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.handleHealth)
	s.mux.HandleFunc("/install.sh", s.handleInstallScript("install.sh.tmpl", "text/x-shellscript; charset=utf-8"))
	s.mux.HandleFunc("/install.ps1", s.handleInstallScript("install.ps1.tmpl", "text/plain; charset=utf-8"))
	s.mux.HandleFunc("/dl/", s.handleDownloadAgent)

	// Auth
	s.mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("/api/v1/auth/check", s.handleAuthCheck)

	// Dashboard & Quotas
	s.mux.HandleFunc("/api/v1/dashboard", s.requireAdmin(s.handleDashboard))
	s.mux.HandleFunc("/api/v1/quotas/rules", s.requireAdmin(s.handleQuotaRules))
	s.mux.HandleFunc("/api/v1/quotas/rules/", s.requireAdmin(s.handleQuotaRuleByID))

	// Devices & Pairing
	s.mux.HandleFunc("/api/v1/devices", s.requireAdmin(s.handleListDevices))
	s.mux.HandleFunc("/api/v1/devices/", s.requireAdmin(s.handleDeviceByID))
	s.mux.HandleFunc("/api/v1/devices/pair/create", s.requireAdmin(s.handleCreatePairCode))
	s.mux.HandleFunc("/api/v1/devices/pair/approve", s.requireAdmin(s.handleApprovePairCode))
	s.mux.HandleFunc("/api/v1/devices/pair/request", s.handleRequestPairCode)
	s.mux.HandleFunc("/api/v1/devices/pair/claim", s.handleClaimPairCode)

	// Agent ingestion
	s.mux.HandleFunc("/api/v1/ingest", s.handleIngest)

	// Embedded Web SPA fallback
	s.mux.HandleFunc("/", s.handleWebSPA)
}

func (s *Server) publicBaseURL(r *http.Request) string {
	if s.cfg.PublicBaseURL != "" {
		return strings.TrimRight(s.cfg.PublicBaseURL, "/")
	}
	scheme := r.Header.Get("X-Forwarded-Proto")
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	prefix := strings.TrimRight(r.Header.Get("X-Forwarded-Prefix"), "/")
	return fmt.Sprintf("%s://%s%s", scheme, r.Host, prefix)
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := extractBearer(r)
		if !s.auth.VerifyAdminToken(tok) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func extractBearer(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"alloc_mb":   float64(m.Alloc) / 1024 / 1024,
		"sys_mb":     float64(m.Sys) / 1024 / 1024,
		"db_size_kb": s.store.DBSizeKB(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Passcode string `json:"passcode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	if !s.auth.VerifyPasscode(strings.TrimSpace(req.Passcode)) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "口令错误"})
		return
	}
	tok, exp := s.auth.IssueAdminToken()
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_at": exp,
	})
}

func (s *Server) handleAuthCheck(w http.ResponseWriter, r *http.Request) {
	ok := s.auth.VerifyAdminToken(extractBearer(r))
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tz := 480
	if v, err := strconv.Atoi(q.Get("tz")); err == nil && v >= -720 && v <= 840 {
		tz = v
	}
	incEst := q.Get("include_estimated") != "0"

	params := DashboardParams{
		Range:            defaultStr(q.Get("range"), "30d"),
		StartDate:        q.Get("start"),
		EndDate:          q.Get("end"),
		Granularity:      q.Get("granularity"),
		GroupBy:          defaultStr(q.Get("group_by"), "model"),
		Devices:          splitCSV(q.Get("devices")),
		Harnesses:        splitCSV(q.Get("harnesses")),
		Models:           splitCSV(q.Get("models")),
		IncludeEstimated: incEst,
		TZOffsetMin:      tz,
		DrillDate:        q.Get("drill_date"),
	}

	resp, err := s.store.QueryDashboard(params)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	devs, err := s.store.ListDevices()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devs})
}

func (s *Server) handleDeviceByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/devices/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid device id"})
		return
	}
	switch r.Method {
	case http.MethodDelete:
		if err := s.store.DeleteDevice(id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodPut:
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid name"})
			return
		}
		if err := s.store.RenameDevice(id, body.Name); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleCreatePairCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	code, exp, err := s.store.CreateAdminPairCode(req.Name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	base := s.publicBaseURL(r)
	unixCmd := fmt.Sprintf("curl -fsSL %s/install.sh | sh -s -- --pair %s", base, code)
	winCmd := fmt.Sprintf("$env:LOOM_PAIR='%s'; irm %s/install.ps1 | iex", code, base)
	if strings.TrimSpace(req.Name) != "" {
		safeName := strings.ReplaceAll(strings.TrimSpace(req.Name), "'", "")
		unixCmd += fmt.Sprintf(" --name '%s'", safeName)
		winCmd = fmt.Sprintf("$env:LOOM_PAIR='%s'; $env:LOOM_NAME='%s'; irm %s/install.ps1 | iex", code, safeName, base)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":        code,
		"expires_at":  exp,
		"unix_cmd":    unixCmd,
		"windows_cmd": winCmd,
		"server_url":  base,
	})
}

func (s *Server) handleRequestPairCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Hostname string `json:"hostname"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	code, exp, err := s.store.RequestDevicePairCode(req.Hostname)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":       code,
		"expires_at": exp,
	})
}

func (s *Server) handleApprovePairCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	if err := s.store.ApproveDevicePairCode(req.Code); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleClaimPairCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Code         string `json:"code"`
		Name         string `json:"name"`
		Hostname     string `json:"hostname"`
		OS           string `json:"os"`
		Arch         string `json:"arch"`
		AgentVersion string `json:"agent_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	devID, devTok, status, err := s.store.ClaimPairCode(req.Code, req.Name, req.Hostname, req.OS, req.Arch, req.AgentVersion)
	if status == "pending" {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "status": status})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "claimed",
		"device_id":    devID,
		"device_token": devTok,
	})
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	devID, err := s.store.AuthDevice(extractBearer(r))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid device token"})
		return
	}

	var reader io.Reader = io.LimitReader(r.Body, 25<<20) // 25MB max compressed payload
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(reader)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid gzip"})
			return
		}
		defer gz.Close()
		reader = io.LimitReader(gz, 80<<20)
	}

	var req model.IngestRequest
	if err := json.NewDecoder(reader).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json: " + err.Error()})
		return
	}
	if len(req.Events) > 10000 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "batch too large (max 10000)"})
		return
	}

	resp, err := s.store.IngestBatch(devID, req)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleQuotaRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules, err := s.store.ListQuotaRules()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
	case http.MethodPost:
		var rule model.QuotaRule
		if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
			return
		}
		saved, err := s.store.UpsertQuotaRule(rule)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, saved)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleQuotaRuleByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/quotas/rules/")
	if id == "" || r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if err := s.store.DeleteQuotaRule(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleInstallScript(tmplName, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := templateFS.ReadFile("templates/" + tmplName)
		if err != nil {
			http.Error(w, "template not found", http.StatusNotFound)
			return
		}
		t, err := template.New(tmplName).Parse(string(raw))
		if err != nil {
			http.Error(w, "template parse error", http.StatusInternalServerError)
			return
		}
		var buf bytes.Buffer
		_ = t.Execute(&buf, map[string]string{
			"BaseURL": s.publicBaseURL(r),
		})
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}
}

func (s *Server) handleDownloadAgent(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/dl/"))
	if !strings.HasPrefix(name, "loom-agent-") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(s.cfg.AgentBinDir, name)
	if _, err := os.Stat(full); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, full)
}

func (s *Server) handleWebSPA(w http.ResponseWriter, r *http.Request) {
	if s.cfg.WebFS == nil {
		http.Error(w, "Web UI not embedded", http.StatusNotFound)
		return
	}
	cleanPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+r.URL.Path)), "/")
	if cleanPath == "" || cleanPath == "." {
		cleanPath = "index.html"
	}

	if f, err := s.cfg.WebFS.Open(cleanPath); err == nil {
		stat, err2 := f.Stat()
		_ = f.Close()
		if err2 == nil && !stat.IsDir() {
			if strings.HasPrefix(cleanPath, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.FileServer(http.FS(s.cfg.WebFS)).ServeHTTP(w, r)
			return
		}
	}

	// SPA fallback -> index.html
	idx, err := fs.ReadFile(s.cfg.WebFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(idx)
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		x = strings.TrimSpace(x)
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func defaultStr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}
