package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/slowslicing-utils/tssh/internal/config"
)

// 脚本只传入已完成的参数，候选始终来自本地，不执行用户输入。
const zshScript = `_tssh() {
  local -a args candidates
  (( CURRENT > 2 )) && args=("${(@)words[2,CURRENT-1]}")
  candidates=("${(@f)$(command tssh --complete "${words[1]:t}" "${args[@]}" 2>/dev/null)}")
  compadd -- "${candidates[@]}"
}
compdef _tssh tssh tscp trsync tssh-k8s tssh-net tssh-arms tssh-db
`
const bashScript = `_tssh() {
  local item cur="${COMP_WORDS[COMP_CWORD]}"
  COMPREPLY=()
  while IFS= read -r item; do
    [[ "$item" == "$cur"* ]] && COMPREPLY+=("$item")
  done < <(command tssh --complete "${COMP_WORDS[0]##*/}" "${COMP_WORDS[@]:1:COMP_CWORD-1}" 2>/dev/null)
}
complete -F _tssh tssh tscp trsync tssh-k8s tssh-net tssh-arms tssh-db
`

func cmdCompletion(args []string) {
	shell := filepath.Base(os.Getenv("SHELL"))
	if len(args) > 0 {
		shell = args[0]
	}
	switch shell {
	case "zsh":
		fmt.Print(zshScript)
	case "bash", ".":
		fmt.Print(bashScript)
	default:
		fatalMsg("用法：tssh completion zsh 或 tssh completion bash")
	}
}

func complete(args []string) {
	seen := map[string]bool{}
	for _, s := range candidates(args) {
		if s != "" && !seen[s] && strings.IndexFunc(s, unicode.IsControl) < 0 {
			fmt.Println(s)
			seen[s] = true
		}
	}
}

func candidates(args []string) []string {
	bin := "tssh"
	if len(args) > 0 {
		bin, args = args[0], args[1:]
	}
	var words []string
	profile := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--profile" {
			i++
			if i == len(args) {
				return config.ListProfiles()
			}
			profile = args[i]
			continue
		}
		words = append(words, args[i])
	}
	hosts := func() []string {
		instances, _ := NewCacheWithProfile(config.CacheKey(profile)).Load()
		var names []string
		for _, inst := range instances {
			if !strings.HasPrefix(inst.Name, "-") {
				names = append(names, inst.Name)
			}
		}
		return names
	}
	groups := map[string]string{"tssh-net": "socks fwd run shell vpn browser", "tssh-db": "redis rds", "tssh-k8s": "ks kf logs events", "tssh-arms": "alerts dash ds open query trace"}
	if len(words) == 0 {
		if group := groups[bin]; group != "" {
			return strings.Fields(group + " --profile --help")
		}
		if bin != "tssh" {
			return hosts()
		}
		return append(strings.Fields("auth use profiles sync list ls info exec cp health ping tail watch diff stop start reboot top tunnel web redis rds arms socks fwd run shell vpn browser ks kf logs events doctor ssh-config history completion version help --profile --help --version --list -L"), hosts()...)
	}
	cmd := words[0]
	if cmd == "profiles" {
		if len(words) == 1 {
			return []string{"edit", "delete"}
		}
		if len(words) == 2 && (words[1] == "edit" || words[1] == "delete") {
			return config.ListProfiles()
		}
		return nil
	}
	if len(words) == 1 {
		switch cmd {
		case "use":
			return config.ListProfiles()
		case "auth":
			return append([]string{config.DefaultName}, config.ListProfiles()...)
		case "completion":
			return []string{"zsh", "bash"}
		case "tunnel":
			return strings.Fields("add edit delete list info status start restart stop help")
		case "arms":
			return strings.Fields(groups["tssh-arms"])
		case "redis", "rds":
			return []string{"list", "info", "help"}
		case "list", "ls", "--list", "-l":
			return append([]string{"--tag", "--json", "-j"}, hosts()...)
		case "exec":
			return append(strings.Fields("--grep --json --quiet --progress --timeout --script --tag --notify --async --fetch --stop"), hosts()...)
		case "start", "stop", "reboot":
			return append(hosts(), "-y")
		case "help", "version", "doctor", "history", "sync", "ssh-config":
			return []string{"--profile"}
		case "-L":
			return nil
		}
	}
	if cmd == "tunnel" && len(words) > 1 {
		dir, err := tunnelDir(config.Resolve(profile))
		if err != nil {
			return nil
		}
		ps, _ := presetsAt(dir)
		runs, _ := activeTunnels(dir)
		var names []string
		for _, p := range ps {
			names = append(names, p.Name)
		}
		if len(words) == 2 {
			switch words[1] {
			case "start":
				return append(names, hosts()...)
			case "info", "status", "stop":
				if words[1] == "stop" {
					names = append(names, "all")
				}
				for _, r := range runs {
					names = append(names, r.ID)
				}
				return names
			case "edit", "restart", "delete":
				return names
			}
		}
		if words[len(words)-1] == "-L" {
			return nil
		}
		switch words[1] {
		case "add":
			if len(words) == 3 {
				return hosts()
			}
			return []string{"-L"}
		case "edit":
			return append([]string{"-L", "--rename"}, hosts()...)
		case "start":
			return []string{"-L"}
		}
		return nil
	}
	return hosts()
}
