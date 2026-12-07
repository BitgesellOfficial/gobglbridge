package workers

import (
	"errors"
	"net/http"
	"os"
)

// serveStaticContent serves one validated regular file and releases its descriptor.
// The caller retains the existing SPA index fallback and HTTP error behavior.
func serveStaticContent(w http.ResponseWriter, r *http.Request, filePath string, info os.FileInfo) error {
	if info == nil || info.IsDir() {
		return errors.New("static content path is not a regular file")
	}

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	http.ServeContent(w, r, file.Name(), info.ModTime(), file)
	return nil
}
