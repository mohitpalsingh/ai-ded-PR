package modelsvc

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed litert.py
var liteRTScript string

func IsLiteRT(path string) bool { return strings.EqualFold(filepath.Ext(path), ".litertlm") }

type worker struct {
	requests  *json.Encoder
	responses *json.Decoder
	busy      chan struct{}
}

type workerReply struct {
	Ready bool
	Text  string
	Error string
}

func startLiteRT(ctx context.Context, path string, size int) (*Server, error) {
	python := os.Getenv("AI_DED_PR_PYTHON")
	if python == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		python = filepath.Join(home, ".cache", "ai-pr-review", "litert-venv", "bin", "python")
		if _, err = os.Stat(python); err != nil {
			return nil, fmt.Errorf("run scripts/setup-litert.sh or set AI_DED_PR_PYTHON: %w", err)
		}
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(root, "ai-ded-pr", "litert")
	if err = os.MkdirAll(cache, 0700); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, python, "-I", "-u", "-c", liteRTScript, path, strconv.Itoa(size), cache)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	log, err := os.CreateTemp("", "ai-ded-pr-litert-*.log")
	if err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	cmd.Stderr = log
	if err = cmd.Start(); err != nil {
		log.Close()
		os.Remove(log.Name())
		return nil, err
	}
	log.Close()
	w := &worker{json.NewEncoder(in), json.NewDecoder(out), make(chan struct{}, 1)}
	srv := &Server{Cmd: cmd, Log: log.Name(), worker: w}
	ready := make(chan error, 1)
	go func() {
		var r workerReply
		err := w.responses.Decode(&r)
		if err == nil && !r.Ready {
			err = errors.New("missing ready signal")
		}
		ready <- err
	}()
	startup, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	select {
	case err = <-ready:
		if err == nil {
			os.Remove(log.Name()) // successful runs leave no persistent runtime logs
			return srv, nil
		}
	case <-startup.Done():
		err = startup.Err()
	}
	srv.Stop()
	return nil, fmt.Errorf("LiteRT startup: %w (see %s)", err, srv.Log)
}

func (s *Server) Client() *Client {
	c := NewClient(s.URL)
	c.worker = s.worker
	return c
}

// A cancelled caller can leave immediately. Drain its reply before handing
// the stream to the next caller so answers never cross review requests.
func (w *worker) chat(ctx context.Context, req chatRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	select {
	case w.busy <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	type result struct {
		reply workerReply
		err   error
	}
	done := make(chan result, 1)
	go func() {
		defer func() { <-w.busy }()
		var r workerReply
		err := w.requests.Encode(req)
		if err == nil {
			err = w.responses.Decode(&r)
		}
		if err == nil && r.Error != "" {
			err = fmt.Errorf("LiteRT inference: %s", r.Error)
		}
		done <- result{r, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		return strings.TrimSpace(r.reply.Text), r.err
	}
}
