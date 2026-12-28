package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// 纯 Go 标准库 ACME v2 客户端（RFC 8555）+ 证书夹 + 商用证书 CSR 申请。
// 支持 Let's Encrypt 生产/测试环境、ZeroSSL（EAB），HTTP-01 与手动 DNS-01 验证。

const (
	acmeDirLEProd    = "https://acme-v02.api.letsencrypt.org/directory"
	acmeDirLEStaging = "https://acme-staging-v02.api.letsencrypt.org/directory"
	acmeDirZeroSSL   = "https://acme.zerossl.com/v2/DV90/directory"
	acmeChallengeDir = "/opt/panel-go/data/acme/challenge"
	certStoreDir     = "/etc/nginx/panel-certs"
	certDataPath     = "/opt/panel-go/data/certs.json"
	acmeAccountPath  = "/opt/panel-go/data/acme/account.key"
	acmePendingPath  = "/opt/panel-go/data/acme/pending.json"
)

type CertItem struct {
	ID         string   `json:"id"`
	Domain     string   `json:"domain"`
	Domains    []string `json:"domains"`
	Issuer     string   `json:"issuer"`
	Brand      string   `json:"brand"`
	Algo       string   `json:"algo"`
	NotBefore  string   `json:"notBefore"`
	Expire     string   `json:"expire"`
	Source     string   `json:"source"`
	Status     string   `json:"status"`
	SiteID     int64    `json:"siteId"`
	SiteDomain string   `json:"siteDomain"`
	HasCert    bool     `json:"hasCert"`
	HasKey     bool     `json:"hasKey"`
	HasCSR     bool     `json:"hasCsr"`
	CreatedAt  int64    `json:"createdAt"`
}

type CertStore struct {
	mu    sync.Mutex
	items []CertItem
}

func newCertStore() (*CertStore, error) {
	s := &CertStore{}
	b, err := os.ReadFile(certDataPath)
	if err == nil && len(b) > 0 {
		_ = json.Unmarshal(b, &s.items)
	}
	if s.items == nil {
		s.items = []CertItem{}
	}
	return s, nil
}

func (s *CertStore) persist() error {
	if err := os.MkdirAll(filepath.Dir(certDataPath), 0755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s.items, "", "  ")
	return os.WriteFile(certDataPath, b, 0644)
}

func (s *CertStore) list() []CertItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CertItem, 0, len(s.items))
	for _, it := range s.items {
		dir := certItemDir(it.ID)
		_, e1 := os.Stat(filepath.Join(dir, "cert.pem"))
		_, e2 := os.Stat(filepath.Join(dir, "key.pem"))
		_, e3 := os.Stat(filepath.Join(dir, "csr.pem"))
		it.HasCert = e1 == nil
		it.HasKey = e2 == nil
		it.HasCSR = e3 == nil
		if it.Expire != "" && it.Status == "已签发" {
			if t, err := time.Parse("2006-01-02", it.Expire); err == nil && t.Before(time.Now()) {
				it.Status = "已过期"
			}
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (s *CertStore) find(id string) *CertItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			cp := s.items[i]
			return &cp
		}
	}
	return nil
}

func (s *CertStore) add(it CertItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == it.ID {
			s.items[i] = it
			return s.persist()
		}
	}
	s.items = append(s.items, it)
	return s.persist()
}

func (s *CertStore) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.items[:0]
	for _, it := range s.items {
		if it.ID != id {
			next = append(next, it)
		}
	}
	s.items = next
	_ = os.RemoveAll(certItemDir(id))
	return s.persist()
}

func certItemDir(id string) string {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(id) {
		return ""
	}
	return filepath.Join(certStoreDir, "items", id)
}

func certDirForSite(id int64) string {
	return filepath.Join(certStoreDir, fmt.Sprintf("site-%d", id))
}

// --- ACME v2 JWS ---

type acmeDirectory struct {
	NewNonce   string `json:"newNonce"`
	NewAccount string `json:"newAccount"`
	NewOrder   string `json:"newOrder"`
	RevokeCert string `json:"revokeCert"`
}

type acmeClient struct {
	dir     acmeDirectory
	acctKey *ecdsa.PrivateKey
	kid     string
	nonce   string
	http    *http.Client
	eabKid  string
	eabKey  string
}

