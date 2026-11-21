import {networkInterfaces} from 'node:os';
import {X509Certificate, createPrivateKey} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {isIPv4} from 'node:net';

export function privateIPv4(address) {
  const n=address.split('.').map(Number);
  return isIPv4(address) && n.length===4 && n.every(v=>Number.isInteger(v)&&v>=0&&v<=255) && (n[0]===10 || (n[0]===192&&n[1]===168) || (n[0]===172&&n[1]>=16&&n[1]<=31));
}

// Prefer the default-route adapter, then physical LANs over VM adapters.
export function resolveLAN(settings, interfaces=networkInterfaces(), preferred=[]) {
  if(settings.lanSharing===false) return {...settings,lanAddress:undefined};
  const candidates=Object.entries(interfaces).flatMap(([name,rows])=>(rows||[]).filter(a=>!a.internal&&a.family==='IPv4'&&privateIPv4(a.address)).map(a=>({name,address:a.address})));
  const physical=candidates.filter(c=>!/(vethernet|wsl|docker|virtual|vmware|vbox|tailscale|zerotier|loopback|tun\d|tap\d)/i.test(c.name));
  const pool=physical;
  const chosen=preferred.map(ip=>pool.find(c=>c.address===ip)).find(Boolean) || pool[0];
  const port=Number(settings.lanPort ?? settings.lanAddress?.split(':').at(-1) ?? 8443);
  if(!Number.isInteger(port)||port<1024||port>65535) throw new Error('LAN port must be an integer from 1024 to 65535');
  return {...settings,lanAddress:chosen?`${chosen.address}:${port}`:undefined};
}

export function certificateMatches(root, settings, now=Date.now()) {
  try {
    const certificate=new X509Certificate(readFileSync(resolve(root,settings.tlsCert)));
    return !!certificate.checkIP(settings.lanAddress.split(':')[0]) && certificate.checkPrivateKey(createPrivateKey(readFileSync(resolve(root,settings.tlsKey)))) && Date.parse(certificate.validFrom)<=now && Date.parse(certificate.validTo)>now+86400000;
  } catch { return false; }
}
