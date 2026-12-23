package slcore

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Valores calculados com uma cópia das funções de customerapi.py (sl-ref/ref.py).
const (
	katRID     = "3f1c2a9e-8b7d-4c6e-9a1b-2d3e4f5a6b7c"
	katRefresh = "rt_0123456789abcdef"
	katAccess  = "at_fedcba9876543210"
)

func TestSLKnownAnswers(t *testing.T) {
	hk := slMD5Hex(katRID + katRefresh)
	if hk != "49ea4f3eb4be1f93c723cc39a33793eb" {
		t.Fatalf("hash_key %s", hk)
	}
	sec := slSecret(katRID, hk)
	if sec != "3f18d709a30d06b6" {
		t.Fatalf("secret %s", sec)
	}
	js, _ := json.Marshal(map[string]any{"homeId": "10000001"})
	q, err := slEncrypt(js, sec, "ABCDEFGHJKMN")
	if err != nil || q != "QUJDREVGR0hKS01ObFyWmRHi+/SSc7z/0NVUpetgHf+O0AfYbyiMnwsSEvlz36JbmA==" {
		t.Fatalf("q %s %v", q, err)
	}
	jb, _ := json.Marshal(map[string]any{"accessToken": katAccess, "terminalId": "term-1"})
	b, _ := slEncrypt(jb, sec, "pqrstwxyz234")
	if b != "cHFyc3R3eHl6MjM0s6NPa9WlmH8iBfugeMI4wCOdaRkJEwWkB9Gt9hNVbuT1g/YiL2fXW4oU3p9/IcV8xYA9qcVrZznf1eSBdursTJLUewO2/w1Yo2Fo" {
		t.Fatalf("b %s", b)
	}
	hdr := map[string]string{"X-appKey": slClientID, "X-requestId": katRID, "X-sid": "", "X-time": "1766432000000", "X-token": katAccess}
	for _, c := range []struct{ q, b, want string }{
		{q, "", "c2074cc4c501c96be0843d2bc22bc7225531ebd3aedac79a465bb3ee3354c756"},
		{"", b, "933b07b66c3e0491ec01120b9fcad5018250fcb122a040ac705360405d9456d3"},
		{"", "", "5437c9c3d17b1367e3b9aad4dca12bbdb407781faf2a3f05b32b283153f33f40"},
	} {
		if got := slSign(hk, hdr, c.q, c.b); got != c.want {
			t.Fatalf("sign %s != %s", got, c.want)
		}
	}
	plain, err := slDecrypt("MDEyMzQ1Njc4OTAxmaqTn3kAGK6qOUokwwfBLxpS3obYvga8YqdeAlEmzsd/aAhMLnWj+L0I9u2p+uSY6fiVsQ==", sec)
	if err != nil || string(plain) != `[{"ownerId":10000001,"name":"Casa"}]` {
		t.Fatalf("decrypt %q %v", plain, err)
	}
	back, _ := slDecrypt(q, sec)
	if string(back) != `{"homeId":"10000001"}` {
		t.Fatalf("roundtrip %q", back)
	}
}

// Servidor falso que faz o papel da Tuya (login + API da conta), conferindo
// assinatura e cifrando as respostas como o servidor real.
type fakeSL struct {
	t                      *testing.T
	srv                    *httptest.Server
	polls, logouts, homesQ int32
	gotHome, gotTerm       string
	gotDetail              string
}

func (f *fakeSL) enc(secret string, v any) string {
	js, _ := json.Marshal(v)
	nonce := []byte("noncenonce12")
	g, _ := slGCM(secret)
	return base64.StdEncoding.EncodeToString(append(nonce, g.Seal(nil, nonce, js, nil)...))
}

