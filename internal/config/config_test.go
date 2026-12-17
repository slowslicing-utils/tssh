package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/slowslicing-utils/tssh/internal/model"
)

func TestLoadFromTsshConfig(t *testing.T) {
	os.Unsetenv("ALIBABA_CLOUD_ACCESS_KEY_ID")
	os.Unsetenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET")

	// Create temp ~/.tssh/config.json
	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	tsshDir := filepath.Join(home, ".tssh")
	os.MkdirAll(tsshDir, 0755)

	cfg := TsshConfig{
		Default: "prod",
		Profiles: []model.Config{
			{ProfileName: "prod", AccessKeyID: "prod-id", AccessKeySecret: "prod-secret", Region: "cn-hangzhou"},
			{ProfileName: "staging", AccessKeyID: "stg-id", AccessKeySecret: "stg-secret", Region: ""},
		},
	}

	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(tsshDir, "config.json"), data, 0644)

	// 读取指定账号
	result, err := Load("prod")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.AccessKeyID != "prod-id" {
		t.Errorf("expected prod-id, got %s", result.AccessKeyID)
	}
	if result.Region != "cn-hangzhou" {
		t.Errorf("expected cn-hangzhou, got %s", result.Region)
	}

	// Load specific profile
	result, err = Load("staging")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.AccessKeyID != "stg-id" {
		t.Errorf("expected stg-id, got %s", result.AccessKeyID)
	}
	if result.Region != "cn-beijing" {
		t.Errorf("empty region should default to cn-beijing, got %s", result.Region)
	}
}

func TestLoadFromTsshConfig_ProfileNotFound(t *testing.T) {
	os.Unsetenv("ALIBABA_CLOUD_ACCESS_KEY_ID")
	os.Unsetenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET")

	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	tsshDir := filepath.Join(home, ".tssh")
	os.MkdirAll(tsshDir, 0755)

	cfg := TsshConfig{
		Profiles: []model.Config{
			{ProfileName: "prod", AccessKeyID: "id", AccessKeySecret: "secret"},
		},
	}
	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(tsshDir, "config.json"), data, 0644)

	_, err := Load("nonexistent")
	if err == nil {
		t.Error("expected error for missing profile")
	}
}

// --- Grafana config tests ---

func TestLoadGrafanaFromEnv(t *testing.T) {
	os.Setenv("TSSH_GRAFANA_URL", "https://grafana.example.com")
	os.Setenv("TSSH_GRAFANA_TOKEN", "glsa_test_token")
	defer func() {
		os.Unsetenv("TSSH_GRAFANA_URL")
		os.Unsetenv("TSSH_GRAFANA_TOKEN")
	}()

	cfg, err := LoadGrafana()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Endpoint != "https://grafana.example.com" {
		t.Errorf("expected https://grafana.example.com, got %s", cfg.Endpoint)
	}
	if cfg.Token != "glsa_test_token" {
		t.Errorf("expected glsa_test_token, got %s", cfg.Token)
	}
}

func TestLoadGrafanaFromConfigFile(t *testing.T) {
	os.Unsetenv("TSSH_GRAFANA_URL")
	os.Unsetenv("TSSH_GRAFANA_TOKEN")

	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	tsshDir := filepath.Join(home, ".tssh")
	os.MkdirAll(tsshDir, 0755)

	cfg := TsshConfig{
		Profiles: []model.Config{
			{ProfileName: "default", AccessKeyID: "id", AccessKeySecret: "secret"},
		},
		Grafana: &model.GrafanaConfig{
			Endpoint: "https://grafana.test.com",
			Token:    "glsa_file_token",
		},
	}
	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(tsshDir, "config.json"), data, 0644)

	result, err := LoadGrafana()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Endpoint != "https://grafana.test.com" {
		t.Errorf("expected https://grafana.test.com, got %s", result.Endpoint)
	}
	if result.Token != "glsa_file_token" {
		t.Errorf("expected glsa_file_token, got %s", result.Token)
	}
}

func TestLoadGrafanaEnvOverridesFile(t *testing.T) {
	os.Setenv("TSSH_GRAFANA_URL", "https://env-grafana.com")
	os.Unsetenv("TSSH_GRAFANA_TOKEN")
	defer os.Unsetenv("TSSH_GRAFANA_URL")

	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	tsshDir := filepath.Join(home, ".tssh")
	os.MkdirAll(tsshDir, 0755)

	cfg := TsshConfig{
		Grafana: &model.GrafanaConfig{
			Endpoint: "https://file-grafana.com",
			Token:    "glsa_file_token",
		},
	}
	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(tsshDir, "config.json"), data, 0644)

	result, err := LoadGrafana()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Endpoint != "https://env-grafana.com" {
		t.Errorf("env should override file endpoint, got %s", result.Endpoint)
	}
	if result.Token != "glsa_file_token" {
		t.Errorf("token should come from file, got %s", result.Token)
	}
}

func TestLoadGrafanaNoConfig(t *testing.T) {
	os.Unsetenv("TSSH_GRAFANA_URL")
	os.Unsetenv("TSSH_GRAFANA_TOKEN")

	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	_, err := LoadGrafana()
	if err == nil {
		t.Error("expected error when no grafana config exists")
	}
}

func TestLoadGrafanaIncompleteConfig(t *testing.T) {
	os.Unsetenv("TSSH_GRAFANA_URL")
	os.Unsetenv("TSSH_GRAFANA_TOKEN")

	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	tsshDir := filepath.Join(home, ".tssh")
	os.MkdirAll(tsshDir, 0755)

	// Only endpoint, no token
	cfg := TsshConfig{
		Grafana: &model.GrafanaConfig{
			Endpoint: "https://grafana.test.com",
			Token:    "",
		},
	}
	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(tsshDir, "config.json"), data, 0644)

	_, err := LoadGrafana()
	if err == nil {
		t.Error("expected error for incomplete grafana config")
	}
}

