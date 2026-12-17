package session

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/slowslicing-utils/tssh/internal/aliyun"
	"github.com/slowslicing-utils/tssh/internal/shared"
)

var relayHost = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

// 只使用现有程序，避免将中转端口暴露给内网其他主机。
func SetupSocatRelay(client *aliyun.Client, jumpID, remoteHost string, remotePort int) (int, string, func(), error) {
	if !relayHost.MatchString(remoteHost) || remotePort < 1 || remotePort > 65535 {
		return 0, "", nil, fmt.Errorf("无效的中转地址或端口")
	}
	port := shared.FindFreePortInRange(19000, 19999)
	cmd := fmt.Sprintf(`command -v socat >/dev/null 2>&1 || exit 127
nohup socat TCP4-LISTEN:%d,bind=127.0.0.1,fork,reuseaddr TCP:%s:%d >/dev/null 2>&1 &
pid=$!
sleep 1
kill -0 "$pid" 2>/dev/null && echo "$pid"`, port, remoteHost, remotePort)
	pid, err := trySocatStart(client, jumpID, cmd)
	if err != nil {
		return 0, "", nil, fmt.Errorf("无法启动中转，请确认远端已安装 socat 且端口可用: %w", err)
	}
	return port, pid, mkSocatCleanup(client, jumpID, pid), nil
}

func trySocatStart(client *aliyun.Client, jumpID, startCmd string) (string, error) {
	res, err := client.RunCommand(jumpID, startCmd, 10)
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
		return "", fmt.Errorf("non-numeric PID %q (socat 可能未安装)", pid)
	}
	return pid, nil
}

func mkSocatCleanup(client *aliyun.Client, jumpID, pid string) func() {
	return func() {
		if pid == "" {
			return
		}
		_, _ = client.RunCommand(jumpID, fmt.Sprintf("kill %s 2>/dev/null", shared.ShellQuote(pid)), 5)
	}
}
