package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var workspaceName = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")

func workspaceRoot() (string, error) {
	if p := os.Getenv("CHICHI_WORKSPACE_ROOT"); p != "" {
		return filepath.Abs(p)
	}
	p, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(p, "ChiChi", "workspaces"), nil
}
func workspacePath(root, name string) (string, error) {
	if !workspaceName.MatchString(name) {
		return "", errors.New("invalid workspace name")
	}
	return filepath.Join(root, name), nil
}
func workspaceEnv(dir string) []string {
	allowed := map[string]bool{"PATH": true, "HOME": true, "USERPROFILE": true, "SYSTEMROOT": true, "WINDIR": true, "TEMP": true, "TMP": true, "TMPDIR": true, "LANG": true, "LC_ALL": true, "TZ": true, "SSL_CERT_FILE": true, "SSL_CERT_DIR": true, "LOCALAPPDATA": true, "APPDATA": true, "PROGRAMDATA": true, "COMSPEC": true, "PATHEXT": true}
	out := []string{}
	for _, v := range os.Environ() {
		k, _, ok := strings.Cut(v, "=")
		if ok && allowed[strings.ToUpper(k)] {
			out = append(out, v)
		}
	}
	return append(out, "APP_BASE_PATH="+dir)
}
func workspaceChild(dir string, args ...string) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	c := exec.Command(exe, args...)
	c.Dir = dir
	c.Env = workspaceEnv(dir)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
func workspacePort(env string) int {
	for _, line := range strings.Split(env, "\n") {
		if strings.HasPrefix(line, "SERVER_PORT=") {
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "SERVER_PORT=")))
			return n
		}
	}
	return 0
}
func workspaceDir(root, name string) (string, error) {
	p, e := workspacePath(root, name)
	if e != nil {
		return "", e
	}
	v, e := os.Lstat(p)
	if e != nil || !v.IsDir() || v.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("workspace unavailable")
	}
	env, e := os.Lstat(filepath.Join(p, ".env"))
	if e != nil || !env.Mode().IsRegular() {
		return "", errors.New("workspace configuration unavailable")
	}
	if e = configIsolationCheck(p); e != nil {
		return "", e
	}
	return p, nil
}

// configIsolationCheck rejects workspace directories beneath a Go module.
// The framework locates the application root by walking upward for go.mod;
// a workspace below a module could otherwise load the parent installation's
// .env (including APP_KEY and database credentials).
func configIsolationCheck(dir string) error {
	abs, e := filepath.Abs(dir)
	if e != nil {
		return errors.New("workspace path unavailable")
	}
	for current := abs; ; current = filepath.Dir(current) {
		if _, e := os.Stat(filepath.Join(current, "go.mod")); e == nil {
			return errors.New("workspace root must be outside the Go source/module tree so it cannot load a parent .env; use a dedicated deployment directory")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return nil
}
func renderWorkspaceEnv(name string, port int) (string, error) {
	raw, e := bundle.ReadFile(".env.example")
	if e != nil {
		return "", e
	}
	env := string(raw)
	b := make([]byte, 24)
	if _, e = rand.Read(b); e != nil {
		return "", e
	}
	env = strings.Replace(env, "SERVER_PORT=8081", "SERVER_PORT="+strconv.Itoa(port), 1)
	env = strings.Replace(env, "APP_URL=http://127.0.0.1:8081", "APP_URL=http://127.0.0.1:"+strconv.Itoa(port), 1)
	env = strings.Replace(env, "CHICHI_BUSINESS_NAME=\"My Business\"", "CHICHI_BUSINESS_NAME=\""+name+"\"", 1)
	env = strings.Replace(env, "CHICHI_ADMIN_USERNAME=\n", "CHICHI_ADMIN_USERNAME=admin\n", 1)
	env = strings.Replace(env, "CHICHI_ADMIN_PASSWORD=\n", "CHICHI_ADMIN_PASSWORD="+hex.EncodeToString(b)+"\n", 1)
	env = strings.Replace(env, "QDRANT_COLLECTION=chichi_go", "QDRANT_COLLECTION=chichi_"+name, 1)
	env = strings.TrimRight(env, "\n") + "\nCHICHI_DEPLOYMENT_ID=" + name + "\nCACHE_PREFIX=chichi_" + name + "_cache_\nSESSION_COOKIE=chichi_" + name + "_session\n"
	return env, nil
}
func workspaceCommand(args []string) error {
	if len(args) < 1 {
		return errors.New("workspace create NAME --port 8101 | workspace list | workspace start NAME")
	}
	root, e := workspaceRoot()
	if e != nil {
		return e
	}
	switch args[0] {
	case "manager":
		return runWorkspaceManager(root, args[1:])
	case "list":
		if len(args) != 1 {
			return errors.New("workspace list takes no arguments")
		}
		rows, e := os.ReadDir(root)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		for _, r := range rows {
			dir, e := workspaceDir(root, r.Name())
			if e != nil {
				continue
			}
			raw, e := os.ReadFile(filepath.Join(dir, ".env"))
			if e != nil {
				continue
			}
			fmt.Printf("%s\t http://127.0.0.1:%d/admin\n", r.Name(), workspacePort(string(raw)))
		}
		return nil
	case "create":
		if len(args) < 2 {
			return errors.New("workspace name required")
		}
		name := args[1]
		dir, e := workspacePath(root, name)
		if e != nil {
			return e
		}
		fs := flag.NewFlagSet("workspace create", flag.ContinueOnError)
		port := fs.Int("port", 8101, "unique local HTTP port")
		if e = fs.Parse(args[2:]); e != nil {
			return e
		}
		if fs.NArg() != 0 || *port < 1024 || *port > 65535 {
			return errors.New("invalid port")
		}
		if e = configIsolationCheck(dir); e != nil {
			return e
		}
		if e = os.MkdirAll(root, 0700); e != nil {
			return e
		}
		rows, e := os.ReadDir(root)
		if e != nil {
			return e
		}
		for _, r := range rows {
			p, e := workspaceDir(root, r.Name())
			if e != nil {
				continue
			}
			b, e := os.ReadFile(filepath.Join(p, ".env"))
			if e == nil && workspacePort(string(b)) == *port {
				return errors.New("workspace port already configured")
			}
		}
		if e = os.Mkdir(dir, 0700); e != nil {
			return errors.New("workspace already exists or cannot be created")
		}
		env, e := renderWorkspaceEnv(name, *port)
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0600); e != nil {
			return e
		}
		if e = workspaceChild(dir, "key:generate"); e != nil {
			return e
		}
		if e = workspaceChild(dir, "migrate"); e != nil {
			return e
		}
		fmt.Printf("Workspace %s initialized at %s. Read its private .env for admin credentials. Live messaging remains disabled.\n", name, dir)
		return nil
	case "start":
		if len(args) != 2 {
			return errors.New("workspace start NAME")
		}
		dir, e := workspaceDir(root, args[1])
		if e != nil {
			return e
		}
		return workspaceChild(dir, "start")
	default:
		return errors.New("unknown workspace command")
	}
}
