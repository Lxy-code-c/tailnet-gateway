const $=(s,r=document)=>r.querySelector(s);
const esc=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
let info=null, curRoot='0', curPath='';

function toast(m){const t=$('#toast');t.textContent=m;t.classList.add('show');clearTimeout(toast.t);toast.t=setTimeout(()=>t.classList.remove('show'),2200);}
async function api(path,opt){const r=await fetch(path,{headers:{'content-type':'application/json'},credentials:'same-origin',...opt});if(r.status===401){location.href='/login';throw new Error('登录过期');}const d=await r.json().catch(()=>({}));if(!r.ok)throw new Error(d.error||('HTTP '+r.status));return d;}

async function load(){
  info=await api('/api/info');
  $('#hostname').textContent=info.hostname||'gateway';
  $('#ips').textContent=(info.ips||[]).join(' · ')||'等待 tailnet IP';
  $('#tailnet').textContent=info.tailnet||'';
  if(info.tailnet==='local-debug'){
    document.querySelector('.eyebrow').textContent='LOCAL DEBUG · NOT IN TAILNET';
    document.querySelector('h1').textContent='本地调试预览。';
  }
  $('#rootSel').innerHTML=(info.roots||[]).map((r,i)=>{const [idx,...rest]=r.split(': ');return `<option value="${esc(idx)}">${esc(rest.join(': '))}</option>`}).join('');
  curRoot=$('#rootSel').value||'0';
  renderWol();renderConnect();listFiles('');loadAudit();
}
function renderWol(){
  $('#wolList').innerHTML=(info.wol||[]).length?info.wol.map(w=>`<div class="item"><div><b>${esc(w.name)}</b><small class="mono">${esc(w.mac)} · ${esc(w.broadcast)}</small></div><button class="btn" data-wol="${esc(w.name)}">唤醒</button></div>`).join(''):'<p class="hint">没有配置 wol 列表。</p>';
  document.querySelectorAll('[data-wol]').forEach(b=>b.onclick=async()=>{
    if(!confirm(`向 ${b.dataset.wol} 发送 Wake-on-LAN 魔术包？`))return;
    b.disabled=true;try{await api('/api/wol',{method:'POST',body:JSON.stringify({name:b.dataset.wol})});toast('魔术包已发送');loadAudit();}catch(e){toast(e.message)}finally{b.disabled=false}
  });
}
function renderConnect(){
  $('#connectList').innerHTML=(info.connect||[]).length?info.connect.map(c=>`<div class="item"><div><b>${esc(c.name)}</b><small class="mono">${esc(c.protocol.toUpperCase())} · ${esc(c.host)}:${c.port}</small></div><button class="btn" data-conn="${esc(c.name)}">打开</button></div>`).join(''):'<p class="hint">没有配置 connect 列表。</p>';
  document.querySelectorAll('[data-conn]').forEach(b=>b.onclick=async()=>{
    const c=info.connect.find(x=>x.name===b.dataset.conn);
    try{
      if(c.protocol==='rdp'){location.href='/api/connect/'+encodeURIComponent(c.name);loadAudit();return;}
      const r=await api('/api/connect/'+encodeURIComponent(c.name));
      if(r.uri) {await navigator.clipboard.writeText(r.uri).catch(()=>{});toast('VNC 地址已复制：'+r.uri);}
      else if(r.command){await navigator.clipboard.writeText(r.command).catch(()=>{});toast('SSH 命令已复制：'+r.command);}
      loadAudit();
    }catch(e){toast(e.message)}
  });
}
async function listFiles(path){
  const box=$('#fileList');box.innerHTML='<div class="frow"><span class="meta">加载中…</span></div>';
  try{
    const d=await api('/api/files?root='+encodeURIComponent(curRoot)+'&path='+encodeURIComponent(path));
    curPath=path;$('#pathLabel').textContent='/'+path;
    const rows=d.entries.map(e=>{
      const p=path?path+'/'+e.name:e.name;
      return e.dir?`<div class="frow"><a href="#" data-dir="${esc(p)}">▸ ${esc(e.name)}</a><span class="meta">目录</span></div>`:
      `<div class="frow"><a href="/api/files?root=${encodeURIComponent(curRoot)}&path=${encodeURIComponent(p)}">${esc(e.name)}</a><span class="meta">${fmtSize(e.size)} · ${esc(e.mtime)}</span></div>`;
    }).join('');
    box.innerHTML=rows||'<div class="frow"><span class="meta">空目录</span></div>';
    document.querySelectorAll('[data-dir]').forEach(a=>a.onclick=ev=>{ev.preventDefault();listFiles(a.dataset.dir)});
  }catch(e){box.innerHTML=`<div class="frow"><span class="bad" style="color:var(--red)">${esc(e.message)}</span></div>`;}
}
function fmtSize(n){if(n<1024)return n+' B';if(n<1048576)return (n/1024).toFixed(1)+' KB';return (n/1048576).toFixed(1)+' MB';}
async function loadAudit(){
  try{const d=await api('/api/audit');$('#auditList').innerHTML=d.entries.length?d.entries.slice().reverse().map(e=>`<div class="arow"><time>${esc(e.at.replace('T',' ').slice(0,19))}</time><b>${esc(e.action)}</b><span>${esc(e.detail)}</span><span class="rem">${esc(e.remote||'')}</span><span class="${e.ok?'ok':'bad'}">${e.ok?'OK':'拒绝'}</span></div>`).join(''):'<p class="hint">还没有记录。</p>';}catch(e){}
}
$('#rootSel').onchange=e=>{curRoot=e.target.value;listFiles('')};
$('#upBtn').onclick=()=>{if(!curPath)return;const parts=curPath.split('/');parts.pop();listFiles(parts.join('/'))};
$('#refreshAudit').onclick=loadAudit;
load().catch(e=>{if(location.pathname!=='/login')toast(e.message)});
