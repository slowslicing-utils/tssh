package main

import (
	"fmt"
	"github.com/slowslicing-utils/tssh/internal/version"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// cmdInfo shows detailed information about an instance
func cmdInfo(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: tssh info <name>")
		os.Exit(1)
	}

	cache := getCache()
	ensureCache(cache)
	inst := resolveInstanceOrExit(cache, args[0])

	fmt.Printf("📋 实例详情\n")
	fmt.Printf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	fmt.Printf("  名称:      %s\n", inst.Name)
	fmt.Printf("  ID:        %s\n", inst.ID)
	fmt.Printf("  状态:      %s\n", inst.Status)
	fmt.Printf("  内网 IP:   %s\n", inst.PrivateIP)
	if inst.PublicIP != "" {
		fmt.Printf("  公网 IP:   %s\n", inst.PublicIP)
	}
	if inst.EIP != "" {
		fmt.Printf("  EIP:       %s\n", inst.EIP)
	}
	fmt.Printf("  区域:      %s\n", inst.Region)
	fmt.Printf("  可用区:    %s\n", inst.Zone)

	if len(inst.Tags) > 0 {
		fmt.Printf("  标签:\n")
		for k, v := range inst.Tags {
			fmt.Printf("    %s = %s\n", k, v)
		}
	}

	// Fetch live details from API
	config := mustLoadConfig()
	client, err := NewAliyunClient(config)
	if err != nil {
		return
	}

	detail, err := client.GetInstanceDetail(inst.ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n⚠️  无法获取详细信息: %v\n", err)
		return
	}

	fmt.Printf("\n  规格:      %s\n", detail.InstanceType)
	fmt.Printf("  CPU:       %d 核\n", detail.CPU)
	fmt.Printf("  内存:      %.1f GB\n", float64(detail.Memory)/1024)
	fmt.Printf("  操作系统:  %s\n", detail.OSName)
	fmt.Printf("  创建时间:  %s\n", detail.CreationTime)
	fmt.Printf("  到期时间:  %s\n", detail.ExpiredTime)
	fmt.Printf("  付费类型:  %s\n", detail.ChargeType)
	fmt.Printf("  VPC:       %s\n", detail.VpcID)
	fmt.Printf("  安全组:    %s\n", strings.Join(detail.SecurityGroupIDs, ", "))
}

// cmdDoctor runs self-diagnostics
func cmdDoctor() {
	fmt.Println("🩺 tssh 自检诊断")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	allOK := true

	// 1. Check credentials
	fmt.Print("  凭证配置... ")
	config, err := LoadConfigWithProfile(globalProfile)
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		allOK = false
	} else {
		fmt.Printf("✅ profile=%s region=%s\n", config.ProfileName, config.Region)
	}

	// 2. Test API connectivity
	fmt.Print("  API 连通性... ")
	if config != nil {
		client, err := NewAliyunClient(config)
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			allOK = false
		} else {
			start := time.Now()
			_, apiErr := client.FetchAllInstances()
			elapsed := time.Since(start)
			if apiErr != nil {
				fmt.Printf("❌ %v\n", apiErr)
				allOK = false
			} else {
				fmt.Printf("✅ (%dms)\n", elapsed.Milliseconds())
			}
		}
	} else {
		fmt.Println("⏭️  跳过 (无凭证)")
	}

	// 3. Check cache
	fmt.Print("  本地缓存... ")
	cache := getCache()
	if !cache.Exists() {
		fmt.Println("⚠️  不存在 (运行 tssh sync)")
		allOK = false
	} else {
		instances, err := cache.Load()
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			allOK = false
		} else {
			age := cache.Age()
			status := "✅"
			if age > 24*time.Hour {
				status = "⚠️"
			}
			fmt.Printf("%s %d 台实例, 更新于 %s 前\n", status, len(instances), formatDuration(age))
		}
	}

	// 4. Sensitive dir permissions: ~/.tssh (credentials, history, browser cookies)
	//    and ~/.cache/tssh (instance metadata, history) should be 0700.
	fmt.Print("  目录权限... ")
	checkDirPerm := func() (string, bool) {
		home, _ := os.UserHomeDir()
		var issues []string
		for _, d := range []string{filepath.Join(home, ".tssh"), filepath.Join(home, ".cache", "tssh")} {
			st, err := os.Stat(d)
			if err != nil {
				continue
			}
			mode := st.Mode().Perm()
			if mode&0077 != 0 {
				issues = append(issues, fmt.Sprintf("%s=%04o", d, mode))
			}
		}
		if len(issues) == 0 {
			return "✅ 0700", true
		}
		return "⚠️  group/other 可读: " + strings.Join(issues, ", ") + " (修复: chmod 700)", false
	}
	if status, ok := checkDirPerm(); ok {
		fmt.Println(status)
	} else {
		fmt.Println(status)
		allOK = false
	}

	// 5. Version + profiles
	fmt.Printf("  tssh 版本... %s (%s/%s)\n", version.Value, runtime.GOOS, runtime.GOARCH)
	profiles := ListProfiles()
	if len(profiles) > 0 {
		fmt.Printf("  可用 profiles... %s\n", strings.Join(profiles, ", "))
	}

	if allOK {
		fmt.Println("\n✅ 所有检查通过")
	} else {
		fmt.Println("\n⚠️  部分检查未通过")
	}
}

// formatDuration formats a duration into human-readable text
func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%.1fh", d.Hours())
	}
	return fmt.Sprintf("%.1f天", d.Hours()/24)
}

// execLookPath wraps exec.LookPath
func execLookPath(name string) (string, error) {
	return osexec.LookPath(name)
}

func cmdUpdate() {
	fmt.Fprintln(os.Stderr, "本地加固版已禁用在线更新，请从审查过的源码重新构建")
	os.Exit(1)
}
