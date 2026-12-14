package app

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Eskelai/smgctl/internal/statefile"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Gateway struct {
	Members     []string `json:"members,omitempty"`
	AuthScope   string   `json:"auth-scope,omitempty"`
	Username    string   `json:"username,omitempty"`
	PasswordEnv string   `json:"password-env,omitempty"`
	Server      string   `json:"server"`
	TokenEnv    string   `json:"token-env,omitempty"`
	CA          string   `json:"ca-file,omitempty"`
}

func (g Gateway) validateAuth() error {
	if g.AuthScope != "" && g.AuthScope != "auto" && g.AuthScope != "all" {
		return errors.New("auth scope must be auto or all")
	}
	if g.Username == "" && g.PasswordEnv == "" {
		return nil
	}
	if g.TokenEnv != "" {
		return errors.New("choose either --token-env or HTTP Basic authentication")
	}
	if g.Username == "" || g.PasswordEnv == "" || strings.Contains(g.Username, ":") {
		return errors.New("HTTP Basic requires --username without a colon and --password-env")
	}
	return nil
}

type Config struct {
	Current  string             `json:"current-context"`
	Contexts map[string]Gateway `json:"contexts"`
}

func configPath() string {
	if p := os.Getenv("SMGCTL_CONFIG"); p != "" {
		return p
	}
	d, e := os.UserConfigDir()
	if e != nil {
		return "smgctl.json"
	}
	return filepath.Join(d, "smgctl", "config.json")
}
func loadConfig() (Config, error) {
	c := Config{Contexts: map[string]Gateway{}}
	b, e := os.ReadFile(configPath())
	if os.IsNotExist(e) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(b, &c)
	if c.Contexts == nil {
		c.Contexts = map[string]Gateway{}
	}
	return c, e
}
func normalizeServer(s string) (string, error) {
	u, e := url.Parse(s)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return "", errors.New("invalid gateway URL (must be HTTP(S) origin)")
	}
	return strings.TrimRight(s, "/"), nil
}
func managerFor(c Config, contextName, server, state string, timeout time.Duration) (Manager, string, error) {
	if contextName == "" {
		contextName = c.Current
	}
	g := Gateway{Server: os.Getenv("SMG_URL"), TokenEnv: "SMG_TOKEN"}
	if contextName != "" {
		var ok bool
		g, ok = c.Contexts[contextName]
		if !ok {
			return Manager{}, "", errors.New("unknown context")
		}
	}
	if server != "" {
		g = Gateway{Server: server, TokenEnv: "SMG_TOKEN"}
		contextName = "override"
	}
	if len(g.Members) > 0 {
		if err := c.validateMesh(contextName); err != nil {
			return Manager{}, "", err
		}
		mesh := Manager{C: Client{Base: g.display()}}
		for _, member := range g.Members {
			child, _, err := managerFor(c, member, "", state, timeout)
			if err != nil {
				return Manager{}, "", fmt.Errorf("%s: %w", member, err)
			}
			mesh.C.members = append(mesh.C.members, meshMember{member, child})
		}
		return mesh, contextName, nil
	}
	if g.Server == "" {
		g.Server = "http://127.0.0.1:30000"
	}
	base, e := normalizeServer(g.Server)
	if e != nil {
		return Manager{}, "", e
	}
	if err := g.validateAuth(); err != nil {
		return Manager{}, "", err
	}
	password := ""
	if g.PasswordEnv != "" {
		password = os.Getenv(g.PasswordEnv)
		if password == "" {
			return Manager{}, "", fmt.Errorf("password environment variable %s missing", g.PasswordEnv)
		}
	}
	token := ""
	if g.TokenEnv != "" {
		token = os.Getenv(g.TokenEnv)
		if token == "" && g.TokenEnv != "SMG_TOKEN" {
			return Manager{}, "", fmt.Errorf("token environment variable %s missing", g.TokenEnv)
		}
	}
	if state == "" {
		state = os.Getenv("XDG_STATE_HOME")
		if state == "" {
			h, e := os.UserHomeDir()
			if e != nil {
				return Manager{}, "", e
			}
			state = filepath.Join(h, ".local", "state")
		}
		state = filepath.Join(state, "smgctl")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if g.CA != "" {
		pem, e := os.ReadFile(g.CA)
		if e != nil {
			return Manager{}, "", e
		}
		pool, e := x509.SystemCertPool()
		if e != nil {
			return Manager{}, "", e
		}
		if !pool.AppendCertsFromPEM(pem) {
			return Manager{}, "", errors.New("invalid CA file")
		}
		tr.TLSClientConfig.RootCAs = pool
	}
	if contextName == "" {
		contextName = "default"
	}
	client := Client{
		Base: base, alwaysAuth: g.AuthScope == "all", Token: token, Username: g.Username, Password: password,
		HTTP: &http.Client{Timeout: timeout, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	dir := filepath.Join(state, fmt.Sprintf("%x", sha256.Sum256([]byte(base))))
	return Manager{C: client, Dir: dir}, contextName, nil
}
func mutateConfig(fn func(*Config) error) error {
	unlock, e := fileLock(configPath() + ".lock")
	if e != nil {
		return e
	}
	defer unlock()
	c, e := loadConfig()
	if e != nil {
		return e
	}
	if e = fn(&c); e != nil {
		return e
	}
	return statefile.WriteJSON(configPath(), c)
}
