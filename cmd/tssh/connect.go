package main

import (
	"fmt"
	"os"
)

// requireRunning 拦截 Stopped/Starting/Stopping 等状态; Cloud Assistant 反向通道
// 在 not-running 实例上要么超时 hang, 要么返回看不懂的 InvalidInstance.NotRunning,
// 不如直接挡掉给用户清晰提示.
func requireRunning(inst *Instance, action string) {
	if inst.Status == "Running" {
		return
	}
	fmt.Fprintf(os.Stderr, "⛔ %s (%s) 当前状态: %s, 不能 %s\n", inst.Name, inst.ID, inst.Status, action)
	fmt.Fprintf(os.Stderr, "   先开机: tssh start %s\n", inst.Name)
	os.Exit(1)
}

// cmdConnect connects interactively
func cmdConnect(target string) {
	cache := getCache()
	ensureCache(cache)

	inst := resolveInstanceOrExit(cache, target)
	requireRunning(inst, "连接")

	config := mustLoadConfig()

	fmt.Printf("🔗 连接: %s (%s / %s)\n", inst.Name, inst.ID, inst.PrivateIP)
	err := ConnectSession(config, inst.ID)
	fatal(err, "connect")
}

// cmdRemoteExec runs a command on a single instance (SSH-like)
func cmdRemoteExec(target, command string, timeout int) {
	cache := getCache()
	inst := resolveInstanceOrExit(cache, target)
	requireRunning(inst, "执行命令")

	config := mustLoadConfig()
	client, err := NewAliyunClient(config)
	fatal(err, "create client")

	if timeout <= 0 {
		timeout = 60
	}

	result, err := client.RunCommand(inst.ID, command, timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %s: %v\n", inst.Name, err)
		if result != nil {
			os.Exit(result.ExitCode)
		}
		os.Exit(255) // SSH convention: 255 = SSH/tssh internal error
	}

	fmt.Print(decodeOutput(result.Output))
	os.Exit(result.ExitCode)
}
