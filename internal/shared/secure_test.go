package shared

import (
	"strings"
	"testing"
)

func TestChildEnv(t *testing.T) {
	for _, key := range []string{"ALIBABA_CLOUD_ACCESS_KEY_ID", "ALIBABA_CLOUD_ACCESS_KEY_SECRET", "ALIBABA_CLOUD_SECURITY_TOKEN", "TSSH_GRAFANA_TOKEN"} {
		t.Setenv(key, "fake-test-value")
	}
	if strings.Contains(strings.Join(ExecCommand("unused").Env, "\n"), "fake-test-value") {
		t.Fatal("子进程环境中包含凭据")
	}
}
