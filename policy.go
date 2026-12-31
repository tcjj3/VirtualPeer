package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type credentials struct {
	Username    string `json:"username"`
	Password    string `json:"password,omitempty"`
	PasswordEnv string `json:"passwordEnv,omitempty"`
}
type hop struct {
	URL        string       `json:"url"`
	Auth       *credentials `json:"auth,omitempty"`
	kind, addr string
}
type policy struct {
	Auth      *credentials `json:"auth,omitempty"`
	Upstreams []hop        `json:"upstreams,omitempty"`
}

func (a *credentials) validate() error {
	if a == nil {
		return nil
	}
	if a.PasswordEnv != "" {
		if a.Password != "" || !strings.HasPrefix(a.PasswordEnv, "VP_") {
			return fmt.Errorf("use only password or a VP_ passwordEnv")
		}
		a.Password = os.Getenv(a.PasswordEnv)
	}
	if len(a.Username) < 1 || len(a.Username) > 255 || strings.Contains(a.Username, ":") || len(a.Password) < 1 || len(a.Password) > 255 {
		return fmt.Errorf("invalid or missing proxy credentials (1-255 bytes, username without colon)")
	}
	return nil
}
func (p *policy) validate() error {
	if e := p.Auth.validate(); e != nil {
		return e
	}
	for i := range p.Upstreams {
		h := &p.Upstreams[i]
		u, e := url.Parse(h.URL)
		if e != nil || u.User != nil || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "socks5") {
			return fmt.Errorf("upstream %d requires http://host:port or socks5://host:port, credentials separate", i+1)
		}
		n, e := strconv.ParseUint(u.Port(), 10, 16)
		if e != nil || n == 0 {
			return fmt.Errorf("invalid upstream port at hop %d", i+1)
		}
		h.kind, h.addr = u.Scheme, u.Host
		if e = h.Auth.validate(); e != nil {
			return e
		}
	}
	return nil
}
func (a *credentials) basic() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(a.Username+":"+a.Password))
}
func (a *credentials) accept(c net.Conn, methods []byte) bool {
	method := byte(0)
	if a != nil {
		method = 2
	}
	if bytes.IndexByte(methods, method) < 0 {
		c.Write([]byte{5, 255})
		return false
	}
	if _, err := c.Write([]byte{5, method}); err != nil {
		return false
	}
	if a == nil {
		return true
	}
	var h [2]byte
	if _, e := io.ReadFull(c, h[:]); e != nil || h[0] != 1 {
		return false
	}
	user := make([]byte, int(h[1])+1)
	if _, e := io.ReadFull(c, user); e != nil {
		return false
	}
	pass := make([]byte, int(user[len(user)-1]))
	if _, e := io.ReadFull(c, pass); e != nil {
		return false
	}
	valid := subtle.ConstantTimeCompare(user[:len(user)-1], []byte(a.Username)) & subtle.ConstantTimeCompare(pass, []byte(a.Password))
	_, e := c.Write([]byte{1, byte(1 - valid)})
	return e == nil && valid == 1
}