func (f *fakeSL) handler(w http.ResponseWriter, r *http.Request) {
	ok := func(res any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "t": time.Now().UnixMilli(), "result": res})
	}
	p := r.URL.Path
	switch {
	case p == "/v1.0/m/life/home-assistant/qrcode/tokens" && r.Method == http.MethodPost:
		q := r.URL.Query()
		if q.Get("clientid") != slClientID || q.Get("schema") != slSchema {
			f.t.Errorf("qr params %v", q)
		}
		if q.Get("usercode") == "Errado1" {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "code": 1106, "msg": "user not exist"})
			return
		}
		ok(map[string]string{"qrcode": "tok123"})
	case p == "/v1.0/m/life/home-assistant/qrcode/tokens/tok123":
		if atomic.AddInt32(&f.polls, 1) < 2 {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "code": "1010", "msg": "token not authorized"})
			return
		}
		ok(map[string]any{"access_token": katAccess, "refresh_token": katRefresh, "uid": "az1", "expire_time": 7200,
			"terminal_id": "term-1", "endpoint": f.srv.URL, "username": "usuario@exemplo.com"})
	case strings.HasPrefix(p, "/v1.0/m/"):
		rid := r.Header.Get("X-requestId")
		if r.Header.Get("X-appKey") != slClientID || r.Header.Get("X-token") != katAccess || rid == "" {
			f.t.Errorf("cabeçalhos %v", r.Header)
		}
		hk := slMD5Hex(rid + katRefresh)
		sec := slSecret(rid, hk)
		qEnc := r.URL.Query().Get("encdata")
		var bEnc string
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			var b struct {
				Encdata string `json:"encdata"`
			}
			if len(raw) > 0 && json.Unmarshal(raw, &b) == nil {
				bEnc = b.Encdata
			}
		}
		hdr := map[string]string{}
		for _, k := range slSignHeaders {
			hdr[k] = r.Header.Get(k)
		}
		if got := r.Header.Get("X-sign"); got != slSign(hk, hdr, qEnc, bEnc) {
			f.t.Errorf("assinatura errada em %s", p)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "code": 1004, "msg": "sign invalid"})
			return
		}
		switch p {
		case "/v1.0/m/life/users/homes":
			atomic.AddInt32(&f.homesQ, 1)
			ok(f.enc(sec, []map[string]any{{"ownerId": 10000001, "name": "Minha casa"}}))
		case "/v1.0/m/life/ha/home/devices":
			plain, err := slDecrypt(qEnc, sec)
			if err != nil {
				f.t.Errorf("encdata: %v", err)
			}
			var q map[string]string
			_ = json.Unmarshal(plain, &q)
			f.gotHome = q["homeId"]
			ok(f.enc(sec, []map[string]any{
				{"id": "bfdemo0000000001", "name": "Laser Distance Meter", "local_key": "0123456789abcdef", "uuid": "tuya1a2b3c4d5e6f", "product_name": "D5T", "online": false, "category": "cjkg"},
                {"id": "outroid00000001", "name": "Outro aparelho", "local_key": "NUNCA-RETORNAR-ISSO", "uuid": "uuidoutro"},
			}))
		case "/v1.0/m/life/ha/devices/detail":
			plain, _ := slDecrypt(qEnc, sec)
			var q map[string]string
			_ = json.Unmarshal(plain, &q)
			f.gotDetail = q["devIds"]
			if q["devIds"] == "outra1234567" {
				ok(f.enc(sec, []map[string]any{{"id": "outra1234567", "name": "Trena 2", "local_key": "fedcba9876543210", "uuid": "tuya999", "online": false}}))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "code": 1106, "msg": "permission deny"})
		case "/v1.0/m/token/terminal/expire":
			plain, _ := slDecrypt(bEnc, sec)
			var b map[string]string
			_ = json.Unmarshal(plain, &b)
			f.gotTerm = b["terminalId"]
			atomic.AddInt32(&f.logouts, 1)
			ok(true)
		default:
			http.NotFound(w, r)
		}
	default:
		http.NotFound(w, r)
	}
}

