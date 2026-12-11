package chrome

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestValidateCDPURL(t *testing.T) {
	for _, raw := range []string{"ws://127.0.0.1:9222/devtools/browser/example", "ws://[::1]:9222/devtools/browser/example", "wss://browser.example/connect?token=placeholder"} {
		if err := validateCDPURL(raw); err != nil {
			t.Fatalf("valid endpoint rejected: %v", err)
		}
	}
	for _, raw := range []string{"http://localhost:9222", "ws://browser.example/socket", "wss://user:password@browser.example/socket", "wss://browser.example/socket#fragment", "not a URL"} {
		if err := validateCDPURL(raw); err == nil {
			t.Fatalf("invalid endpoint accepted")
		}
	}
}

func TestSnapshotURL(t *testing.T) {
	if got := snapshotURL("https://name:pass@example.invalid/path?secret=sample#fragment"); got != "https://example.invalid/path" {
		t.Fatalf("unexpected redacted URL: %q", got)
	}
	if got := snapshotURL("data:text/html,private"); got != "data:" {
		t.Fatalf("data URL was not redacted: %q", got)
	}
}

func TestCaptureCDPSnapshot(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/browser/full" || r.URL.Query().Get("test") != "fixture" {
			t.Error("endpoint path or query was not preserved")
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error("could not accept fixture connection")
			return
		}
		defer conn.CloseNow()
		methods := []string{"Target.getTargets", "Target.attachToTarget", "Performance.enable", "Performance.getMetrics", "Performance.disable", "Target.detachFromTarget", "Target.attachToTarget"}
		for i, method := range methods {
			var request cdpMessage
			if err := wsjson.Read(ctx, conn, &request); err != nil {
				t.Errorf("read request %d: %v", i, err)
				return
			}
			if method != request.Method {
				t.Errorf("request %d: got %s, want %s", i, request.Method, method)
				return
			}
			if strings.HasPrefix(method, "Performance.") && request.SessionID != "fixture-session" {
				t.Error("performance command missing its attached session")
				return
			}
			var body any = map[string]any{}
			var replyError json.RawMessage
			switch method {
			case "Target.getTargets":
				body = map[string]any{"targetInfos": []map[string]string{
					{"targetId": "page1", "type": "page", "title": "Synthetic receipt", "url": "https://example.invalid/test?sample=secret#fragment"},
					{"targetId": "worker1", "type": "worker", "title": "Ignore"},
					{"targetId": "page2", "type": "page", "title": "Gone", "url": "data:text/html,fixture"},
				}}
				// The CDP event precedes the command's response.
				_ = wsjson.Write(ctx, conn, map[string]any{"method": "Target.targetInfoChanged", "params": map[string]any{}})
			case "Target.attachToTarget":
				if i == 6 {
					replyError = json.RawMessage(`{"code":-32000,"message":"synthetic private error"}`)
				} else {
					params := request.Params.(map[string]any)
					if params["targetId"] != "page1" || params["flatten"] != true {
						t.Error("attached the wrong target or used a non-flattened session")
					}
					body = map[string]string{"sessionId": "fixture-session"}
				}
			case "Performance.getMetrics":
				body = map[string]any{"metrics": []cdpMetric{
					{Name: "JSHeapUsedSize", Value: 4096},
					{Name: "Nodes", Value: 12},
					{Name: "LayoutCount", Value: 0},
					{Name: "TaskDuration", Value: 0.5},
				}}
			}
			data, _ := json.Marshal(body)
			if err := wsjson.Write(ctx, conn, cdpMessage{ID: request.ID, Result: data, Error: replyError}); err != nil {
				t.Errorf("write response: %v", err)
				return
			}
		}
	}))
	defer server.Close()
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/browser/full?test=fixture"
	got, err := CaptureCDPSnapshot(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if got.Complete || len(got.Pages) != 2 {
		t.Fatalf("expected partial report with two pages: %+v", got)
	}
	a, b := got.Pages[0], got.Pages[1]
	if a.Status != "ok" || a.HeapBytes == nil || *a.HeapBytes != 4096 || a.Nodes == nil || *a.Nodes != 12 || a.LayoutCount == nil || *a.LayoutCount != 0 || a.TaskSeconds == nil || *a.TaskSeconds != 0.5 {
		t.Fatalf("incorrect measured metrics: %+v", a)
	}
	if a.URL != "https://example.invalid/test" || b.URL != "data:" || b.Status != "unavailable" || b.HeapBytes != nil {
		t.Fatal("redaction or unavailable metrics behavior differs")
	}
}

func TestSnapshotDoesNotFollowRedirect(t *testing.T) {
	var targetCalled atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetCalled.Store(true)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer source.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := CaptureCDPSnapshot(ctx, "ws"+strings.TrimPrefix(source.URL, "http")+"?secret=fixture")
	if err == nil || strings.Contains(err.Error(), "fixture") || targetCalled.Load() {
		t.Fatal("redirect followed or error disclosed endpoint")
	}
}

func TestSnapshotDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		var message cdpMessage
		if wsjson.Read(ctx, conn, &message) == nil {
			<-ctx.Done()
		}
	}))
	defer server.Close()
	start := time.Now()
	_, err := CaptureCDPSnapshot(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"?secret=sample")
	if err == nil || strings.Contains(err.Error(), "sample") || time.Since(start) > 2*time.Second {
		t.Fatal("stalled endpoint was not bounded or error exposed credential")
	}
}

func TestSnapshotMissingTargetList(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		var request cdpMessage
		if wsjson.Read(ctx, conn, &request) == nil {
			_ = wsjson.Write(ctx, conn, cdpMessage{ID: request.ID, Result: json.RawMessage(`{}`)})
		}
	}))
	defer server.Close()
	_, err := CaptureCDPSnapshot(ctx, "ws"+strings.TrimPrefix(server.URL, "http"))
	if err == nil {
		t.Fatal("missing target list was incorrectly treated as an empty complete snapshot")
	}
}
