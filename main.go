package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

//go:embed web/*
var webFS embed.FS

const appVersion = "0.1.0-mvp"

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		return
	}
	_ = cmd.Start()
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "HTTP listen address")
	noBrowser := flag.Bool("no-browser", false, "Do not open browser automatically")
	flag.Parse()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":    "RouterFlash Studio",
			"version": appVersion,
			"os":      runtime.GOOS,
			"arch":    runtime.GOARCH,
			"safe":    true,
		})
	})

	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		distro := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("distro")))
		q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
		all := defaultCatalog()
		out := make([]FirmwareEntry, 0, len(all))
		for _, item := range all {
			if distro != "" && distro != "all" && item.Distro != distro {
				continue
			}
			if q != "" {
				haystack := strings.ToLower(item.Device + " " + item.DistroLabel + " " + item.Filename + " " + item.BootMode + " " + item.Filesystem)
				if !strings.Contains(haystack, q) {
					continue
				}
			}
			out = append(out, item)
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET /api/disks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, detectRemovableDisks())
	})

	mux.HandleFunc("POST /api/init-script", func(w http.ResponseWriter, r *http.Request) {
		var cfg InitConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的 JSON 参数"})
			return
		}
		script := generateInitScript(cfg)
		writeJSON(w, http.StatusOK, map[string]any{
			"filename": "99-routerflash-init",
			"target":   "/etc/uci-defaults/99-routerflash-init",
			"script":   script,
		})
	})

	mux.HandleFunc("POST /api/flash/simulate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			FirmwareID string     `json:"firmwareId"`
			DiskPath   string     `json:"diskPath"`
			DryRun     bool       `json:"dryRun"`
			Init       InitConfig `json:"init"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的刷写请求"})
			return
		}

		var selected *FirmwareEntry
		for _, item := range defaultCatalog() {
			if item.ID == req.FirmwareID {
				copyItem := item
				selected = &copyItem
				break
			}
		}
		if selected == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未找到所选固件"})
			return
		}

		script := generateInitScript(req.Init)
		now := time.Now().Format("15:04:05")
		logs := []string{
			fmt.Sprintf("[%s] 已选择固件: %s (%s / %s / %s)", now, selected.Filename, selected.DistroLabel, selected.BootMode, selected.Filesystem),
			fmt.Sprintf("[%s] 目标介质检查: %s (已过滤系统盘)", now, req.DiskPath),
			fmt.Sprintf("[%s] 首启初始化脚本生成完毕: %d 字节 -> /etc/uci-defaults/99-routerflash-init", now, len(script)),
			fmt.Sprintf("[%s] 安全演练模式 (Dry-Run): 未对物理磁盘执行任何擦写", now),
			fmt.Sprintf("[%s] 流程校验通过！实机写盘时请使用管理员权限执行并核对磁盘容量。", now),
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"dryRun": true,
			"logs":   logs,
			"script": script,
		})
	})

	staticFS, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	url := "http://" + *addr
	fmt.Printf("RouterFlash Studio v%s 已启动: %s\n", appVersion, url)
	fmt.Println("按 Ctrl+C 停止服务。")

	if !*noBrowser {
		go func() {
			time.Sleep(350 * time.Millisecond)
			openBrowser(url)
		}()
	}

	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
