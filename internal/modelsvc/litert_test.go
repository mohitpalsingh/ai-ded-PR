package modelsvc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestWorkerCancellationDrainsResponse(t *testing.T) {
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	req, input := io.Pipe()
	output, resp := io.Pipe()
	defer req.Close()
	defer output.Close()
	w := &worker{json.NewEncoder(input), json.NewDecoder(output), make(chan struct{}, 1)}
	c := (&Server{worker: w}).Client()
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := c.Chat(first, "review", "first"); done <- err }()
	decoded := json.NewDecoder(req)
	var r chatRequest
	time.AfterFunc(3*time.Second, func() { req.Close(); resp.Close() })
	if err := decoded.Decode(&r); err != nil {
		t.Fatal(err)
	}
	if len(r.Messages) != 2 || r.Messages[1].Content != "first" || r.MaxTokens != 4096 {
		t.Fatalf("bad request %+v", r)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	go func() {
		enc := json.NewEncoder(resp)
		enc.Encode(workerReply{Text: "stale"})
		if decoded.Decode(&r) == nil {
			enc.Encode(workerReply{Text: "fresh"})
		}
	}()
	if got, err := c.Chat(ctx, "review", "second"); err != nil || got != "fresh" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestWorkerErrors(t *testing.T) {
	for _, reply := range []string{"", "!", `{"error":"RuntimeError"}`} {
		w := &worker{json.NewEncoder(io.Discard), json.NewDecoder(strings.NewReader(reply)), make(chan struct{}, 1)}
		if _, err := w.chat(context.Background(), chatRequest{}); err == nil {
			t.Errorf("accepted %q", reply)
		}
	}
}

func TestLiteRTSelection(t *testing.T) {
	if IsLiteRT("x.gguf") || !IsLiteRT("a b.LITERTLM") {
		t.Fatal("model selection")
	}
	t.Setenv("AI_DED_PR_PYTHON", t.TempDir()+"/missing")
	_, err := StartServer(context.Background(), "not-llama", "x.litertlm", 0, 8192, false)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatal(err)
	}
}
