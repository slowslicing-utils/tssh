package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/slowslicing-utils/tssh/internal/config"
)

const tunnelHelp = `用法：tssh [--profile 账号] tunnel <操作>
  add <预设名> <实例名或ID> -L 15432:5432 [-L 16379:6379 ...]
  edit <预设名> [实例名或ID] [--rename 新名称] [-L 本地端口:远端端口 ...]
  delete <预设名>                 确认后删除已停用的预设
  list                           查看当前账号的全部预设及临时隧道
  info <预设名或编号>             显示已保存的配置和实际运行的映射
  status [预设名或编号]           查看监听状态与最近的会话错误
  start <预设名>                 启动整组映射
  start <实例> -L 15432:5432     不保存预设，直接启动；可重复 -L
  stop <预设名或编号|all>         停止指定隧道或本账号所有隧道
  restart <预设名>               按已保存的配置重新启动
编辑时提供 -L 会替换整组映射。后台只支持目标实例本机端口。`

func cmdTunnel(args []string) {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(tunnelHelp)
		return
	}
	fatal(tunnelCommand(args), "隧道")
}

func presetsAt(dir string) ([]preset, error) {
	data, err := os.ReadFile(filepath.Join(dir, "presets.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ps []preset
	if err = json.Unmarshal(data, &ps); err != nil {
		return nil, fmt.Errorf("读取预设失败: %w", err)
	}
	return ps, nil
}

func findPreset(ps []preset, name string) int {
	return slices.IndexFunc(ps, func(p preset) bool { return p.Name == name })
}

func parsePreset(p preset, args []string, editing bool) (preset, error) {
	var specs []string
	target := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-L":
			i++
			if i == len(args) {
				return p, errors.New("-L 缺少映射")
			}
			specs = append(specs, args[i])
		case "--rename":
			i++
			if !editing || i == len(args) {
				return p, errors.New("仅编辑时支持 --rename 新名称")
			}
			p.Name = args[i]
		default:
			if target != "" || strings.HasPrefix(args[i], "-") {
				return p, fmt.Errorf("多余的参数 %q", args[i])
			}
			target = args[i]
		}
	}
	if len(specs) > 0 {
		ports, _, err := parseForwards(specs, false)
		if err != nil {
			return p, err
		}
		p.Ports = ports
	}
	if len(p.Ports) == 0 {
		return p, errors.New("请用 -L 指定至少一条映射")
	}
	if target != "" {
		// 只按完整 ID 或唯一名称选择，避免将模糊搜索的结果固化为预设。
		items, err := getCache().Load()
		if err != nil && !strings.HasPrefix(target, "i-") {
			if err = cmdSyncQuiet(); err != nil {
				return p, err
			}
			items, err = getCache().Load()
			if err != nil {
				return p, err
			}
		}
		var matches []Instance
		for _, inst := range items {
			if inst.ID == target {
				matches = []Instance{inst}
				break
			}
			if inst.Name == target {
				matches = append(matches, inst)
			}
		}
		if len(matches) == 1 {
			p.Instance = matches[0].Name
			p.InstanceID = matches[0].ID
		} else if len(matches) == 0 && strings.HasPrefix(target, "i-") && len(target) > 2 && config.ValidName(target) {
			p.Instance = target
			p.InstanceID = target
		} else {
			return p, errors.New("请指定完整实例 ID 或同步后使用唯一实例名")
		}
	}
	if p.InstanceID == "" {
		return p, errors.New("请指定实例名或实例 ID")
	}
	return p, nil
}

