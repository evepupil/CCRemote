package app

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// version 默认值；CI 打包时通过 -ldflags "-X github.com/ccremote/ccr/internal/app.version=..." 注入
var version = "0.1.0"

func sshExec(cfg *Config, cmd string) (string, error) {
	return NewSSH(cfg).Exec(cmd)
}

func Main(args []string) int {
	if len(args) == 0 {
		return cmdDefault()
	}
	cmd := args[0]
	rest := args[1:]
	// 远端替身：这个二进制在 Mac 上名叫 git，被调用时走这里
	if cmd == "__git" || strings.EqualFold(filepath.Base(os.Args[0]), "git") || strings.EqualFold(filepath.Base(os.Args[0]), "git.exe") {
		return GitShim(os.Args[1:])
	}
	switch cmd {
	case "init":
		return cmdInit(rest)
	case "add":
		return cmdAdd(rest)
	case "ls", "list":
		return cmdList()
	case "rm", "remove":
		return cmdRemove(rest)
	case "open", "run":
		return cmdOpen(rest)
	case "status", "st":
		return cmdStatus()
	case "sync":
		return cmdSync(rest)
	case "provider", "prov":
		return cmdProvider(rest)
	case "sessions", "session":
		return cmdSessions(rest)
	case "exec":
		return cmdExec(rest)
	case "doctor":
		return cmdDoctor()
	case "tunnel", "daemon":
		return cmdTunnel(rest)
	case "help", "-h", "--help":
		usage()
		return 0
	case "version", "-v", "--version":
		fmt.Println("ccr " + version)
		return 0
	default:
		// ccr <项目名> 直接开
		return cmdOpen(append([]string{cmd}, rest...))
	}
}