func b64u(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func ecdsaSignRaw(priv *ecdsa.PrivateKey, data []byte) ([]byte, error) {
	h := sha256.Sum256(data)
	r, s, err := ecdsa.Sign(rand.Reader, priv, h[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out, nil
}

func jwkThumbprint(pub *ecdsa.PublicKey) string {
	canonical := fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":"%s","y":"%s"}`,
		b64u(padCoord(pub.X.FillBytes(make([]byte, 32)))),
		b64u(padCoord(pub.Y.FillBytes(make([]byte, 32)))))
	sum := sha256.Sum256([]byte(canonical))
	return b64u(sum[:])
}

func padCoord(b []byte) []byte { return b }

func loadAcmeAccountKey() (*ecdsa.PrivateKey, string, error) {
	if b, err := os.ReadFile(acmeAccountPath); err == nil {
		if blk, _ := pem.Decode(b); blk != nil {
			if k, err := x509.ParseECPrivateKey(blk.Bytes); err == nil {
				return k, jwkThumbprint(&k.PublicKey), nil
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(filepath.Dir(acmeAccountPath), 0700); err != nil {
		return nil, "", err
	}
	b := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(acmeAccountPath, b, 0600); err != nil {
		return nil, "", err
	}
	return key, jwkThumbprint(&key.PublicKey), nil
}

func accountKidPath(dirNewAccount string) string {
	h := sha256.Sum256([]byte(dirNewAccount))
	return acmeAccountPath + ".kid." + hex.EncodeToString(h[:6])
}

func loadOrCreateAccountKid(cl *acmeClient, email string) (string, error) {
	kidPath := accountKidPath(cl.dir.NewAccount)
	if b, err := os.ReadFile(kidPath); err == nil {
		kid := strings.TrimSpace(string(b))
		if kid != "" {
			return kid, nil
		}
	}
	jwk := map[string]string{
		"crv": "P-256", "kty": "EC",
		"x": b64u(cl.acctKey.X.FillBytes(make([]byte, 32))),
		"y": b64u(cl.acctKey.Y.FillBytes(make([]byte, 32))),
	}
	payload := map[string]interface{}{"termsOfServiceAgreed": true}
	if email != "" {
		payload["contact"] = []string{"mailto:" + email}
	}
	if cl.eabKid != "" && cl.eabKey != "" {
		rawKey, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(cl.eabKey, "="))
		if err != nil {
			return "", fmt.Errorf("EAB HMAC Key 不是有效的 Base64URL: %v", err)
		}
		eabHeader := map[string]interface{}{
			"alg": "HS256", "kid": cl.eabKid, "nonce": cl.nonce, "url": cl.dir.NewAccount,
		}
		prot, _ := json.Marshal(eabHeader)
		jwkBytes, _ := json.Marshal(jwk)
		signingInput := b64u(prot) + "." + b64u(jwkBytes)
		mac := hmac.New(sha256.New, rawKey)
		mac.Write([]byte(signingInput))
		payload["externalAccountBinding"] = map[string]string{
			"protected": b64u(prot),
			"payload":   b64u(jwkBytes),
			"signature": b64u(mac.Sum(nil)),
		}
	}
	status, body, hdr, err := cl.rawPost(cl.dir.NewAccount, payload, jwk, true)
	if err != nil {
		return "", err
	}
	cl.nonce = hdr.Get("Replay-Nonce")
	if status < 200 || status >= 300 {
		return "", acmeError(status, body)
	}
	kid := hdr.Get("Location")
	if kid == "" {
		var resp struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(body, &resp)
		var account struct {
			Kid string `json:"kid"`
		}
		_ = json.Unmarshal(body, &account)
		kid = account.Kid
	}
	if kid == "" {
		return "", fmt.Errorf("ACME 账户注册未返回 kid")
	}
	_ = os.WriteFile(kidPath, []byte(kid), 0600)
	return kid, nil
}

func acmeError(status int, body []byte) error {
	var resp struct {
		Type   string `json:"type"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(body, &resp) == nil && resp.Detail != "" {
		return fmt.Errorf("ACME 错误: %s", resp.Detail)
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 260 {
		s = s[:260]
	}
	return fmt.Errorf("ACME HTTP %d: %s", status, s)
}

func (cl *acmeClient) rawPost(target string, payload interface{}, jwk interface{}, useJWK bool) (int, []byte, http.Header, error) {
	var payloadBytes []byte
	if payload == nil {
		payloadBytes = []byte("")
	} else {
		var err error
		payloadBytes, err = json.Marshal(payload)
		if err != nil {
			return 0, nil, nil, err
		}
	}
	for attempt := 0; attempt < 3; attempt++ {
		protected := map[string]interface{}{
			"alg":   "ES256",
			"nonce": cl.nonce,
			"url":   target,
		}
		if useJWK {
			protected["jwk"] = jwk
		} else {
			protected["kid"] = cl.kid
		}
		protBytes, _ := json.Marshal(protected)
		signingInput := b64u(protBytes) + "." + b64u(payloadBytes)
		sig, err := ecdsaSignRaw(cl.acctKey, []byte(signingInput))
		if err != nil {
			return 0, nil, nil, err
		}
		body := map[string]string{
			"protected": b64u(protBytes),
			"payload":   b64u(payloadBytes),
			"signature": b64u(sig),
		}
		raw, _ := json.Marshal(body)
		req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(raw))
		if err != nil {
			return 0, nil, nil, err
		}
		req.Header.Set("Content-Type", "application/jose+json")
		resp, err := cl.http.Do(req)
		if err != nil {
			return 0, nil, nil, err
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		cl.nonce = resp.Header.Get("Replay-Nonce")
		if resp.StatusCode == 400 && bytes.Contains(data, []byte("badNonce")) && cl.nonce != "" {
			continue
		}
		return resp.StatusCode, data, resp.Header, nil
	}
	return 0, nil, nil, fmt.Errorf("ACME nonce 重试失败")
}

func (cl *acmeClient) post(target string, payload interface{}) ([]byte, error) {
	return cl.postWithStatus(target, payload, false)
}

func (cl *acmeClient) postWithStatus(target string, payload interface{}, allowError bool) ([]byte, error) {
	status, body, _, err := cl.rawPost(target, payload, nil, false)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		if allowError {
			return body, acmeError(status, body)
		}
		return nil, acmeError(status, body)
	}
	return body, nil
}

func newAcmeClient(dirURL, email, eabKid, eabKey string) (*acmeClient, error) {
	httpClient := &http.Client{Timeout: 20 * time.Second}
	resp, err := httpClient.Get(dirURL)
	if err != nil {
		return nil, fmt.Errorf("无法连接证书签发机构: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("读取 ACME 目录失败 HTTP %d", resp.StatusCode)
	}
	var dir acmeDirectory
	if err := json.Unmarshal(b, &dir); err != nil || dir.NewOrder == "" {
		return nil, fmt.Errorf("ACME 目录格式不正确")
	}
	key, _, err := loadAcmeAccountKey()
	if err != nil {
		return nil, err
	}
	cl := &acmeClient{dir: dir, acctKey: key, http: httpClient, nonce: resp.Header.Get("Replay-Nonce"), eabKid: eabKid, eabKey: eabKey}
	if cl.nonce == "" {
		nr, err := httpClient.Head(dir.NewNonce)
		if err != nil {
			return nil, fmt.Errorf("获取 ACME nonce 失败: %v", err)
		}
		cl.nonce = nr.Header.Get("Replay-Nonce")
		_ = nr.Body.Close()
	}
	kid, err := loadOrCreateAccountKid(cl, email)
	if err != nil {
		return nil, err
	}
	cl.kid = kid
	return cl, nil
}

type acmePending struct {
	SiteID        int64               `json:"siteId"`
	Brand         string              `json:"brand"`
	DirURL        string              `json:"dirUrl"`
	Email         string              `json:"email"`
	EABKID        string              `json:"eabKid"`
	EABKey        string              `json:"eabKey"`
	Domains       []string            `json:"domains"`
	Method        string              `json:"method"`
	OrderURL      string              `json:"orderUrl"`
	Finalize      string              `json:"finalize"`
	AuthzURLs     []string            `json:"authzUrls"`
	ChallengeURLs []string            `json:"challengeUrls"`
	Records       []map[string]string `json:"records"`
	CreatedAt     int64               `json:"createdAt"`
}

func savePending(p *acmePending) error {
	b, _ := json.MarshalIndent(p, "", "  ")
	return os.WriteFile(acmePendingPath, b, 0600)
}

func loadPending() (*acmePending, error) {
	b, err := os.ReadFile(acmePendingPath)
	if err != nil {
		return nil, err
	}
	var p acmePending
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

type acmeOrder struct {
	Status         string   `json:"status"`
	Authorizations []string `json:"authorizations"`
	Finalize       string   `json:"finalize"`
	Certificate    string   `json:"certificate"`
	Error          struct {
		Detail string `json:"detail"`
	} `json:"error"`
}

type acmeAuthz struct {
	Status     string `json:"status"`
	Identifier struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"identifier"`
	Challenges []struct {
		Type   string `json:"type"`
		URL    string `json:"url"`
		Token  string `json:"token"`
		Status string `json:"status"`
		Error  struct {
			Detail string `json:"detail"`
		} `json:"error"`
	} `json:"challenges"`
}

func domainKey(d string) string {
	d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "*.")
	return regexp.MustCompile(`[^a-z0-9._-]`).ReplaceAllString(d, "_")
}

func isIPDomain(d string) bool {
	return net.ParseIP(strings.TrimSpace(d)) != nil
}

func normalizeApplyDomains(input []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, d := range input {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(d, "http://")
		d = strings.TrimPrefix(d, "https://")
		d = strings.Split(d, "/")[0]
		d = strings.Split(d, ":")[0]
		if d == "" || seen[d] {
			continue
		}
		if !regexp.MustCompile(`^(\*\.)?[a-z0-9-]+(\.[a-z0-9-]+)+$`).MatchString(d) && !isIPDomain(d) {
			return nil, fmt.Errorf("域名格式不正确：%s", d)
		}
		seen[d] = true
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("请选择要申请证书的域名")
	}
	sort.Slice(out, func(i, j int) bool {
		if isIPDomain(out[i]) != isIPDomain(out[j]) {
			return !isIPDomain(out[i])
		}
		return len(out[i]) < len(out[j])
	})
	return out, nil
}

func writeAcmeChallenge(token, value string) error {
	if err := os.MkdirAll(acmeChallengeDir, 0755); err != nil {
		return err
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(token) {
		return fmt.Errorf("无效的验证 token")
	}
	return os.WriteFile(filepath.Join(acmeChallengeDir, token), []byte(value), 0644)
}

func cleanupAcmeChallenge() {
	entries, err := os.ReadDir(acmeChallengeDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			_ = os.Remove(filepath.Join(acmeChallengeDir, e.Name()))
		}
	}
}

func generateDomainCSR(domains []string) ([]byte, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	tmpl := &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: domains[0]},
	}
	for _, d := range domains {
		if ip := net.ParseIP(d); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, d)
		}
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, tmpl, key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), key, nil
}

