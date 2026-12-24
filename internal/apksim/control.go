package apksim

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"time"
)

func SendControl(port int, command string, timeout time.Duration) (string, error) {
	if port <= 0 || port > 65535 {
		return "", fmt.Errorf("无效控制口端口: %d", port)
	}
	cmdLine := strings.TrimSpace(command)
	if cmdLine == "" {
		return "", fmt.Errorf("控制口命令为空")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return "", fmt.Errorf("连接控制口 %s 失败: %w", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	if _, err := fmt.Fprintf(conn, "%s\n", cmdLine); err != nil {
		return "", fmt.Errorf("发送命令失败: %w", err)
	}
	reader := bufio.NewReader(conn)
	reply, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("读取回复失败: %w", err)
	}
	return strings.TrimSpace(reply), nil
}

func ControlQuit(port int) (string, error) {
	reply, err := SendControl(port, "quit", 5*time.Second)
	// apksim 收到 quit 后会立即退出并关闭连接，返回 EOF 属于正常终止。
	if err != nil && errors.Is(err, io.EOF) {
		return "ok (closed)", nil
	}
	return reply, err
}

func ControlShotPath(env EnvInfo, pid int) string {
	name := fmt.Sprintf("apksim-shot-%d-%d.png", pid, time.Now().Unix())
	return filepath.Join("/tmp", name)
}

func ControlShot(port int, targetPath string) (string, error) {
	clean := filepath.Clean(targetPath)
	if !strings.HasPrefix(clean, "/tmp/") {
		return "", fmt.Errorf("受 macOS 沙箱限制，截图路径必须位于 /tmp/ 下")
	}
	return SendControl(port, "shot "+clean, 15*time.Second)
}
