package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"loom_trace/internal/collector"
	"loom_trace/internal/collector/parsers"
	"loom_trace/internal/model"
)

const agentVersion = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	sub := os.Args[1]
	args := os.Args[2:]

	switch sub {
	case "pair":
		runPair(args)
	case "sync":
		runSync(args)
	case "daemon":
		runDaemon(args)
	case "install-service":
		runInstallService()
	case "status":
		runStatus()
	case "version":
		fmt.Println("loom-agent", agentVersion)
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("LoomTrace Agent", agentVersion)
	fmt.Println("Usage:")
	fmt.Println("  loom-agent pair --server <URL> [--code <6CHAR>] [--name <LABEL>]")
	fmt.Println("  loom-agent sync [--full]")
	fmt.Println("  loom-agent daemon [--interval 60s]")
	fmt.Println("  loom-agent install-service")
	fmt.Println("  loom-agent status")
}

func runPair(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	serverURL := fs.String("server", "", "LoomTrace server base URL (e.g. https://your-domain.com/loom)")
	code := fs.String("code", "", "Optional 6-character pairing code from dashboard")
	name := fs.String("name", "", "Friendly device display name")
	_ = fs.Parse(args)

	srv := strings.TrimRight(strings.TrimSpace(*serverURL), "/")
	if srv == "" {
		log.Fatal("--server is required")
	}
	hostname, _ := os.Hostname()
	devName := strings.TrimSpace(*name)
	if devName == "" {
		devName = hostname
	}

	client := &http.Client{Timeout: 20 * time.Second}
	pairCode := strings.ToUpper(strings.TrimSpace(*code))

	if pairCode == "" {
		// Interactive device-initiated pairing flow
		reqBody, _ := json.Marshal(map[string]string{"hostname": devName})
		resp, err := client.Post(srv+"/api/v1/devices/pair/request", "application/json", bytes.NewReader(reqBody))
		if err != nil {
			log.Fatalf("请求配对码失败: %v", err)
		}
		defer resp.Body.Close()
		var pr struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&pr)
		if resp.StatusCode != 200 || pr.Code == "" {
			log.Fatalf("服务器返回错误: %s", pr.Error)
		}
		pairCode = pr.Code
		fmt.Printf("\n========================================\n")
		fmt.Printf(" 请在网页或小程序【设备】页输入配对码: %s\n", pairCode)
		fmt.Printf(" 控制台地址: %s\n", srv)
		fmt.Printf(" 等待确认中...\n")
		fmt.Printf("========================================\n")
	}

	// Claim (poll if pending)
	deadline := time.Now().Add(10 * time.Minute)
	for {
		claimPayload, _ := json.Marshal(map[string]string{
			"code":          pairCode,
			"name":          devName,
			"hostname":      hostname,
			"os":            runtime.GOOS,
			"arch":          runtime.GOARCH,
			"agent_version": agentVersion,
		})
		resp, err := client.Post(srv+"/api/v1/devices/pair/claim", "application/json", bytes.NewReader(claimPayload))
		if err != nil {
			log.Fatalf("配对请求失败: %v", err)
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		var cr struct {
			Status      string `json:"status"`
			DeviceID    string `json:"device_id"`
			DeviceToken string `json:"device_token"`
			Error       string `json:"error"`
		}
		_ = json.Unmarshal(bodyBytes, &cr)

		if resp.StatusCode == http.StatusAccepted || cr.Status == "pending" {
			if time.Now().After(deadline) {
				log.Fatal("配对超时，请重新运行。")
			}
			time.Sleep(2 * time.Second)
			continue
		}
		if resp.StatusCode != http.StatusOK || cr.DeviceToken == "" {
			log.Fatalf("配对失败 (%d): %s", resp.StatusCode, cr.Error)
		}

		cfg := collector.AgentConfig{
			ServerURL:   srv,
			DeviceID:    cr.DeviceID,
			DeviceToken: cr.DeviceToken,
			DeviceName:  devName,
		}
		if err := collector.SaveConfig(cfg); err != nil {
			log.Fatalf("保存配置失败: %v", err)
		}
		fmt.Printf("[LoomTrace] 配对成功！设备: %s (ID: %s)\n", devName, cr.DeviceID)
		return
	}
}

