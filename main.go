package main

import (
	"context"
	"encoding/hex"
	"flag"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var sidFormat = regexp.MustCompile(`^[0-9a-f]{32}$`)

func allowed(ctx context.Context, sid string) bool {
	if !sidFormat.MatchString(sid) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/ucode", "/usr/libexec/doona-auth.uc")
	cmd.Stdin = strings.NewReader(sid + "\n")
	return cmd.Run() == nil
}

func main() {
	lan := flag.String("lan", "", "private IPv4 address of the LuCI LAN interface")
	flag.Parse()
	ip, err := netip.ParseAddr(*lan)
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		log.Fatal("-lan requires a private IPv4 address")
	}
	const path = "/etc/doona-luci.key"
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		log.Fatal("Expected a private key file at " + path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	secret := strings.TrimSpace(string(raw))
	if _, err := hex.DecodeString(secret); err != nil || len(secret) != 64 {
		log.Fatal("Expected a 64-character hex token")
	}
	target := &url.URL{Scheme: "http", Host: "127.0.0.1:19527"}
	srv := &http.Server{Addr: ip.String() + port, Handler: newGateway(ip.String(), allowed, newProxy(target, secret)), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
