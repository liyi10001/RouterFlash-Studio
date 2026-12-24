package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DownloadStatus tracks an active or completed firmware download.
type DownloadStatus struct {
	State      string `json:"state"`      // idle | downloading | verifying | done | error
	URL        string `json:"url"`
	DestPath   string `json:"destPath"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
	Percent    int    `json:"percent"`
	SHA256     string `json:"sha256"`
	Verified   bool   `json:"verified"`
	Expected   string `json:"expected,omitempty"`
	Error      string `json:"error,omitempty"`
	UpdatedAt  string `json:"updatedAt"`
}

type downloadManager struct {
	mu     sync.Mutex
	status DownloadStatus
}

var dlManager = &downloadManager{
	status: DownloadStatus{State: "idle"},
}

func (m *downloadManager) getStatus() DownloadStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *downloadManager) setStatus(fn func(s *DownloadStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.status)
	m.status.UpdatedAt = time.Now().Format("15:04:05")
}

// computeFileSHA256 calculates the lowercase hex SHA-256 digest and byte size of a file.
func computeFileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func defaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", "downloads")
	}
	return filepath.Join(home, "Downloads", "RouterFlash-Studio")
}

func (m *downloadManager) startDownload(rawURL, expectedSHA, filename string) error {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return errors.New("仅支持 http/https 镜像下载链接")
	}

	m.mu.Lock()
	if m.status.State == "downloading" || m.status.State == "verifying" {
		m.mu.Unlock()
		return errors.New("已有下载任务正在进行中")
	}
	m.status = DownloadStatus{
		State:     "downloading",
		URL:       rawURL,
		Expected:  strings.ToLower(strings.TrimSpace(expectedSHA)),
		UpdatedAt: time.Now().Format("15:04:05"),
	}
	m.mu.Unlock()

	if filename == "" {
		base := filepath.Base(rawURL)
		if base == "" || base == "." || base == "/" {
			base = "firmware.img.gz"
		}
		filename = base
	}
	dir := defaultDownloadDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.Error = fmt.Sprintf("创建下载目录失败: %v", err)
		})
		return err
	}
	dest := filepath.Join(dir, filename)

	go m.run(rawURL, dest, strings.ToLower(strings.TrimSpace(expectedSHA)))
	return nil
}

func (m *downloadManager) run(rawURL, dest, expectedSHA string) {
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Get(rawURL)
	if err != nil {
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.Error = fmt.Sprintf("下载失败: %v", err)
		})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.Error = fmt.Sprintf("服务器返回异常状态码: %d", resp.StatusCode)
		})
		return
	}

	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.Error = fmt.Sprintf("创建临时文件失败: %v", err)
		})
		return
	}

	h := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)

	m.setStatus(func(s *DownloadStatus) {
		s.DestPath = dest
		s.Total = total
	})

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				_ = out.Close()
				m.setStatus(func(s *DownloadStatus) {
					s.State = "error"
					s.Error = fmt.Sprintf("写入文件失败: %v", wErr)
				})
				return
			}
			_, _ = h.Write(buf[:n])
			downloaded += int64(n)
			pct := 0
			if total > 0 {
				pct = int((downloaded * 100) / total)
			}
			m.setStatus(func(s *DownloadStatus) {
				s.Downloaded = downloaded
				s.Percent = pct
			})
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = out.Close()
			m.setStatus(func(s *DownloadStatus) {
				s.State = "error"
				s.Error = fmt.Sprintf("读取数据流失败: %v", readErr)
			})
			return
		}
	}

	if err := out.Close(); err != nil {
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.Error = fmt.Sprintf("关闭文件失败: %v", err)
		})
		return
	}

	sum := hex.EncodeToString(h.Sum(nil))
	verified := expectedSHA == "" || sum == expectedSHA
	if !verified {
		_ = os.Remove(tmp)
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.SHA256 = sum
			s.Verified = false
			s.Error = fmt.Sprintf("SHA256 校验失败: 期望 %s，实际 %s", expectedSHA, sum)
		})
		return
	}

	if err := os.Rename(tmp, dest); err != nil {
		m.setStatus(func(s *DownloadStatus) {
			s.State = "error"
			s.Error = fmt.Sprintf("重命名文件失败: %v", err)
		})
		return
	}

	m.setStatus(func(s *DownloadStatus) {
		s.State = "done"
		s.Percent = 100
		s.SHA256 = sum
		s.Verified = true
	})
}
