package shop

import (
	"net/http/httptest"
	"testing"
)

func TestReceiptHandler(t *testing.T) {
	dir := t.TempDir()
	if err := SaveReceipt(dir, 7, Cart{{"pen", 150, 2}}); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]int{"7.txt": 200, "8.txt": 404} {
		w := httptest.NewRecorder()
		ReceiptHandler(dir)(w, httptest.NewRequest("GET", "/receipt?file="+file, nil))
		if w.Code != want {
			t.Errorf("%s: status %d, want %d", file, w.Code, want)
		}
	}
}
