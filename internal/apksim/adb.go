package apksim

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	KeyCodeHome       = 3
	KeyCodeBack       = 4
	KeyCodePower      = 26
	KeyCodeEnter      = 66
	KeyCodeAppSwitch  = 187
)

type AdbDevice struct {
	Serial  string
	State   string
	Model   string
	Product string
	Device  string
}

func AdbConnect(env EnvInfo, port int) (string, error) {
	if env.AdbPath == "" {
		return "", fmt.Errorf("未找到 adb 可执行文件")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, env.AdbPath, "connect", fmt.Sprintf("localhost:%d", port))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("adb connect 失败: %s", strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func AdbDevices(env EnvInfo) ([]AdbDevice, error) {
	if env.AdbPath == "" {
		return nil, fmt.Errorf("未找到 adb 可执行文件")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, env.AdbPath, "devices", "-l")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("adb devices 失败: %s", strings.TrimSpace(string(out)))
	}
	return parseAdbDevices(string(out)), nil
}

func parseAdbDevices(output string) []AdbDevice {
	var list []AdbDevice
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		dev := AdbDevice{
			Serial: fields[0],
			State:  fields[1],
		}
		for _, tok := range fields[2:] {
			if k, v, ok := strings.Cut(tok, ":"); ok {
				switch k {
				case "model":
					dev.Model = v
				case "product":
					dev.Product = v
				case "device":
					dev.Device = v
				}
			}
		}
		list = append(list, dev)
	}
	return list
}

func ensureAdbReady(env EnvInfo, serial string) error {
	if env.AdbPath == "" {
		return fmt.Errorf("未找到 adb 可执行文件")
	}
	if strings.TrimSpace(serial) == "" {
		return fmt.Errorf("请先选择启用了 --adb 的实例")
	}
	if strings.HasPrefix(serial, "localhost:") {
		_, _ = AdbConnect(env, parsePort(serial))
	}
	return nil
}

func runAdb(env EnvInfo, serial string, timeout time.Duration, args ...string) (string, error) {
	if err := ensureAdbReady(env, serial); err != nil {
		return "", err
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := append([]string{"-s", serial}, args...)
	cmd := exec.CommandContext(ctx, env.AdbPath, full...)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return "", fmt.Errorf("adb 失败: %s", text)
		}
		return "", fmt.Errorf("adb 失败: %w", err)
	}
	return text, nil
}

func AdbKeyEvent(env EnvInfo, serial string, keyCode int) (string, error) {
	return runAdb(env, serial, 5*time.Second, "shell", "input", "keyevent", fmt.Sprintf("%d", keyCode))
}

func escapeAdbText(s string) string {
	return strings.ReplaceAll(s, " ", "%s")
}

func AdbInputText(env EnvInfo, serial, text string) (string, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", fmt.Errorf("请输入要发送的文本")
	}
	return runAdb(env, serial, 5*time.Second, "shell", "input", "text", escapeAdbText(trimmed))
}

func AdbOpenURL(env EnvInfo, serial, rawURL string) (string, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return "", fmt.Errorf("请输入要打开的 URL 或 Deep Link")
	}
	return runAdb(env, serial, 8*time.Second, "shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", u)
}

func AdbForceStop(env EnvInfo, serial, pkg string) (string, error) {
	p := strings.TrimSpace(pkg)
	if p == "" {
		return "", fmt.Errorf("当前实例缺少包名，无法强停")
	}
	return runAdb(env, serial, 8*time.Second, "shell", "am", "force-stop", p)
}

func AdbClearData(env EnvInfo, serial, pkg string) (string, error) {
	p := strings.TrimSpace(pkg)
	if p == "" {
		return "", fmt.Errorf("当前实例缺少包名，无法清空数据")
	}
	return runAdb(env, serial, 10*time.Second, "shell", "pm", "clear", p)
}

func AdbPushFile(env EnvInfo, serial, localPath, remoteDir string) (string, error) {
	src := strings.TrimSpace(localPath)
	if src == "" {
		return "", fmt.Errorf("请输入本地文件路径")
	}
	dst := strings.TrimSpace(remoteDir)
	if dst == "" {
		dst = "/sdcard/"
	}
	return runAdb(env, serial, 30*time.Second, "push", src, dst)
}

func AdbShellArgs(env EnvInfo, serial string, args ...string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("请输入 shell 命令")
	}
	full := append([]string{"shell"}, args...)
	return runAdb(env, serial, 10*time.Second, full...)
}

func StopInstance(env EnvInfo, inst Instance) (string, error) {
	// 严禁使用裸 pkill java；优先使用 adb emu kill，其次控制口 quit。
	if inst.AdbSerial != "" && strings.HasPrefix(inst.AdbSerial, "emulator-") && env.AdbPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, env.AdbPath, "-s", inst.AdbSerial, "emu", "kill")
		out, err := cmd.CombinedOutput()
		if err == nil {
			return "已通过 adb emu kill 停止实例: " + strings.TrimSpace(string(out)), nil
		}
	}
	if inst.ControlPort > 0 {
		reply, err := ControlQuit(inst.ControlPort)
		if err == nil {
			return "已通过控制口 quit 停止实例: " + reply, nil
		}
		return "", fmt.Errorf("停止实例失败: %w", err)
	}
	return "", fmt.Errorf("实例缺少 emulator adb serial 和 control 端口，无法安全停止")
}

func StreamLogcat(ctx context.Context, env EnvInfo, serial string, onLine func(string)) error {
	if err := ensureAdbReady(env, serial); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, env.AdbPath, "-s", serial, "logcat", "-v", "time")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if onLine != nil {
			onLine(sc.Text())
		}
	}
	return cmd.Wait()
}

func parsePort(serial string) int {
	var p int
	_, _ = fmt.Sscanf(serial, "localhost:%d", &p)
	return p
}