// ---------- init ----------

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	user := fs.String("user", "", "CCRemote 用户名（首版只做标识，用来隔离远端工作区）")
	host := fs.String("host", "", "ssh 目标，如 golfjoy@100.73.218.30 或 ~/.ssh/config 里的别名")
	port := fs.Int("port", 0, "ssh 端口（默认 22）")
	ident := fs.String("identity", "", "私钥路径（留空用默认密钥/agent）")
	root := fs.String("root", "", "远端每用户根目录（默认 ~/ccr/<user>）")
	mutagenPath := fs.String("mutagen", "", "mutagen 可执行文件路径")
	macBinary := fs.String("mac-binary", "", "远端替身用的可执行文件（默认找同目录的 ccr-darwin-arm64）")
	installKey := fs.Bool("install-key", false, "把本机公钥装到远端 authorized_keys")
	_ = fs.Parse(reorderArgs(args, "--user", "--host", "--port", "--identity", "--root", "--mutagen", "--mac-binary"))

	if *user == "" || *host == "" {
		fmt.Println("用法: ccr init --user <名字> --host <user@host> [--port 22]")
		return 2
	}
	if strings.ContainsAny(*user, "/ \\:@") {
		fmt.Println("用户名不能带 / \\ : @")
		return 2
	}
	// --host 可以直接写 ~/.ssh/config 里的别名，这里展开成一段 ssh 配置
	target := *host
	identOverride := ""
	if *ident != "" {
		if abs, err := filepath.Abs(*ident); err == nil {
			identOverride = abs
		}
	}
	block, err := resolveHostBlock(target, *port, identOverride)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	cfg := &Config{User: *user, SSHHost: target, Mutagen: *mutagenPath, Block: block}
	cfg.RemoteRoot = *root
	if cfg.RemoteRoot == "" {
		cfg.RemoteRoot = "~/ccr/" + cfg.User
	}
	// 远端根目录必须是 mac 上的路径。git-bash 会把 /tmp/x 之类的参数改写成 C:/Users/...，
	// 那种值一旦发过去就会在 mac 上建出一个叫 "C:" 的目录（踩过）。
	if len(cfg.RemoteRoot) >= 2 && cfg.RemoteRoot[1] == ':' || (!strings.HasPrefix(cfg.RemoteRoot, "/") && !strings.HasPrefix(cfg.RemoteRoot, "~")) {
		fmt.Printf("--root 要写远端（mac）上的路径，比如 ~/ccr/%s 或 /Users/xxx/ccr/%s\n", cfg.User, cfg.User)
		fmt.Printf("现在这个值像是本机路径：%s\n", cfg.RemoteRoot)
		fmt.Println("（git-bash 会把 /tmp/... 这类参数自动改写成 Windows 路径，换成 ~/... 就没事）")
		return 2
	}
	cfg.CreatedAt = time.Now().Format(time.RFC3339)
	if err := cfg.writeSSHConfig(); err != nil {
		fmt.Println("写 SSH 配置失败：" + err.Error())
		return 1
	}
	if err := cfg.Save(); err != nil {
		fmt.Println("写配置失败：" + err.Error())
		return 1
	}

	s := NewSSH(cfg)
	fmt.Printf("连接 %s（ssh 别名 %s）...\n", target, cfg.Alias())
	if err := s.Ensure(); err != nil {
		switch {
		case HostKeyChanged(err):
			fmt.Println("这台机器的 ssh 指纹跟上次记录的不一样，先别继续：")
			fmt.Printf("  %s\n", err.Error())
			fmt.Println("确认是你自己换过机器/重装系统的话，删掉 ~/.ccr/known_hosts 里对应那行再跑一次。")
			return 1
		case HostKeyUnknown(err):
			fmt.Println("第一次连这台机器。下面是它的主机公钥指纹：")
			if e2 := s.TrustHostKey(confirmFingerprint); e2 != nil {
				fmt.Println("没装主机公钥，先不继续：" + e2.Error())
				return 1
			}
			s = NewSSH(cfg)
			if e2 := s.Ensure(); e2 != nil {
				fmt.Println("主机公钥装好了但还连不上：" + e2.Error())
				return 1
			}
		case isAuthErr(err):
			// 第一次得把公钥装上去；之后全程不需要密码
			fmt.Printf("主机指纹没问题，但认证没过：%s\n", err.Error())
			fmt.Println("这个 ccr 不自带密码登录，也不用密码：装一次公钥就行。")
			pub := pickPublicKey(cfg)
			if pub == "" {
				fmt.Println("本机没找到公钥。先生成一把：ssh-keygen -t ed25519，再重跑 ccr init --install-key")
				return 1
			}
			if e2 := installKeyInteractive(cfg, pub); e2 != nil {
				fmt.Println()
				fmt.Println("自动装公钥没成功：" + e2.Error())
				fmt.Println("手动方式（任选一种）：")
				fmt.Printf("  1) 在能登进那台机器的终端里跑： ssh-copy-id -i %s %s\n", pub, cfg.Alias())
				fmt.Printf("  2) 或者把 %s 里的内容追加到那台机器的 ~/.ssh/authorized_keys\n", pub)
				return 1
			}
			s = NewSSH(cfg)
			if e2 := s.Ensure(); e2 != nil {
				fmt.Println("公钥装上了但还连不上：" + e2.Error())
				return 1
			}
			fmt.Println("公钥已装好，之后不再需要密码。")
		default:
			fmt.Println("连不上：" + err.Error())
			fmt.Println("提示：先确认 `ssh " + target + "` 能直接登进去（密钥、known_hosts、网络是否通）")
			return 1
		}
	}

	if strings.HasPrefix(cfg.RemoteRoot, "~") {
		home, err := s.Exec(`printf %s "$HOME"`)
		if err != nil {
			fmt.Println("取远端 HOME 失败：" + strings.TrimSpace(home))
			return 1
		}
		home = strings.TrimSpace(home)
		if home == "" || strings.ContainsAny(home, "\n ") {
			fmt.Println("取远端 HOME 失败：" + home)
			return 1
		}
		cfg.RemoteRoot = home + strings.TrimPrefix(cfg.RemoteRoot, "~")
	}

	if *installKey {
		if err := installKeyRemote(cfg); err != nil {
			fmt.Println("重装公钥失败（不影响后续，如果你已经能免密登录就忽略）：" + err.Error())
		}
	}

	setup := fmt.Sprintf(
		"mkdir -p %s %s && printf '%%s\\n' %s > %s",
		shq(cfg.WorkspaceDir()), shq(cfg.ClaudeDir()), shq(cfg.User), shq(joinRemote(cfg.RemoteRoot, "USER")))
	if out, err := s.Exec(setup); err != nil {
		fmt.Println("建远端目录失败：" + strings.TrimSpace(out))
		return 1
	}
	if err := cfg.Save(); err != nil {
		fmt.Println("写配置失败：" + err.Error())
		return 1
	}

	// 远端 git 替身：Mac 上名为 bin/git，实际是这份二进制，通过隧道回本机执行 git
	bin := *macBinary
	if bin == "" {
		bin = findShimBinary()
	}
	if bin == "" {
		fmt.Println()
		fmt.Println("注意：没找到远端替身二进制（ccr-darwin-arm64），远端 git 会走系统那个 ——")
		fmt.Println("      远端工作区没有 .git，所以 claude 在远端敲 git 会报 not a git repository。")
		fmt.Println("      修法：把 build 出来的 ccr-darwin-arm64 放到 ccr.exe 同目录，再跑一次 ccr init。")
	} else if err := deployShim(cfg, bin); err != nil {
		fmt.Println("部署远端 git 替身失败：" + err.Error())
	} else {
		fmt.Printf("远端 git 替身已部署：%s/bin/git（%s）\n", cfg.RemoteRoot, filepath.Base(bin))
	}

	fmt.Println()
	fmt.Printf("完成。用户 %s，远端根目录 %s\n", cfg.User, cfg.RemoteRoot)
	fmt.Printf("  工作区  %s\n", cfg.WorkspaceDir())
	fmt.Printf("  配置    %s\n", cfg.ClaudeDir())
	fmt.Printf("  ssh 别名 %s（mutagen 也用它）\n", cfg.Alias())
	fmt.Println()
	fmt.Println("下一步：ccr add <项目目录> 然后 ccr")
	return 0
}

