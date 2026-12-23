# Trena Soares — PWA 1.3.0

Aplicativo instalável de medição e croqui, com funcionamento local e offline. A versão
web não usa login ou API do Smart Life. Endereço: https://trena-soares.vercel.app/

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
   sem login em nuvem. Se não houver chave, a descoberta GATT continua disponível,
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

## Teste e limitações

- Teste automatizado do núcleo e fluxo de descoberta com periférico simulado:
  `node --test tests/pwa-core.test.cjs`. O roteiro de teste completo em Chromium
  está em `tests/test_pwa_browser.py` (requer Playwright, Chromium e servidor HTTP local).
- A integração D5T precisa de teste físico de descoberta, autenticação, validação
  de distância, repetição de uma mesma medida, desconexão e reconexão.
- O servidor Smart Life antigo permanece no histórico/código legado; a PWA não o usa.
- Não foi implementado novo pareamento de equipamentos Tuya.

Referências:
- https://developer.chrome.com/docs/capabilities/bluetooth
- https://developer.mozilla.org/en-US/docs/Web/API/Bluetooth/getDevices
- https://imagemeter.com/manual/bluetooth/mileseey-tuya/