// --- Additional tests for 100% coverage ---

func TestLoadFromTsshConfig_NoDefaultFallsToDefault(t *testing.T) {
	os.Unsetenv("ALIBABA_CLOUD_ACCESS_KEY_ID")
	os.Unsetenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET")

	home := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", home)
	defer os.Setenv("HOME", origHome)

	tsshDir := filepath.Join(home, ".tssh")
	os.MkdirAll(tsshDir, 0755)

	// No "default" field in config, and no explicit profile → falls to "default" profile name
	cfg := TsshConfig{
		Default: "",
		Profiles: []model.Config{
			{ProfileName: "default", AccessKeyID: "def-id", AccessKeySecret: "def-secret", Region: "cn-beijing"},
		},
	}
	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(tsshDir, "config.json"), data, 0644)

	result, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.AccessKeyID != "def-id" {
		t.Errorf("expected def-id, got %s", result.AccessKeyID)
	}
}

func TestLocalCredentialsOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_ID", "external")
	t.Setenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET", "external")
	t.Setenv("ALIBABA_CLOUD_PROFILE", "prod")
	dir := filepath.Join(home, ".aliyun")
	os.Mkdir(dir, 0700)
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"current":"default","profiles":[{"name":"default","access_key_id":"other","access_key_secret":"other"}]}`), 0600)
	if len(ListProfiles()) != 0 {
		t.Fatal("不应列出外部账号")
	}
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), "tssh auth") {
		t.Fatal("未提示认证")
	}
	p := model.Config{ProfileName: "prod", AccessKeyID: "abc", AccessKeySecret: "secret", Region: "cn-hangzhou"}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(""); err == nil {
		t.Fatal("命名账号不能代替默认账号")
	}
	p.ProfileName = "default"
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	key := CacheKey("")
	if key != CacheKey("default") || key == CacheKey("prod") {
		t.Fatal("账号缓存未隔离")
	}
	p.Region = "cn-beijing"
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if key == CacheKey("") {
		t.Fatal("地域变更后使用了旧缓存")
	}
	if !reflect.DeepEqual(ListProfiles(), []string{"default", "prod"}) {
		t.Fatal(ListProfiles())
	}
	for _, name := range []string{"default", "prod"} {
		got, err := Load(name)
		if err != nil || got.AccessKeyID != "abc" || got.AccessKeySecret != "secret" {
			t.Fatal("凭据未正确保存")
		}
	}
	path, _ := configPath()
	for file, mode := range map[string]os.FileMode{path: 0600, filepath.Dir(path): 0700} {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal("权限错误")
		}
	}
}

func TestSavePreservesSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path, _ := configPath()
	os.Mkdir(filepath.Dir(path), 0755)
	os.WriteFile(path, []byte(`{"other":true,"grafana":{"endpoint":"local","token":"fake"},"profiles":[{"name":"dev","custom":"keep"}]}`), 0644)
	p := model.Config{ProfileName: "default", Region: "cn-hangzhou", AccessKeyID: "test", AccessKeySecret: "fake"}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	for _, want := range []string{"keep", "grafana", "other"} {
		if !strings.Contains(string(raw), want) {
			t.Fatal(want)
		}
	}
	os.WriteFile(path, []byte("{"), 0600)
	if Save(p) == nil {
		t.Fatal("覆盖了损坏的文件")
	}
	if data, _ := os.ReadFile(path); string(data) != "{" {
		t.Fatal("原文件丢失")
	}
}

func TestSwitchDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := model.Config{ProfileName: "default", Region: "cn-hangzhou", AccessKeyID: "one", AccessKeySecret: "test"}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	original := CacheKey("")
	p.ProfileName = "production"
	p.AccessKeyID = "two"
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := Use("production"); err != nil {
		t.Fatal(err)
	}
	if CacheKey("") == original || CacheKey("") != CacheKey("production") {
		t.Fatal("默认账号缓存未切换")
	}
	if err := Use("missing"); err == nil {
		t.Fatal("应拒绝未知账号")
	}
	p.ProfileName = "default"
	p.AccessKeyID = "one"
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if x, err := Load("default"); err != nil || x.AccessKeyID != "one" {
		t.Fatal("单次指定失败")
	}
	if x, err := Load(""); err != nil || x.AccessKeyID != "two" {
		t.Fatal("默认选择丢失")
	}
	if err := Use("default"); err != nil || CacheKey("") != original {
		t.Fatal("切回失败")
	}
}

func TestEditAndDeleteProfiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base := model.Config{ProfileName: "default", Region: "cn-hangzhou", AccessKeyID: "fake-id", AccessKeySecret: "fake-secret"}
	old := base
	old.ProfileName = "prod"
	for _, p := range []model.Config{base, old} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := Use("prod"); err != nil {
		t.Fatal(err)
	}
	if Edit(old, base) == nil {
		t.Fatal("不应覆盖其他账号")
	}
	next := old
	next.ProfileName = "新账号"
	next.Region = "cn-shanghai"
	if err := Edit(old, next); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(""); err != nil || *got != next {
		t.Fatal("当前账号修改未生效")
	}
	if Delete(old) == nil {
		t.Fatal("不应删除已改名的账号")
	}
	stale := next
	stale.AccessKeyID = "different"
	if Delete(stale) == nil {
		t.Fatal("不应删除已更新的账号")
	}
	if err := Delete(next); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(""); err != nil || *got != base {
		t.Fatal("删除后未切回 default")
	}
	if err := Delete(base); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(""); err == nil || len(ListProfiles()) != 0 {
		t.Fatal("未清空账号")
	}
}
