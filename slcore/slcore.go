// Package slcore: login no Smart Life por QR e leitura das chaves dos
// aparelhos, para a versão web do Trena Soares (api/smartlife.go na Vercel).
// Mesmo código do TrenaSoares.exe, sem estado no servidor: o navegador guarda
// o token do QR e manda a cada consulta.
//
// É o mesmo caminho que o Home Assistant usa (SDK oficial da Tuya,
// tuya-device-sharing-sdk, versão 0.2.15, lido e reescrito aqui em Go):
//  1. o usuário digita o "Código do usuário" do app (Eu › Configurações ›
//     Conta e segurança);
//  2. o programa pede um QR à Tuya e mostra na tela;
//  3. o usuário lê o QR com o Smart Life e confirma no celular;
//  4. o programa recebe um acesso temporário, consulta o ID informado
//     (id, uuid, local_key) e tenta encerrar esse acesso na hora.
//
// Nenhum token é gravado em disco nem no registro.

package slcore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alexsoares25/trena-soares/internal/qr"
)

const (
	slClientID = "HA_3y9q4ak7g4ephrvke" // cliente público do SDK de compartilhamento
	slSchema   = "haauthorize"
	slQRPrefix = "tuyaSmart--qrLogin?token="
)

var (
	LoginBase = "https://apigw.iotbing.com"
	AllowHTTP = false // só os testes ligam
	slHTTP    = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	slCodeRe  = regexp.MustCompile(`^[A-Za-z0-9]{4,32}$`)
)

// ---------- criptografia e assinatura (iguais ao customerapi.py) ----------

func slMD5Hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// slSecret: HMAC-SHA256(chave=rid, msg=hashKey) em hex, 16 primeiros caracteres
// (sid vazio). Esses 16 caracteres ASCII são a chave AES-128.
func slSecret(rid, hashKey string) string {
	m := hmac.New(sha256.New, []byte(rid))
	m.Write([]byte(hashKey))
	return hex.EncodeToString(m.Sum(nil))[:16]
}

func slGCM(secret string) (cipher.AEAD, error) {
	blk, err := aes.NewCipher([]byte(secret))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// slEncrypt: base64(nonce) + base64(cifrado||tag), nonce de 12 caracteres ASCII.
func slEncrypt(plain []byte, secret, nonce string) (string, error) {
	if len(nonce) != 12 {
		return "", errors.New("nonce inválido")
	}
	g, err := slGCM(secret)
	if err != nil {
		return "", err
	}
	ct := g.Seal(nil, []byte(nonce), plain, nil)
	return base64.StdEncoding.EncodeToString([]byte(nonce)) + base64.StdEncoding.EncodeToString(ct), nil
}

// slDecrypt: base64 → 12 bytes de nonce + cifrado||tag.
func slDecrypt(b64, secret string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	if len(raw) < 12+16 {
		return nil, errors.New("resposta curta demais")
	}
	g, err := slGCM(secret)
	if err != nil {
		return nil, err
	}
	return g.Open(nil, raw[:12], raw[12:], nil)
}

var slSignHeaders = []string{"X-appKey", "X-requestId", "X-sid", "X-time", "X-token"}

// slSign: HMAC-SHA256(chave=hashKey) de "k=v||k=v..." (só cabeçalhos com valor)
// seguido do encdata da query e do corpo; hex minúsculo.
func slSign(hashKey string, hdr map[string]string, qEnc, bEnc string) string {
	parts := make([]string, 0, len(slSignHeaders))
	for _, k := range slSignHeaders {
		if v := hdr[k]; v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	m := hmac.New(sha256.New, []byte(hashKey))
	m.Write([]byte(strings.Join(parts, "||") + qEnc + bEnc))
	return hex.EncodeToString(m.Sum(nil))
}

const slNonceChars = "ABCDEFGHJKMNPQRSTWXYZabcdefhijkmnprstwxyz2345678"

func slRandom(n int, chars string) string {
	b := make([]byte, n)
	max := big.NewInt(int64(len(chars)))
	for i := range b {
		x, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err)
		}
		b[i] = chars[x.Int64()]
	}
	return string(b)
}

func slUUID4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// ---------- respostas ----------

type slResp struct {
	Success bool            `json:"success"`
	Code    json.RawMessage `json:"code"`
	Msg     string          `json:"msg"`
	T       int64           `json:"t"`
	Result  json.RawMessage `json:"result"`
}

func (r slResp) codeStr() string {
	s := strings.Trim(string(r.Code), `"`)
	if s == "null" {
		return ""
	}
	return s
}

