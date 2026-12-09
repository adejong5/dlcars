package ha

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSelfInfo(t *testing.T) {
	body := `{"result":"ok","data":{"slug":"a0d7b954_dlcars","network":{"8080/tcp":8099}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/addons/self/info" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()

	info, err := SelfInfo(context.Background(), srv.URL, "tok", 8080)
	if err != nil || info.Slug != "a0d7b954_dlcars" || info.ConsolePort != 8099 {
		t.Fatalf("info %+v, err %v", info, err)
	}
	body = `{"result":"ok","data":{"slug":"local_dlcars","network":{"8080/tcp":null}}}`
	if info, err := SelfInfo(context.Background(), srv.URL, "tok", 8080); err != nil || info.ConsolePort != 0 {
		t.Fatalf("unmapped port: %+v, %v", info, err)
	}
	if _, err := SelfInfo(context.Background(), srv.URL, "bad", 8080); err == nil {
		t.Fatal("bad token accepted")
	}
}