func installKeyRemote(cfg *Config) error {
	home, _ := os.UserHomeDir()
	var pub string
	for _, f := range []string{"id_ed25519.pub", "id_rsa.pub"} {
		if b, err := os.ReadFile(filepath.Join(home, ".ssh", f)); err == nil {
			pub = strings.TrimSpace(string(b))
			break
		}
	}
	if pub == "" {
		return fmt.Errorf("本机没有公钥（ssh-keygen -t ed25519）")
	}
	cmd := `mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && ` +
		`grep -qxF ` + shq(pub) + ` ~/.ssh/authorized_keys || echo ` + shq(pub) + ` >> ~/.ssh/authorized_keys; chmod 600 ~/.ssh/authorized_keys`
	if out, err := sshExec(cfg, cmd); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(out))
	}
	return nil
}

// ---------- add / ls / rm ----------

func cmdAdd(args []string) int {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	name := fs.String("name", "", "项目名（默认用目录名）")
	_ = fs.Parse(reorderArgs(args, "--name"))
	dir := fs.Arg(0)

	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	local, err := resolveLocal(dir)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if p := reg.findByLocal(local); p != nil {
		fmt.Printf("这个目录已经加过了：%s\n", p.Name)
		return 0
	}
	n := *name
	if n == "" {
		n = normName(filepath.Base(local))
	}
	n = normName(n)
	if reg.find(n) != nil {
		fmt.Printf("项目名 %s 已被占用，用 --name 换一个\n", n)
		return 1
	}

	p := newProject(cfg, n, local)
	s := NewSSH(cfg)
	if out, err := s.Exec("mkdir -p " + shq(p.Remote)); err != nil {
		fmt.Println("建远端目录失败：" + strings.TrimSpace(out))
		return 1
	}
	m, err := NewMutagen(cfg)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if err := m.EnsureProject(cfg, p, logf); err != nil {
		fmt.Println(err)
		return 1
	}
	if err := m.FlushProject(cfg, p); err != nil {
		fmt.Println(err)
		return 1
	}
	reg.Projects = append(reg.Projects, p)
	if err := reg.save(); err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("已加项目 %s\n  本地 %s\n  远端 %s\n", p.Name, p.Local, p.Remote)
	fmt.Println("现在敲 ccr 就能在远端开它。")
	return 0
}

func cmdDefault() int { return cmdOpen(nil) }

func cmdList() int {
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if len(reg.Projects) == 0 {
		fmt.Println("还没有项目。ccr add <目录>")
		return 0
	}
	fmt.Printf("用户 %s 的项目：\n", cfg.User)
	fmt.Printf("%-20s %-45s %s\n", "项目", "本地", "远端")
	for _, p := range reg.Projects {
		fmt.Printf("%-20s %-45s %s\n", p.Name, shorten(p.Local, 45), p.Remote)
	}
	return 0
}