func slReadResp(resp *http.Response) (slResp, error) {
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var r slResp
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("resposta inesperada da Tuya (HTTP %d)", resp.StatusCode)
	}
	return r, nil
}

func slErr(r slResp) error {
	msg := strings.TrimSpace(r.Msg)
	low := strings.ToLower(msg)
	hint := ""
	switch {
	case strings.Contains(low, "user") && (strings.Contains(low, "not") || strings.Contains(low, "exist") || strings.Contains(low, "invalid")),
		strings.Contains(low, "usercode"), strings.Contains(low, "user code"):
		hint = "Código do usuário não encontrado. Confira em Smart Life › Eu › Configurações › Conta e segurança"
	case strings.Contains(low, "expire"):
		hint = "o acesso expirou, gere outro QR"
	}
	code := r.codeStr()
	switch {
	case hint != "" && msg != "":
		return fmt.Errorf("%s (Tuya %s: %s)", hint, code, msg)
	case msg != "":
		return fmt.Errorf("Tuya %s: %s", code, msg)
	}
	return fmt.Errorf("a Tuya recusou (código %s)", code)
}

// ---------- login por QR ----------

func GetQR(userCode string) (string, error) {
	u := LoginBase + "/v1.0/m/life/home-assistant/qrcode/tokens?clientid=" + url.QueryEscape(slClientID) +
		"&usercode=" + url.QueryEscape(userCode) + "&schema=" + url.QueryEscape(slSchema)
	resp, err := slHTTP.Post(u, "application/json", nil)
	if err != nil {
		return "", fmt.Errorf("sem conexão com a Tuya (%v)", err)
	}
	r, err := slReadResp(resp)
	if err != nil {
		return "", err
	}
	if !r.Success {
		return "", slErr(r)
	}
	var res struct {
		QRCode string `json:"qrcode"`
	}
	if json.Unmarshal(r.Result, &res) != nil || res.QRCode == "" {
		return "", errors.New("a Tuya não devolveu o QR")
	}
	return res.QRCode, nil
}

type LoginInfo struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	UID          string `json:"uid"`
	ExpireTime   int64  `json:"expire_time"`
	TerminalID   string `json:"terminal_id"`
	Endpoint     string `json:"endpoint"`
}

// LoginResult: ok=false enquanto o usuário não confirmou no celular.
func LoginResult(token, userCode string) (bool, LoginInfo, string, error) {
	var info LoginInfo
	u := LoginBase + "/v1.0/m/life/home-assistant/qrcode/tokens/" + url.PathEscape(token) +
		"?clientid=" + url.QueryEscape(slClientID) + "&usercode=" + url.QueryEscape(userCode)
	resp, err := slHTTP.Get(u)
	if err != nil {
		return false, info, "", fmt.Errorf("sem conexão com a Tuya (%v)", err)
	}
	r, err := slReadResp(resp)
	if err != nil {
		return false, info, "", err
	}
	if !r.Success {
		return false, info, strings.TrimSpace(r.Msg), nil
	}
	if err := json.Unmarshal(r.Result, &info); err != nil || info.AccessToken == "" {
		return false, info, "", errors.New("a Tuya confirmou, mas não mandou o acesso")
	}
	return true, info, "", nil
}

// ---------- API da conta (customerapi.py) ----------

type API struct {
	endpoint, clientID, access, refresh string
	hc                                  *http.Client
	now                                 func() time.Time
	rid                                 func() string
	nonce                               func() string
}

func NewAPI(info LoginInfo) (*API, error) {
	ep := strings.TrimRight(strings.TrimSpace(info.Endpoint), "/")
	pu, err := url.Parse(ep)
	if err != nil || pu.Host == "" || pu.User != nil || pu.RawQuery != "" || pu.Fragment != "" || pu.Path != "" || (pu.Scheme != "https" && !(AllowHTTP && pu.Scheme == "http")) {
		return nil, errors.New("endereço da Tuya inválido na resposta")
	}
	if !AllowHTTP && (!hostAllowed(pu.Hostname()) || pu.Port() != "") {
		return nil, errors.New("endereço da Tuya fora da lista permitida")
	}
	return &API{
		endpoint: ep, clientID: slClientID, access: info.AccessToken, refresh: info.RefreshToken,
		hc: slHTTP, now: time.Now, rid: slUUID4,
		nonce: func() string { return slRandom(12, slNonceChars) },
	}, nil
}

