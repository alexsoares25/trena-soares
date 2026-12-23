const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const html = fs.readFileSync(require('node:path').join(__dirname,'../index.html'),'utf8');
const core = html.split('/* Recuperação opcional:')[1].split('function parseKeyLine(t)')[0].split('*/')[1];
function setup(responses){
  const nodes = {}, requests = [], saves = [], timers = new Map();
  let seq=0, apiFails=false;
  const $ = id => nodes[id] ||= {value:'',hidden:false,disabled:false,textContent:'',removeAttribute(k){delete this[k]},addEventListener(){}};
  const DB={set:{tuya:null}};
  const context=vm.createContext({$,DB,navigator:{onLine:true},AbortController,Date,
    setTimeout:(fn)=>{timers.set(++seq,fn);return seq},clearTimeout:id=>timers.delete(id),
    api:async (path,opt)=>{requests.push({path,opt});let data=responses.shift();if(!data)throw Error('no response');return {ok:true,json:async()=>data}},
    saveTuya:cr=>{if(apiFails)return false;saves.push(cr);DB.set.tuya=cr;return true},
    closeSheet:()=>{},toast:()=>{},esc:String,openSheet:()=>{}});
  const f=vm.runInContext(core+';({generateRecoveryQR,pollRecoveryQR,stopQRRecovery,recoverCredential,applyRecoveredCredential,current:()=>qrRecovery})', context);
  $('#qrCode').value='Fake123';$('#qrDevice').value='testdevice123';
  return {f,$,requests,saves,timers,DB,fail:()=>{apiFails=true}};
}
const qr={qr:'data:image/png;base64,AAAA',token:'temporary-token'};
const valid={id:'testdevice123',uuid:'example-uuid',local_key:'example-secret',nome:'Laser'};
test('QR, polling, confirmação explícita e apenas credencial do ID escolhido',async()=>{
  const x=setup([qr,{aguardando:true},{dispositivo:valid,sessaoEncerrada:true}]);
  await x.f.generateRecoveryQR({preventDefault(){}});
  assert.equal(x.requests[0].path,'/api/smartlife/qr');
  assert.equal(x.requests[0].opt.cache,'no-store');
  assert.equal(x.$('#qrCode').value,'');assert.equal(x.saves.length,0);
  const r=x.f.current();
  await x.f.pollRecoveryQR(r);
  await x.f.pollRecoveryQR(r);
  assert.equal(x.$('#qrApply').hidden,false);
  assert.equal(r.token,'');assert.equal(r.code,'');assert.equal(x.saves.length,0);
  x.f.applyRecoveredCredential();assert.equal(x.saves.length,1);
  assert.equal(x.saves[0].key,'example-secret');
});
test('recusa credencial de outro ID ou incompleta, não sobrescreve',async()=>{
  const x=setup([qr,{dispositivo:{...valid,id:'wrongdevice'},sessaoEncerrada:true}]);
  await x.f.generateRecoveryQR({preventDefault(){}});
  await x.f.pollRecoveryQR(x.f.current());
  assert.equal(x.$('#qrApply').hidden,true);
  x.f.applyRecoveredCredential();assert.equal(x.saves.length,0);
  assert.equal(x.f.recoverCredential({...valid,local_key:''},valid.id),null);
});
test('cancelar descarta token/código e não consulta novamente',async()=>{
  const x=setup([qr]);
  await x.f.generateRecoveryQR({preventDefault(){}});
  const r=x.f.current();x.f.stopQRRecovery();
  assert.equal(r.token,'');assert.equal(r.code,'');assert.equal(x.f.current(),null);
  await x.f.pollRecoveryQR(r);assert.equal(x.requests.length,1);
});
test('falha ao salvar não muda a credencial anterior',async()=>{
  const x=setup([qr,{dispositivo:valid,sessaoEncerrada:false}]);
  const previous={id:'earlier'};x.DB.set.tuya=previous;
  await x.f.generateRecoveryQR({preventDefault(){}});
  await x.f.pollRecoveryQR(x.f.current());
  assert.match(x.$('#qrStatus').textContent,/Não foi possível confirmar/);
  x.fail();x.f.applyRecoveredCredential();assert.equal(x.DB.set.tuya,previous);
  assert.match(x.$('#qrStatus').textContent,/Não foi possível salvar/);
});
