// Command profile captures a small, deterministic Chrome DevTools performance
// receipt from an ndev-browser session without adding a browser dependency to
// the game itself.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type target struct {
	Type     string `json:"type"`
	URL      string `json:"url"`
	Debugger string `json:"webSocketDebuggerUrl"`
}

type request struct {
	ID     int            `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params,omitempty"`
}

type response struct {
	ID     int             `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

type cdpClient struct {
	connection *websocket.Conn
	nextID     int
}

func (client *cdpClient) call(ctx context.Context, method string, params map[string]any, result any) error {
	client.nextID++
	id := client.nextID
	if err := wsjson.Write(ctx, client.connection, request{ID: id, Method: method, Params: params}); err != nil {
		return err
	}
	for {
		var message response
		if err := wsjson.Read(ctx, client.connection, &message); err != nil {
			return err
		}
		if message.ID != id {
			continue
		}
		if len(message.Error) > 0 {
			return fmt.Errorf("%s: %s", method, message.Error)
		}
		if result != nil && len(message.Result) > 0 {
			return json.Unmarshal(message.Result, result)
		}
		return nil
	}
}

func main() {
	port := flag.Int("port", 0, "Chrome remote-debugging port")
	pageURL := flag.String("url", "http://127.0.0.1:8080", "page to profile")
	output := flag.String("out", "evidence/generated/browser-performance.json", "receipt output")
	wait := flag.Duration("wait", 5*time.Second, "settle time after navigation")
	flag.Parse()
	if *port == 0 {
		fmt.Fprintln(os.Stderr, "-port is required: the remote-debugging port of an already-running Chrome")
		fmt.Fprintln(os.Stderr, "(start one with --remote-debugging-port=<port>, or read it from your browser harness)")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	targets := []target{}
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", *port))
	if err != nil {
		fatal(err)
	}
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(&targets); err != nil {
		fatal(err)
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].Type == "page" && targets[j].Type != "page" })
	if len(targets) == 0 || targets[0].Debugger == "" {
		fatal(fmt.Errorf("no debuggable page on port %d", *port))
	}
	connection, _, err := websocket.Dial(ctx, targets[0].Debugger, nil)
	if err != nil {
		fatal(err)
	}
	defer connection.Close(websocket.StatusNormalClosure, "profile complete")
	client := &cdpClient{connection: connection}
	for _, method := range []string{"Page.enable", "Performance.enable", "Network.enable"} {
		if err := client.call(ctx, method, nil, nil); err != nil {
			fatal(err)
		}
	}
	if err := client.call(ctx, "Network.setCacheDisabled", map[string]any{"cacheDisabled": true}, nil); err != nil {
		fatal(err)
	}
	if err := client.call(ctx, "Page.navigate", map[string]any{"url": *pageURL}, nil); err != nil {
		fatal(err)
	}
	select {
	case <-time.After(*wait):
	case <-ctx.Done():
		fatal(ctx.Err())
	}

	var metricsResult struct {
		Metrics []struct {
			Name  string  `json:"name"`
			Value float64 `json:"value"`
		} `json:"metrics"`
	}
	if err := client.call(ctx, "Performance.getMetrics", nil, &metricsResult); err != nil {
		fatal(err)
	}
	expression := `JSON.stringify((() => {
      const nav = performance.getEntriesByType('navigation')[0];
      const resources = performance.getEntriesByType('resource');
      return {
        navigation: nav ? { duration: nav.duration, domInteractive: nav.domInteractive, loadEventEnd: nav.loadEventEnd, transferSize: nav.transferSize, decodedBodySize: nav.decodedBodySize } : null,
        paints: Object.fromEntries(performance.getEntriesByType('paint').map(e => [e.name, e.startTime])),
        resources: resources.map(r => ({ name: r.name, duration: r.duration, transferSize: r.transferSize, decodedBodySize: r.decodedBodySize })).sort((a,b) => b.duration-a.duration),
        renderer: document.querySelector('#performance-badge')?.textContent ?? null,
        consoleReady: Boolean(document.querySelector('[data-test="join-town"]'))
      };
    })())`
	var evaluation struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := client.call(ctx, "Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true}, &evaluation); err != nil {
		fatal(err)
	}
	var page any
	if err := json.Unmarshal([]byte(evaluation.Result.Value), &page); err != nil {
		fatal(err)
	}
	selectedMetrics := map[string]float64{}
	for _, metric := range metricsResult.Metrics {
		switch metric.Name {
		case "Timestamp", "Documents", "Frames", "JSEventListeners", "Nodes", "LayoutCount", "RecalcStyleCount", "LayoutDuration", "RecalcStyleDuration", "ScriptDuration", "TaskDuration", "JSHeapUsedSize", "JSHeapTotalSize":
			selectedMetrics[metric.Name] = metric.Value
		}
	}
	receipt := map[string]any{
		"schemaVersion": 1,
		"capturedAt":    time.Now().UTC(),
		"target":        *pageURL,
		"cacheDisabled": true,
		"settleMs":      wait.Milliseconds(),
		"page":          page,
		"cdpMetrics":    selectedMetrics,
	}
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		fatal(err)
	}
	if err := os.MkdirAll("evidence/generated", 0o755); err != nil {
		fatal(err)
	}
	if err := os.WriteFile(*output, append(data, '\n'), 0o644); err != nil {
		fatal(err)
	}
	fmt.Println(*output)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "profile:", err)
	os.Exit(1)
}
