package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/slowslicing-utils/tssh/internal/config"
	"github.com/slowslicing-utils/tssh/internal/session"
)

type preset struct {
	Name       string    `json:"name,omitempty"`
	Instance   string    `json:"instance"`
	InstanceID string    `json:"instance_id"`
	Ports      []mapping `json:"ports"`
}
type tunnelEntry struct {
	preset
	ID       string         `json:"id"`
	PID      int            `json:"pid"`
	Started  time.Time      `json:"started"`
	Problems map[int]string `json:"problems,omitempty"`
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func tunnelDir(profile string) (string, error) {
	if !config.ValidName(profile) {
		return "", errors.New("无效的账号名称")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".tssh", "tunnels", profile), nil
}

func startWorker(p preset) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	input, err := json.Marshal(p)
	if err != nil {
		return err
	}
	cmd := execCommand(exe, "--profile", globalProfile, "_tunnel-worker")
	detach(cmd)
	cmd.Stdin = strings.NewReader(string(input))
	ready, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer ready.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	// 子进程先绑定所有端口并登记，再给父进程确认。只对本次启动的子进程执行失败回收。
	pid := cmd.Process.Pid
	reply := make(chan workerReply, 1)
	go func() {
		var response workerReply
		if err := json.NewDecoder(ready).Decode(&response); err != nil {
			response.Error = "后台进程未确认启动"
		}
		reply <- response
	}()
	select {
	case r := <-reply:
		if r.Error == "" && r.ID != "" && pid > 1 {
			if err = cmd.Process.Release(); err != nil {
				return err
			}
			fmt.Printf("已启动 %s [%s] PID=%d，共 %d 个本地监听端口\n", p.Name, r.ID, pid, len(p.Ports))
			return nil
		}
		err = fmt.Errorf("启动失败：%s", r.Error)
	case <-time.After(10 * time.Second):
		err = errors.New("后台进程启动超时")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return err
}

type workerReply struct{ ID, Error string }

func runWorker() (err error) {
	enc := json.NewEncoder(os.Stdout)
	ready := false
	defer func() {
		if err != nil && !ready {
			_ = enc.Encode(workerReply{Error: err.Error()})
		}
	}()
	var p preset
	if err = json.NewDecoder(os.Stdin).Decode(&p); err != nil {
		return err
	}
	dir, err := tunnelDir(globalProfile)
	if err != nil {
		return err
	}
	cfg, err := config.Load(globalProfile)
	if err != nil {
		return err
	}
	e := tunnelEntry{preset: p, ID: "t-" + rand.Text()[:12], PID: os.Getpid(), Started: time.Now(), Problems: map[int]string{}}
	base := filepath.Join(dir, e.ID)
	lock, err := os.OpenFile(base+".lock", os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(base + ".lock")
	defer lock.Close()
	if ok, err := tryLock(lock); err != nil || !ok {
		return errors.New("无法锁定后台进程记录")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	defer os.Remove(base + ".stop")
	defer os.Remove(base + ".json")
	var mu sync.Mutex
	closed := false
	defer func() { mu.Lock(); closed = true; mu.Unlock() }()
	report := func(port int, msg string) {
		mu.Lock()
		defer mu.Unlock()
		if closed || e.Problems[port] == msg {
			return
		}
		if msg == "" {
			delete(e.Problems, port)
		} else {
			e.Problems[port] = msg
		}
		_ = writeJSON(base+".json", e)
	}
	g, err := session.BindForwards(cfg, p.InstanceID, p.Ports, report)
	if err != nil {
		return err
	}
	defer g.Close()
	mu.Lock()
	err = writeJSON(base+".json", e)
	mu.Unlock()
	if err != nil {
		return err
	}
	if err = enc.Encode(workerReply{ID: e.ID}); err != nil {
		return err
	}
	ready = true
	os.Stdout.Close()
	go func() {
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, err := os.Stat(base + ".stop"); err == nil {
					cancel()
					return
				}
				if _, err := os.Stat(base + ".json"); errors.Is(err, os.ErrNotExist) {
					cancel()
					return
				}
			}
		}
	}()
	return g.Wait(ctx)
}

// 锁由子进程持有，进程异常退出后由系统释放，绝不根据历史 PID 发信号。
func workerAlive(base string) (bool, error) {
	f, err := os.OpenFile(base+".lock", os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	acquired, err := tryLock(f)
	return !acquired, err
}

func activeTunnels(dir string) ([]tunnelEntry, error) {
	files, err := filepath.Glob(filepath.Join(dir, "t-*.json"))
	if err != nil {
		return nil, err
	}
	var result []tunnelEntry
	for _, file := range files {
		base := strings.TrimSuffix(file, ".json")
		live, err := workerAlive(base)
		if err != nil {
			return nil, err
		}
		if !live {
			continue
		}
		raw, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var e tunnelEntry
		if json.Unmarshal(raw, &e) != nil || e.ID != filepath.Base(base) || e.PID <= 1 {
			return nil, errors.New("隧道状态文件无效")
		}
		result = append(result, e)
	}
	return result, nil
}

func stopWorker(dir string, e tunnelEntry) error {
	base := filepath.Join(dir, e.ID)
	if err := os.WriteFile(base+".stop", nil, 0600); err != nil {
		return err
	}
	for i := 0; i < 100; i++ {
		live, err := workerAlive(base)
		if err != nil {
			return err
		}
		if !live {
			os.Remove(base + ".stop")
			fmt.Printf("已停止 %s [%s]\n", e.Name, e.ID)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("隧道 %s 未确认停止", e.ID)
}
