package server

import (
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/skip2/go-qrcode"
)

func info(w http.ResponseWriter, req *http.Request) {
	writeJSON(w, http.StatusOK, map[string][]string{"urls": lanURLs(req)})
}

// Keep VPN and container adapters available as a fallback. Prefer the device's
// private Wi-Fi/Ethernet address, which guests on the same LAN can usually reach.
func lanURLs(req *http.Request) []string {
	_, port, _ := net.SplitHostPort(req.Host)
	scheme := "http://"
	if req.TLS != nil {
		scheme = "https://"
	}
	var groups [3][]string
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, addr := range addresses {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil || !ip.IsGlobalUnicast() {
				continue
			}
			host := ip.String()
			if port != "" {
				host = net.JoinHostPort(host, port)
			}
			group := 1
			name := strings.ToLower(iface.Name)
			if strings.HasPrefix(name, "en") || strings.HasPrefix(name, "wl") ||
				strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "wi-fi") {
				group = 0
			} else if !ip.IsPrivate() || iface.Flags&net.FlagPointToPoint != 0 ||
				strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "bridge") ||
				strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") ||
				strings.HasPrefix(name, "utun") {
				group = 2
			}
			groups[group] = append(groups[group], scheme+host)
		}
	}
	urls := make([]string, 0)
	for _, group := range groups {
		sort.Strings(group)
		urls = append(urls, group...)
	}
	return urls
}

func qrCode(w http.ResponseWriter, req *http.Request) {
	raw := req.URL.Query().Get("url")
	if len(raw) > 512 || !isLocalURL(req, raw) {
		fail(w, http.StatusBadRequest, "Некорректная ссылка на комнату")
		return
	}
	png, err := qrcode.Encode(raw, qrcode.Medium, 384)
	if err != nil {
		fail(w, http.StatusBadRequest, "Не удалось создать QR-код")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=600")
	_, _ = w.Write(png)
}

func isLocalURL(req *http.Request, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if strings.EqualFold(u.Host, req.Host) {
		return true
	}
	for _, base := range lanURLs(req) {
		if u.Scheme+"://"+u.Host == base {
			return true
		}
	}
	return false
}
