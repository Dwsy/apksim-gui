package apksim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type CompatReport struct {
	Package           string          `json:"package"`
	MinSDK            int             `json:"minSdk"`
	TargetSDK         int             `json:"targetSdk"`
	DexFiles          int             `json:"dexFiles"`
	HostOS            string          `json:"hostOS"`
	HostABI           string          `json:"hostAbi"`
	GLESLibrary       string          `json:"glesLibrary"`
	ABIs              []string        `json:"abis"`
	Libraries         []CompatLibrary `json:"libraries"`
	FrameworkDefaults []string        `json:"frameworkDefaults"`
	Findings          []CompatFinding `json:"findings"`
}

type CompatLibrary struct {
	Name                string   `json:"name"`
	Aligned16K          *bool    `json:"aligned16k"`
	SharedCodeData16K   bool     `json:"sharedCodeData16k"`
	MissingDependencies []string `json:"missingDependencies"`
	MissingImports      []string `json:"missingImports"`
	Error               string   `json:"error"`
}

type CompatFinding struct {
	Status  string `json:"status"`
	Check   string `json:"check"`
	Message string `json:"message"`
}

func RunCompat(ctx context.Context, env EnvInfo, apkPath string) (*CompatReport, error) {
	if env.ApksimPath == "" {
		return nil, missingApksimErr()
	}
	if strings.TrimSpace(apkPath) == "" {
		return nil, fmt.Errorf("APK 路径为空")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, env.ApksimPath, "compat", "--json", apkPath)
	cmd.Env = withTMPDIR(os.Environ())

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("compat 预检失败: %s", msg)
	}

	var report CompatReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		return nil, fmt.Errorf("解析 compat JSON 失败: %w", err)
	}
	return &report, nil
}
