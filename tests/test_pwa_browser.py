"""Local browser tests with a synthetic BLE peripheral, never real hardware.
Run a local HTTP server at http://127.0.0.1:8765 and use an installed Chromium.
"""
from playwright.sync_api import sync_playwright
from pathlib import Path
import os

url = os.environ.get("TRENA_TEST_URL", "http://127.0.0.1:8765/")
chrome = os.environ.get("CHROMIUM_PATH", "/usr/bin/chromium")
core = (Path(__file__).parent.parent / "index.html").read_text().split("/*CORE-START*/")[1].split("/*CORE-END*/")[0]
mock = """(() => {
""" + core + """
const dev = new EventTarget();
dev.id='test-d5t'; dev.name='TY-D5T-TEST';
const notify = new EventTarget();
notify.uuid=TUYA.NOTIFY[0];notify.properties={notify:true};
notify.startNotifications=async()=>notify;
const write=new EventTarget();write.uuid=TUYA.WRITE[0];write.properties={write:true};
let seq=10;
const cr={id:'testdevice123',uuid:'1234567890123456',key:'123456abc'};
const k=enc8(cr.key.slice(0,6)), lk=MD5(k), rand=Uint8Array.from([1,2,3,4,5,6]), sk=MD5(concatB(k,rand));
const iv=new Uint8Array(16).fill(12), rx=new TuyaRx();
function emit(code,data,respTo=0,flag=5,sequence=++seq){
  const pkts=tuyaBuild(sequence,code,Uint8Array.from(data),respTo,flag===4?lk:sk,flag,3,iv);
  for(const pkt of pkts){notify.value=new DataView(pkt.buffer,pkt.byteOffset,pkt.byteLength);notify.dispatchEvent(new Event('characteristicvaluechanged'));}
}
window.mockWrites=[];
write.writeValue=async pkt=>{
  const full=rx.push(pkt);if(!full)return;
  const m=tuyaParse(full,f=>f===4?lk:sk);
  mockWrites.push(m.code);
  if(m.code===0){const data=new Uint8Array(46);data[0]=1;data[2]=3;data[5]=1;data.set(rand,6);emit(0,data,m.seq,4);}
  if(m.code===1)emit(1,[0],m.seq);
  if(m.code===3)emit(3,[0],m.seq);
};
dev.gatt={connected:false,async connect(){this.connected=true;return this;},disconnect(){this.connected=false;dev.dispatchEvent(new Event('gattserverdisconnected'));},async getPrimaryServices(){return [{uuid:TUYA.SERVICES[0],getCharacteristics:async()=>[notify,write]}]}};
window.mockMeasure=(v,sequence)=>{const n=Math.round(v*1000), bytes=[7,2,4,n>>>24,(n>>>16)&255,(n>>>8)&255,n&255];emit(0x8001,bytes,0,5,sequence);};
window.mockOff=()=>dev.gatt.disconnect();
Object.defineProperty(navigator,'bluetooth',{configurable:true,value:{requestDevice:async opts=>{window.mockFilters=opts;localStorage.setItem('test-perm','1');return dev;},getDevices:async()=>localStorage.getItem('test-perm')?[dev]:[]}});
})();"""
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=chrome, args=["--no-sandbox"])
    page = browser.new_page(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    errors=[]; requests=[]
    page.on("pageerror",lambda e:errors.append(str(e)))
    page.on("request",lambda r:requests.append(r.url))
    page.add_init_script(mock)
    page.goto(url)
    page.get_by_role("button",name="Trena",exact=True).click()
    page.get_by_role("button",name="Localizar trena",exact=True).click()
    page.get_by_text("Detectada · chave local",exact=True).first.wait_for()
    assert page.evaluate("mockWrites.length") == 0
    assert page.evaluate("!!mockFilters.filters && !mockFilters.acceptAllDevices")
    # Only fictional credentials in isolated local browser.
    page.locator('details[data-k="key"] summary').click()
    page.locator("#tyId").fill("testdevice123")
    page.locator("#tyUuid").fill("1234567890123456")
    page.locator("#tyKey").fill("123456abc")
    page.get_by_role("button",name="Salvar dados locais").click()
    page.get_by_text("Acesso OK · validar",exact=True).first.wait_for(timeout=7000)
    page.evaluate("mockMeasure(2.345,100)")
    page.locator("#learnV").fill("2,345")
    page.locator("#learnForm button").click()
    page.wait_for_timeout(50)
    page.evaluate("mockMeasure(3.59,101)")
    page.locator("#learnV").fill("3,590")
    page.locator("#learnForm button").click()
    page.get_by_text("Pronta para medir",exact=True).first.wait_for()
    count=lambda:page.evaluate("JSON.parse(localStorage.getItem('trena-soares/v1')).projects[0].meds.length")
    assert count()==0, "Validation samples must not automatically enter measurements"
    page.evaluate("mockMeasure(4.12,102);mockMeasure(4.12,102);mockMeasure(4.12,103)")
    assert count()==2, "Two equal values arrived in distinct messages"
    page.reload()
    page.get_by_text("Pronta para medir",exact=True).first.wait_for(timeout=10000)
    page.evaluate("mockMeasure(1.14,200)")
    assert count()==3
    page.get_by_role("button",name="Trena",exact=True).click()
    page.get_by_role("button",name="Desconectar",exact=True).click()
    page.get_by_text("Desconectada",exact=True).first.wait_for()
    assert not any("/api/smartlife" in r for r in requests)
    assert not errors,errors
    print("PASS: scan, no unauthorized writes, offline credentials, authentication, unique DP validation, equal values, dedupe, reload/reconnect, disconnect, no cloud")
    p2=browser.new_page(viewport={"width":390,"height":844},is_mobile=True,user_agent="Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)")
    p2.add_init_script("Object.defineProperty(navigator,'bluetooth',{value:undefined});")
    p2.goto(url)
    p2.get_by_role("button",name="Trena",exact=True).click()
    p2.get_by_text("Bluetooth indisponível.",exact=False).wait_for()
    assert p2.get_by_role("button",name="Localizar trena",exact=True).is_disabled()
    p2.locator("#btnType").click()
    p2.locator("#entryInp").fill("2,123")
    p2.locator("#entryForm button[type=submit]").click()
    assert p2.locator("#lcdVal").inner_text()=="2,123"
    p2.evaluate("navigator.serviceWorker.ready")
    p2.reload()
    p2.get_by_text("2,123",exact=True).first.wait_for()
    p2.context.set_offline(True)
    p2.reload()
    p2.get_by_text("2,123",exact=True).first.wait_for()
    print("PASS: iPhone without BLE, manual entry, reload and PWA offline")
    browser.close()