func cmdRemove(args []string) int {
	fs := flag.NewFlagSet("rm", flag.ExitOnError)
	purge := fs.Bool("purge-remote", false, "连远端目录一起删")
	_ = fs.Parse(reorderArgs(args))
	if fs.NArg() == 0 {
		fmt.Println("用法: ccr rm <项目名> [--purge-remote]")
		return 2
	}
	name := fs.Arg(0)
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	p := reg.find(name)
	if p == nil {
		fmt.Println("没有这个项目：" + name)
		return 1
	}
	m, err := NewMutagen(cfg)
	if err == nil {
		m.TerminateProject(cfg, p)
	}
	if *purge {
		if out, err := sshExec(cfg, "rm -rf "+shq(p.Remote)); err != nil {
			fmt.Println("删远端失败：" + strings.TrimSpace(out))
		}
	}
	var keep []*Project
	for _, x := range reg.Projects {
		if x.Name != name {
			keep = append(keep, x)
		}
	}
	reg.Projects = keep
	if err := reg.save(); err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Println("已移除 " + name + "（本地文件没动）")
	return 0
}

// ---------- open ----------

func cmdOpen(args []string) int {
	fs := flag.NewFlagSet("open", flag.ExitOnError)
	safe := fs.Bool("safe", false, "不加 --permission-mode bypassPermissions")
	noTmux := fs.Bool("no-tmux", false, "不用 tmux（掉线就结束会话）")
	_ = fs.Parse(reorderArgs(args))

	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if len(reg.Projects) == 0 {
		fmt.Println("还没有项目。先 ccr add <目录>")
		return 1
	}
	var p *Project
	if fs.NArg() > 0 {
		if p = reg.find(fs.Arg(0)); p == nil {
			fmt.Println("没有这个项目：" + fs.Arg(0))
			return 1
		}
	} else {
		if cwd, err := os.Getwd(); err == nil {
			p = reg.findByLocal(cwd)
		}
		if p == nil {
			p = pick(reg.Projects)
			if p == nil {
				return 1
			}
		}
	}

	m, err := NewMutagen(cfg)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if err := m.EnsureProject(cfg, p, nil); err != nil {
		fmt.Println(err)
		return 1
	}
	if err := m.FlushProject(cfg, p); err != nil {
		fmt.Println(err)
		return 1
	}

	s := NewSSH(cfg)
	if err := s.Ensure(); err != nil {
		fmt.Println(err)
		return 1
	}
	if _, err := s.Exec(cfg.PathBootstrap() + " command -v claude >/dev/null 2>&1"); err != nil {
		fmt.Println("远端没有 claude（不在 PATH 里）。先在那台机器上装一次并用公司账号登录：")
		fmt.Println("  npm i -g @anthropic-ai/claude-code   # 然后在前台跑一次 claude 完成登录")
		fmt.Printf("登录后配置会落在 %s，正好是这个用户独占的目录。\n", cfg.ClaudeDir())
		return 1
	}

	// 隧道层面的保活：掉线自动重建，不管会话
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go s.KeepAlive(ctx, 20*time.Second, logf)

	// 远端 git 反向隧道：Mac 上的 git 替身通过 ssh -R 回来在本机执行
	gp, gerr := StartGitProxy(cfg, reg, logf)
	if gerr != nil {
		fmt.Println("提示：git 反向隧道没起来（" + gerr.Error() + "），远端会用系统 git")
	}
	var forwards []string
	if gp != nil {
		defer gp.Close()
		forwards = append(forwards, gp.Forward())
	}

	// 供应商：local 模式再开一条 -R 到本机端点，并把 BASE_URL 指到隧道口
	provEnv := ""
	if prv := cfg.provider(); prv.Mode == "local" {
		lport, perr := prv.localPort()
		if perr != nil {
			fmt.Println(perr)
			return 1
		}
		if err := DialLocal(lport); err != nil {
			fmt.Printf("本机端点 %d 没在听（%v）。先把网关起起来，或 ccr provider login 切回远端登录。\n", lport, err)
			return 1
		}
		rport := 42000 + randInt(2000)
		forwards = append(forwards, fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", rport, lport))
		provEnv = prv.exportLine(fmt.Sprintf("http://127.0.0.1:%d", rport))
		fmt.Printf("供应商: %s → 本机 %d → 隧道 %d\n", prv.BaseURL, lport, rport)
	} else if prv := cfg.provider(); prv.Mode == "direct" {
		provEnv = prv.exportLine("")
		fmt.Printf("供应商: 远端直连 %s\n", prv.BaseURL)
	}

	mode := "claude"
	if !*safe {
		mode += " --permission-mode bypassPermissions"
	}
	env := cfg.PathBootstrap() + " export CLAUDE_CONFIG_DIR=" + shq(cfg.ClaudeDir()) + " TERM=xterm-256color;"
	if provEnv != "" {
		env += provEnv
	}
	if gp != nil {
		env += gp.EnvExport()
	}
	base := "cd " + shq(p.Remote) + " && " + env + " "
	launch := base + "exec " + mode
	if !*noTmux {
		sess := "ccr-" + cfg.User + "-" + p.Name
		launch = base + "if command -v tmux >/dev/null 2>&1; then exec tmux new -A -s " + shq(sess) + " " + mode +
			"; else exec " + mode + "; fi"
	}
	fmt.Printf("→ %s @ %s\n", p.Name, p.Remote)
	if err := s.Interactive(launch, forwards...); err != nil {
		fmt.Println("远端会话结束：" + err.Error())
		// 退出后把远端改动拉回本地，别让它停在那儿
		if ferr := m.FlushProject(cfg, p); ferr != nil {
			fmt.Println(ferr)
		}
		return 1
	}
	if err := m.FlushProject(cfg, p); err != nil {
		fmt.Println(err)
	}
	return 0
}

func pick(ps []*Project) *Project {
	fmt.Println("选一个项目：")
	for i, p := range ps {
		fmt.Printf("  %2d) %s   %s\n", i+1, p.Name, p.Local)
	}
	fmt.Print("编号（回车取消）: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	n, err := strconv.Atoi(line)
	if err != nil || n < 1 || n > len(ps) {
		fmt.Println("无效编号")
		return nil
	}
	return ps[n-1]
}

// ---------- status ----------

func cmdStatus() int {
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, _ := loadRegistry()
	fmt.Printf("用户 %s   机器 %s   远端 %s\n", cfg.User, cfg.SSHHost, cfg.RemoteRoot)

	s := NewSSH(cfg)
	if err := s.Ensure(); err != nil {
		fmt.Println("连接: 断开 (" + err.Error() + ")")
	} else {
		fmt.Println("连接: 正常 (" + s.SSHHostDisplay() + ")")
	}

	m, err := NewMutagen(cfg)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if v, err := m.ok(); err == nil {
		fmt.Println("mutagen: " + v)
	}
	if reg != nil && len(reg.Projects) > 0 {
		out, err := m.ListUser(cfg)
		if err != nil {
			fmt.Println("同步: " + strings.TrimSpace(out))
		} else {
			printSyncSummary(out)
		}
	}
	if hits, err := m.Conflicts(cfg, ""); err == nil && len(hits) > 0 {
		fmt.Println("冲突:")
		for _, h := range hits {
			fmt.Println("  - " + h)
		}
		fmt.Println("  用 ccr sync --conflicts 看详情，ccr sync --resolve <相对路径> --keep local|remote 选一边")
	}
	return 0
}

func printSyncSummary(out string) {
	var name, st string
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "Name:"):
			if name != "" {
				fmt.Printf("  %-34s %s\n", name, st)
			}
			name = strings.TrimSpace(strings.TrimPrefix(t, "Name:"))
			st = ""
		case strings.HasPrefix(t, "Status:"):
			st = strings.TrimSpace(strings.TrimPrefix(t, "Status:"))
		}
	}
	if name != "" {
		fmt.Printf("  %-34s %s\n", name, st)
	}
}

