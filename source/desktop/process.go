package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const readyPrefix = "HODA_READY "

type readyOutput struct {
	pending string
	ready   chan string
}

func (r *readyOutput) Write(p []byte) (int, error) {
	r.pending += string(p)
	for {
		i := strings.IndexByte(r.pending, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSpace(r.pending[:i])
		r.pending = r.pending[i+1:]
		if strings.HasPrefix(line, readyPrefix) {
			select {
			case r.ready <- strings.TrimPrefix(line, readyPrefix):
			default:
			}
		}
	}
	if len(r.pending) > 16384 {
		r.pending = ""
	}
	return len(p), nil
}

type engineProcess struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
}

func homePath() (string, error) {
	if p := os.Getenv("HODA_HOME"); p != "" {
		return p, nil
	}
	p, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(p, "HoDA-Lab"), nil
}
func cleanEnvironment(overrides map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, line := range os.Environ() {
		key, _, _ := strings.Cut(line, "=")
		if _, ok := overrides[strings.ToUpper(key)]; !ok {
			env = append(env, line)
		}
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}
func validLocalAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.Port() != "" && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.User == nil
}
func startEngine(executable, home string, log io.Writer) (*engineProcess, string, error) {
	cmd := exec.Command(executable)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = cleanEnvironment(map[string]string{"HODA_DESKTOP": "1", "HODA_SILENT": "1", "HODA_HOME": home})
	hideChild(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", err
	}
	ready := &readyOutput{ready: make(chan string, 1)}
	cmd.Stdout = io.MultiWriter(log, ready)
	cmd.Stderr = log
	if err = cmd.Start(); err != nil {
		stdin.Close()
		return nil, "", err
	}
	p := &engineProcess{cmd: cmd, stdin: stdin, done: make(chan struct{})}
	go func() { p.waitErr = cmd.Wait(); close(p.done) }()
	timer := time.NewTimer(120 * time.Second)
	defer timer.Stop()
	var endpoint string
	select {
	case endpoint = <-ready.ready:
	case <-p.done:
		return nil, "", fmt.Errorf("The engine closed before startup. Check desktop.log: %v", p.waitErr)
	case <-timer.C:
		_ = p.stop()
		return nil, "", errors.New("The engine did not start within two minutes. See desktop.log.")
	}
	if !validLocalAddress(endpoint) {
		_ = p.stop()
		return nil, "", errors.New("Invalid engine address")
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	for i := 0; i < 20; i++ {
		res, e := client.Get(endpoint + "/api/state")
		if e == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return p, endpoint, nil
			}
		}
		select {
		case <-p.done:
			return nil, "", fmt.Errorf("Engine exited: %v", p.waitErr)
		case <-time.After(150 * time.Millisecond):
		}
	}
	_ = p.stop()
	return nil, "", errors.New("The engine started but did not respond.")
}
func (p *engineProcess) stop() error {
	p.stopOnce.Do(func() { _ = p.stdin.Close() })
	select {
	case <-p.done:
		return p.waitErr
	case <-time.After(60 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
		return errors.New("The engine did not shut down within 60 seconds. The latest periodic checkpoint may be recovered on the next launch.")
	}
}
