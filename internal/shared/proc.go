package shared

import (
	"os"
	"os/exec"
	"strings"
	"time"
)

// SleepDuration sleeps N seconds. A trivial helper that callers kept writing
// in slightly different ways (time.Duration math) — centralizing makes the
// call sites read the same.
func SleepDuration(seconds int) {
	time.Sleep(time.Duration(seconds) * time.Second)
}

// SleepMs sleeps N milliseconds.
func SleepMs(ms int) {
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

// 不向浏览器、代理、交互式终端等外部程序传递云端凭据。
func ChildEnv() []string {
	env := []string{}
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(key) {
		case "ALIBABA_CLOUD_ACCESS_KEY_ID", "ALIBABA_CLOUD_ACCESS_KEY_SECRET", "ALIBABA_CLOUD_SECURITY_TOKEN", "TSSH_GRAFANA_TOKEN", "TSSH_WEB_TOKEN", "TSSH_WEBHOOK_URL":
			continue
		}
		env = append(env, item)
	}
	return env
}
func ExecCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = ChildEnv()
	return cmd
}
