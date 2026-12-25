// The existing room selector stays in the transport and invite URL only.
// No nicknames, session tokens or graphics settings in a cross-origin link.
const codePattern=/^[A-HJ-NP-Z2-9]{6}$/;
const ipv4Pattern=/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;
function localIPv4(host,loopback=false){
 const match=ipv4Pattern.exec(host),octets=match?.slice(1).map(Number);
 if(!octets||octets.some((x,i)=>x<0||x>255||String(x)!==match[i+1]))return false;
 const [a,b]=octets;
 return a===10||a===172&&b>=16&&b<=31||a===192&&b===168||a===169&&b===254||loopback&&a===127;
}
function peerAddress(address){
 if(typeof address!=='string')return false;
 const match=/^http:\/\/(\d{1,3}(?:\.\d{1,3}){3}):(\d{1,5})$/.exec(address);
 return !!match&&localIPv4(match[1])&&Number(match[2])>=1&&Number(match[2])<=65535&&String(Number(match[2]))===match[2];
}
export function localServerAddress(value){
 if(typeof value!=='string')return '';
 const match=/^(?:http:\/\/)?(\d{1,3}(?:\.\d{1,3}){3}|localhost)(?::(\d{1,5}))?\/?$/.exec(value.trim());
 if(!match||match[1]!=='localhost'&&!localIPv4(match[1],true))return '';
 const port=Number(match[2]||3000);if(port<1||port>65535)return '';
 return 'http://'+match[1]+':'+port;
}
export function invitePath(code){return typeof code==='string'&&codePattern.test(code)?'/?room='+code:'';}
export function parseLANRooms(data){
 const fail=()=>{throw new Error('Не удалось прочитать список комнат. Обновите его или откройте адрес ведущего.')};
 if(!data||!Array.isArray(data.rooms)||data.rooms.length>80||typeof data.searchAvailable!=='boolean')fail();
 const seen=new Set(),rooms=[];
 for(const r of data.rooms){
  if(!r||!invitePath(r.code)||!['ring','delta','reservoir','quarry','dams'].includes(r.map)||!['ffa','teams'].includes(r.mode)||
   !['control','elimination'].includes(r.objective)||!Number.isInteger(r.players)||r.players<1||r.players>=8||
   typeof r.local!=='boolean'||(r.local?!!r.address:!peerAddress(r.address)))fail();
  const key=(r.local?'local':r.address)+'/'+r.code;
  if(seen.has(key))fail();seen.add(key);
  rooms.push({code:r.code,map:r.map,mode:r.mode,objective:r.objective,players:r.players,local:r.local,...(!r.local?{address:r.address}:{})});
 }
 return {rooms,searchAvailable:data.searchAvailable};
}
