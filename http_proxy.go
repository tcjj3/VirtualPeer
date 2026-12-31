package main

import (
	"context"
	"crypto/subtle"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

func stripHop(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, k := range strings.Split(v, ",") {
			h.Del(strings.TrimSpace(k))
		}
	}
	for _, k := range []string{"Connection", "Proxy-Connection", "Proxy-Authorization", "Proxy-Authenticate", "Keep-Alive", "TE", "Trailer", "Transfer-Encoding", "Upgrade"} {
		h.Del(k)
	}
}
func (g gateway) httpServe(l net.Listener) {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, s string) (net.Conn, error) { return g.dial(ctx, "tcp", s) }, DisableCompression: true, DisableKeepAlives: true, ResponseHeaderTimeout: 30 * time.Second}
	srv := http.Server{ReadHeaderTimeout: 12 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 65536}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := g.policy.Auth; a != nil && subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(a.basic())) != 1 {
			w.Header().Set("Proxy-Authenticate", `Basic realm="VirtualPeer"`)
			http.Error(w, "proxy authentication required", 407)
			return
		}
		if r.Method == http.MethodConnect {
			if _, _, e := net.SplitHostPort(r.Host); e != nil {
				http.Error(w, "CONNECT requires host:port", 400)
				return
			}
			back, e := g.dial(r.Context(), "tcp", r.Host)
			if e != nil {
				http.Error(w, "dial failed", 502)
				return
			}
			defer back.Close()
			c, rw, e := w.(http.Hijacker).Hijack()
			if e != nil {
				return
			}
			defer c.Close()
			c.SetDeadline(time.Time{})
			if _, e = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); e == nil {
				tunnel(c, back, rw.Reader)
			}
			return
		}
		if r.URL.Scheme != "http" || r.URL.Host == "" || r.URL.User != nil {
			http.Error(w, "expected absolute http URL", 400)
			return
		}
		req := r.Clone(r.Context())
		req.RequestURI = ""
		req.Host = req.URL.Host
		stripHop(req.Header)
		res, e := tr.RoundTrip(req)
		if e != nil {
			http.Error(w, "upstream unavailable", 502)
			return
		}
		defer res.Body.Close()
		stripHop(res.Header)
		for k, v := range res.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	})
	_ = srv.Serve(l)
}