func (a *API) do(method, path string, params, body map[string]any) (json.RawMessage, error) {
	rid := a.rid()
	hashKey := slMD5Hex(rid + a.refresh)
	secret := slSecret(rid, hashKey)

	u := a.endpoint + path
	qEnc, bEnc := "", ""
	if len(params) > 0 {
		js, _ := json.Marshal(params)
		enc, err := slEncrypt(js, secret, a.nonce())
		if err != nil {
			return nil, err
		}
		qEnc = enc
		u += "?encdata=" + url.QueryEscape(enc)
	}
	var rdr io.Reader
	if len(body) > 0 {
		js, _ := json.Marshal(body)
		enc, err := slEncrypt(js, secret, a.nonce())
		if err != nil {
			return nil, err
		}
		bEnc = enc
		bb, _ := json.Marshal(map[string]string{"encdata": enc})
		rdr = bytes.NewReader(bb)
	}
	req, err := http.NewRequest(method, u, rdr)
	if err != nil {
		return nil, err
	}
	hdr := map[string]string{
		"X-appKey":    a.clientID,
		"X-requestId": rid,
		"X-sid":       "",
		"X-time":      strconv.FormatInt(a.now().UnixMilli(), 10),
		"X-token":     a.access,
	}
	for _, k := range slSignHeaders {
		req.Header[k] = []string{hdr[k]} // mesma grafia do SDK
	}
	req.Header["X-sign"] = []string{slSign(hashKey, hdr, qEnc, bEnc)}
	if rdr != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sem conexão com a Tuya (%v)", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		resp.Body.Close()
		return nil, fmt.Errorf("a Tuya respondeu HTTP %d", resp.StatusCode)
	}
	r, err := slReadResp(resp)
	if err != nil {
		return nil, err
	}
	if !r.Success {
		return nil, slErr(r)
	}
	var enc string
	if json.Unmarshal(r.Result, &enc) == nil {
		if enc == "" {
			return nil, nil
		}
		plain, err := slDecrypt(enc, secret)
		if err != nil {
			return nil, errors.New("não consegui abrir a resposta da Tuya")
		}
		return plain, nil
	}
	return r.Result, nil // já veio aberto
}

func slDecodeList(raw json.RawMessage) ([]map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var list []map[string]any
	if err := dec.Decode(&list); err != nil {
		return nil, errors.New("lista em formato inesperado")
	}
	return list, nil
}

// Diag contém apenas contagens e etapas, nunca nomes, identificadores ou chaves de terceiros.
type Diag struct {
	Casas   int    `json:"casas"`
	Aparelhos int  `json:"aparelhos"`
	Direta  string `json:"direta"`
}

var slDevIDRe = regexp.MustCompile(`^[A-Za-z0-9]{6,40}$`)

func usableDevice(d Device) bool {
	return slDevIDRe.MatchString(d.ID) && len(d.UUID) >= 4 && len(d.UUID) <= 64 && len(d.LocalKey) >= 6 && len(d.LocalKey) <= 64
}

// Busca exclusivamente o ID que o proprietário informou. Não devolve outras
// credenciais, mesmo que a autorização da Tuya inclua toda a residência.
func RecoverDevice(a *API, wantID string) (*Device, Diag, error) {
	diag := Diag{}
	if !slDevIDRe.MatchString(wantID) { return nil, diag, errors.New("ID inválido") }
	find := func(devs []map[string]any) *Device {
		for _, d := range devs {
			td := toDevice(d)
			if td.ID == wantID && usableDevice(td) { return &td }
		}
		return nil
	}
	raw, err := a.do(http.MethodGet, "/v1.0/m/life/ha/devices/detail", map[string]any{"devIds": wantID}, nil)
	if err == nil {
		if devs, e := slDecodeList(raw); e == nil {
			if d := find(devs); d != nil { diag.Direta = "encontrada"; return d, diag, nil }
		}
		diag.Direta = "sem credencial completa"
	} else { diag.Direta = "não disponível" }
	raw, err = a.do(http.MethodGet, "/v1.0/m/life/users/homes", nil, nil)
	if err != nil { return nil, diag, err }
	homes, err := slDecodeList(raw)
	if err != nil { return nil, diag, err }
	for _, h := range homes {
		hid := asString(h["ownerId"])
		if hid == "" { continue }
		diag.Casas++
		raw, err := a.do(http.MethodGet, "/v1.0/m/life/ha/home/devices", map[string]any{"homeId": hid}, nil)
		if err != nil { return nil, diag, err }
		devs, err := slDecodeList(raw)
		if err != nil { return nil, diag, err }
		diag.Aparelhos += len(devs)
		if d := find(devs); d != nil { return d, diag, nil }
	}
	return nil, diag, nil
}

