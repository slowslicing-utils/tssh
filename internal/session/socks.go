package session

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/slowslicing-utils/tssh/internal/aliyun"
	"github.com/slowslicing-utils/tssh/internal/shared"
)

// 仅启动远端已安装的 microsocks，限制为本机访问。
func StartRemoteSocks(client *aliyun.Client, instanceID string, port int) (string, error) {
	cmd := fmt.Sprintf(`command -v microsocks >/dev/null 2>&1 || exit 127
nohup microsocks -i 127.0.0.1 -p %d >/dev/null 2>&1 &
pid=$!
sleep 1
kill -0 "$pid" 2>/dev/null && echo "$pid"`, port)
	return tryStartSocks(client, instanceID, cmd)
}

func tryStartSocks(client *aliyun.Client, instanceID, startCmd string) (string, error) {
	res, err := client.RunCommand(instanceID, startCmd, 10)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("远端程序未启动，请检查是否已预装以及端口是否可用")
	}
	pid := strings.TrimSpace(shared.DecodeOutput(res.Output))
	if pid == "" {
		return "", fmt.Errorf("empty PID")
	}
	if n, perr := strconv.Atoi(pid); perr != nil || n <= 1 {
		return "", fmt.Errorf("invalid PID %q (microsocks 可能未安装)", pid)
	}
	return pid, nil
}
