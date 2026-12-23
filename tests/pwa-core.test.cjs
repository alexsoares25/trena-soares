const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const crypto = require('node:crypto');
const html = fs.readFileSync(require('node:path').join(__dirname,'../index.html'),'utf8');
const core = html.split('/*CORE-START*/')[1].split('/*CORE-END*/')[0];
const ctx = vm.createContext({Uint8Array,Uint32Array,DataView,TextEncoder,TextDecoder,crypto:crypto.webcrypto,setTimeout,clearTimeout,console});
const {MD5,AES128,tuyaBuild,tuyaParse,TuyaRx,TuyaSession,tuyaDPs,learnFormat,ruleSig} = vm.runInContext(core+';({MD5,AES128,tuyaBuild,tuyaParse,TuyaRx,TuyaSession,tuyaDPs,learnFormat,ruleSig})',ctx);
const b = a => Uint8Array.from(a);
const hex = a => Buffer.from(a).toString('hex');
const key = b(Array(16).fill(17)), iv=b(Array(16).fill(42));
test('AES e MD5 conferem com a biblioteca criptográfica do Node',()=>{
  const msg=b([1,2,3,4]);
  assert.equal(hex(MD5(msg)),crypto.createHash('md5').update(msg).digest('hex'));
  const payload=b(Array(32).fill(3)), cipher=crypto.createCipheriv('aes-128-cbc',key,iv);cipher.setAutoPadding(false);
  assert.equal(hex(AES128.cbcEncrypt(key,iv,payload)),Buffer.concat([cipher.update(payload),cipher.final()]).toString('hex'));
});
test('fragmentação, remontagem e CRC',()=>{
  const data=b([1,2,3,4,5,6,7]);
  const packets=tuyaBuild(11,0x8001,data,0,key,5,3,iv), rx=new TuyaRx();
  let complete;for(const pkt of packets)complete=rx.push(pkt);
  assert.equal(hex(tuyaParse(complete,()=>key).data),hex(data));
  complete[complete.length-1]^=1;assert.throws(()=>tuyaParse(complete,()=>key),/CRC|tamanho/);
});
test('DP numérico requer quatro bytes',()=>{
  const d=tuyaDPs(b([7,2,4,0,0,9,41]),0,false).dps;
  assert.equal(d[0].value,2345);
  assert.throws(()=>tuyaDPs(b([7,2,2,0,8]),0,false),/inválido/);
});
test('nova distância discrimina um perfil DP',()=>{
  const a=learnFormat(2.345,[],[],[{id:7,value:2345},{id:8,value:2345}]);
  const c=learnFormat(3.59,[],[],[{id:7,value:3590},{id:8,value:2345}]);
  const ss=new Set(c.map(x=>ruleSig(x.rule)));
  assert.equal(a.filter(x=>ss.has(ruleSig(x.rule))).length,1);
});
test('não envia comando de vínculo quando identificação informa não vinculado',async()=>{
  const s=new TuyaSession(async()=>{}, {id:'test-device',uuid:'1234567890123456',key:'123456abcdef'}, {});
  const cmds=[];s.send=async(code)=>{cmds.push(code);s.info={bound:false};};
  await assert.rejects(()=>s.start(),/Vínculo não confirmado/);
  assert.deepEqual(cmds,[0]);
});
test('descarta evento com a mesma sequência, preserva medições iguais em sequências distintas',()=>{
  const seen=[],s=new TuyaSession(async()=>{}, {id:'test-device',uuid:'1234567890123456',key:'123456abcdef'}, {onDP:list=>seen.push(list[0].value)});
  s.paired=true;s.sessionKey=key;s.reply=()=>{};
  for(const seq of [101,101,102]){
    for(const pkt of tuyaBuild(seq,0x8001,b([7,2,4,0,0,9,41]),0,key,5,3,iv)) s.onNotify(pkt);
  }
  assert.deepEqual(seen,[2345,2345]);
});
test('fluxo sem credencial detecta a D5T; reconecta apenas a autorizada', async()=>{
  const section=html.split('/* ================= Bluetooth ================= */')[1].split('function consoleHTML(){')[0];
  const c=vm.createContext({Uint8Array,Uint32Array,DataView,TextEncoder,TextDecoder,crypto:crypto.webcrypto,
    setTimeout,clearTimeout,EventTarget,Event,console});
  const run=vm.runInContext(core+'\n'+
    'const DB={set:{auto:true,uuids:[]}}; const screen={dataset:{},textContent:""}; const $=()=>screen; const curSide=()=>"dev"; const renderDev=()=>{}; const toast=()=>{}; const updateConsole=()=>{}; const setTab=()=>{}; const save=()=>true; const onMeasure=()=>{}; const sleep=ms=>Promise.resolve(); const location={}; const window={isSecureContext:true};'+
    'const dev=new EventTarget(); dev.id="test-d5t";dev.name="TY-D5T"; const notify=new EventTarget();notify.uuid=TUYA.NOTIFY[0];notify.properties={notify:true};notify.startNotifications=async()=>notify;const write=new EventTarget();write.uuid=TUYA.WRITE[0];write.properties={write:true};let writes=0;write.writeValue=async()=>{writes++};let selected=0,opts,connections=0;dev.gatt={connected:false,connect:async function(){this.connected=true;connections++;return this;},disconnect:function(){this.connected=false;},getPrimaryServices:async()=>[{uuid:TUYA.SERVICES[0],getCharacteristics:async()=>[notify,write]}]};const other={id:"other",gatt:{connect(){throw Error("dispositivo errado")}}};const navigator={userAgent:"Chrome",bluetooth:{requestDevice:async o=>{opts=o;selected++;return dev;},getDevices:async()=>[other,dev]}};'+
    section+';({btConnect,btDisconnect,reconnectSaved,BT,DB,access:()=>({writes,selected,opts,connections}),enable:()=>{manualOff=false;}})',c);
  await run.btConnect();
  assert.equal(run.BT.tuyaState,'falta');
  assert.equal(run.access().writes,0);
  assert.ok(run.access().opts.filters.length);
  assert.equal(run.DB.set.lastDevice.id,'test-d5t');
  run.btDisconnect();await run.reconnectSaved();
  assert.equal(run.access().connections,1,'Desconexão manual deve ser respeitada');
  run.enable();await run.reconnectSaved();
  assert.equal(run.access().connections,2);
  assert.equal(run.access().selected,1);
});