// ---------- sync ----------

func cmdSync(args []string) int {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	conflicts := fs.Bool("conflicts", false, "看冲突详情")
	resolve := fs.String("resolve", "", "解决冲突：相对项目根目录的路径")
	keep := fs.String("keep", "", "local 或 remote")
	pause := fs.Bool("pause", false, "暂停该用户所有同步")
	resume := fs.Bool("resume", false, "恢复")
	proj := fs.String("project", "", "只处理某个项目")
	_ = fs.Parse(reorderArgs(args, "--resolve", "--keep", "--project"))
	if fs.NArg() > 0 && *proj == "" {
		*proj = fs.Arg(0)
	}

	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	m, err := NewMutagen(cfg)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, _ := loadRegistry()

	if *pause || *resume {
		out, err := m.Pause(cfg, *pause)
		fmt.Print(out)
		if err != nil {
			return 1
		}
		return 0
	}
	if *conflicts {
		sel := *proj
		if sel == "" {
			fmt.Println("用法: ccr sync --conflicts <项目>")
			return 2
		}
		out, _ := m.run("sync", "list", "--long", sessionName(cfg.User, sel, ""))
		printConflicts(out)
		return 0
	}
	if *resolve != "" {
		if *proj == "" || *keep == "" {
			fmt.Println("用法: ccr sync <项目> --resolve <相对路径> --keep local|remote")
			return 2
		}
		p := reg.find(*proj)
		if p == nil {
			fmt.Println("没有这个项目：" + *proj)
			return 1
		}
		if err := m.Resolve(cfg, p, *resolve, *keep); err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Printf("已保留 %s 那边的 %s\n", *keep, *resolve)
		return 0
	}

	// 默认：全部（或指定项目）立刻同步一遍
	if *proj != "" {
		p := reg.find(*proj)
		if p == nil {
			fmt.Println("没有这个项目：" + *proj)
			return 1
		}
		if err := m.EnsureProject(cfg, p, logf); err != nil {
			fmt.Println(err)
			return 1
		}
		if err := m.FlushProject(cfg, p); err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Println("已同步 " + p.Name)
		return 0
	}
	for _, p := range reg.Projects {
		if err := m.EnsureProject(cfg, p, nil); err != nil {
			fmt.Println(err)
			return 1
		}
		if err := m.FlushProject(cfg, p); err != nil {
			fmt.Println(err)
			return 1
		}
	}
	fmt.Println("已同步全部项目")
	return 0
}