func call(acao, body, origin string) (int, map[string]any) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "https://trena.example/api/smartlife?acao="+acao, strings.NewReader(body))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	Handle(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func TestHandleSemEstado(t *testing.T) {
	f := &fakeSL{t: t}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handler))
	defer f.srv.Close()
	oldBase, oldHTTP := LoginBase, AllowHTTP
	LoginBase, AllowHTTP = f.srv.URL, true
	defer func() { LoginBase, AllowHTTP = oldBase, oldHTTP }()

	if c, m := call("ok", "", ""); c != 200 || m["ok"] != true {
		t.Fatalf("ok: %d %v", c, m)
	}
	if c, _ := call("qr", `{"codigo":"Ab12CdE"}`, "https://outro-site.com"); c != http.StatusForbidden {
		t.Fatalf("outra origem deveria ser recusada: %d", c)
	}
	c, m := call("qr", `{"codigo":"Errado1","deviceId":"bfdemo0000000001"}`, "https://trena.example")
	if c != http.StatusBadGateway || !strings.Contains(m["erro"].(string), "Confira o código do usuário") {
		t.Fatalf("código errado: %d %v", c, m)
	}
	c, m = call("qr", `{"codigo":"Ab12CdE","deviceId":"bfdemo0000000001"}`, "https://trena.example")
	if c != 200 || m["token"] != "tok123" || !strings.HasPrefix(m["qr"].(string), "data:image/png;base64,") {
		t.Fatalf("qr: %d %v", c, m)
	}
	if c, _ := call("aguardar", `{"codigo":"Ab12CdE"}`, ""); c != http.StatusConflict {
		t.Fatalf("sem token: %d", c)
	}
	c, m = call("aguardar", `{"codigo":"Ab12CdE","token":"tok123","deviceId":"bfdemo0000000001"}`, "")
	if c != 200 || m["aguardando"] != true {
		t.Fatalf("1ª espera: %d %v", c, m)
	}
	c, m = call("aguardar", `{"codigo":"Ab12CdE","token":"tok123","deviceId":"bfdemo0000000001"}`, "")
	if c != 200 {
		t.Fatalf("2ª espera: %d %v", c, m)
	}
	d := m["dispositivo"].(map[string]any)
	if d["uuid"] != "tuya1a2b3c4d5e6f" || d["local_key"] != "0123456789abcdef" || f.logouts != 1 || f.gotDetail != "bfdemo0000000001" || m["sessaoEncerrada"] != true {
		t.Fatalf("aparelho %v logouts %d detail %q", d, f.logouts, f.gotDetail)
	}
    jb, _ := json.Marshal(m)
    if strings.Contains(string(jb), "NUNCA-RETORNAR-ISSO") || strings.Contains(string(jb), katAccess) || strings.Contains(string(jb), katRefresh) {
        t.Fatal("resposta contém credencial fora do escopo")
    }
    if c, _ := call("qr", `{"codigo":"Ab12CdE"}`, "https://trena.example"); c != http.StatusBadRequest {
        t.Fatalf("ID obrigatório: %d", c)
    }
    c, m = call("aguardar", `{"codigo":"Ab12CdE","token":"tok123","deviceId":"outra1234567"}`, "")
    if c != 200 || m["dispositivo"].(map[string]any)["id"] != "outra1234567" || f.logouts != 2 {
        t.Fatalf("busca direta: %d %v",c,m)
    }
    c, m = call("aguardar", `{"codigo":"Ab12CdE","token":"tok123","deviceId":"naoexiste1"}`, "")
    if c != 200 || m["dispositivo"] != nil || f.logouts != 3 {
        t.Fatalf("vazio: %d %v",c,m)
    }
    // endereço devolvido pela Tuya fora da lista: recusado quando não é teste
	AllowHTTP = false
	atomic.StoreInt32(&f.polls, 5)
	if c, m := call("aguardar", `{"codigo":"Ab12CdE","token":"tok123","deviceId":"bfdemo0000000001"}`, ""); c != http.StatusBadGateway {
		t.Fatalf("endereço fora da lista: %d %v", c, m)
	}
}

func TestHostAllowed(t *testing.T) {
	for h, want := range map[string]bool{"apigw.tuyaus.com": true, "apigw.iotbing.com": true, "a1.tuyaeu.com": true, "evil.com": false, "tuyaus.com.evil.com": false} {
		if hostAllowed(h) != want {
			t.Fatalf("%s", h)
		}
	}
}
