// Package engineproc 桌面模式编排内嵌 Python 引擎子进程: 拉起→健康检查→停止
package engineproc

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/alchemy-furnace/server/internal/engineendpoint"
	"github.com/alchemy-furnace/server/internal/paths"
)

// ResolveRuntimeRoot 定位内嵌 Python 运行时根目录
// env ALCHEMY_PYTHON_RUNTIME 优先(开发用本机环境);否则相对可执行文件
func ResolveRuntimeRoot() (string, error) {
	if v := os.Getenv("ALCHEMY_PYTHON_RUNTIME"); v != "" {
		return filepath.Abs(v)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return runtimeRootFromExecutable(exe)
}

// runtimeRootFromExecutable 先绝对化可执行文件路径，再推导 bundle 资源目录。
// 从终端用相对路径启动 .app 时，部分系统会让 os.Executable 返回相对路径；
// 子进程又会切换到 engine 目录，若不绝对化，python 路径会被二次相对解析而启动失败。
func runtimeRootFromExecutable(exe string) (string, error) {
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return "", fmt.Errorf("解析桌面可执行文件绝对路径失败: %w", err)
	}
	if runtime.GOOS == "darwin" {
		// <.app>/Contents/MacOS/<bin> → <.app>/Contents/Resources/python-runtime
		return filepath.Join(filepath.Dir(absExe), "..", "Resources", "python-runtime"), nil
	}
	return filepath.Join(filepath.Dir(absExe), "runtime"), nil
}

// pythonBin 返回可执行的 Python 解释器路径(跨平台)
func pythonBin(root string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(root, "python.exe")
	}
	return filepath.Join(root, "bin", "python3")
}

// pickPort 让 OS 选一个空闲端口(127.0.0.1:0)
func pickPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// waitHealthy waits for the embedded engine to accept requests.
func waitHealthy(ctx context.Context, baseURL string, timeout time.Duration) error {
	return waitForProcessHealth(ctx, baseURL, timeout, nil)
}

func waitForProcessHealth(ctx context.Context, baseURL string, timeout time.Duration, exited <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := &http.Client{Timeout: time.Second}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-exited:
			return fmt.Errorf("Python 进程在就绪前退出，请查看 Python 日志")
		case <-ticker.C:
		}
	}
}

// Start launches Python and returns a bounded, idempotent graceful stop.
func Start(ctx context.Context) (baseURL string, stop func(), err error) {
	root, err := ResolveRuntimeRoot()
	if err != nil {
		return "", nil, fmt.Errorf("定位 Python 运行时失败: %w", err)
	}
	dataDir, err := paths.DataDir()
	if err != nil {
		return "", nil, fmt.Errorf("定位日志目录失败: %w", err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		port, portErr := pickPort()
		if portErr != nil {
			err = portErr
			continue
		}
		cmd := exec.Command(pythonBin(root), "-m", "app.desktop_engine", "--port", fmt.Sprint(port))
		cmd.Dir = filepath.Join(root, "engine")
		input, pipeErr := cmd.StdinPipe()
		if pipeErr != nil {
			return "", nil, fmt.Errorf("建立 Python 停机管道: %w", pipeErr)
		}
		pythonLog, logErr := newPythonLogWriter(filepath.Join(dataDir, "logs", "python.log"))
		if logErr != nil {
			_ = input.Close()
			return "", nil, fmt.Errorf("打开 Python 日志失败: %w", logErr)
		}
		cmd.Stdout, cmd.Stderr = pythonLog, pythonLog
		cmd.Env = pythonProcessEnv(os.Environ())
		setProcGroup(cmd)
		if err = cmd.Start(); err != nil {
			_ = input.Close()
			_ = pythonLog.Close()
			continue
		}
		exited := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			_ = pythonLog.Close()
			close(exited)
		}()
		stop := sync.OnceFunc(func() {
			_ = input.Close()
			timer := time.NewTimer(6 * time.Second)
			defer timer.Stop()
			select {
			case <-exited:
			case <-timer.C:
				killProcGroup(cmd)
				<-exited
			}
		})
		baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
		if err = waitForProcessHealth(ctx, baseURL, 20*time.Second, exited); err == nil {
			engineendpoint.Set(baseURL)
			return baseURL, sync.OnceFunc(func() {
				stop()
				engineendpoint.Set("")
			}), nil
		}
		stop()
	}
	return "", nil, fmt.Errorf("Python 引擎启动失败(重试 3 次): %w", err)
}

// pythonProcessEnv 返回内嵌引擎的隔离环境。运行时位于已签名的 macOS app
// bundle 内，必须禁止生成 __pycache__，否则首次启动会修改 Resources 并破坏 seal。
func pythonProcessEnv(parent []string) []string {
	out := filterPythonEnv(parent)
	return append(out, "PYTHONDONTWRITEBYTECODE=1")
}

// filterPythonEnv 保留 PATH/HOME 等必要 env,移除 Python app 已知冲突的键
// 桌面 .app bundle 启动时会 inherit 父 shell 的全部 env,某些自定义
// (如 LOG_FORMAT=json)与 Python app 自己的 %-style logging 配置冲突,
// 导致 uvicorn 启动时 raise ValueError。这里白名单 + 黑名单策略。
func filterPythonEnv(parent []string) []string {
	// 必须保留的(让 python3 / uvicorn 能找到依赖)
	keep := map[string]bool{
		"PATH": true, "HOME": true, "USER": true, "TMPDIR": true,
		"LANG": true, "LC_ALL": true, "LC_CTYPE": true,
		"PYTHONHOME": true, "PYTHONPATH": true, "PYTHONUNBUFFERED": true,
		// 桌面端自己的 env
		"ALCHEMY_DESKTOP": true, "ALCHEMY_PYTHON_RUNTIME": true, "GIN_MODE": true,
	}
	// 必须移除的(冲突或与 desktop 模式无关)
	drop := map[string]bool{
		"LOG_FORMAT":              true, // 父 shell 的 json 格式与 Python app %-style 冲突
		"LOG_LEVEL":               true, // 留给 Python app 自己 default
		"RUST_LOG":                true, // rust 工具链噪声
		"OS_ACTIVITY":             true, // macOS
		"PYTHONDONTWRITEBYTECODE": true, // pythonProcessEnv 强制为 1
	}
	out := make([]string, 0, len(parent))
	for _, kv := range parent {
		eq := strings.IndexByte(kv, '=')
		if eq < 0 {
			continue
		}
		k := kv[:eq]
		if drop[k] {
			continue
		}
		if !keep[k] {
			// 不在白名单的也透传(避免漏掉必要变量)
			// 实际更稳妥:全透传 + drop 黑名单
		}
		out = append(out, kv)
	}
	return out
}