func printConflicts(longOut string) {
	in := false
	n := 0
	for _, line := range strings.Split(longOut, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "Conflicts:") {
			in = !strings.HasPrefix(t, "Conflicts: 0")
			if in {
				fmt.Println(t)
				n++
			}
			continue
		}
		if in {
			if t == "" || strings.HasPrefix(t, "Problems:") {
				in = false
				continue
			}
			fmt.Println("  " + t)
		}
	}
	if n == 0 {
		fmt.Println("没有冲突")
	}
}

// ---------- doctor / tunnel ----------

func cmdDoctor() int {
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	fail := 0
	report := func(ok bool, name, detail string) {
		mark := "OK  "
		if !ok {
			mark = "FAIL"
			fail++
		}
		fmt.Printf("[%s] %-16s %s\n", mark, name, detail)
	}

	report(true, "配置", fmt.Sprintf("%s (user=%s)", configPath(), cfg.User))
	if prv := cfg.provider(); true {
		switch prv.Mode {
		case "local":
			port, _ := prv.localPort()
			ok := DialLocal(port) == nil
			report(ok, "供应商", fmt.Sprintf("local %s（本机端口 %d %s）", prv.BaseURL, port, map[bool]string{true: "在听", false: "没在听"}[ok]))
		case "direct":
			report(true, "供应商", "direct "+prv.BaseURL+"（远端直连）")
		default:
			report(true, "供应商", "login（远端自己的 Claude 账号）")
		}
	}

	m, merr := NewMutagen(cfg)
	if merr != nil {
		report(false, "mutagen", merr.Error())
	} else {
		v, err := m.ok()
		report(err == nil, "mutagen", v)
	}

	s := NewSSH(cfg)
	err = s.Ensure()
	report(err == nil, "ssh", map[bool]string{true: cfg.SSHHost + " (" + s.Mode() + ")", false: fmt.Sprint(err)}[err == nil])
	if err == nil {
		out, e2 := s.Exec(cfg.PathBootstrap() + " printf '%s|%s|%s|%s' \"$HOME\" \"$(command -v claude || echo -)\" \"$(command -v tmux || echo -)\" \"$(command -v git || echo -)\"")
		if e2 != nil {
			report(false, "远端环境", strings.TrimSpace(out))
		} else {
			f := strings.Split(strings.TrimSpace(out), "|")
			if len(f) == 4 {
				report(true, "远端 HOME", f[0])
				report(f[1] != "-", "远端 claude", dash(f[1]))
				report(true, "远端 tmux", dash(f[2])+"（没有也能跑，只是掉线不能接回）")
				report(true, "远端 git", dash(f[3]))
				if !strings.HasPrefix(f[0], "/Users/") {
					report(true, "提示", "远端不是 macOS？路径 "+f[0])
				}
			}
		}
		out2, e3 := s.Exec("test -d " + shq(cfg.WorkspaceDir()) + " && ls -A " + shq(cfg.ClaudeDir()) + " | head -3")
		report(e3 == nil, "工作区", cfg.WorkspaceDir()+" 存在"+" "+oneLine(out2))
		shim := joinRemote(cfg.RemoteRoot, "bin")
		_, e4 := s.Exec("test -x " + shq(shim+"/ccr") + " -a -L " + shq(shim+"/git"))
		report(e4 == nil, "git 替身", map[bool]string{true: shim + "/git（远端 git 走隧道回本机）", false: "未部署，重跑 ccr init"}[e4 == nil])
	}

	reg, _ := loadRegistry()
	report(len(reg.Projects) > 0, "项目", fmt.Sprintf("%d 个", len(reg.Projects)))
	for _, p := range reg.Projects {
		_, statErr := os.Stat(p.Local)
		report(statErr == nil, "本地目录", p.Name+" -> "+p.Local)
	}

	fmt.Println()
	if fail > 0 {
		fmt.Printf("%d 项有问题\n", fail)
		return 1
	}
	fmt.Println("都正常。记住一条规矩：git 提交只在远端做（本地 .git 不参与同步）。")
	return 0
}