func parseCertMeta(certPEM string) (issuer, algo, notBefore, expire string, names []string, err error) {
	blk, _ := pem.Decode([]byte(certPEM))
	if blk == nil {
		return "", "", "", "", nil, fmt.Errorf("证书内容不是有效的 PEM")
	}
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return "", "", "", "", nil, err
	}
	issuer = cert.Issuer.CommonName
	if len(cert.Issuer.Organization) > 0 && cert.Issuer.Organization[0] != "" {
		issuer = cert.Issuer.Organization[0]
	}
	algo = cert.SignatureAlgorithm.String()
	notBefore = cert.NotBefore.Format("2006-01-02")
	expire = cert.NotAfter.Format("2006-01-02")
	names = append(names, cert.DNSNames...)
	for _, ip := range cert.IPAddresses {
		names = append(names, ip.String())
	}
	return issuer, algo, notBefore, expire, names, nil
}

func encodePrivateKey(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
}

// 创建 ACME 订单，返回 pending（DNS-01）或继续完成 HTTP-01 验证
func createAcmeOrder(site *Site, domains []string, brand, method, email, eabKid, eabKey string) (*acmePending, error) {
	dirURL := acmeDirLEProd
	brandName := "Let's Encrypt"
	switch brand {
	case "staging":
		dirURL = acmeDirLEStaging
		brandName = "Let's Encrypt (测试)"
	case "zerossl":
		dirURL = acmeDirZeroSSL
		brandName = "ZeroSSL"
	}
	for _, d := range domains {
		if strings.Contains(d, "*") && method == "file" {
			return nil, fmt.Errorf("通配符证书只能使用 DNS 验证")
		}
		if isIPDomain(d) && method != "file" {
			return nil, fmt.Errorf("IP 证书只能使用文件验证")
		}
		if isIPDomain(d) && brand != "letsencrypt" && brand != "staging" {
			return nil, fmt.Errorf("这个免费品牌不签发 IP 证书")
		}
	}
	cl, err := newAcmeClient(dirURL, email, eabKid, eabKey)
	if err != nil {
		return nil, err
	}
	identifiers := make([]map[string]string, 0, len(domains))
	for _, d := range domains {
		identifiers = append(identifiers, map[string]string{"type": "dns", "value": d})
	}
	_, orderBody, orderHdr, err := cl.rawPost(cl.dir.NewOrder, map[string]interface{}{"identifiers": identifiers}, nil, false)
	if err != nil {
		return nil, err
	}
	var order acmeOrder
	if err := json.Unmarshal(orderBody, &order); err != nil {
		return nil, fmt.Errorf("解析 ACME 订单失败: %v", err)
	}
	if order.Status == "invalid" {
		return nil, fmt.Errorf("创建订单失败：%s", order.Error.Detail)
	}
	orderURL := orderHdr.Get("Location")
	if orderURL == "" {
		orderURL = cl.dir.NewOrder
	}
	p := &acmePending{
		SiteID: site.ID, Brand: brandName, DirURL: dirURL, Email: email,
		EABKID: eabKid, EABKey: eabKey, Domains: domains, Method: method,
		OrderURL: orderURL, Finalize: order.Finalize, AuthzURLs: order.Authorizations,
		Records: []map[string]string{}, CreatedAt: time.Now().UnixMilli(),
	}
	_, thumb, _ := loadAcmeAccountKey()
	for _, authzURL := range order.Authorizations {
		ab, err := cl.post(authzURL, nil)
		if err != nil {
			return nil, err
		}
		var authz acmeAuthz
		if err := json.Unmarshal(ab, &authz); err != nil {
			return nil, err
		}
		wantType := "http-01"
		if method == "dns" {
			wantType = "dns-01"
		}
		chosen := -1
		for i, c := range authz.Challenges {
			if c.Type == wantType {
				chosen = i
				break
			}
		}
		if chosen < 0 {
			return nil, fmt.Errorf("证书机构不支持 %s 验证方式", wantType)
		}
		c := authz.Challenges[chosen]
		if method == "file" {
			val := c.Token + "." + thumb
			if err := writeAcmeChallenge(c.Token, val); err != nil {
				return nil, err
			}
		} else {
			digest := sha256.Sum256([]byte(c.Token + "." + thumb))
			rec := map[string]string{
				"type":   "TXT",
				"name":   "_acme-challenge." + strings.TrimPrefix(authz.Identifier.Value, "*."),
				"value":  b64u(digest[:]),
				"domain": authz.Identifier.Value,
			}
			p.Records = append(p.Records, rec)
		}
		p.ChallengeURLs = append(p.ChallengeURLs, c.URL)
		if method == "file" {
			if _, err := cl.post(c.URL, map[string]interface{}{}); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

func finalizeAcmeOrder(p *acmePending, site *Site, store *SiteStore, certs *CertStore) (map[string]interface{}, error) {
	cl, err := newAcmeClient(p.DirURL, p.Email, p.EABKID, p.EABKey)
	if err != nil {
		return nil, err
	}
	// 轮询授权状态
	deadline := time.Now().Add(70 * time.Second)
	for _, authzURL := range p.AuthzURLs {
		for {
			ab, err := cl.post(authzURL, nil)
			if err != nil {
				return nil, err
			}
			var authz acmeAuthz
			_ = json.Unmarshal(ab, &authz)
			if authz.Status == "valid" {
				break
			}
			if authz.Status == "invalid" {
				reason := "域名验证未通过"
				for _, c := range authz.Challenges {
					if c.Error.Detail != "" {
						reason = c.Error.Detail
					}
				}
				return nil, fmt.Errorf("验证失败：%s（请确认域名已解析到本机且 80 端口可从公网访问）", reason)
			}
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("等待域名验证超时，请稍后重试或改用 DNS 验证")
			}
			time.Sleep(2 * time.Second)
		}
	}
	csrPEM, key, err := generateDomainCSR(p.Domains)
	if err != nil {
		return nil, err
	}
	keyPEM, err := encodePrivateKey(key)
	if err != nil {
		return nil, err
	}
	finBody, err := cl.post(p.Finalize, map[string]string{"csr": b64u(csrPEM)})
	if err != nil {
		return nil, err
	}
	var order acmeOrder
	_ = json.Unmarshal(finBody, &order)
	for {
		if order.Status == "valid" && order.Certificate != "" {
			break
		}
		if order.Status == "invalid" {
			return nil, fmt.Errorf("签发失败：%s", order.Error.Detail)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("等待证书签发超时")
		}
		orderURL := p.OrderURL
		if orderURL == "" || orderURL == p.Finalize {
			orderURL = p.Finalize[:strings.LastIndex(p.Finalize, "/")]
		}
		ob, err := cl.post(orderURL, nil)
		if err != nil {
			return nil, err
		}
		_ = json.Unmarshal(ob, &order)
		time.Sleep(2 * time.Second)
	}
	certPEM, err := cl.post(order.Certificate, nil)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(certPEM, []byte("BEGIN CERTIFICATE")) {
		return nil, fmt.Errorf("证书签发机构未返回有效证书")
	}
	issuer, algo, notBefore, expire, names, err := parseCertMeta(string(certPEM))
	if err != nil {
		return nil, err
	}
	itemID := "cert-" + hex.EncodeToString([]byte(fmt.Sprintf("%d-%d", site.ID, time.Now().UnixNano())))[:16]
	dir := certItemDir(itemID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	_ = os.WriteFile(filepath.Join(dir, "cert.pem"), certPEM, 0644)
	_ = os.WriteFile(filepath.Join(dir, "key.pem"), keyPEM, 0600)
	_ = os.WriteFile(filepath.Join(dir, "csr.pem"), csrPEM, 0644)

	siteDir := certDirForSite(site.ID)
	if err := os.MkdirAll(siteDir, 0700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(siteDir, "fullchain.pem"), certPEM, 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(siteDir, "privkey.pem"), keyPEM, 0600); err != nil {
		return nil, err
	}
	if exp, err := time.Parse("2006-01-02", expire); err == nil {
		ms := exp.AddDate(0, 0, 1).UnixMilli()
		site.SSLExpireAt = &ms
	}
	site.SSL = true
	site.CertPEM = string(certPEM)
	site.KeyPEM = string(keyPEM)
	site.SSLIssuer = issuer
	site.SSLAlgo = algo
	site.SSLCertDomains = names
	if err := applyNginx(site, store.configs[site.ID]); err != nil {
		return nil, err
	}
	if err := store.persist(); err != nil {
		return nil, err
	}
	_ = certs.add(CertItem{
		ID: itemID, Domain: p.Domains[0], Domains: p.Domains, Issuer: issuer, Brand: p.Brand,
		Algo: algo, NotBefore: notBefore, Expire: expire, Source: "acme", Status: "已签发",
		SiteID: site.ID, SiteDomain: site.Domains[0], CreatedAt: time.Now().UnixMilli(),
	})
	_ = os.Remove(acmePendingPath)
	cleanupAcmeChallenge()
	return map[string]interface{}{
		"id": itemID, "domain": p.Domains[0], "domains": names, "issuer": issuer,
		"brand": p.Brand, "algo": algo, "notBefore": notBefore, "expire": expire,
		"ssl": true, "sslExpireAt": site.SSLExpireAt, "site": site,
	}, nil
}

// --- HTTP 处理器 ---

func sslBrands() []map[string]interface{} {
	return []map[string]interface{}{
		{"value": "letsencrypt", "name": "Let's Encrypt", "summary": "免费 DV 证书，90 天有效期，自动续签", "needEab": false, "expire": "约 90 天", "ip": true},
		{"value": "zerossl", "name": "ZeroSSL", "summary": "免费 DV 证书，90 天有效期，需填写 EAB 凭证", "needEab": true, "expire": "约 90 天", "ip": false},
		{"value": "staging", "name": "Let's Encrypt 测试环境", "summary": "仅用于联调测试，浏览器不信任该证书", "needEab": false, "expire": "约 90 天", "ip": true},
	}
}

func handleSSLBrands(w http.ResponseWriter) {
	ok(w, map[string]interface{}{"brands": sslBrands()})
}

func handleSSLCerts(w http.ResponseWriter, r *http.Request, certs *CertStore) {
	switch r.Method {
	case http.MethodGet:
		ok(w, map[string]interface{}{"items": certs.list()})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if err := certs.remove(id); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, true)
	default:
		fail(w, "不支持的方法")
	}
}

func handleSSLCertDownload(w http.ResponseWriter, r *http.Request, certs *CertStore, id string) {
	it := certs.find(id)
	if it == nil {
		fail(w, "证书不存在")
		return
	}
	dir := certItemDir(it.ID)
	if dir == "" {
		fail(w, "证书编号无效")
		return
	}
	kind := r.URL.Query().Get("type")
	name := "cert.pem"
	switch kind {
	case "key":
		name = "key.pem"
	case "csr":
		name = "csr.pem"
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		fail(w, "文件不存在或尚未生成")
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-%s\"", domainKey(it.Domain), name))
	_, _ = w.Write(b)
}

func handleSSLCertDeploy(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore, id string) {
	var body struct {
		SiteID int64 `json:"siteId"`
	}
	if err := decodeJSON(r, &body); err != nil || body.SiteID == 0 {
		fail(w, "请选择要部署的网站")
		return
	}
	it := certs.find(id)
	if it == nil || !it.HasCert || !it.HasKey {
		fail(w, "证书文件不完整，无法部署")
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	site, idx := store.find(fmt.Sprintf("%d", body.SiteID))
	if idx < 0 {
		fail(w, "站点不存在")
		return
	}
	certPEM, err := os.ReadFile(filepath.Join(certItemDir(id), "cert.pem"))
	if err != nil {
		fail(w, "读取证书失败")
		return
	}
	keyPEM, err := os.ReadFile(filepath.Join(certItemDir(id), "key.pem"))
	if err != nil {
		fail(w, "读取私钥失败")
		return
	}
	issuer, algo, _, expire, names, err := parseCertMeta(string(certPEM))
	if err != nil {
		fail(w, err.Error())
		return
	}
	site.CertPEM = string(certPEM)
	site.KeyPEM = string(keyPEM)
	site.SSLIssuer = issuer
	site.SSLAlgo = algo
	site.SSLCertDomains = names
	site.SSL = true
	if t, err := time.Parse("2006-01-02", expire); err == nil {
		ms := t.AddDate(0, 0, 1).UnixMilli()
		site.SSLExpireAt = &ms
	}
	if _, err := ensureSiteCert(site); err != nil {
		fail(w, err.Error())
		return
	}
	if err := applyNginx(site, store.configs[site.ID]); err != nil {
		fail(w, err.Error())
		return
	}
	if err := store.persist(); err != nil {
		fail(w, err.Error())
		return
	}
	it.SiteID = site.ID
	it.SiteDomain = site.Domains[0]
	_ = certs.add(*it)
	ok(w, map[string]interface{}{"site": site, "domain": it.Domain})
}

func handleSSLCheck(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if domain == "" || !regexp.MustCompile(`^[a-z0-9.-]+$`).MatchString(domain) || strings.Contains(domain, "..") {
		fail(w, "请填写有效域名")
		return
	}
	items := []map[string]interface{}{}
	ips, err := net.LookupIP(domain)
	localIPs := localIPv4s()
	matched := false
	if err == nil {
		for _, ip := range ips {
			if ip.To4() != nil && localIPs[ip.To4().String()] {
				matched = true
			}
		}
	}
	items = append(items, map[string]interface{}{
		"name": "DNS 解析", "ok": matched,
		"detail": func() string {
			if err != nil {
				return "无法解析该域名，请添加 A 记录指向本机公网 IP"
			}
			if matched {
				return "已解析到本机"
			}
			got := []string{}
			for _, ip := range ips {
				got = append(got, ip.String())
			}
			return "当前解析到 " + strings.Join(got, ", ") + "，请确认指向本机公网 IP"
		}(),
	})
	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Get("http://" + domain + "/.well-known/acme-challenge/panel-self-check")
	reachable := false
	detail := "80 端口 HTTP 无法访问，请检查防火墙与安全组"
	if err == nil {
		_ = resp.Body.Close()
		reachable = true
		detail = fmt.Sprintf("80 端口可访问（HTTP %d）", resp.StatusCode)
	}
	items = append(items, map[string]interface{}{"name": "HTTP 80 端口", "ok": reachable, "detail": detail})
	ok(w, map[string]interface{}{"items": items, "allOk": matched && reachable, "localIps": localIPKeys(localIPs)})
}

func localIPv4s() map[string]bool {
	m := map[string]bool{}
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
					m[ipnet.IP.To4().String()] = true
				}
			}
		}
	}
	return m
}

