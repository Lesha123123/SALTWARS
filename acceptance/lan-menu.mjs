import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {parseLANRooms,localServerAddress,invitePath} from '../web/lan-menu.js';
const valid={code:'ABC234',map:'dams',mode:'teams',objective:'elimination',players:1,local:true};
assert.deepEqual(parseLANRooms({rooms:[valid],searchAvailable:false}),{rooms:[valid],searchAvailable:false});
const peer={...valid,local:false,address:'http://192.168.20.7:3000'};
assert.deepEqual(parseLANRooms({rooms:[peer],searchAvailable:true}).rooms,[peer]);
for(const address of ['https://192.168.20.7:3000','http://8.8.8.8:3000','http://evil.test','http://192.168.20.7@example.com:3000','http://192.168.20.7:3000/evil','http://192.168.20.7:3000?x=1','http://127.0.0.1:3000','http://0xC0A81407:3000']){
 assert.throws(()=>parseLANRooms({rooms:[{...peer,address}],searchAvailable:true}),address);
}
for(const room of [{...valid,players:8},{...valid,local:'true'},{...valid,code:'bad'},{...valid,objective:'skirmish'},{...valid,address:'http://192.168.20.7:3000'}])assert.throws(()=>parseLANRooms({rooms:[room],searchAvailable:false}));
assert.equal(localServerAddress('192.168.20.7:3000'),'http://192.168.20.7:3000');
assert.equal(localServerAddress('10.4.8.1'),'http://10.4.8.1:3000');
assert.equal(localServerAddress('http://172.16.2.1:8080'),'http://172.16.2.1:8080');
for(const value of ['javascript:alert(1)','https://192.168.1.2','http://192.168.1.2:3000/secret','172.32.1.3:3000','192.168.1.8:99999'])assert.equal(localServerAddress(value),'',value);
assert.equal(invitePath('ABC234'),'/?room=ABC234');assert.equal(invitePath('javascript:'),'');
const app=await readFile(new URL('../web/app.js',import.meta.url),'utf8');
assert(!app.includes('id="join-code"')&&!app.includes('id="copy-code"')&&!app.includes('Код комнаты'));
assert(app.includes('net.listRooms(')&&app.includes("launcherButton('play'")&&app.includes('id="lan-rooms"'));
assert(app.includes('net.enter({name,code})')&&app.includes('location.assign(room.address + invitePath(room.code))'));
assert(app.includes('id="recover-match"')&&app.includes('net.recover(inviteCode)'));
console.log('PASS strict LAN directory, no manual codes, safe private IPv4 direct fallback and invitation/recovery flow');