func dash(s string) string {
	if s == "-" || s == "" {
		return "未安装"
	}
	return s
}

func oneLine(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if s == "" {
		return ""
	}
	return "(" + s + ")"
}

func cmdTunnel(args []string) int {
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	s := NewSSH(cfg)
	if err := s.Ensure(); err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Println("隧道已连（" + s.Mode() + "），Ctrl+C 退出")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	s.KeepAlive(ctx, 15*time.Second, logf)
	return 0
}

func logf(format string, a ...any) {
	fmt.Printf(format+"\n", a...)
}

func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n+1:]
}

func usage() {
	fmt.Print(`ccr ` + version + ` — 本地编辑，Claude Code 跑在远端 Mac

  ccr init --user <名字> --host <user@host> [--port 22] [--identity 私钥] [--install-key]
        初始化：连远端、建隔离工作区、写 SSH 别名（mutagen 也用它）

  ccr add [目录] [--name 名字]   把一个本地目录加进工作区（建双向同步）
  ccr ls                        列出项目
  ccr                           选项目 → 在远端直接开 Claude Code
  ccr <项目名>                   同上，跳过选择
  ccr open <项目名> [--safe] [--no-tmux]

  ccr status                    连接、同步状态、冲突
  ccr sync [项目]               立刻同步一遍
  ccr sync --conflicts <项目>   看冲突
  ccr sync <项目> --resolve <相对路径> --keep local|remote
  ccr sync --pause | --resume   暂停 / 恢复

  ccr provider [show|login|local|direct|test]
                                远端那个 Claude 用哪个后端：
                                  login  远端自己登录 Claude 账号（默认）
                                  local  本机端点（magpie/自建网关），经 ssh -R 隧道，远端不用登录
                                         ccr provider local --from-claude-settings
                                         ccr provider local --url http://127.0.0.1:3425 --token xxx
                                  direct 远端能直连的端点：ccr provider direct --url https://... --key xxx
  ccr sessions import <项目> [--dry-run] [--force] [--since 7d]
                                把本机这个项目的会话搬到远端（一次性，不实时同步）
  ccr sessions export <项目>     反向拉回来

  ccr doctor                    体检
  ccr tunnel                    前台保持隧道（自带重连）

规矩：.git 不参与同步，git 提交在远端做；两边同时改同一文件时记冲突，不覆盖。
`)
}

// reorderArgs 把 flag 挪到位置参数前面。Go 的 flag 包一碰到第一个位置参数就不解析了，
// 于是 `ccr sync ccr-smoke --resolve a.txt --keep local` 里的 flag 会被当成位置参数吞掉。
// withValue 列出「后面跟一个值」的 flag。
func reorderArgs(args []string, withValue ...string) []string {
	has := map[string]bool{}
	for _, f := range withValue {
		has[f] = true
	}
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			if has[a] && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

// findShimBinary 在 ccr 可执行文件旁边找远端替身二进制。
func findShimBinary() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	exeDir := filepath.Dir(exe)
	dirs := []string{exeDir, filepath.Join(exeDir, "build")}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "build"))
	}
	for _, dir := range dirs {
		for _, n := range []string{"ccr-darwin-arm64", "ccr-darwin-amd64"} {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// deployShim 把二进制 scp 到远端 <root>/bin/ccr，再建一个叫 git 的软链。
func deployShim(cfg *Config, src string) error {
	bin := joinRemote(cfg.RemoteRoot, "bin")
	s := NewSSH(cfg)
	if out, err := s.Exec("mkdir -p " + shq(bin)); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(out))
	}
	c := exec.Command("scp", "-q", src, cfg.Alias()+":"+bin+"/ccr")
	if out, err := c.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("scp 失败：%s", msg)
	}
	cmd := "chmod +x " + shq(bin+"/ccr") + " && ln -sf ccr " + shq(bin+"/git")
	if out, err := s.Exec(cmd); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(out))
	}
	return nil
}

