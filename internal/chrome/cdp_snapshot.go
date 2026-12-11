package chrome

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// CDPPage reports page-target metrics, not the operating system's Task Manager
// counters. A nil metric is unavailable, never a measured zero.
type CDPPage struct {
	TargetID    string   `json:"targetId"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	HeapBytes   *float64 `json:"jsHeapUsedBytes"`
	Nodes       *float64 `json:"nodes"`
	LayoutCount *float64 `json:"layoutCount"`
	TaskSeconds *float64 `json:"taskDurationSeconds"`
	Status      string   `json:"status"`
}

type CDPSnapshot struct {
	Complete bool      `json:"complete"`
	Pages    []CDPPage `json:"pages"`
}

// validateCDPURL permits explicitly supplied browser-level endpoints only.
// Remote connections require ordinary verified TLS. Plain WebSocket is for
// loopback browser fixtures. Never return or log the supplied credential.
func validateCDPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("invalid CDP endpoint")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if u.Scheme == "wss" || (u.Scheme == "ws" && (strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback()))) {
		return nil
	}
	return errors.New("CDP endpoint must use wss or a loopback ws URL")
}

func snapshotURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		if u.Scheme == "" {
			return ""
		}
		return u.Scheme + ":"
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	return u.String()
}

type cdpMessage struct {
	ID        int             `json:"id"`
	Method    string          `json:"method,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Params    any             `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     json.RawMessage `json:"error,omitempty"`
}

type cdpSnapshotClient struct {
	conn *websocket.Conn
	id   int
}

// call handles one request at a time. Events can arrive between responses.
// The caller never logs the protocol's raw error text or any bearer URL.
func (c *cdpSnapshotClient) call(ctx context.Context, method, sessionID string, params, result any) error {
	c.id++
	id := c.id
	if err := wsjson.Write(ctx, c.conn, cdpMessage{ID: id, Method: method, SessionID: sessionID, Params: params}); err != nil {
		return errors.New("CDP request could not be sent")
	}
	for {
		var reply cdpMessage
		if err := wsjson.Read(ctx, c.conn, &reply); err != nil {
			return errors.New("CDP response could not be read")
		}
		if reply.ID != id {
			continue
		}
		if len(reply.Error) > 0 && string(reply.Error) != "null" {
			return errors.New("CDP command failed")
		}
		if result != nil && json.Unmarshal(reply.Result, result) != nil {
			return errors.New("invalid CDP response")
		}
		return nil
	}
}

type cdpMetric struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// readMetrics creates and detaches only its own inspector session. It never
// navigates, activates, closes, creates, or modifies a page.
func (c *cdpSnapshotClient) readMetrics(ctx context.Context, page *CDPPage) (err error) {
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call(ctx, "Target.attachToTarget", "", map[string]any{"targetId": page.TargetID, "flatten": true}, &attached); err != nil {
		return err
	}
	if attached.SessionID == "" {
		return errors.New("CDP target session missing")
	}
	defer func() {
		if cleanupErr := c.call(ctx, "Target.detachFromTarget", "", map[string]string{"sessionId": attached.SessionID}, nil); err == nil && cleanupErr != nil {
			err = cleanupErr
		}
	}()
	if err := c.call(ctx, "Performance.enable", attached.SessionID, nil, nil); err != nil {
		return err
	}
	defer func() {
		if cleanupErr := c.call(ctx, "Performance.disable", attached.SessionID, nil, nil); err == nil && cleanupErr != nil {
			err = cleanupErr
		}
	}()
	var result struct {
		Metrics []cdpMetric `json:"metrics"`
	}
	if err := c.call(ctx, "Performance.getMetrics", attached.SessionID, nil, &result); err != nil {
		return err
	}
	for _, metric := range result.Metrics {
		v := metric.Value
		switch metric.Name {
		case "JSHeapUsedSize":
			page.HeapBytes = &v
		case "Nodes":
			page.Nodes = &v
		case "LayoutCount":
			page.LayoutCount = &v
		case "TaskDuration":
			page.TaskSeconds = &v
		}
	}
	if page.HeapBytes == nil || page.Nodes == nil || page.LayoutCount == nil || page.TaskSeconds == nil {
		return errors.New("one or more page metrics unavailable")
	}
	return nil
}

// CaptureCDPSnapshot reads metrics from an explicitly authorized browser-level
// WebSocket. It does not use the local AppleScript or Task Manager paths.
func CaptureCDPSnapshot(ctx context.Context, endpoint string) (CDPSnapshot, error) {
	if err := validateCDPURL(endpoint); err != nil {
		return CDPSnapshot{}, err
	}
	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return CDPSnapshot{}, errors.New("could not attach to CDP browser")
	}
	defer conn.CloseNow()
	conn.SetReadLimit(8 << 20)
	c := &cdpSnapshotClient{conn: conn}
	var result struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			Title    string `json:"title"`
			URL      string `json:"url"`
		} `json:"targetInfos"`
	}
	if err := c.call(ctx, "Target.getTargets", "", nil, &result); err != nil {
		return CDPSnapshot{}, err
	}
	if result.TargetInfos == nil {
		return CDPSnapshot{}, errors.New("CDP target list missing")
	}
	snapshot := CDPSnapshot{Complete: true, Pages: []CDPPage{}}
	for _, target := range result.TargetInfos {
		if target.Type != "page" || target.TargetID == "" {
			continue
		}
		snapshot.Pages = append(snapshot.Pages, CDPPage{
			TargetID: target.TargetID, Title: target.Title, URL: snapshotURL(target.URL), Status: "unavailable",
		})
	}
	for i := range snapshot.Pages {
		if ctx.Err() != nil {
			snapshot.Complete = false
			break
		}
		if err := c.readMetrics(ctx, &snapshot.Pages[i]); err != nil {
			snapshot.Complete = false
			continue
		}
		snapshot.Pages[i].Status = "ok"
	}
	return snapshot, nil
}
