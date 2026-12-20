package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestDeleteOrderFilesCanRetryBothPrefixes(t *testing.T) {
	const id = "ffffffff-ffff-ffff-ffff-ffffffffffff"
	staffFile := "orders/" + id + "/staff.png"
	portalFile := "portal/" + id + "/abandoned.png"
	otherFile := "orders/" + id + "0/unrelated.png"
	files := map[string]bool{staffFile: true, portalFile: true, otherFile: true}
	var mu sync.Mutex
	failPortal := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			prefix := r.URL.Query().Get("prefix")
			fmt.Fprint(w, "<ListBucketResult><IsTruncated>false</IsTruncated>")
			for key := range files {
				if strings.HasPrefix(key, prefix) {
					fmt.Fprintf(w, "<Contents><Key>%s</Key></Contents>", key)
				}
			}
			fmt.Fprint(w, "</ListBucketResult>")
		case http.MethodDelete:
			key := strings.TrimPrefix(r.URL.Path, "/test/")
			if failPortal && key == portalFile {
				failPortal = false
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			delete(files, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected storage request %s", r.Method)
		}
	}))
	defer server.Close()
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(server.URL), Region: "auto", UsePathStyle: true,
		Credentials: aws.AnonymousCredentials{}, Retryer: aws.NopRetryer{},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := deleteOrderFiles(ctx, client, "test", id); err == nil {
		t.Fatal("cleanup must report failed object deletion")
	}
	if err := deleteOrderFiles(ctx, client, "test", id); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(files) != 1 || !files[otherFile] {
		t.Fatalf("unexpected files left after retry: %v", files)
	}
}
