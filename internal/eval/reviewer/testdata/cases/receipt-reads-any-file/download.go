package shop

import (
	"net/http"
	"os"
	"path/filepath"
)

// ReceiptHandler sends the receipt file named in the query.
func ReceiptHandler(dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile(filepath.Join(dir, r.URL.Query().Get("file")))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}
}