// Logout encerra o acesso que o QR criou (o mesmo que remover a integração no HA).
func Logout(a *API, terminalID string) error {
	if terminalID == "" {
		return errors.New("terminal não informado")
	}
	_, err := a.do(http.MethodPost, "/v1.0/m/token/terminal/expire", nil,
		map[string]any{"accessToken": a.access, "terminalId": terminalID})
	return err
}

func slQRDataURL(text string) (string, error) {
	c, err := qr.Encode(text, qr.Q)
	if err != nil {
		return "", err
	}
	c.Scale = 6
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG()), nil
}

// ---------- aparelhos ----------

type Device struct {
	ID       string `json:"id"`
	Nome     string `json:"nome"`
	Produto  string `json:"produto"`
	UUID     string `json:"uuid"`
	LocalKey string `json:"local_key"`
	Online   bool   `json:"online"`
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	}
	return ""
}

func toDevice(m map[string]any) Device {
	on, _ := m["online"].(bool)
	if b, ok := m["isOnline"].(bool); ok && !on {
		on = b
	}
	return Device{
		ID: asString(m["id"]), Nome: asString(m["name"]), Produto: asString(m["product_name"]),
		UUID: asString(m["uuid"]), LocalKey: asString(m["local_key"]), Online: on,
	}
}

// ---------- rotas (sem estado: o navegador manda token e código) ----------

var allowedHosts = []string{".tuyaus.com", ".tuyaeu.com", ".tuyacn.com", ".tuyain.com", ".iotbing.com", ".tuya.com"}

func hostAllowed(h string) bool {
	h = strings.ToLower(h)
	for _, s := range allowedHosts {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"erro": msg})
}

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// sameOrigin recusa chamadas de outros sites pelo navegador.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

// Handle atende /api/smartlife/{ok,qr,aguardar,cancelar} (acao vem da query).
func Handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !sameOrigin(r) {
		fail(w, http.StatusForbidden, "origem não permitida")
		return
	}
	acao := r.URL.Query().Get("acao")
	if acao == "ok" {
		ok(w, map[string]bool{"ok": true})
		return
	}
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	var in struct {
		Codigo   string `json:"codigo"`
		Token    string `json:"token"`
		DeviceID string `json:"deviceId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "dados inválidos")
		return
	}
	code := strings.TrimSpace(in.Codigo)
	switch acao {
	case "cancelar":
		ok(w, map[string]bool{"ok": true})
	case "qr":
		if !slDevIDRe.MatchString(strings.TrimSpace(in.DeviceID)) { fail(w, http.StatusBadRequest, "Informe o ID virtual da trena"); return }
		if !slCodeRe.MatchString(code) {
			fail(w, http.StatusBadRequest, "Código do usuário inválido: só letras e números, como aparece no Smart Life")
			return
		}
		tok, err := GetQR(code)
		if err != nil {
			fail(w, http.StatusBadGateway, "Não foi possível gerar o QR. Confira o código do usuário e tente novamente.")
			return
		}
		img, err := slQRDataURL(slQRPrefix + tok)
		if err != nil {
			fail(w, http.StatusInternalServerError, "não consegui desenhar o QR")
			return
		}
		ok(w, map[string]any{"qr": img, "token": tok})
	case "aguardar":
		tok := strings.TrimSpace(in.Token)
		if !slCodeRe.MatchString(code) || tok == "" || len(tok) > 200 {
			fail(w, http.StatusConflict, "gere o QR primeiro")
			return
		}
		wantID := strings.TrimSpace(in.DeviceID)
		if !slDevIDRe.MatchString(wantID) {
			fail(w, http.StatusBadRequest, "Informe o ID virtual da trena"); return
		}
		okLogin, info, msg, err := LoginResult(tok, code)
		if err != nil {
			fail(w, http.StatusBadGateway, "Não foi possível consultar a autorização da Tuya.")
			return
		}
		if !okLogin {
			if strings.Contains(strings.ToLower(msg), "expir") {
				fail(w, http.StatusGone, "QR expirado. Gere outro.")
				return
			}
			ok(w, map[string]any{"aguardando": true})
			return
		}
		a, err := NewAPI(info)
		if err != nil {
			fail(w, http.StatusBadGateway, "Endereço da Tuya não autorizado.")
			return
		}
		device, diag, err := RecoverDevice(a, wantID)
		closed := Logout(a, info.TerminalID) == nil
		if err != nil {
			ok(w, map[string]any{"erro": "A conta foi autorizada, mas a consulta falhou.", "diag": diag, "sessaoEncerrada": closed})
			return
		}
		ok(w, map[string]any{"dispositivo": device, "diag": diag, "sessaoEncerrada": closed})
	default:
		fail(w, http.StatusNotFound, "ação desconhecida")
	}
}
