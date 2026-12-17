package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/slowslicing-utils/tssh/internal/config"
	"golang.org/x/term"
)

func cmdUse(args []string) {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println("tssh use <账号名>  切换默认账号。可用 tssh profiles 查看已保存账号。")
		return
	}
	if len(args) != 1 || globalProfile != "" {
		fatalMsg("用法：tssh use <账号名>，无需同时指定 --profile")
	}
	fatal(config.Use(args[0]), "切换默认账号")
	fmt.Printf("默认账号已切换为 %s\n", args[0])
}

func cmdProfiles(args []string) {
	profiles, err := config.Profiles()
	fatal(err, "读取账号")
	if len(args) > 0 {
		if len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
			fmt.Println("tssh profiles [edit|delete <账号名>]  查看、修改或删除本地账号")
			return
		}
		if len(args) != 2 || (args[0] != "edit" && args[0] != "delete") {
			fatalMsg("用法：tssh profiles edit <账号名> 或 tssh profiles delete <账号名>")
		}
		for _, p := range profiles {
			if p.ProfileName == args[1] {
				fatal(manageProfile(args[0], p), "管理账号")
				return
			}
		}
		fatalMsg("找不到指定账号，请运行 tssh profiles 查看")
	}
	active := config.Resolve("")
	if len(profiles) == 0 || profiles[0].ProfileName != config.DefaultName {
		fmt.Println("  default  未配置，请运行 tssh auth")
	}
	for _, p := range profiles {
		marker := " "
		if p.ProfileName == active {
			marker = "→"
		}
		region := p.Region
		if region == "" {
			region = "cn-beijing"
		}
		fmt.Printf("%s %-16s %s\n", marker, p.ProfileName, region)
	}
}

func cmdAuth(args []string) {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println("tssh auth [账号名]  保存本地账号，默认使用 default。密钥输入时隐藏，明文保存在 ~/.tssh/config.json，仅本人可读写。")
		return
	}
	name := globalProfile
	if len(args) > 1 || (len(args) == 1 && name != "") {
		fatal(fmt.Errorf("用法为 tssh auth [账号名]"), "配置账号")
	}
	if len(args) == 1 {
		name = args[0]
	}
	if name == "" {
		name = config.DefaultName
	}
	if !config.ValidName(name) {
		fatal(fmt.Errorf("账号名须以字母或数字开头，可包含中文、点、下划线和短横线，最长 64 字符"), "配置账号")
	}
	fatal(promptAuth(name), "配置账号")
}

func promptAuth(name string) error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return fmt.Errorf("请在交互式终端中运行，避免密钥进入命令历史")
	}
	profiles, err := config.Profiles()
	if err != nil {
		return err
	}
	fmt.Printf("配置账号 %s · 密钥将明文保存到 ~/.tssh/config.json（仅本人可读写）\n", name)
	reader := bufio.NewReader(os.Stdin)
	line := func(prompt string) (string, error) {
		fmt.Print(prompt)
		s, err := reader.ReadString('\n')
		if err != nil {
			return "", fmt.Errorf("输入中断，未保存")
		}
		return strings.TrimSpace(s), nil
	}
	for _, p := range profiles {
		if p.ProfileName == name {
			answer, err := line("此账号已存在，替换凭据？[y/N] ")
			if err != nil {
				return err
			}
			if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
				fmt.Println("已取消")
				return nil
			}
		}
	}
	id, err := line("KEY_ID: ")
	if err != nil {
		return err
	}
	if id == "" {
		return fmt.Errorf("KEY_ID 不能为空")
	}
	if reader.Buffered() != 0 {
		return fmt.Errorf("请逐项输入，未保存")
	}
	secret, err := hiddenSecret(fd, false)
	if err != nil {
		return err
	}
	defer clear(secret)
	region, err := line("REGION_ID（如 cn-hangzhou）: ")
	if err != nil {
		return err
	}
	if err = config.Save(Config{ProfileName: name, AccessKeyID: id, AccessKeySecret: string(secret), Region: region}); err != nil {
		return err
	}
	prefix := "tssh"
	if name != config.Resolve("") {
		prefix += " --profile " + name
	}
	fmt.Printf("已保存 %s（%s）。运行 %s sync 验证凭据并同步实例。\n", name, region, prefix)
	return nil
}

// 中断输入时恢复终端回显。
func hiddenSecret(fd int, keep bool) ([]byte, error) {
	state, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	defer signal.Stop(ch)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ch:
			term.Restore(fd, state)
			fmt.Fprintln(os.Stderr, "\n已取消")
			os.Exit(130)
		case <-done:
		}
	}()
	if keep {
		fmt.Print("KEY_SECRET（隐藏，回车保留）: ")
	} else {
		fmt.Print("KEY_SECRET（输入隐藏）: ")
	}
	secret, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil || (!keep && len(secret) == 0) {
		return nil, fmt.Errorf("密钥为空或输入已中断，未保存")
	}
	return secret, nil
}

func manageProfile(action string, old Config) error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return fmt.Errorf("请在交互式终端中操作")
	}
	reader := bufio.NewReader(os.Stdin)
	ask := func(label, previous string) (string, error) {
		fmt.Print(label)
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", fmt.Errorf("输入中断，未保存")
		}
		if value := strings.TrimSpace(line); value != "" {
			return value, nil
		}
		return previous, nil
	}
	if action == "delete" {
		if config.Resolve("") == old.ProfileName {
			if old.ProfileName != config.DefaultName && slices.Contains(config.ListProfiles(), config.DefaultName) {
				fmt.Println("删除后将切回 default。")
			} else {
				fmt.Println("删除后将没有可用的默认账号，请重新认证或运行 tssh use 选择其他账号。")
			}
		}
		reply, err := ask(fmt.Sprintf("仅删除本地账号 %s，不撤销云端密钥。确认删除？[y/N] ", old.ProfileName), "")
		if err != nil {
			return err
		}
		if !strings.EqualFold(reply, "y") && !strings.EqualFold(reply, "yes") {
			fmt.Println("已取消")
			return nil
		}
		if err = config.Delete(old); err != nil {
			return err
		}
		fmt.Println("已删除本地账号", old.ProfileName)
		return nil
	}
	fmt.Println("逐项修改，回车保留原值。")
	next := old
	var err error
	next.ProfileName, err = ask("账号名 ["+old.ProfileName+"]: ", old.ProfileName)
	if err != nil {
		return err
	}
	next.AccessKeyID, err = ask("KEY_ID ["+old.AccessKeyID+"]: ", old.AccessKeyID)
	if err != nil {
		return err
	}
	if reader.Buffered() != 0 {
		return fmt.Errorf("请逐项输入，未保存")
	}
	secret, err := hiddenSecret(fd, true)
	if err != nil {
		return err
	}
	defer clear(secret)
	if len(secret) > 0 {
		next.AccessKeySecret = string(secret)
	}
	if next.AccessKeyID != old.AccessKeyID || len(secret) > 0 {
		next.SecurityToken = ""
	}
	next.Region, err = ask("REGION_ID ["+old.Region+"]: ", old.Region)
	if err != nil {
		return err
	}
	if next == old {
		fmt.Println("账号未变更")
		return nil
	}
	if err = config.Edit(old, next); err != nil {
		return err
	}
	fmt.Printf("已保存 %s（%s）\n", next.ProfileName, next.Region)
	return nil
}