func localIPKeys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		if !strings.HasPrefix(k, "127.") {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func handleSiteSSLApply(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore, id string) {
	var body struct {
		Domains []string `json:"domains"`
		Brand   string   `json:"brand"`
		Method  string   `json:"method"`
		Email   string   `json:"email"`
		EABKID  string   `json:"eabKid"`
		EABKey  string   `json:"eabKey"`
	}
	if err := decodeJSON(r, &body); err != nil {
		fail(w, "参数错误")
		return
	}
	site, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	domains := body.Domains
	if len(domains) == 0 {
		domains = site.Domains
	}
	domains, err := normalizeApplyDomains(domains)
	if err != nil {
		fail(w, err.Error())
		return
	}
	if body.Brand == "" {
		body.Brand = "letsencrypt"
	}
	if body.Method == "" {
		body.Method = "file"
	}
	if body.Method != "file" && body.Method != "dns" {
		fail(w, "验证方式只能为 file 或 dns")
		return
	}
	if body.Brand == "zerossl" && (body.EABKID == "" || body.EABKey == "") {
		fail(w, "ZeroSSL 需要填写 EAB KID 和 HMAC Key")
		return
	}
	p, err := createAcmeOrder(site, domains, body.Brand, body.Method, body.Email, body.EABKID, body.EABKey)
	if err != nil {
		cleanupAcmeChallenge()
		fail(w, err.Error())
		return
	}
	if body.Method == "dns" {
		if err := savePending(p); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{
			"pending": true, "records": p.Records, "domains": p.Domains,
			"message": "请按记录添加 TXT 解析后点击完成验证",
		})
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	cur, idx := store.find(id)
	if idx < 0 {
		fail(w, "站点不存在")
		return
	}
	res, err := finalizeAcmeOrder(p, cur, store, certs)
	if err != nil {
		cleanupAcmeChallenge()
		fail(w, err.Error())
		return
	}
	ok(w, res)
}

func handleSiteSSLDNSVerify(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore, id string) {
	p, err := loadPending()
	if err != nil || p.SiteID == 0 {
		fail(w, "没有待验证的申请记录，请先重新申请")
		return
	}
	if fmt.Sprintf("%d", p.SiteID) != id {
		fail(w, "待验证订单不属于当前站点")
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	site, idx := store.find(id)
	if idx < 0 {
		fail(w, "站点不存在")
		return
	}
	cl, err := newAcmeClient(p.DirURL, p.Email, p.EABKID, p.EABKey)
	if err != nil {
		fail(w, err.Error())
		return
	}
	for _, chURL := range p.ChallengeURLs {
		if _, err := cl.post(chURL, map[string]interface{}{}); err != nil {
			fail(w, "提交验证失败："+err.Error())
			return
		}
	}
	res, err := finalizeAcmeOrder(p, site, store, certs)
	if err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, res)
}

func handleSiteSSLRenew(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore, id string) {
	site, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	domains := site.SSLCertDomains
	if len(domains) == 0 {
		domains = site.Domains
	}
	if len(domains) == 0 {
		fail(w, "没有可续订的域名")
		return
	}
	brand := "letsencrypt"
	if site.SSLIssuer != "" && strings.Contains(strings.ToLower(site.SSLIssuer), "zerossl") {
		brand = "zerossl"
	}
	method := "file"
	for _, d := range domains {
		if strings.Contains(d, "*") {
			method = "dns"
		}
	}
	p, err := createAcmeOrder(site, domains, brand, method, "", "", "")
	if err != nil {
		cleanupAcmeChallenge()
		fail(w, err.Error())
		return
	}
	if method == "dns" {
		_ = savePending(p)
		ok(w, map[string]interface{}{"pending": true, "records": p.Records, "domains": p.Domains, "message": "请按记录更新 TXT 解析后点击完成验证"})
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	cur, idx := store.find(id)
	if idx < 0 {
		fail(w, "站点不存在")
		return
	}
	res, err := finalizeAcmeOrder(p, cur, store, certs)
	if err != nil {
		cleanupAcmeChallenge()
		fail(w, err.Error())
		return
	}
	ok(w, res)
}

func handleSSLCommercial(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore) {
	var body struct {
		SiteID  int64    `json:"siteId"`
		Domains []string `json:"domains"`
		Type    string   `json:"type"`
		Org     string   `json:"org"`
		Email   string   `json:"email"`
		Remark  string   `json:"remark"`
	}
	if err := decodeJSON(r, &body); err != nil {
		fail(w, "参数错误")
		return
	}
	site, _ := store.Get(fmt.Sprintf("%d", body.SiteID))
	domains := body.Domains
	if len(domains) == 0 && site != nil {
		domains = site.Domains[:1]
	}
	domains, err := normalizeApplyDomains(domains)
	if err != nil {
		fail(w, err.Error())
		return
	}
	if strings.TrimSpace(body.Org) == "" {
		fail(w, "请填写申请单位名称")
		return
	}
	csrPEM, _, err := generateDomainCSR(domains)
	if err != nil {
		fail(w, err.Error())
		return
	}
	id := "csr-" + hex.EncodeToString([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))[:16]
	dir := certItemDir(id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		fail(w, err.Error())
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "csr.pem"), csrPEM, 0644)
	item := CertItem{
		ID: id, Domain: domains[0], Domains: domains, Issuer: "待厂商签发",
		Brand: body.Type + " 商用证书", Algo: "ECDSA P-256", Status: "待签发",
		Source: "commercial", CreatedAt: time.Now().UnixMilli(),
	}
	if site != nil {
		item.SiteID = site.ID
		item.SiteDomain = site.Domains[0]
	}
	if err := certs.add(item); err != nil {
		fail(w, err.Error())
		return
	}
	remark := strings.TrimSpace(body.Remark)
	if body.Email != "" {
		remark += " 联系邮箱：" + body.Email
	}
	ok(w, map[string]interface{}{"item": item, "csr": string(csrPEM), "remark": remark})
}

func handleSiteSSL(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	// ssl/brands, ssl/certs, ssl/check, ssl/commercial, ssl/certs/{id}/download
	if len(seg) >= 2 && seg[0] == "ssl" {
		switch seg[1] {
		case "brands":
			handleSSLBrands(w)
			return
		case "certs":
			if len(seg) == 4 && seg[3] == "download" {
				handleSSLCertDownload(w, r, certs, seg[2])
				return
			}
			if len(seg) == 4 && seg[3] == "deploy" {
				handleSSLCertDeploy(w, r, store, certs, seg[2])
				return
			}
			handleSSLCerts(w, r, certs)
			return
		case "check":
			handleSSLCheck(w, r)
			return
		case "commercial":
			handleSSLCommercial(w, r, store, certs)
			return
		}
	}
	// sites/{id}/ssl/apply | dns-verify | renew
	if len(seg) == 4 && seg[0] == "sites" && seg[2] == "ssl" {
		switch seg[3] {
		case "apply":
			handleSiteSSLApply(w, r, store, certs, seg[1])
			return
		case "dns-verify":
			handleSiteSSLDNSVerify(w, r, store, certs, seg[1])
			return
		case "renew":
			handleSiteSSLRenew(w, r, store, certs, seg[1])
			return
		}
	}
	fail(w, "接口不存在")
}
