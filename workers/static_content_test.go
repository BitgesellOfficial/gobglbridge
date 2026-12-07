package workers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStaticFixture(t *testing.T) (string, os.FileInfo) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "asset.txt")
	if err := os.WriteFile(path, []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, info
}

func TestServeStaticContentFullAndRange(t *testing.T) {
	path, info := writeStaticFixture(t)
	for _, tc := range []struct {
		name, rangeHeader, wantBody string
		wantStatus int
	}{
		{"full", "", "abcdef", http.StatusOK},
		{"range", "bytes=1-3", "bcd", http.StatusPartialContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/asset.txt", nil)
			if tc.rangeHeader != "" {
				request.Header.Set("Range", tc.rangeHeader)
			}
			response := httptest.NewRecorder()
			if err := serveStaticContent(response, request, path, info); err != nil {
				t.Fatal(err)
			}
			if response.Code != tc.wantStatus || response.Body.String() != tc.wantBody {
				t.Fatalf("got status=%d body=%q, want status=%d body=%q",
					response.Code, response.Body.String(), tc.wantStatus, tc.wantBody)
			}
			if !strings.HasPrefix(response.Header().Get("Content-Type"), "text/plain") {
				t.Fatalf("unexpected content type: %q", response.Header().Get("Content-Type"))
			}
		})
	}
}

func TestServeStaticContentMissingAndDirectory(t *testing.T) {
	path, _ := writeStaticFixture(t)
	for _, tc := range []struct {
		name, path string
		info os.FileInfo
	}{
		{"missing-info", path, nil},
		{"missing-file", path + ".missing", mustStat(t, path)},
		{"directory", filepath.Dir(path), mustStat(t, filepath.Dir(path))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/asset.txt", nil)
			if err := serveStaticContent(response, request, tc.path, tc.info); err == nil {
				t.Fatalf("expected an error for %s", tc.name)
			}
		})
	}
}

func mustStat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestServeStaticContentReleasesFileDescriptors(t *testing.T) {
	// Linux-only resource regression. No server or external RPC is started.
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("/proc/self/fd is unavailable on this platform")
	}
	before := len(entries)
	path, info := writeStaticFixture(t)
	for i := 0; i < 120; i++ {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/asset.txt", nil)
		if err := serveStaticContent(response, request, path, info); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || response.Body.String() != "abcdef" {
			t.Fatalf("request %d: status=%d body=%q", i, response.Code, response.Body.String())
		}
	}
	entries, err = os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	// The old code left one open descriptor per request.
	if len(entries) > before+2 {
		t.Fatalf("static GET leaked descriptors: before=%d after=%d", before, len(entries))
	}
}
