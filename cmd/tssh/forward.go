package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/slowslicing-utils/tssh/internal/session"
)

type mapping = session.Mapping

// 两段写法保留 local:host，用数字作第二段时明确表示远端端口。
func parseMapping(spec string) (mapping, string, error) {
	parts := strings.Split(spec, ":")
	host, remote := "127.0.0.1", parts[0]
	switch len(parts) {
	case 1:
	case 2:
		if _, err := strconv.Atoi(parts[1]); err == nil {
			remote = parts[1]
		} else {
			host = parts[1]
		}
	case 3:
		host, remote = parts[1], parts[2]
	default:
		return mapping{}, "", fmt.Errorf("无效的映射 %q", spec)
	}
	local, e1 := strconv.Atoi(parts[0])
	rp, e2 := strconv.Atoi(remote)
	if e1 != nil || e2 != nil || local < 1 || local > 65535 || rp < 1 || rp > 65535 || host == "" {
		return mapping{}, "", fmt.Errorf("无效的映射 %q，端口范围 1–65535", spec)
	}
	if host == "localhost" || host == "127.0.0.1" {
		host = ""
	}
	return mapping{Local: local, Remote: rp}, host, nil
}

func parseForwards(specs []string, foreground bool) ([]mapping, string, error) {
	var ports []mapping
	var relay string
	seen := map[int]bool{}
	for _, s := range specs {
		m, host, err := parseMapping(s)
		if err != nil {
			return nil, "", err
		}
		if host != "" && (!foreground || len(specs) > 1) {
			return nil, "", fmt.Errorf("跨主机中转只支持前台单端口，批量映射请用 本地端口:远端端口")
		}
		if seen[m.Local] {
			return nil, "", fmt.Errorf("重复的本地端口 %d", m.Local)
		}
		seen[m.Local] = true
		ports = append(ports, m)
		relay = host
	}
	return ports, relay, nil
}

func cmdPortForward(target string, specs []string) error {
	ports, host, err := parseForwards(specs, true)
	if err != nil {
		return err
	}
	inst := resolveInstanceOrExit(getCache(), target)
	requireRunning(inst, "端口转发")
	cfg := mustLoadConfig()
	if host != "" {
		client, err := NewAliyunClient(cfg)
		if err != nil {
			return err
		}
		port, _, cleanup, err := setupSocatRelay(client, inst.ID, host, ports[0].Remote)
		if err != nil {
			return err
		}
		defer cleanup()
		fmt.Printf("经 %s 中转到 %s:%d\n", inst.Name, host, ports[0].Remote)
		ports[0].Remote = port
	}
	return session.Foreground(cfg, inst.ID, ports)
}
