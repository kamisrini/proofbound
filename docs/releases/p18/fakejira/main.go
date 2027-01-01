// A fake Jira Cloud site for the P18 demo. It is an HTTPS proxy on this computer that answers for one
// site from a JSON file, with a certificate it makes at start, so the real program runs unchanged: its
// site rule, HTTPS and certificate checks are all in force.
//
//	go run main.go <tickets.json> <certificate to write> <file for the proxy's address>
//
// Standard library only. It answers GET requests and refuses everything else.
package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

const site = "demo-shop.atlassian.net"

type ticket struct {
	Type     string   `json:"type"`
	Level    int      `json:"level"`
	Parent   string   `json:"parent"`
	Summary  string   `json:"summary"`
	Reporter string   `json:"reporter"`
	Criteria []string `json:"criteria"`
	Comments []struct {
		ID, By, Text string
	} `json:"comments"`
}

func para(s string) any {
	return map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": s}}}
}

func doc(blocks ...any) any { return map[string]any{"type": "doc", "version": 1, "content": blocks} }

func issue(key string, t ticket) any {
	blocks := []any{para("Background for the team.")}
	if len(t.Criteria) > 0 {
		var items []any
		for _, c := range t.Criteria {
			items = append(items, map[string]any{"type": "listItem", "content": []any{para(c)}})
		}
		blocks = append(blocks, map[string]any{"type": "heading", "attrs": map[string]any{"level": 2}, "content": []any{map[string]any{"type": "text", "text": "Acceptance criteria"}}},
			map[string]any{"type": "bulletList", "content": items})
	}
	f := map[string]any{"summary": t.Summary, "updated": "2027-01-01T10:00:00.000+0000", "reporter": map[string]any{"displayName": t.Reporter},
		"issuetype": map[string]any{"name": t.Type, "hierarchyLevel": t.Level}, "description": doc(blocks...)}
	if t.Parent != "" {
		f["parent"] = map[string]any{"key": t.Parent}
	}
	return map[string]any{"key": key, "fields": f}
}

func answer(file string, r *http.Request) (int, any) {
	if r.Method != http.MethodGet {
		return 405, nil
	}
	if u, p, ok := r.BasicAuth(); !ok || u == "" || p != "demo-token" {
		return 401, nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return 500, nil
	}
	tickets := map[string]ticket{}
	if err := json.Unmarshal(raw, &tickets); err != nil {
		return 500, nil
	}
	p := strings.TrimPrefix(r.URL.Path, "/rest/api/3/")
	if p == "field" {
		return 200, []any{}
	}
	if p == "search/jql" {
		words := strings.Fields(r.URL.Query().Get("jql"))
		var keys []string
		for k, t := range tickets {
			if len(words) > 2 && t.Parent == words[2] {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		out := []any{}
		for _, k := range keys {
			out = append(out, issue(k, tickets[k]))
		}
		return 200, map[string]any{"issues": out, "isLast": true}
	}
	key, comments := strings.CutSuffix(strings.TrimPrefix(p, "issue/"), "/comment")
	t, ok := tickets[key]
	if !ok {
		return 404, nil
	}
	if !comments {
		return 200, issue(key, t)
	}
	out := []any{}
	for _, c := range t.Comments {
		out = append(out, map[string]any{"id": c.ID, "created": "2027-01-01T11:00:00.000+0000", "author": map[string]any{"displayName": c.By}, "body": doc(para(c.Text))})
	}
	return 200, map[string]any{"total": len(out), "startAt": 0, "maxResults": 100, "comments": out}
}

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: main <tickets.json> <certificate> <address file>")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "P18 demo"}, DNSNames: []string{site},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[2], pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		log.Fatal(err)
	}
	conf := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[3], []byte("http://"+l.Addr().String()), 0o644); err != nil {
		log.Fatal(err)
	}
	for {
		c, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go serve(c, conf)
	}
}

func serve(c net.Conn, conf *tls.Config) {
	defer c.Close()
	br := bufio.NewReader(c)
	r, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if r.Method != http.MethodConnect || r.Host != site+":443" {
		fmt.Fprint(c, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
		return
	}
	fmt.Fprint(c, "HTTP/1.1 200 OK\r\n\r\n")
	s := tls.Server(c, conf)
	in := bufio.NewReader(s)
	for {
		r, err := http.ReadRequest(in)
		if err != nil {
			return
		}
		code, v := answer(os.Args[1], r)
		raw, _ := json.Marshal(v)
		fmt.Fprintf(s, "HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", code, http.StatusText(code), len(raw), raw)
	}
}
