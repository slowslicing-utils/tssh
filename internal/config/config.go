package config

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/slowslicing-utils/tssh/internal/model"
)

// TsshConfig is the tssh-specific config file structure (~/.tssh/config.json)
type TsshConfig struct {
	Default  string               `json:"default"`
	Profiles []model.Config       `json:"profiles"`
	Grafana  *model.GrafanaConfig `json:"grafana,omitempty"`
}

// LoadGrafana reads Grafana configuration.
// Priority: env vars → ~/.tssh/config.json
func LoadGrafana() (*model.GrafanaConfig, error) {
	endpoint := os.Getenv("TSSH_GRAFANA_URL")
	token := os.Getenv("TSSH_GRAFANA_TOKEN")

	if endpoint != "" && token != "" {
		return &model.GrafanaConfig{Endpoint: endpoint, Token: token}, nil
	}

	home, _ := os.UserHomeDir()
	tsshConfigPath := filepath.Join(home, ".tssh", "config.json")
	if data, err := os.ReadFile(tsshConfigPath); err == nil {
		var cfg TsshConfig
		if err := json.Unmarshal(data, &cfg); err == nil && cfg.Grafana != nil {
			g := cfg.Grafana
			if endpoint != "" {
				g.Endpoint = endpoint
			}
			if token != "" {
				g.Token = token
			}
			if g.Endpoint == "" || g.Token == "" {
				return nil, fmt.Errorf("grafana 配置不完整: 需要 endpoint 和 token")
			}
			return g, nil
		}
	}

	return nil, fmt.Errorf("未找到 Grafana 配置: 请设置环境变量 TSSH_GRAFANA_URL/TSSH_GRAFANA_TOKEN 或在 ~/.tssh/config.json 中添加 grafana 段")
}

const DefaultName = "default"

