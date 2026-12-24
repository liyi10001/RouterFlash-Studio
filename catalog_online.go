package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	reSemverDir = regexp.MustCompile(`href="(\d+\.\d+\.\d+)/"`)
	reImgGzHref = regexp.MustCompile(`href="([^"/]+\.img\.gz)"`)
	reIStoreVer = regexp.MustCompile(`istoreos-(\d+\.\d+\.\d+)-(\d{8,12})-`)
)

type semver [3]int

func parseSemver(s string) (semver, bool) {
	parts := strings.Split(strings.TrimSpace(s), ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var v semver
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return semver{}, false
		}
		v[i] = n
	}
	return v, true
}

func (a semver) greaterThan(b semver) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// latestSemverFromHTML finds the highest stable X.Y.Z directory link in an index HTML page.
// When branchPrefix is non-empty (e.g. "24.10"), only versions matching that branch are considered.
func latestSemverFromHTML(html string, branchPrefix ...string) (string, error) {
	prefix := ""
	if len(branchPrefix) > 0 {
		prefix = strings.TrimSpace(branchPrefix[0])
	}
	matches := reSemverDir.FindAllStringSubmatch(html, -1)
	var best semver
	bestStr := ""
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		if prefix != "" && !strings.HasPrefix(m[1], prefix+".") {
			continue
		}
		v, ok := parseSemver(m[1])
		if !ok {
			continue
		}
		if bestStr == "" || v.greaterThan(best) {
			best = v
			bestStr = m[1]
		}
	}
	if bestStr == "" {
		return "", fmt.Errorf("未在目录页中找到正式版本号")
	}
	return bestStr, nil
}

// parseSHA256Sums parses standard GNU sha256sum lines ("<hex> *<filename>" or "<hex>  <filename>").
func parseSHA256Sums(content string) map[string]string {
	out := make(map[string]string)
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		out[name] = sum
	}
	return out
}

// pickLatestIStoreOSFilename selects the newest matching .img.gz filename from an iStoreOS index HTML.
func pickLatestIStoreOSFilename(html, substr string) (string, string, error) {
	matches := reImgGzHref.FindAllStringSubmatch(html, -1)
	type cand struct {
		name  string
		ver   semver
		build string
	}
	var cands []cand
	seen := make(map[string]bool)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		name := m[1]
		if seen[name] || !strings.Contains(name, substr) {
			continue
		}
		seen[name] = true
		c := cand{name: name}
		if vm := reIStoreVer.FindStringSubmatch(name); len(vm) == 3 {
			if v, ok := parseSemver(vm[1]); ok {
				c.ver = v
			}
			c.build = vm[2]
		}
		cands = append(cands, c)
	}
	if len(cands) == 0 {
		return "", "", fmt.Errorf("未找到包含 %q 的 iStoreOS 镜像", substr)
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].ver != cands[j].ver {
			return cands[i].ver.greaterThan(cands[j].ver)
		}
		if cands[i].build != cands[j].build {
			return cands[i].build > cands[j].build
		}
		return cands[i].name > cands[j].name
	})
	ver := fmt.Sprintf("%d.%d.%d", cands[0].ver[0], cands[0].ver[1], cands[0].ver[2])
	if cands[0].build != "" {
		ver = ver + "-" + cands[0].build
	}
	return cands[0].name, ver, nil
}

// OnlineCatalogResult reports refreshed firmware entries with live URLs and official SHA-256 sums.
type OnlineCatalogResult struct {
	Track     string          `json:"track"` // "24.10" | "latest"
	UpdatedAt string          `json:"updatedAt"`
	Cached    bool            `json:"cached"`
	Entries   []FirmwareEntry `json:"entries"`
	Warnings  []string        `json:"warnings,omitempty"`
}

var onlineCache struct {
	mu      sync.Mutex
	entries map[string]struct {
		expires time.Time
		result  OnlineCatalogResult
	}
}

func httpFetchText(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "RouterFlash-Studio/"+appVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d (%s)", resp.StatusCode, url)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func matchSumKey(sums map[string]string, mustContain ...string) (string, string, bool) {
	var keys []string
	for k := range sums {
		ok := true
		for _, sub := range mustContain {
			if !strings.Contains(k, sub) {
				ok = false
				break
			}
		}
		if ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", "", false
	}
	sort.Strings(keys)
	return keys[0], sums[keys[0]], true
}

func matchSumSuffix(sums map[string]string, suffix string) (string, string, bool) {
	var keys []string
	for k := range sums {
		if strings.HasSuffix(k, suffix) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", "", false
	}
	sort.Strings(keys)
	return keys[0], sums[keys[0]], true
}

