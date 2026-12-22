# Trena Soares (versão web)

App para medir com a trena laser Bluetooth **Mileseey D5T** e desenhar o croqui da planta.
Um app só para celular, iPad e notebook.

## Onde abrir

- **Principal (Vercel):** o endereço que a Vercel der ao importar este repositório (ex.: trena-soares.vercel.app). Tem tudo, inclusive pegar a chave da trena pelo Smart Life.
- **Alternativo:** https://raw.githack.com/alexsoares25/trena-soares/main/index.html (sem o login do Smart Life: a chave precisa ser colada).

## Navegador

- **iPhone e iPad:** o Safari e o Chrome da Apple não têm Bluetooth para sites. Use o **Bluefy** (grátis na App Store).
- **Android:** Chrome.
- **Notebook:** Chrome ou Edge. No Windows também dá para usar o programa TrenaSoares.exe.

## Chave da trena

A D5T usa o Bluetooth criptografado da Tuya: o app precisa de Device ID, UUID e Local Key.
Aba Trena › Chave da trena › "Pegar a chave pelo Smart Life": digite o Código do usuário
(Smart Life › Eu › Configurações › Conta e segurança), gere o QR e leia com o Smart Life.
No próprio celular a tela não se lê: gere o QR no notebook ou iPad, depois use **Copiar** e cole no celular.

## Como funciona

- Arquivos do site na raiz (index.html, sw.js, manifest, fontes, ícones).
- `api/smartlife.go`: função da Vercel que conversa com a Tuya (login por QR, lista de aparelhos).
  Não guarda nada: o navegador manda o token do QR a cada consulta, e o acesso à conta é encerrado logo depois.
- `slcore/`: código desse login (reescrito do SDK oficial tuya-device-sharing-sdk, MIT), com testes (`go test ./...`). Os testes usam só dados fictícios.
- `internal/qr/`: cópia de rsc/qr (BSD) para desenhar o QR.

Os projetos ficam guardados só no aparelho (navegador). Faça backup pelo menu do projeto.