var profileName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_.-]{0,63}$`)
var regionName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)

func ValidName(name string) bool { return profileName.MatchString(name) }
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".tssh", "config.json"), nil
}

func readConfig() (string, []byte, TsshConfig, error) {
	var cfg TsshConfig
	path, err := configPath()
	if err != nil {
		return "", nil, cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil, cfg, nil
	}
	if err != nil {
		return path, nil, cfg, err
	}
	if json.Unmarshal(data, &cfg) != nil || strings.TrimSpace(string(data)) == "null" {
		return path, nil, cfg, fmt.Errorf("无法解析 %s，原文件已保留", path)
	}
	seen := map[string]bool{}
	for _, p := range cfg.Profiles {
		if !ValidName(p.ProfileName) || seen[p.ProfileName] {
			return path, nil, cfg, fmt.Errorf("请检查 %s 中重复或无效的账号名称", path)
		}
		seen[p.ProfileName] = true
	}
	return path, data, cfg, nil
}

func (cfg TsshConfig) active() string {
	if cfg.Default != "" {
		return cfg.Default
	}
	return DefaultName
}

// 一次命令只确定一次账号，避免其他终端切换时让缓存和请求使用不同身份。
func Resolve(profile string) string {
	if profile != "" {
		return profile
	}
	_, _, cfg, _ := readConfig()
	return cfg.active()
}

func Load(profile string) (*model.Config, error) {
	_, _, cfg, err := readConfig()
	if err != nil {
		return nil, err
	}
	return cfg.lookup(profile)
}

func (cfg TsshConfig) lookup(profile string) (*model.Config, error) {
	if profile == "" {
		profile = cfg.active()
	}
	for _, p := range cfg.Profiles {
		if p.ProfileName != profile {
			continue
		}
		if p.AccessKeyID == "" || p.AccessKeySecret == "" {
			return nil, fmt.Errorf("凭据不完整，请运行 tssh auth %s", profile)
		}
		if p.Region == "" {
			p.Region = "cn-beijing"
		}
		return &p, nil
	}
	if profile == DefaultName {
		return nil, errors.New("未配置默认账号，请先运行 tssh auth")
	}
	return nil, fmt.Errorf("未配置账号 %s，请运行 tssh auth %s", profile, profile)
}

// 账号名相同但密钥标识或地域变化时，不能命中上一次同步的机器。
func CacheKey(profile string) string {
	p, err := Load(profile)
	if err != nil {
		return "unconfigured"
	}
	sum := sha256.Sum256([]byte(p.ProfileName + "\x00" + p.AccessKeyID + "\x00" + p.Region))
	return fmt.Sprintf("account_%x", sum[:16])
}

func Profiles() ([]model.Config, error) {
	_, _, cfg, err := readConfig()
	if err != nil {
		return nil, err
	}
	profiles := cfg.Profiles
	sort.SliceStable(profiles, func(i, j int) bool {
		return profiles[i].ProfileName == DefaultName && profiles[j].ProfileName != DefaultName
	})
	return profiles, nil
}

func ListProfiles() []string {
	profiles, _ := Profiles()
	var names []string
	for _, p := range profiles {
		names = append(names, p.ProfileName)
	}
	return names
}

// Save 创建或覆盖同名账号。修改和删除时还会复核交互前的记录。
func Save(p model.Config) error         { return changeProfile(nil, &p) }
func Edit(old, next model.Config) error { return changeProfile(&old, &next) }
func Delete(old model.Config) error     { return changeProfile(&old, nil) }

func changeProfile(old, next *model.Config) error {
	if next != nil && (!ValidName(next.ProfileName) || !regionName.MatchString(next.Region) || strings.TrimSpace(next.AccessKeyID) == "" || strings.TrimSpace(next.AccessKeySecret) == "") {
		return errors.New("账号、密钥或地域无效。地域请使用 cn-hangzhou 这样的标识")
	}
	path, data, cfg, err := readConfig()
	if err != nil {
		return err
	}
	root := map[string]json.RawMessage{}
	var entries []json.RawMessage
	if data != nil {
		if err = json.Unmarshal(data, &root); err != nil {
			return err
		}
		if raw := root["profiles"]; raw != nil {
			if err = json.Unmarshal(raw, &entries); err != nil {
				return err
			}
		}
	}
	active := cfg.active()
	idx := -1
	for i, p := range cfg.Profiles {
		if old != nil && p.ProfileName == old.ProfileName {
			if p != *old {
				return errors.New("账号已被其他进程修改，请重新操作")
			}
			idx = i
		} else if next != nil && p.ProfileName == next.ProfileName {
			if old != nil {
				return errors.New("已有同名账号")
			}
			idx = i
		}
	}
	if old != nil && idx < 0 {
		return errors.New("账号已不存在")
	}
	if next == nil {
		entries = append(entries[:idx], entries[idx+1:]...)
		if active == old.ProfileName {
			active = DefaultName
		}
	} else {
		entry, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if idx < 0 {
			entries = append(entries, entry)
		} else {
			var fields, updates map[string]json.RawMessage
			if err = json.Unmarshal(entries[idx], &fields); err != nil {
				return err
			}
			if err = json.Unmarshal(entry, &updates); err != nil {
				return err
			}
			delete(fields, "sts_token")
			for key, val := range updates {
				fields[key] = val
			}
			entries[idx], err = json.Marshal(fields)
			if err != nil {
				return err
			}
		}
		if old != nil && active == old.ProfileName {
			active = next.ProfileName
		}
	}
	root["profiles"], err = json.Marshal(entries)
	if err != nil {
		return err
	}
	return writeConfig(path, root, active)
}

func Use(name string) error {
	if !ValidName(name) {
		return errors.New("请指定有效的账号名")
	}
	path, data, cfg, err := readConfig()
	if err != nil {
		return err
	}
	if _, err = cfg.lookup(name); err != nil {
		return err
	}
	if cfg.active() == name {
		return nil
	}
	var root map[string]json.RawMessage
	if err = json.Unmarshal(data, &root); err != nil {
		return err
	}
	return writeConfig(path, root, name)
}

func writeConfig(path string, root map[string]json.RawMessage, active string) error {
	root["default"], _ = json.Marshal(active)
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("账号目录必须是本机普通目录")
	}
	if err = os.Chmod(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".auth-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(out, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
