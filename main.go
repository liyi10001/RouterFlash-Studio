package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

//go:embed web/*
var webFS embed.FS

const appVersion = "0.9.0"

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
	elevatedRestart := flag.Bool("elevated-restart", false, "Internal flag when relaunching with admin privileges")
	flag.Parse()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":          "RouterFlash Studio",
			"version":       appVersion,
			"os":            runtime.GOOS,
			"arch":          runtime.GOARCH,
			"isAdmin":       isAdmin(),
			"injectBackend": detectInjectBackend(),
			"safe":          true,
		})
	})

	mux.HandleFunc("GET /api/catalog/online", func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("refresh") == "1"
		track := r.URL.Query().Get("track")
		res := resolveOnlineCatalog(r.Context(), force, track)
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/inject/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, detectInjectBackend())
	})

	mux.HandleFunc("POST /api/image/inject", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ImagePath string     `json:"imagePath"`
			Init      InitConfig `json:"init"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ImagePath) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先提供有效的本地 .img 或 .img.gz 路径"})
			return
		}
		res, err := injectInitIntoImage(req.ImagePath, req.Init)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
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

	mux.HandleFunc("GET /api/network/gateway", func(w http.ResponseWriter, r *http.Request) {
		gw := detectDefaultGateway()
		if gw == "" {
			writeJSON(w, http.StatusOK, map[string]any{"found": false, "gateway": "", "suggestedLanIp": ""})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"found":          true,
			"gateway":        gw,
			"suggestedLanIp": suggestSiblingIP(gw),
		})
	})

	mux.HandleFunc("POST /api/disk/eject", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			DiskPath string `json:"diskPath"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.DiskPath) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请指定目标磁盘路径"})
			return
		}
		if strings.HasPrefix(req.DiskPath, "DRYRUN://") {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "演示模式虚拟盘已模拟安全弹出"})
			return
		}
		if err := ejectPhysicalDisk(req.DiskPath); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("安全弹出失败: %v", err)})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "已发送安全弹出指令，可以拔出存储介质"})
	})

	mux.HandleFunc("POST /api/elevate", func(w http.ResponseWriter, r *http.Request) {
		if isAdmin() {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "alreadyAdmin": true})
			return
		}
		if err := relaunchElevated(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "已发起管理员权限重启，请在新窗口中继续操作"})
		go func() {
			time.Sleep(150 * time.Millisecond)
			os.Exit(0)
		}()
	})

	mux.HandleFunc("POST /api/init-script", func(w http.ResponseWriter, r *http.Request) {
		var cfg InitConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的 JSON 参数"})
			return
		}
		script := generateInitScript(cfg)
		writeJSON(w, http.StatusOK, map[string]any{
			"filename":       "99-routerflash-init",
			"target":         "/etc/uci-defaults/99-routerflash-init",
			"script":         script,
			"expandScript":   generateExpandScript(),
			"passwallScript": generatePassWallSetupScript(),
			"applyCommand":   generateApplyCommand(cfg),
		})
	})

	mux.HandleFunc("POST /api/download", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL      string `json:"url"`
			SHA256   string `json:"sha256"`
			Filename string `json:"filename"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的下载参数"})
			return
		}
		if err := dlManager.startDownload(req.URL, req.SHA256, req.Filename); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, dlManager.getStatus())
	})

	mux.HandleFunc("GET /api/download/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, dlManager.getStatus())
	})

	mux.HandleFunc("POST /api/dialog/open-file", func(w http.ResponseWriter, r *http.Request) {
		path, err := openImageFileDialog()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": path})
	})

	mux.HandleFunc("GET /api/downloads", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"dir":   defaultDownloadDir(),
			"items": listDownloadedImages(),
		})
	})

	mux.HandleFunc("POST /api/downloads/delete", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的请求参数"})
			return
		}
		if err := deleteDownloadedImage(req.Name); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/router/probe", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IP string `json:"ip"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的 IP 参数"})
			return
		}
		ip := strings.TrimSpace(req.IP)
		if net.ParseIP(ip) == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请输入有效的 IPv4 地址"})
			return
		}
		checkPort := func(port string) bool {
			c, err := net.DialTimeout("tcp", net.JoinHostPort(ip, port), 1500*time.Millisecond)
			if err != nil {
				return false
			}
			_ = c.Close()
			return true
		}
		httpOK := checkPort("80")
		sshOK := checkPort("22")
		writeJSON(w, http.StatusOK, map[string]any{
			"ip":     ip,
			"http80": httpOK,
			"ssh22":  sshOK,
		})
	})

	mux.HandleFunc("POST /api/verify-local", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path     string `json:"path"`
			Expected string `json:"expected"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请提供有效的本地镜像路径"})
			return
		}
		sum, size, err := computeFileSHA256(strings.TrimSpace(req.Path))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("读取文件失败: %v", err)})
			return
		}
		expected := strings.ToLower(strings.TrimSpace(req.Expected))
		writeJSON(w, http.StatusOK, map[string]any{
			"path":      strings.TrimSpace(req.Path),
			"sizeBytes": size,
			"sizeHuman": formatBytes(size),
			"sha256":    sum,
			"verified":  expected == "" || sum == expected,
		})
	})

	mux.HandleFunc("POST /api/image/inspect", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请提供有效的本地 .img 或 .img.gz 路径"})
			return
		}
		info, err := inspectImageFile(req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, info)
	})

	mux.HandleFunc("POST /api/flash/start", func(w http.ResponseWriter, r *http.Request) {
		var req FlashRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的刷写请求"})
			return
		}
		if err := flManager.start(req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, flManager.getStatus())
	})

	mux.HandleFunc("GET /api/flash/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, flManager.getStatus())
	})

	mux.HandleFunc("POST /api/flash/cancel", func(w http.ResponseWriter, r *http.Request) {
		ok := flManager.cancelJob()
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": ok})
	})

	// Keep legacy endpoint for backward compatibility.
	mux.HandleFunc("POST /api/flash/simulate", func(w http.ResponseWriter, r *http.Request) {
		var req FlashRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的刷写请求"})
			return
		}
		req.DryRun = true
		script := generateInitScript(req.Init)
		now := time.Now().Format("15:04:05")
		logs := []string{
			fmt.Sprintf("[%s] 目标介质检查: %s (已过滤系统盘)", now, req.DiskPath),
			fmt.Sprintf("[%s] 首启初始化脚本生成完毕: %d 字节 -> /etc/uci-defaults/99-routerflash-init", now, len(script)),
			fmt.Sprintf("[%s] 安全演练模式 (Dry-Run): 未对物理磁盘执行任何擦写", now),
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"dryRun": true,
			"logs":   logs,
			"script": script,
		})
	})

	mux.HandleFunc("POST /api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "RouterFlash Studio 服务已退出"})
		go func() {
			time.Sleep(250 * time.Millisecond)
			os.Exit(0)
		}()
	})

	staticFS, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	url := "http://" + *addr
	if *elevatedRestart {
		// Wait briefly for the previous non-admin process to release the port before binding.
		for i := 0; i < 30; i++ {
			c, err := net.DialTimeout("tcp", *addr, 150*time.Millisecond)
			if err != nil {
				break
			}
			_ = c.Close()
			time.Sleep(150 * time.Millisecond)
		}
	} else {
		// If already running on this address, simply reopen the browser and exit cleanly.
		checkClient := &http.Client{Timeout: 600 * time.Millisecond}
		if resp, err := checkClient.Get(url + "/api/info"); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				if !*noBrowser {
					openBrowser(url)
				}
				return
			}
		}
	}

	fmt.Printf("RouterFlash Studio v%s 已启动: %s\n", appVersion, url)
	fmt.Printf("管理员权限: %v\n", isAdmin())
	fmt.Println("按 Ctrl+C 或点击网页右上角「退出程序」停止服务。")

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
