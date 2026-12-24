package apksim

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type ServeOptions struct {
	Bind        string
	Port        int
	Codec       string // auto | h264 | vp9 | jpeg
	Bitrate     int    // KBPS, 0 = default
	Quality     int    // 0 = default
	AllowLogcat bool
	Apps        []string
}

func DefaultServeOptions() ServeOptions {
	return ServeOptions{
		Bind:        "127.0.0.1",
		Port:        8765,
		Codec:       "auto",
		AllowLogcat: true,
	}
}

func (o ServeOptions) URL() string {
	bind := strings.TrimSpace(o.Bind)
	if bind == "" || bind == "0.0.0.0" {
		bind = "127.0.0.1"
	}
	port := o.Port
	if port <= 0 {
		port = 8765
	}
	return fmt.Sprintf("http://%s:%d", bind, port)
}

func (o ServeOptions) BuildArgs() ([]string, error) {
	port := o.Port
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("无效监听端口: %d（应为 1-65535）", o.Port)
	}
	bind := strings.TrimSpace(o.Bind)
	if bind == "" {
		bind = "127.0.0.1"
	}
	codec := strings.TrimSpace(o.Codec)
	if codec == "" {
		codec = "auto"
	}
	switch codec {
	case "auto", "h264", "vp9", "jpeg":
	default:
		return nil, fmt.Errorf("不支持的视频编码: %s", codec)
	}

	args := []string{
		"serve",
		"--bind", bind,
		"--port", strconv.Itoa(port),
		"--codec", codec,
	}
	if o.Bitrate > 0 {
		args = append(args, "--bitrate", strconv.Itoa(o.Bitrate))
	}
	if o.Quality > 0 {
		args = append(args, "--quality", strconv.Itoa(o.Quality))
	}
	if o.AllowLogcat {
		args = append(args, "--allow-logcat")
	}
	for _, app := range o.Apps {
		if trimmed := strings.TrimSpace(app); trimmed != "" {
			args = append(args, "--apps", trimmed)
		}
	}
	return args, nil
}

type ServeManager struct {
	mu  sync.Mutex
	cmd *exec.Cmd
	url string
}

func NewServeManager() *ServeManager {
	return &ServeManager{}
}

func (m *ServeManager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cmd != nil
}

func (m *ServeManager) URL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.url
}

func (m *ServeManager) Start(env EnvInfo, opts ServeOptions, onLog func(line string), onExit func(err error)) (string, error) {
	if env.ApksimPath == "" {
		return "", missingApksimErr()
	}
	args, err := opts.BuildArgs()
	if err != nil {
		return "", err
	}

	m.mu.Lock()
	if m.cmd != nil {
		u := m.url
		m.mu.Unlock()
		return u, fmt.Errorf("apksim serve 已在运行 (%s)", u)
	}
	cmd := exec.Command(env.ApksimPath, args...)
	cmd.Env = withTMPDIR(os.Environ())

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	if err := cmd.Start(); err != nil {
		m.mu.Unlock()
		return "", fmt.Errorf("启动 apksim serve 失败: %w", err)
	}
	u := opts.URL()
	m.cmd = cmd
	m.url = u
	m.mu.Unlock()

	stream := func(r io.Reader) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for sc.Scan() {
			if onLog != nil {
				onLog(sc.Text())
			}
		}
	}
	go stream(stdout)
	go stream(stderr)

	go func() {
		waitErr := cmd.Wait()
		m.mu.Lock()
		if m.cmd == cmd {
			m.cmd = nil
			m.url = ""
		}
		m.mu.Unlock()
		if onExit != nil {
			onExit(waitErr)
		}
	}()
	return u, nil
}

func (m *ServeManager) Stop() {
	m.mu.Lock()
	cmd := m.cmd
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
}

func OpenBrowserURL(url string) error {
	if runtime.GOOS == "js" {
		return fmt.Errorf("浏览器预览模式不支持调用系统 open 命令")
	}
	cmd := exec.Command("open", url)
	return cmd.Start()
}

func LaunchScrcpy(serial string) error {
	if runtime.GOOS == "js" {
		return fmt.Errorf("浏览器预览模式不支持启动本地 scrcpy")
	}
	if strings.TrimSpace(serial) == "" {
		return fmt.Errorf("缺少设备序列号")
	}
	scrcpyPath, err := exec.LookPath("scrcpy")
	if err != nil {
		return fmt.Errorf("未找到 scrcpy，可通过 brew install scrcpy 安装")
	}
	cmd := exec.Command(scrcpyPath, "-s", serial)
	return cmd.Start()
}