func runSync(args []string) {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	full := fs.Bool("full", false, "Ignore local cursors and rescan all historical logs")
	_ = fs.Parse(args)

	cfg, err := collector.LoadConfig()
	if err != nil {
		log.Fatalf("尚未配对设备，请先运行 loom-agent pair: %v", err)
	}
	accepted, deduped, harnesses, err := syncOnce(cfg, *full)
	if err != nil {
		log.Fatalf("同步失败: %v", err)
	}
	fmt.Printf("[LoomTrace] 同步完成: 新增 %d 条记录 (去重跳过 %d 条), 已检测到工具: %v\n", accepted, deduped, harnesses)
}

func runDaemon(args []string) {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	interval := fs.Duration("interval", 60*time.Second, "Sync polling interval")
	_ = fs.Parse(args)

	cfg, err := collector.LoadConfig()
	if err != nil {
		log.Fatalf("未找到配置文件: %v", err)
	}
	log.Printf("LoomTrace daemon started (device=%s, interval=%s)", cfg.DeviceName, *interval)

	for {
		acc, ded, _, err := syncOnce(cfg, false)
		if err != nil {
			log.Printf("sync error: %v", err)
		} else if acc > 0 {
			log.Printf("synced %d new events (dedup=%d)", acc, ded)
		}
		time.Sleep(*interval)
	}
}

func runInstallService() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("cannot locate executable: %v", err)
	}
	if err := collector.InstallBackgroundService(exe); err != nil {
		log.Fatalf("注册后台服务失败: %v", err)
	}
	fmt.Println("[LoomTrace] 后台自启动守护服务已就绪。")
}

func runStatus() {
	cfg, err := collector.LoadConfig()
	if err != nil {
		fmt.Println("状态: 未配对")
		return
	}
	fmt.Printf("状态: 已配对\n设备名称: %s\n设备ID: %s\n服务端: %s\n配置目录: %s\n",
		cfg.DeviceName, cfg.DeviceID, cfg.ServerURL, collector.StateDir())
}

func syncOnce(cfg collector.AgentConfig, full bool) (totalAccepted, totalDeduped int, harnesses []string, err error) {
	cs := collector.LoadCursors()
	if full {
		cs.Clear()
	}

	// Scan local logs (purely read-only)
	scan := parsers.ScanAll(cs)

	// Non-blocking quota probe in parallel / bounded timeout
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	cliQuotas := collector.CollectQuotas(ctx)
	cancel()
	allQuotas := append(scan.Quotas, cliQuotas...)

	// Upload in chunks of 2000 events with gzip compression
	const batchSize = 2000
	client := &http.Client{Timeout: 45 * time.Second}

	if len(scan.Events) == 0 {
		// Still send heartbeat + quotas + harnesses detected
		resp, err := postIngest(client, cfg, model.IngestRequest{
			Events:            nil,
			Quotas:            allQuotas,
			HarnessesDetected: scan.Harnesses,
			AgentVersion:      agentVersion,
		})
		if err != nil {
			return 0, 0, scan.Harnesses, err
		}
		_ = cs.Save()
		return resp.Accepted, resp.Deduplicated, scan.Harnesses, nil
	}

	for i := 0; i < len(scan.Events); i += batchSize {
		end := i + batchSize
		if end > len(scan.Events) {
			end = len(scan.Events)
		}
		req := model.IngestRequest{
			Events:            scan.Events[i:end],
			HarnessesDetected: scan.Harnesses,
			AgentVersion:      agentVersion,
		}
		if i == 0 {
			req.Quotas = allQuotas
		}
		resp, err := postIngest(client, cfg, req)
		if err != nil {
			return totalAccepted, totalDeduped, scan.Harnesses, err
		}
		totalAccepted += resp.Accepted
		totalDeduped += resp.Deduplicated
	}

	_ = cs.Save()
	return totalAccepted, totalDeduped, scan.Harnesses, nil
}

func postIngest(client *http.Client, cfg collector.AgentConfig, payload model.IngestRequest) (model.IngestResponse, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if err := json.NewEncoder(gz).Encode(payload); err != nil {
		return model.IngestResponse{}, err
	}
	if err := gz.Close(); err != nil {
		return model.IngestResponse{}, err
	}

	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(cfg.ServerURL, "/")+"/api/v1/ingest", &buf)
	if err != nil {
		return model.IngestResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.DeviceToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")

	resp, err := client.Do(req)
	if err != nil {
		return model.IngestResponse{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return model.IngestResponse{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	var out model.IngestResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return model.IngestResponse{}, err
	}
	return out, nil
}
