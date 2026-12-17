package main

import (
	"github.com/slowslicing-utils/tssh/internal/config"
	"slices"
	"strings"
	"testing"
)

func TestLocalCompletion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"default", "production"} {
		if err := config.Save(Config{ProfileName: name, AccessKeyID: "fake", AccessKeySecret: "fake", Region: "cn-hangzhou"}); err != nil {
			t.Fatal(err)
		}
		if err := NewCacheWithProfile(config.CacheKey(name)).Save([]Instance{{Name: name + "-server"}}); err != nil {
			t.Fatal(err)
		}
	}
	for line, want := range map[string]string{
		"tssh profiles": "edit", "tssh profiles edit": "production", "tssh profiles delete": "default", "tssh": "use", "tssh use": "production", "tssh --profile": "production", "tssh auth": "production", "tssh info": "default-server", "tssh --profile production tunnel": "start", "tssh tunnel start --profile production": "production-server", "tssh --profile production -L 15432:localhost:5432": "production-server", "tssh exec": "--timeout", "tssh completion": "zsh",
	} {
		got := candidates(strings.Fields(line))
		if !slices.Contains(got, want) {
			t.Errorf("%s 缺少 %s", line, want)
		}
		if slices.Contains(got, "production-server") && slices.Contains(got, "default-server") {
			t.Error("实例混入了其他账号")
		}
	}
}
