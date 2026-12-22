// Função da Vercel: /api/smartlife/{ok,qr,aguardar,cancelar}
// (o vercel.json reescreve para /api/smartlife?acao=...).
package handler

import (
	"net/http"

	"github.com/alexsoares25/trena-soares/slcore"
)

func SmartLife(w http.ResponseWriter, r *http.Request) {
	slcore.Handle(w, r)
}