func tunnelCommand(args []string) error {
	dir, err := tunnelDir(globalProfile)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// 串行化当前账号的管理操作。进程崩溃时系统会释放锁。
	guard, err := os.OpenFile(filepath.Join(dir, "manager.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	for i := 0; ; i++ {
		ok, e := tryLock(guard)
		if e != nil {
			return e
		}
		if ok {
			break
		}
		if i >= 200 {
			return errors.New("其他隧道操作仍在进行，请稍后重试")
		}
		time.Sleep(50 * time.Millisecond)
	}
	ps, err := presetsAt(dir)
	if err != nil {
		return err
	}
	runs, err := activeTunnels(dir)
	if err != nil {
		return err
	}
	action := args[0]
	name := ""
	if len(args) > 1 {
		name = args[1]
	}
	idx := findPreset(ps, name)
	var run *tunnelEntry
	for i := range runs {
		if name != "" && (runs[i].ID == name || runs[i].Name == name) {
			run = &runs[i]
			break
		}
	}
	usage := errors.New("参数无效，请运行 tssh tunnel help")
	missing := fmt.Errorf("账号 %s 下没有找到 %q", globalProfile, name)
	path := filepath.Join(dir, "presets.json")
	switch action {
	case "list", "ls", "status", "info":
		if len(args) > 2 || (action == "info" && name == "") {
			return usage
		}
		if name != "" && idx < 0 && run == nil {
			return missing
		}
		fmt.Println("账号", globalProfile)
		if len(ps)+len(runs) == 0 {
			fmt.Println("没有预设或运行中的隧道")
			return nil
		}
		for _, p := range ps {
			if name != "" && p.Name != name {
				continue
			}
			var live *tunnelEntry
			for i := range runs {
				if runs[i].Name == p.Name {
					live = &runs[i]
				}
			}
			showTunnel(p, live, action == "info")
		}
		for i, e := range runs {
			if e.ID == name || (name == "" && (e.Name == "" || findPreset(ps, e.Name) < 0)) {
				saved := e.preset
				if j := findPreset(ps, e.Name); j >= 0 {
					saved = ps[j]
				}
				showTunnel(saved, &runs[i], action == "info")
			}
		}
		return nil
	case "add", "save", "edit":
		if len(args) < 3 {
			return usage
		}
		editing := action == "edit"
		if editing && idx < 0 {
			return missing
		}
		if !editing && idx >= 0 {
			return errors.New("已有同名预设，请用 edit 修改")
		}
		if _, err = config.Load(globalProfile); err != nil {
			return err
		}
		p := preset{Name: name}
		if editing {
			p = ps[idx]
		}
		p, err = parsePreset(p, args[2:], editing)
		if err != nil {
			return err
		}
		if !config.ValidName(p.Name) || p.Name == "all" || strings.HasPrefix(p.Name, "t-") {
			return errors.New("预设名无效，不能用 all 或 t- 前缀")
		}
		if p.Name != name && (findPreset(ps, p.Name) >= 0 || run != nil) {
			return errors.New("请先停止隧道，并确保新名称未被占用")
		}
		if editing {
			ps[idx] = p
		} else {
			ps = append(ps, p)
		}
		if err = writeJSON(path, ps); err != nil {
			return err
		}
		fmt.Printf("已保存 %s，共 %d 条映射\n", p.Name, len(p.Ports))
		if run != nil {
			fmt.Printf("运行中的映射未改变，请执行 tssh tunnel restart %s 生效\n", p.Name)
		}
		return nil
	case "delete", "remove":
		if len(args) != 2 {
			return usage
		}
		if idx < 0 {
			return missing
		}
		if run != nil {
			return errors.New("请先停止隧道再删除预设")
		}
		fmt.Printf("删除预设 %s？[y/N] ", name)
		reply, e := bufio.NewReader(os.Stdin).ReadString('\n')
		if e != nil || !strings.EqualFold(strings.TrimSpace(reply), "y") {
			fmt.Println("已取消")
			return nil
		}
		if err = writeJSON(path, slices.Delete(ps, idx, idx+1)); err != nil {
			return err
		}
		fmt.Println("已删除", name)
		return nil
	case "start", "restart":
		if name == "" {
			return usage
		}
		if action == "start" && len(args) > 2 {
			p, e := parsePreset(preset{}, args[1:], false)
			if e != nil {
				return e
			}
			return startWorker(p)
		}
		if len(args) != 2 {
			return usage
		}
		if idx < 0 {
			return missing
		}
		if run != nil {
			if action == "start" {
				return fmt.Errorf("%s 已运行 [%s]", name, run.ID)
			}
			if _, err = config.Load(globalProfile); err != nil {
				return err
			}
			if err = stopWorker(dir, *run); err != nil {
				return err
			}
		}
		return startWorker(ps[idx])
	case "stop":
		if len(args) != 2 {
			return usage
		}
		if name == "all" {
			var errs []error
			for _, e := range runs {
				errs = append(errs, stopWorker(dir, e))
			}
			return errors.Join(errs...)
		}
		if run == nil {
			if idx >= 0 {
				return errors.New("预设未运行")
			}
			return missing
		}
		return stopWorker(dir, *run)
	}
	return usage
}

func showTunnel(p preset, e *tunnelEntry, detail bool) {
	name := p.Name
	if name == "" {
		name = "临时隧道"
	}
	fmt.Printf("%s · %s (%s) ", name, p.Instance, p.InstanceID)
	if e == nil {
		fmt.Printf("已停止，共 %d 条映射\n", len(p.Ports))
		if detail {
			showPorts(p.Ports, nil)
		}
		return
	}
	fmt.Printf("本地监听中 [%s] PID=%d 启动于 %s\n", e.ID, e.PID, e.Started.Format("2006-01-02 15:04:05"))
	if p.InstanceID != e.InstanceID || !slices.Equal(p.Ports, e.Ports) {
		fmt.Println("  配置已修改，重启生效。已保存的映射：")
		showPorts(p.Ports, nil)
		fmt.Println("  实际监听目标", e.InstanceID)
	}
	showPorts(e.Ports, e.Problems)
}
func showPorts(ports []mapping, problems map[int]string) {
	for _, m := range ports {
		fmt.Printf("  127.0.0.1:%d → 127.0.0.1:%d  %s\n", m.Local, m.Remote, problems[m.Local])
	}
}
