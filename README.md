# Trena Soares — PWA 1.4.0

Aplicativo instalável de medição e croqui, com funcionamento local e offline. A versão
web usa Bluetooth local; o Smart Life é opcional apenas para recuperar uma credencial existente. Endereço: https://trena-soares.vercel.app/

## Compatibilidade

- Windows/macOS: Chrome ou Edge com adaptador BLE e permissões disponíveis.
- Android: Chrome com Bluetooth ativado.
- iPhone/iPad: a PWA pode ser instalada pelo Safari e usada para registrar medidas
  manualmente, editar projetos e exportar. A API Web Bluetooth não está disponível
  no Safari/Chrome do iOS; instalar uma PWA não concede acesso nativo ao Bluetooth.

## Conectar

1. Ligue a trena, feche outros aplicativos conectados a ela e toque em Conectar trena.
2. Autorize a seleção no navegador. A busca prioriza nomes e serviços conhecidos.
3. Dispositivos anteriormente autorizados e reconhecidos serão reconectados quando
   `getDevices()` estiver disponível e a reconexão estiver habilitada.
4. Para equipamentos Tuya BLE já vinculados, a autenticação exige os dados legítimos
   do vínculo existente (ID, UUID, chave local). A PWA reaproveita os dados salvos,
   sem login em nuvem no uso diário. Se não houver chave, a descoberta GATT continua disponível,
   mas não há como decifrar os dados. Nenhum novo vínculo/reset é feito.
5. Para a D5T, o formato da distância precisa ser validado com amostras distintas
   até restar uma hipótese única, vinculada àquele dispositivo. Só então novas
   medidas são registradas automaticamente. Dados de acessórios com protocolos
   abertos ainda requerem teste físico específico.

O armazenamento local do navegador guarda dados e credenciais já existentes.
Não compartilhe a chave nem os arquivos do navegador; o backup de projetos exclui
as credenciais. A chave local deve ter backup privado independente. A PWA não perde
o histórico por contagem de medidas, mas o armazenamento do navegador é finito.
Faça backups regularmente. Dados de aparelhos diferentes não são sincronizados.

## Recuperação opcional com QR Code

1. Em Trena, toque em Recuperar credencial por QR Code.
2. No Smart Life, em Informações do dispositivo, copie o ID virtual da trena.
   Em Mim > Configurações > Conta e segurança, copie o Código do usuário
   (não é a senha). Informe ambos na tela da PWA.
3. Gere o QR em uma segunda tela e escaneie dentro do Smart Life. Confirme
   somente se a autorização for a esperada. O serviço de compartilhamento
   pode aparecer como Home Assistant.
4. A PWA consulta o ID informado mediante autorização da própria conta.
   A função tenta a consulta direta e, se necessário, verifica as residências.
   Nenhum outro dispositivo é exibido ou devolvido ao navegador.
5. Se a Tuya fornecer a credencial completa, confirme Salvar credencial
   recuperada. Feche o Smart Life e conecte a trena pelo Bluetooth da PWA.
   A autenticação e a validação física das medidas ainda são necessárias.

A recuperação requer internet e usa a função HTTPS da própria PWA na Vercel
como intermediária com o serviço de compartilhamento da Tuya. A função não
persiste dados ou tokens e não os registra em logs de aplicação. O acesso
temporário é encerrado quando possível; a tela informa quando não foi possível
confirmar o encerramento. Ao cancelar/expirar antes da consulta, revise os
serviços autorizados no Smart Life caso tenha confirmado o QR. O token de QR
e o código do usuário são mantidos apenas em memória durante a recuperação.
O armazenamento local protege contra compartilhamento acidental pelo app,
mas não é um cofre criptográfico do sistema operacional. A recuperação não
modifica o vínculo existente. A Tuya pode não expor determinada trena na API;
a opção não garante a disponibilidade da credencial. Se não houver resposta
completa, não substituímos os dados existentes.

## Teste e limitações

- Teste automatizado do núcleo e fluxo de descoberta com periférico simulado:
  `node --test tests/*.test.cjs`. A função Go tem testes de contrato com servidor simulado em `slcore/slcore_test.go` (`go test ./...`). O roteiro de teste completo em Chromium
  está em `tests/test_pwa_browser.py` (requer Playwright, Chromium e servidor HTTP local).
- A integração D5T precisa de teste físico de descoberta, autenticação, validação
  de distância, repetição de uma mesma medida, desconexão e reconexão.
- A PWA só chama a função de recuperação quando o usuário inicia esse fluxo. O cache offline não inclui APIs nem respostas de credenciais.
- Não foi implementado novo pareamento de equipamentos Tuya.

Referências:
- https://developer.chrome.com/docs/capabilities/bluetooth
- https://developer.mozilla.org/en-US/docs/Web/API/Bluetooth/getDevices
- https://imagemeter.com/manual/bluetooth/mileseey-tuya/
- https://github.com/tuya/tuya-device-sharing-sdk
