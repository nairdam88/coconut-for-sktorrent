package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/text"
)

// HTTPS at home. Stremio and Nuvio take addons only over https. The name 192-168-1-10.local-ip.medicmobile.org
// leads to 192.168.1.10 and the service gives everyone its valid certificate with the key.
//
// That key is public, so this is no protection from others in the same network. For home use only.

var homeDomain = "local-ip.medicmobile.org"

type homeTLS struct {
	web     *fetch.Client
	file    string
	port    string
	cert    atomic.Pointer[tls.Certificate]
	up      atomic.Bool
	closing sync.WaitGroup
}

type pemPair struct{ Cert, Key string }

func (p pemPair) load(now time.Time) (*tls.Certificate, error) {
	c, err := tls.X509KeyPair([]byte(p.Cert), []byte(p.Key))
	if err != nil {
		return nil, err
	}
	if c.Leaf == nil {
		if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
			return nil, err
		}
	}
	if err := c.Leaf.VerifyHostname("10-0-0-1." + homeDomain); err != nil {
		return nil, err
	}
	if now.After(c.Leaf.NotAfter) {
		return nil, errors.New("the certificate has expired")
	}
	return &c, nil
}

func (h *homeTLS) refresh(ctx context.Context) error {
	var saved pemPair
	if b, err := os.ReadFile(h.file); err == nil {
		json.Unmarshal(b, &saved)
	}
	old, _ := saved.load(time.Now())
	if old != nil {
		h.cert.Store(old)
		if time.Until(old.Leaf.NotAfter) > 20*24*time.Hour {
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cert, _, err := h.web.Send(ctx, "GET", "https://"+homeDomain+"/fullchain", nil, nil)
	if err != nil {
		return err
	}
	key, _, err := h.web.Send(ctx, "GET", "https://"+homeDomain+"/key", nil, nil)
	if err != nil {
		return err
	}
	fresh := pemPair{string(cert), string(key)}
	c, err := fresh.load(time.Now())
	if err != nil {
		return err
	}
	h.cert.Store(c)
	b, _ := json.Marshal(fresh)
	return os.WriteFile(h.file, b, 0o600)
}

func (h *homeTLS) serve(ctx context.Context, handler http.Handler) {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, TLSConfig: &tls.Config{
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			if c := h.cert.Load(); c != nil {
				return c, nil
			}
			return nil, errors.New("no certificate yet")
		}}}
	h.closing.Go(func() { <-ctx.Done(); server.Close() })
	started := false
	for {
		err := h.refresh(ctx)
		if err != nil {
			log.Printf("https: %v (http works, trying again later)", err)
		}
		if h.cert.Load() != nil && !started {
			started = true
			go func() {
				l, err := net.Listen("tcp", ":"+h.port)
				if err != nil {
					log.Printf("https: %v", err)
					return
				}
				h.up.Store(true)
				for _, a := range h.addresses() {
					log.Printf("settings: %s/configure", a)
				}
				server.ServeTLS(l, "", "")
			}()
		}
		wait := 12 * time.Hour
		if !started {
			wait = 10 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

var virtualNet = regexp.MustCompile(`(?i)^(?:docker|br-|veth|virbr|cni|flannel|kube|vmnet|vboxnet)`)

// homeIPs are this computer's addresses in the network. LAN_IP replaces them, for example in Docker.
func homeIPs() []string {
	if own := os.Getenv("LAN_IP"); own != "" {
		return text.Filter(strings.Split(own, ","), func(s string) bool { return net.ParseIP(s).To4() != nil })
	}
	var lan, other []string
	list, _ := net.Interfaces()
	for _, i := range list {
		if virtualNet.MatchString(i.Name) || i.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
				continue
			}
			if strings.HasPrefix(strings.ToLower(i.Name), "tailscale") {
				other = append(other, n.IP.String())
			} else {
				lan = append(lan, n.IP.String())
			}
		}
	}
	return append(lan, other...)
}

func (h *homeTLS) addresses() []string {
	out := []string{}
	if h == nil || !h.up.Load() {
		return out
	}
	for _, ip := range homeIPs() {
		out = append(out, "https://"+strings.ReplaceAll(ip, ".", "-")+"."+homeDomain+":"+h.port)
	}
	return out
}

var homeName = regexp.MustCompile(`^[\w-]+$|\.(?:local|lan|home|internal|home\.arpa|ts\.net)$`)

// fromHome is true for a direct visit from the home network, not through a proxy from the internet.
// Only such a visitor may see the home addresses.
func fromHome(r *http.Request) bool {
	if publicURL != "" {
		return false
	}
	for _, h := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip", "Forwarded", "Cf-Connecting-Ip"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	name := strings.ToLower(r.Host)
	if h, _, err := net.SplitHostPort(name); err == nil {
		name = h
	}
	if ip := net.ParseIP(strings.Trim(name, "[]")); ip != nil {
		_, tailscale, _ := net.ParseCIDR("100.64.0.0/10")
		return ip.IsPrivate() || ip.IsLoopback() || tailscale.Contains(ip)
	}
	return homeName.MatchString(name) || strings.HasSuffix(name, "."+homeDomain)
}