func resolveOnlineCatalog(ctx context.Context, forceRefresh bool, track string) OnlineCatalogResult {
	track = strings.TrimSpace(track)
	if track != "24.10" && track != "latest" {
		track = "24.10"
	}
	branchPrefix := ""
	if track == "24.10" {
		branchPrefix = "24.10"
	}

	onlineCache.mu.Lock()
	if onlineCache.entries != nil {
		if cached, ok := onlineCache.entries[track]; !forceRefresh && ok && time.Now().Before(cached.expires) {
			res := cached.result
			res.Cached = true
			onlineCache.mu.Unlock()
			return res
		}
	}
	onlineCache.mu.Unlock()

	client := &http.Client{Timeout: 12 * time.Second}
	entries := defaultCatalog()
	warnings := []string{}

	type releaseTargetKey struct{ distro, target string }
	verCache := map[string]string{}
	sumCache := map[releaseTargetKey]map[string]string{}

	fetchVer := func(distro, baseURL string) string {
		if v, ok := verCache[distro]; ok {
			return v
		}
		html, err := httpFetchText(ctx, client, baseURL)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s 版本索引获取失败: %v", distro, err))
			verCache[distro] = ""
			return ""
		}
		v, err := latestSemverFromHTML(html, branchPrefix)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s 版本解析失败: %v", distro, err))
			verCache[distro] = ""
			return ""
		}
		verCache[distro] = v
		return v
	}

	fetchSums := func(distro, baseURL, ver, target string) map[string]string {
		key := releaseTargetKey{distro, target}
		if m, ok := sumCache[key]; ok {
			return m
		}
		sumURL := fmt.Sprintf("%s%s/targets/%s/sha256sums", baseURL, ver, target)
		text, err := httpFetchText(ctx, client, sumURL)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s %s (%s) sha256sums 获取失败: %v", distro, ver, target, err))
			sumCache[key] = nil
			return nil
		}
		m := parseSHA256Sums(text)
		sumCache[key] = m
		return m
	}

	istoreHTMLCache := map[string]string{}
	fetchIStoreHTML := func(dirURL string) string {
		if h, ok := istoreHTMLCache[dirURL]; ok {
			return h
		}
		h, err := httpFetchText(ctx, client, dirURL)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("iStoreOS 目录获取失败 (%s): %v", dirURL, err))
			istoreHTMLCache[dirURL] = ""
			return ""
		}
		istoreHTMLCache[dirURL] = h
		return h
	}

	for i := range entries {
		e := &entries[i]
		switch e.Distro {
		case "openwrt", "immortalwrt":
			base := "https://downloads.openwrt.org/releases/"
			if e.Distro == "immortalwrt" {
				base = "https://downloads.immortalwrt.org/releases/"
			}
			ver := fetchVer(e.Distro, base)
			if ver == "" {
				continue
			}
			sums := fetchSums(e.Distro, base, ver, e.Target)
			if sums == nil {
				continue
			}
			var fname, sha string
			var ok bool
			if e.MatchSuffix != "" {
				fname, sha, ok = matchSumSuffix(sums, e.MatchSuffix)
			} else if e.BootMode == "UEFI" {
				fname, sha, ok = matchSumKey(sums, "x86-64-generic", e.Filesystem, "combined-efi.img.gz")
			} else {
				fname, sha, ok = matchSumKey(sums, "x86-64-generic", e.Filesystem, "combined.img.gz")
			}
			if ok {
				e.Version = ver
				e.Filename = fname
				e.DownloadURL = fmt.Sprintf("%s%s/targets/%s/%s", base, ver, e.Target, fname)
				e.SHA256 = sha
			}

		case "istoreos":
			dirURL := e.DownloadURL
			if !strings.HasSuffix(dirURL, "/") {
				continue
			}
			html := fetchIStoreHTML(dirURL)
			if html == "" {
				continue
			}
			substr := "squashfs"
			if e.Filesystem == "ext4" {
				substr = "ext4"
			}
			fname, ver, err := pickLatestIStoreOSFilename(html, substr)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("iStoreOS (%s) 未匹配到最新镜像: %v", e.ID, err))
				continue
			}
			e.Version = ver
			e.Filename = fname
			e.DownloadURL = dirURL + fname
		}
	}

	res := OnlineCatalogResult{
		Track:     track,
		UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
		Cached:    false,
		Entries:   entries,
		Warnings:  warnings,
	}
	onlineCache.mu.Lock()
	if onlineCache.entries == nil {
		onlineCache.entries = make(map[string]struct {
			expires time.Time
			result  OnlineCatalogResult
		})
	}
	onlineCache.entries[track] = struct {
		expires time.Time
		result  OnlineCatalogResult
	}{expires: time.Now().Add(10 * time.Minute), result: res}
	onlineCache.mu.Unlock()
	return res
}
