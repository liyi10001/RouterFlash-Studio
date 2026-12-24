package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestComputeFileSHA256(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.img")
	payload := []byte("routerflash-test-image-data")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(payload)
	want := hex.EncodeToString(sum[:])

	got, size, err := computeFileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("sha256 mismatch: got %s, want %s", got, want)
	}
	if size != int64(len(payload)) {
		t.Fatalf("size mismatch: got %d, want %d", size, len(payload))
	}
}

func TestDownloadManagerSuccess(t *testing.T) {
	payload := []byte("fake-openwrt-firmware-bytes")
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	mgr := &downloadManager{status: DownloadStatus{State: "idle"}}
	dest := filepath.Join(t.TempDir(), "fw.img.gz")
	mgr.run(srv.URL+"/fw.img.gz", dest, wantHash)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := mgr.getStatus()
		if st.State == "done" {
			if !st.Verified || st.SHA256 != wantHash {
				t.Fatalf("unexpected status: %+v", st)
			}
			return
		}
		if st.State == "error" {
			t.Fatalf("download failed: %s", st.Error)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for download completion")
}