// cmdExec 用与 ccr 相同的环境（含 git 反向隧道）在远端跑一条命令。
// 日常用不到，主要用来验证和排查：ccr exec <项目> -- git status
func cmdExec(args []string) int {
	var rest []string
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep < 1 || sep == len(args)-1 {
		fmt.Println("用法: ccr exec <项目> -- <远端命令>")
		return 2
	}
	name := args[0]
	rest = args[sep+1:]

	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	p := reg.find(name)
	if p == nil {
		fmt.Println("没有这个项目：" + name)
		return 1
	}
	m, err := NewMutagen(cfg)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if err := m.EnsureProject(cfg, p, nil); err != nil {
		fmt.Println(err)
		return 1
	}
	_ = m.FlushProject(cfg, p)

	gp, gerr := StartGitProxy(cfg, reg, nil)
	if gerr != nil {
		fmt.Println("git 隧道没起来：" + gerr.Error())
		return 1
	}
	defer gp.Close()
	var forwards []string
	forwards = append(forwards, gp.Forward())

	provEnv := ""
	if prv := cfg.provider(); prv.Mode == "local" {
		lport, perr := prv.localPort()
		if perr != nil {
			fmt.Println(perr)
			return 1
		}
		rport := 42000 + randInt(2000)
		forwards = append(forwards, fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", rport, lport))
		provEnv = prv.exportLine(fmt.Sprintf("http://127.0.0.1:%d", rport))
	} else if prv := cfg.provider(); prv.Mode == "direct" {
		provEnv = prv.exportLine("")
	}
	env := cfg.PathBootstrap() + " export CLAUDE_CONFIG_DIR=" + shq(cfg.ClaudeDir()) + ";" + provEnv + gp.EnvExport()
	line := env + " cd " + shq(p.Remote) + " && " + strings.Join(rest, " ")
	out, err := NewSSH(cfg).RunWithForwards(line, forwards)
	fmt.Print(out)
	if err != nil {
		return 1
	}
	return 0
}

// isAuthErr 判断是不是"远端不认我们的公钥"，这种情况值得引导用户装公钥。
func isAuthErr(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "permission denied") || strings.Contains(m, "no supported authentication") ||
		strings.Contains(m, "publickey")
}

// pickPublicKey 找要装到远端的公钥：优先 --identity 对应那把，其次默认那把。
func pickPublicKey(cfg *Config) string {
	home, _ := os.UserHomeDir()
	cands := []string{}
	for _, id := range cfg.IdentityFiles() {
		cands = append(cands, id+".pub")
	}
	for _, n := range []string{"id_ed25519.pub", "id_rsa.pub"} {
		cands = append(cands, filepath.Join(home, ".ssh", n))
	}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && strings.HasSuffix(p, ".pub") {
			if b, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(b)) != "" {
				return p
			}
		}
	}
	return ""
}

// installKeyInteractive 装公钥。优先 ssh-copy-id（本机没有它就用 ssh 自己干：
// 把公钥写进远端命令里，stdin 留给密码提示）。密码由 ssh 自己处理，ccr 不接触、不保存。
func installKeyInteractive(cfg *Config, pub string) error {
	raw, err := os.ReadFile(pub)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(string(raw))
	if key == "" {
		return fmt.Errorf("公钥是空的：%s", pub)
	}
	if _, err := exec.LookPath("ssh-copy-id"); err == nil {
		fmt.Println("接下来会走一次 ssh-copy-id，可能要你输一次远端密码：")
		c := exec.Command("ssh-copy-id", "-i", pub, cfg.Alias())
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		return c.Run()
	}
	// 本机没有 ssh-copy-id（Windows 的 PATH 里通常就没有），自己拼一条远端命令
	remote := "mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && " +
		"grep -qxF " + shq(key) + " ~/.ssh/authorized_keys || echo " + shq(key) + " >> ~/.ssh/authorized_keys; " +
		"chmod 600 ~/.ssh/authorized_keys"
	fmt.Println("接下来要你输一次远端密码（只为装公钥，之后不再需要）：")
	c := exec.Command("ssh", "-tt", "-o", "NumberOfPasswordPrompts=1", cfg.Alias(), remote)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// confirmFingerprint 打所有指纹，问一次 yes。
func confirmFingerprint(fps []string) bool {
	for _, fp := range fps {
		fmt.Printf("  %s\n", fp)
	}
	fmt.Print("信任这台机器吗？输 yes 继续: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(line), "yes") || strings.EqualFold(strings.TrimSpace(line), "y")
}

func newFlagSet(name string) *flag.FlagSet { return flag.NewFlagSet(name, flag.ExitOnError) }
