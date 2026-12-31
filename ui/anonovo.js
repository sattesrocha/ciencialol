// 🎆 Tema de Ano Novo (esboço): céu de réveillon com fogos de artifício sobre a orla, contagem
// regressiva pra meia-noite no início, "2027" dourado e efeitos de fogos, confete e champanhe.
// Liga/desliga no botão "🎆 Ano Novo" do menu (desliga o Natal e o Halloween: um tema de cada vez).
"use strict";
(function(){
  // esboço 1: noite de fogos (azul-meia-noite, dourado e prata)
  const MAP = [
    ["#070d1a","#020208"],["#0b1424","#05060f"],["#0f1b2e","#0b0c1c"],["#13223a","#111326"],
    ["#1f3352","#22253f"],["#2b4569","#33375a"],["#c8aa6e","#f3c969"],["#f0e6d2","#fff4dc"],
    ["#785a28","#8a6418"],["#0ac8b9","#8fd3ff"],["#0397ab","#4f8fd6"],["#dfe7f2","#eef0fa"],
    ["#8a9bb4","#9da0bf"],["#5b6d88","#6b6e8f"],["#c9d4e4","#d9dbee"],["#b9c6da","#c6c8e2"],
    ["#0c1729","#07081a"],["#7ff3e8","#c9ebff"],["#1d2f4b","#1c1f38"],
    ["rgba(200,170,110,","rgba(243,201,105,"],["rgba(10,200,185,","rgba(143,211,255,"],
    ["rgba(7,13,26,","rgba(2,2,8,"],["rgba(3,6,12,","rgba(1,1,5,"],["rgba(20,40,70,","rgba(28,30,58,"],
    ["rgba(19,34,58,","rgba(17,19,38,"],["rgba(15,27,46,","rgba(11,12,28,"],["rgba(12,23,41,","rgba(7,8,26,"],
  ];
  // esboço 2: réveillon de branco (claro: branco, champanhe e dourado, como a roupa da virada)
  const MAP2 = [ // claro neutro: cinza bem claro e branco, com dourado nos destaques
    ["#070d1a","#eeedea"],["#0b1424","#f5f4f1"],["#0f1b2e","#ffffff"],["#13223a","#f3f2ee"],
    ["#1f3352","#dddad3"],["#2b4569","#c9c4b8"],["#c8aa6e","#a87b17"],["#f0e6d2","#26241f"],
    ["#785a28","#e3d7bb"],["#0ac8b9","#b8860b"],["#0397ab","#8a6418"],["#dfe7f2","#2b2925"],
    ["#8a9bb4","#6f6a60"],["#5b6d88","#7d786d"],["#c9d4e4","#3a3731"],["#b9c6da","#4a463e"],
    ["#0c1729","#fafaf8"],["#7ff3e8","#c9952b"],["#1d2f4b","#e7e4dd"],["#0a0f1c","#ecebe7"],["#0a1322","#f5f4f1"],
    ["#9fb0c8","#625d53"],["#2fd38a","#2e8f52"],["#e84057","#b83a35"],
    ["rgba(200,170,110,","rgba(168,123,23,"],["rgba(10,200,185,","rgba(184,134,11,"],
    ["rgba(7,13,26,","rgba(226,224,218,"],["rgba(3,6,12,","rgba(214,211,204,"],["rgba(20,40,70,","rgba(222,219,212,"],
    ["rgba(19,34,58,","rgba(255,255,255,"],["rgba(15,27,46,","rgba(250,249,246,"],["rgba(12,23,41,","rgba(243,242,238,"],
    ["rgba(255,255,255,.08)","rgba(40,36,28,.07)"],["rgba(255,255,255,.05)","rgba(40,36,28,.05)"],["rgba(255,255,255,.06)","rgba(40,36,28,.06)"],["rgba(255,255,255,.04)","rgba(40,36,28,.04)"],
  ];
  const AN = { on:false, orig:new Map(), els:[] };
  { let v; try{ v=localStorage.getItem("anvar"); }catch(e){} AN.v2 = v==="2"; }
  const swap = css => { let s=css; for(const [a,b] of (AN.v2?MAP2:MAP)) s=s.split(a).join(b).split(a.toUpperCase()).join(b); return s; };
  const rnd = (a,b) => a + Math.random()*(b-a);
  function styles(){ return [...document.querySelectorAll("style")].filter(s=>!s.dataset.hw); }
  function add(el, parent){ (parent||document.body).appendChild(el); AN.els.push(el); return el; }
  function mk(html){ const d=document.createElement("div"); d.innerHTML=html.trim(); return d.firstChild; }
  const ANO = () => { const d=new Date(); return d.getMonth()===11 ? d.getFullYear()+1 : d.getFullYear(); };

  // ---------- fogos de artifício (canvas; pausa com a janela minimizada) ----------
  const CORES1 = ["#ffd36b","#fff4dc","#ff5fae","#8fd3ff","#b98cff","#ffffff","#ffb347"];
  const CORES2 = ["#d4a537","#b8860b","#e86f9a","#5aa7e0","#9b6ed6","#e8b44a","#c6403f"];
  const FW = { cv:null, c:null, w:0, h:0, rk:[], pt:[], raf:0, last:0, next:0, boost:0 };
  function fwStart(){
    const cv=add(mk(`<canvas id="anfw" aria-hidden="true"></canvas>`)); FW.cv=cv; FW.c=cv.getContext("2d");
    const fit=()=>{ const d=Math.min(2, devicePixelRatio||1); FW.w=innerWidth; FW.h=innerHeight; cv.width=FW.w*d; cv.height=FW.h*d; FW.c.setTransform(d,0,0,d,0,0); };
    fit(); FW.fit=fit; addEventListener("resize", fit);
    FW.rk=[]; FW.pt=[]; FW.last=performance.now(); FW.next=600; FW.raf=requestAnimationFrame(fwTick);
    for(let i=0;i<4;i++) setTimeout(()=>rocket(), 150+i*380);
  }
  function rocket(x, y){
    const side=document.querySelector(".side"), L=side?side.getBoundingClientRect().width:0;
    x = x ?? rnd(L+60, FW.w-60); const ty = y ?? rnd(FW.h*.10, FW.h*.42);
    const cores = AN.v2 ? CORES2 : CORES1;
    FW.rk.push({ x, y:FW.h+10, vx:rnd(-30,30), vy:-Math.sqrt(2*420*(FW.h+10-ty)), ty, cor:cores[Math.floor(Math.random()*cores.length)], cor2:cores[Math.floor(Math.random()*cores.length)], tr:[] });
  }
  function explode(r){
    const n = 90 + Math.floor(Math.random()*60), tipo = Math.random();
    for(let i=0;i<n;i++){
      const a = (i/n)*Math.PI*2 + rnd(-.05,.05);
      const sp = tipo<.35 ? rnd(170,200) : rnd(50,220); // anel ou peônia
      FW.pt.push({ x:r.x, y:r.y, vx:Math.cos(a)*sp, vy:Math.sin(a)*sp, life:0, max:rnd(1.1,1.9), cor: i%3===0 ? r.cor2 : r.cor, sz:rnd(1.6,2.8), glit: Math.random()<.25 });
    }
    flash = { x:r.x, y:r.y, t:0, cor:r.cor };
    const sky=document.querySelector("#anbg .an-sky"); if(sky){ sky.style.setProperty("--fc", r.cor); sky.classList.remove("go"); void sky.offsetWidth; sky.classList.add("go"); }
  }
  let flash=null;
  function fwTick(t){
    if(!AN.on) return;
    FW.raf=requestAnimationFrame(fwTick);
    const dt=Math.min(.05,(t-FW.last)/1000); FW.last=t;
    if(AN.minimized || document.hidden) return;
    const c=FW.c; c.clearRect(0,0,FW.w,FW.h);
    FW.next -= dt*1000*(1+FW.boost);
    if(FW.next<=0){ rocket(); if(Math.random()<.35) setTimeout(()=>rocket(), 180); FW.next=rnd(900,2000); }
    if(FW.boost>0) FW.boost=Math.max(0, FW.boost-dt*.5);
    c.globalCompositeOperation = AN.v2 ? "source-over" : "lighter";
    for(let i=FW.rk.length-1;i>=0;i--){ const r=FW.rk[i];
      r.vy+=420*dt; r.x+=r.vx*dt; r.y+=r.vy*dt; r.tr.push([r.x,r.y]); if(r.tr.length>10) r.tr.shift();
      c.strokeStyle=r.cor; c.lineWidth=2; c.globalAlpha=.8; c.beginPath(); r.tr.forEach(([x,y],k)=>k?c.lineTo(x,y):c.moveTo(x,y)); c.stroke();
      if(r.vy>=-30 || r.y<=r.ty){ explode(r); FW.rk.splice(i,1); }
    }
    for(let i=FW.pt.length-1;i>=0;i--){ const p=FW.pt[i];
      p.life+=dt; if(p.life>p.max){ FW.pt.splice(i,1); continue; }
      const ox=p.x, oy=p.y;
      p.vx*=Math.pow(.3,dt); p.vy=p.vy*Math.pow(.3,dt)+60*dt; p.x+=p.vx*dt; p.y+=p.vy*dt;
      const k=1-p.life/p.max; c.globalAlpha = p.glit ? k*(Math.random()<.5?1:.25) : k;
      // rastro curto (cara de fogos) + ponto brilhante na ponta
      c.strokeStyle=p.cor; c.lineWidth=p.sz*(.5+k*.7); c.lineCap="round";
      c.beginPath(); c.moveTo(ox-(p.x-ox)*3, oy-(p.y-oy)*3); c.lineTo(p.x,p.y); c.stroke();
      c.fillStyle=p.cor; c.beginPath(); c.arc(p.x,p.y,p.sz*(.5+k*.6),0,6.283); c.fill();
    }
    if(flash){ flash.t+=dt; const k=1-flash.t/.5; if(k<=0) flash=null; else { c.globalAlpha=k*.3; const R=220, g=c.createRadialGradient(flash.x,flash.y,0,flash.x,flash.y,R); g.addColorStop(0,flash.cor); g.addColorStop(1,"transparent"); c.fillStyle=g; c.fillRect(flash.x-R,flash.y-R,2*R,2*R); } }
    c.globalAlpha=1; c.globalCompositeOperation="source-over";
  }
  function fwStop(){ cancelAnimationFrame(FW.raf); if(FW.fit) removeEventListener("resize", FW.fit); FW.cv=null; }
  AN.fogos = (n=4, x, y) => { for(let i=0;i<n;i++) setTimeout(()=>rocket(x!=null?x+rnd(-80,80):undefined, y), i*160); FW.boost=2; };

  // ---------- orla da cidade (prédios com janelas acesas, mar refletindo os fogos) ----------
  function orla(){
    let b="", x=0; const cores = AN.v2 ? ["#dedbd4","#d4d0c7","#cbc6bb"] : ["#07081a","#0a0b22","#05061a"];
    while(x<1600){ const w=rnd(34,90), h=rnd(60,220), cor=cores[Math.floor(Math.random()*3)];
      b+=`<rect x="${x.toFixed(0)}" y="${(300-h).toFixed(0)}" width="${w.toFixed(0)}" height="${h.toFixed(0)}" fill="${cor}"/>`;
      for(let wy=300-h+10; wy<290; wy+=14) for(let wx=x+6; wx<x+w-8; wx+=11) if(Math.random()<.32) b+=`<rect class="an-win" x="${wx.toFixed(0)}" y="${wy.toFixed(0)}" width="5" height="7" style="animation-delay:${rnd(0,9).toFixed(1)}s"/>`;
      x+=w+rnd(2,10); }
    return `<svg class="an-city" viewBox="0 0 1600 300" preserveAspectRatio="xMidYMax slice" aria-hidden="true">${b}</svg><div class="an-sea"></div>`;
  }

  // ---------- contagem pra meia-noite ----------
  let cdT=0;
  function contagem(){
    const el=document.getElementById("anCount"); if(!el){ return; }
    const ano=ANO(), alvo=new Date(ano,0,1,0,0,0), ms=alvo-Date.now();
    if(ms>0 && ms<86400000*2){
      const h=Math.floor(ms/3600000), m=Math.floor(ms/60000)%60, s=Math.floor(ms/1000)%60;
      el.innerHTML = `<span class="an-lbl">Faltam</span> <b>${h}h ${String(m).padStart(2,"0")}min ${String(s).padStart(2,"0")}s</b> <span class="an-lbl">pra ${ano}</span>`;
      if(ms<10500 && !AN.virou){ AN.fogos(2); }
    } else {
      el.innerHTML = `<b>Feliz ${new Date().getFullYear()}!</b> <span class="an-lbl">🥂 Boas partidas e muitas ciências</span>`;
      if(!AN.virou){ AN.virou=true; AN.fogos(10); }
    }
  }

  function decorate(){
    let stars=""; for(let i=0;i<90;i++) stars+=`<i style="left:${rnd(0,100).toFixed(1)}%;top:${rnd(0,60).toFixed(1)}%;animation-delay:${rnd(0,4).toFixed(2)}s;transform:scale(${rnd(.4,1.3).toFixed(2)})"></i>`;
    add(mk(`<div id="anbg" class="${AN.v2?"v2":""}" aria-hidden="true"><div class="an-sky"></div><div class="an-glow"></div><div class="an-stars">${AN.v2?"":stars}</div>${orla()}</div>`));
    fwStart();
    // serpentinas no alto
    const side=document.querySelector(".side"), left = side ? side.getBoundingClientRect().width : 0;
    let serp=""; const sc=AN.v2?["#d4a537","#e86f9a","#5aa7e0","#c6403f"]:["#ffd36b","#ff5fae","#8fd3ff","#b98cff"];
    for(let i=0;i<14;i++) serp+=`<svg viewBox="0 0 40 120" style="left:${(i*7.4+rnd(-1,1)).toFixed(1)}%;animation-delay:${rnd(0,3).toFixed(1)}s"><path d="M20 0C5 18 35 30 20 48S5 78 20 96 35 112 22 120" fill="none" stroke="${sc[i%4]}" stroke-width="4" stroke-linecap="round"/></svg>`;
    const sp=add(mk(`<div id="anserp" aria-hidden="true">${serp}</div>`)); sp.style.left=left+"px";
    // início: 2027 dourado com brilho e a contagem
    const hl=document.querySelector(".hero-title");
    if(hl) hl.insertAdjacentElement("afterend", add(mk(`<div class="an-hero"><div class="an-year">${[...String(ANO())].map((d,i)=>`<span style="animation-delay:${(i*.18).toFixed(2)}s">${d}</span>`).join("")}</div><div class="an-count" id="anCount"></div></div>`), hl.parentNode));
    const ap=document.querySelector(".alpha-pill"); if(ap) ap.insertAdjacentElement("afterend", add(mk(`<span class="an-pill">🎆 Edição de Ano Novo</span>`), ap.parentNode));
    const cdt=document.querySelector(".cd-tag"); if(cdt){ AN.orig.set("cdtag", cdt.textContent); cdt.textContent="CONTAGEM REGRESSIVA"; }
    // taça de champanhe pendurada no menu
    if(side) add(mk(`<div class="an-hang" title="Saúde! 🥂"><i class="an-thread"></i><span>🥂</span></div>`), side);
    contagem(); cdT=setInterval(contagem, 1000);
    segCard();
  }
  function undecorate(){
    fwStop(); clearInterval(cdT); AN.els.forEach(e=>e.remove()); AN.els=[];
    const cdt=document.querySelector(".cd-tag"); if(cdt && AN.orig.has("cdtag")) cdt.textContent=AN.orig.get("cdtag");
  }

  AN.set = function(on){
    on=!!on; if(on===AN.on) return;
    if(on){ try{ if(window.XM && XM.on) XM.set(false); }catch(e){} try{ if(window.HW && HW.on) HW.set(false); }catch(e){} }
    AN.on=on;
    styles().forEach(s=>{ if(!AN.orig.has(s)) AN.orig.set(s, s.textContent); s.textContent = on ? swap(AN.orig.get(s)) : AN.orig.get(s); });
    document.documentElement.classList.toggle("an", on);
    document.documentElement.classList.toggle("an2", on && AN.v2);
    on ? decorate() : undecorate();
    const t=document.getElementById("anToggle"); if(t) t.classList.toggle("on", on);
    AN.music.sync(); renderEstilo();
  };
  AN.esboco = n => { const was=AN.on; if(was) AN.set(false); AN.orig=new Map(); AN.v2 = n===2; try{ localStorage.setItem("anvar", String(n)); }catch(e){} try{ S.opts.anEstilo = n===2 ? "claro" : "noite"; save(); }catch(e){} if(was) AN.set(true); renderEstilo(); };
  // escolha do estilo (embaixo no menu; só aparece com o Ano Novo ligado)
  function renderEstilo(){
    const b=document.getElementById("anEstilo"); if(!b) return;
    b.style.display = AN.on ? "" : "none";
    b.innerHTML = `<span>Estilo</span><button data-e="1" class="${AN.v2?"":"on"}">🎆 Noite</button><button data-e="2" class="${AN.v2?"on":""}">🥂 Claro</button>`;
  }
  function estiloBtn(){
    const cr=document.querySelector(".credits"); if(!cr || document.getElementById("anEstilo")) return;
    const b=mk(`<div class="xmestilo" id="anEstilo" title="Escolha o visual do tema de Ano Novo"></div>`);
    cr.insertAdjacentElement("afterend", b);
    b.onclick=e=>{ const x=e.target.closest("[data-e]"); if(!x) return; const n=+x.dataset.e; if((n===2)!==AN.v2) AN.esboco(n); };
    renderEstilo();
  }

  // ---------- efeitos ----------
  function burst(x, y, items, opts={}){
    for(let i=0;i<items.length;i++){
      const e=document.createElement("div"); e.className="an-pop "+(opts.cls||""); e.textContent=items[i];
      const ang = opts.up ? (-Math.PI/2 + (Math.random()-.5)*1.7) : opts.down ? (Math.PI/2 + (Math.random()-.5)*1.2) : Math.random()*Math.PI*2, dist=(opts.dist||140)*(.6+Math.random()*.6);
      e.style.left=x+"px"; e.style.top=y+"px";
      e.style.setProperty("--dx", (Math.cos(ang)*dist).toFixed(0)+"px"); e.style.setProperty("--dy", (Math.sin(ang)*dist - (opts.lift||0)).toFixed(0)+"px");
      e.style.setProperty("--rot", ((Math.random()-.5)*160).toFixed(0)+"deg"); e.style.animationDelay=(Math.random()*.12).toFixed(2)+"s";
      document.body.appendChild(e); setTimeout(()=>e.remove(), 1900);
    }
  }
  function confete(x, y, n=40){
    const cores = AN.v2 ? CORES2 : CORES1;
    for(let i=0;i<n;i++){ const e=document.createElement("i"); e.className="an-conf";
      e.style.left=x+"px"; e.style.top=y+"px"; e.style.background=cores[i%cores.length];
      const a=-Math.PI/2+(Math.random()-.5)*2.2, d=rnd(120,300);
      e.style.setProperty("--dx",(Math.cos(a)*d).toFixed(0)+"px"); e.style.setProperty("--dy",(Math.sin(a)*d).toFixed(0)+"px"); e.style.setProperty("--rot",(rnd(-720,720)).toFixed(0)+"deg");
      document.body.appendChild(e); setTimeout(()=>e.remove(), 2200); }
  }
  document.addEventListener("click", e=>{
    if(!AN.on) return;
    const d=e.target.closest("#drawBtn"); if(d && !d.disabled){ const r=d.getBoundingClientRect(); confete(r.left+r.width/2, r.top+r.height/2, 46); AN.fogos(5); return; }
    const r=e.target.closest("[data-res]"); if(r && !r.classList.contains("on") && !r.closest(".locked")){
      const b=r.getBoundingClientRect();
      if(r.dataset.res==="w"){ burst(b.left+b.width/2, b.top+b.height/2, ["🥂","🍾","✨","🎆","⭐","🥂"], {up:true, dist:160}); confete(b.left+b.width/2, b.top, 30); }
      else burst(b.left+b.width/2, b.top+b.height/2, ["🍇","🍇","🌊","🍇"], {down:true, dist:90});
    }
    if(e.target.closest(".an-count")){ const falta=new Date(ANO(),0,1)-Date.now(); if(falta>0 && falta<86400000*2) AN.efeito("an_naoeanonovo"); else AN.fogos(6); AN.achou("ainda"); }
    const h=e.target.closest(".an-hang"); if(h){ h.classList.remove("spin"); void h.offsetWidth; h.classList.add("spin"); const b=h.getBoundingClientRect(); burst(b.left+b.width/2, b.bottom-20, ["✨","🫧","✨","🫧"], {dist:70}); }
  }, true);

  // ---------- sons (snd/an_*.mp3) ----------
  const mv = () => { try{ return S.opts.xmMusic ?? 40; }catch(e){ return 40; } };
  const soundOn = () => { try{ return S.opts.sound!==false; }catch(e){ return true; } };
  const master = () => { try{ return Math.pow((S.opts.vol??70)/100, 1.8); }catch(e){ return .5; } };
  const nativo = () => typeof NSND!=="undefined" && NSND.ok && typeof nativeSound==="function";
  const toca = (nome, vol, fim) => { let a; if(nativo()) a=nativeSound(nome, vol, false); else { a=new Audio("snd/"+nome+".mp3"); a.volume=vol; a.onended=fim; a.play().catch(()=>{}); } return a; };
  const FAIXAS = [{n:"an_musica1", d:263.2},{n:"an_musica2", d:227.2}];
  AN.faixas = FAIXAS.length;
  // a música só existe na versão do grupo (os arquivos ficam fora da versão pública)
  AN.has = { musica:false, efeito:false };
  [["musica","an_musica1"],["efeito","an_naoeanonovo"]].forEach(([k,f])=>{ try{ fetch("snd/"+f+".mp3", {method:"HEAD"}).then(r=>{ AN.has[k]=r.ok; AN.music.sync(); }).catch(()=>{}); }catch(e){} });
  const renderMus = () => { try{ if(window.XM && XM.renderMus) XM.renderMus(); }catch(e){} };
  const ducks = new Set();
  AN.music = { a:null, i:0, t:0,
    vol(){ return (AN.minimized || ducks.size) ? 0 : Math.min(1, master()*mv()/100); },
    want(){ return AN.on && AN.has.musica && soundOn() && mv()>0 && (typeof NSND==="undefined" || NSND.done || !window.sndReady); },
    start(){ const f=FAIXAS[this.i]; clearTimeout(this.t); const a=toca(f.n, 0, ()=>{ if(this.a===a) this.go(1); }); this.a=a;
      if(nativo()) this.t=setTimeout(()=>this.go(1), f.d*1000+300); this.ramp(this.vol(), 1500); },
    stop(){ clearTimeout(this.t); const a=this.a; this.a=null; if(a) this.ramp(0, 500, ()=>{ try{ a.pause(); }catch(e){} }, a); },
    go(d){ this.i=(this.i+d+FAIXAS.length)%FAIXAS.length; this.stop(); if(this.want()) this.start(); renderMus(); },
    ramp(to, ms, done, a=this.a){ if(!a) return; clearInterval(a._ft); const from=+a.volume||0, t0=Date.now();
      a._ft=setInterval(()=>{ const k=Math.min(1,(Date.now()-t0)/ms); try{ a.volume=from+(to-from)*k; }catch(e){} if(k>=1){ clearInterval(a._ft); done&&done(); } }, 60); },
    sync(){ if(this.want()){ if(!this.a) this.start(); else this.ramp(this.vol(), 600); } else if(this.a) this.stop(); renderMus(); },
  };
  AN.duck = (on, why) => { on ? ducks.add(why) : ducks.delete(why); AN.music.sync(); };
  AN.efeito = nome => { if(!soundOn() || AN._ef || !AN.has.efeito) return; AN._ef=true; AN.duck(true,"ef"); toca(nome, Math.min(1, master()*1.1)); setTimeout(()=>{ AN._ef=false; AN.duck(false,"ef"); }, 10200); };
  const baseWin = window.__winState;
  window.__winState = st => { AN.minimized = st==="min"; AN.music.sync(); if(baseWin) baseWin(st); };

  // ---------- pop-up de Feliz Ano Novo (ao abrir o app, com opção de não mostrar mais) ----------
  // mensagens especiais vêm da configuração privada (window.__ANMSG); sem ela, só a mensagem geral
  AN.popup = (manual=false) => {
    if(!AN.on || document.getElementById("anPop")) return;
    const esc_ = t => String(t||"").replace(/[&<>"]/g, c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;"}[c]));
    const msgs = Array.isArray(window.__ANMSG) ? window.__ANMSG : [];
    const ano = new Date().getMonth()===0 && new Date().getDate()<15 ? new Date().getFullYear() : ANO();
    // uma mensagem só, pros dois juntos (texto e assinatura vêm da configuração privada)
    const m = msgs[0] || { texto:"Feliz ano novo! Que o ano que chega seja leve e cheio de coisas boas." };
    const el=mk(`<div class="an-pop-bg" id="anPop" role="dialog" aria-label="Feliz Ano Novo"><div class="an-pop-card">
      <div class="an-pop-title">FELIZ ${ano}</div>
      ${m.nome?`<div class="an-pop-para">${esc_(m.nome)}</div>`:""}
      <p class="an-pop-txt">${esc_(m.texto)}</p>
      ${m.assinatura?`<div class="an-pop-sign">${esc_(m.assinatura)}</div>`:""}
      <div class="an-pop-foot">${manual?"":`<label><input type="checkbox" id="anPopNo"> Não mostrar mais</label>`}<button class="btn gold" id="anPopOk">Fechar</button></div></div></div>`);
    document.body.appendChild(el);
    const fechar=()=>{ const no=el.querySelector("#anPopNo"); if(no && no.checked){ try{ localStorage.setItem("anPopOff","1"); S.opts.anPopOff=true; save(); }catch(e){} }
      el.classList.add("out"); setTimeout(()=>el.remove(), 350); document.removeEventListener("keydown", k); };
    const k=e=>{ if(e.key==="Escape") fechar(); };
    el.querySelector("#anPopOk").onclick=fechar; el.onclick=e=>{ if(e.target===el) fechar(); }; document.addEventListener("keydown", k);
    requestAnimationFrame(()=>el.classList.add("on")); setTimeout(()=>AN.fogos(6), 300);
  };
  function popupAoAbrir(tent=0){
    setTimeout(()=>{
      if(!AN.on) return; try{ if(localStorage.getItem("anPopOff")==="1" || S.opts.anPopOff) return; }catch(e){}
      const ocupado = document.querySelector(".pfx, .cd.on, #overlay.on, .uic") || document.hidden;
      if(ocupado){ if(tent<20) popupAoAbrir(tent+1); return; }
      AN.popup();
    }, tent?3000:1800);
  }

  function toggleBtn(){
    if(document.getElementById("anToggle")) return;
    const ref=document.getElementById("xmToggle") || document.getElementById("hwToggle") || document.querySelector(".volbar"); if(!ref) return;
    const b=mk(`<button class="antoggle" id="anToggle" title="Liga ou desliga o tema de Ano Novo"><span>🎆</span>Ano Novo<i class="sw"></i></button>`);
    ref.parentNode.insertBefore(b, ref);
    b.classList.toggle("on", AN.on);
    b.onclick=()=>{ AN.set(!AN.on); AN.save(); };
  }
  AN.save = () => {
    try{ localStorage.setItem("anpref", AN.on?"1":"0"); if(AN.on){ localStorage.setItem("xmpref","0"); localStorage.setItem("hwpref","0"); } }catch(e){}
    try{ S.opts.anonovo=AN.on; if(AN.on){ S.opts.natal=false; S.opts.halloween=false; } save(); }catch(e){}
  };
  // estilo salvo (vale mais que o do navegador)
  try{ const e=window.__ANVAR; if(e==="claro"||e==="noite") AN.v2 = e==="claro"; }catch(e){}
  // aplica já na abertura, antes de mostrar a janela (o resto entra quando a tela terminar de carregar)
  window.addEventListener("load", ()=>{ setTimeout(()=>{ toggleBtn(); estiloBtn();
    try{ const e=S.opts.anEstilo; if((e==="claro"||e==="noite") && (e==="claro")!==AN.v2) AN.esboco(e==="claro"?2:1); }catch(e){}
    if(AN.on){ popupAoAbrir(); AN.music.sync(); renderSeg(); setTimeout(renderSeg, 2500); } }, 300); });
  document.addEventListener("visibilitychange", ()=>{ AN.minimized=document.hidden; AN.music.sync(); });
  // ---------- surpresas escondidas ----------
  const aviso = t => { try{ if(typeof toast==="function") return toast(t); }catch(e){} const el=mk(`<div class="an-toast">${t}</div>`); document.body.appendChild(el); setTimeout(()=>el.remove(), 3600); };
  const chuva = (itens, n=24) => { for(let i=0;i<n;i++){ const e=document.createElement("div"); e.className="an-rain"; e.textContent=itens[i%itens.length];
    e.style.left=rnd(5,95)+"vw"; e.style.animationDuration=rnd(2.2,3.8).toFixed(2)+"s"; e.style.animationDelay=rnd(0,1.2).toFixed(2)+"s"; e.style.fontSize=rnd(20,34).toFixed(0)+"px";
    document.body.appendChild(e); setTimeout(()=>e.remove(), 5200); } };
  // ---- os segredos (com pistas no início, num cartão "Segredos da virada") ----
  const SEG = [
    ["ano",     "🔢", "Escreva no teclado o ano que está chegando."],
    ["uvas",    "🍇", "Tá com fome? Passe o mouse no frasco do menu e dê 12 mordidas."],
    ["brinde",  "🥂", "Faça 7 brindes com a taça que balança no menu."],
    ["ainda",   "⏳", "Tá com pressa? Clique na contagem antes da hora e escute."],
    ["copa",    "🏖️", "Ache o caminho pra Copacabana: monte o mapa e siga as coordenadas."],
  ];
  const lerAchados = () => { let a=[]; try{ if(Array.isArray(S.opts.anEggs)) a=S.opts.anEggs; else a=JSON.parse(localStorage.getItem("anEggs")||"[]"); }catch(e){ try{ a=JSON.parse(localStorage.getItem("anEggs")||"[]"); }catch(_){} } const ok=new Set(SEG.map(x=>x[0])); return new Set(a.filter(x=>ok.has(x))); };
  AN.achou = id => {
    const a=lerAchados(); if(a.has(id)){ renderSeg(); return; } a.add(id);
    try{ localStorage.setItem("anEggs", JSON.stringify([...a])); }catch(e){} try{ S.opts.anEggs=[...a]; save(); }catch(e){}
    renderSeg(id);
    if(a.size===SEG.length){ setTimeout(()=>{ aviso("🏆 Mestre da virada: você achou todos os segredos!"); let n=0; const t=setInterval(()=>{ AN.fogos(4); if(++n>=12) clearInterval(t); }, 700); chuva(["🏆","🥂","✨","🎆"], 30); }, 1200); }
    else aviso(`✨ Segredo encontrado! (${a.size}/${SEG.length})`);
  };
  function renderSeg(novo){
    const box=document.getElementById("anSeg"); if(!box) return;
    const a=lerAchados();
    box.querySelector(".an-seg-n").textContent=`${a.size}/${SEG.length}`;
    box.classList.toggle("todos", a.size===SEG.length); box.classList.toggle("novo0", a.size===0);
    const z=box.querySelector(".an-seg-zera"); if(z) z.style.display = a.size ? "" : "none";
    box.querySelector(".an-seg-list").innerHTML = SEG.map(([id,ic,dica])=>`<li class="${a.has(id)?"ok":""}${novo===id?" novo":""}"><span class="ic">${a.has(id)?"✅":ic}</span><span>${dica}${id==="copa"&&!a.has(id)?`<button class="an-mapa-btn" id="anMapaBtn">🗺️ Montar o mapa</button><span class="an-lock" id="anLock">${KON.map(()=>"<i></i>").join("")}</span>`:""}</span></li>`).join("");
    const mb=box.querySelector("#anMapaBtn"); if(mb) mb.onclick=()=>mapa();
    lockShow();
  }
  function segCard(){
    const v=document.getElementById("v-inicio"); if(!v || document.getElementById("anSeg")) return;
    let aberto=false; try{ aberto = localStorage.getItem("anSegFechado")==="0"; }catch(e){} // começa fechado (só o título piscando)
    const el=add(mk(`<div class="an-seg${aberto?" open":""}" id="anSeg"><button class="an-seg-h" title="Pistas dos segredos do Ano Novo">🎆 Segredos da virada <b class="an-seg-n"></b><i>▾</i></button><ol class="an-seg-list"></ol><button class="an-seg-zera">🔁 Zerar os segredos</button></div>`), v);
    el.querySelector(".an-seg-zera").onclick=()=>{ try{ localStorage.setItem("anEggs","[]"); S.opts.anEggs=[]; save(); }catch(e){} renderSeg(); aviso("Segredos zerados: boa caça!"); };
    el.querySelector(".an-seg-h").onclick=()=>{ el.classList.toggle("open"); try{ localStorage.setItem("anSegFechado", el.classList.contains("open")?"0":"1"); }catch(e){} };
    renderSeg();
  }
  // 1) digitar o ano que chega: show de fogos
  let tecl="";
  // 5) Copacabana (↑↑↓↓←→←→BA): fogos por 25 s; o cadeado do cartão acende a cada tecla certa
  const KON=["ArrowUp","ArrowUp","ArrowDown","ArrowDown","ArrowLeft","ArrowRight","ArrowLeft","ArrowRight","b","a"]; let ki=0;
  function lockShow(erro){
    const l=document.getElementById("anLock"); if(!l) return;
    [...l.children].forEach((x,i)=>x.classList.toggle("on", i<ki));
    if(erro){ l.classList.remove("err"); void l.offsetWidth; l.classList.add("err"); }
  }
  document.addEventListener("keydown", e=>{
    if(!AN.on) return;
    const alvo=e.target; if(alvo && (alvo.tagName==="INPUT"||alvo.tagName==="TEXTAREA"||alvo.isContentEditable)) return;
    tecl=(tecl+e.key).slice(-4);
    if(tecl===String(ANO()) || (tecl===String(new Date().getFullYear()) && new Date().getMonth()===0)){ tecl=""; AN.fogos(12); chuva(["✨","🎆","🥂","⭐"], 20); AN.achou("ano"); }
    const k=e.key.length===1?e.key.toLowerCase():e.key, antes=ki;
    ki = k===KON[ki] ? ki+1 : (k===KON[0]?1:0);
    if(ki===KON.length){ ki=0; lockShow(); AN.achou("copa");
      const mp=document.getElementById("anMapa"); if(mp){ mp.classList.add("out"); setTimeout(()=>mp.remove(), 350); } aviso("🏖️ Modo Copacabana: fogos por 25 segundos!"); let n=0; const t=setInterval(()=>{ AN.fogos(3); if(++n>=25) clearInterval(t); }, 1000); }
    else lockShow(antes>0 && ki<=antes && KON.includes(k));
  });
  // 3) 7 brindes na taça: bolhas de champanhe sobem pela tela
  let brindes=0, brindesT=0;
  // 2) passar o mouse no frasco do menu: o cursor vira uma boquinha; 12 mordidas = chuva de uvas
  let uvas=0, uvasT=0, boca=null;
  const BOCA=`<svg viewBox="0 0 60 44" aria-hidden="true"><path class="lab-c" d="M6 18C14 6 46 6 54 18C46 12 14 12 6 18Z" fill="#e0405a"/><path class="lab-b" d="M6 26C14 40 46 40 54 26C46 32 14 32 6 26Z" fill="#c42e48"/><rect class="dentes" x="14" y="18" width="32" height="6" rx="2" fill="#fff"/></svg>`;
  document.addEventListener("mousemove", e=>{
    if(!AN.on){ if(boca){ boca.remove(); boca=null; } return; }
    const f=e.target.closest && e.target.closest(".logo .flask");
    if(f){ if(!boca){ boca=document.createElement("div"); boca.className="an-boca"; boca.innerHTML=BOCA+`<span class="an-boca-n"></span>`; document.body.appendChild(boca); }
      boca.style.left=e.clientX+"px"; boca.style.top=e.clientY+"px"; boca.querySelector(".an-boca-n").textContent = uvas ? `🍇 ${uvas}/12` : "";
    } else if(boca){ boca.remove(); boca=null; }
  });
  document.addEventListener("click", e=>{
    if(!AN.on) return;
    if(e.target.closest(".an-hang")){ clearTimeout(brindesT); brindesT=setTimeout(()=>brindes=0, 8000);
      if(++brindes===7){ brindes=0; bolhas(); AN.achou("brinde"); } }
    if(e.target.closest(".logo .flask")){ e.preventDefault(); clearTimeout(uvasT); uvasT=setTimeout(()=>{ uvas=0; }, 10000);
      if(boca){ boca.classList.remove("morde"); void boca.offsetWidth; boca.classList.add("morde"); }
      const r=e.target.closest(".logo .flask").getBoundingClientRect(); burst(e.clientX, e.clientY, ["🍇"], {dist:40});
      if(++uvas===12){ uvas=0; chuva(["🍇"], 14); AN.achou("uvas"); }
      if(boca) boca.querySelector(".an-boca-n").textContent = uvas ? `🍇 ${uvas}/12` : "🍇 12/12"; }
  }, true);
  // 5) mapa de Copacabana: quebra-cabeça deslizante 3x3; montado, mostra as coordenadas (a sequência de teclas)
  function desenhoMapa(){
    const N=360, cv=document.createElement("canvas"); cv.width=cv.height=N; const c=cv.getContext("2d");
    const g=c.createLinearGradient(0,0,N,N); g.addColorStop(0,"#3a1f6e"); g.addColorStop(.35,"#22357e"); g.addColorStop(.62,"#1d5a8a"); g.addColorStop(.63,"#0e3f5c"); g.addColorStop(1,"#0a2438"); c.fillStyle=g; c.fillRect(0,0,N,N);
    for(let i=0;i<60;i++){ c.fillStyle="rgba(255,255,255,"+rnd(.3,.9)+")"; c.fillRect(rnd(0,N),rnd(0,N*.55),1.5,1.5); }
    [[70,70,"#ffd36b"],[290,60,"#ff5fae"],[190,40,"#8fd3ff"]].forEach(([x,y,cor])=>{ c.strokeStyle=cor; c.lineWidth=2; for(let k=0;k<24;k++){ const a=k/24*6.283; c.beginPath(); c.moveTo(x+Math.cos(a)*8,y+Math.sin(a)*8); c.lineTo(x+Math.cos(a)*30,y+Math.sin(a)*30); c.stroke(); } });
    let x=0; while(x<N){ const w=rnd(18,40), h=rnd(30,90); c.fillStyle="#080a26"; c.fillRect(x,N*.63-h,w,h); c.fillStyle="#ffd98a"; for(let wy=N*.63-h+6; wy<N*.63-6; wy+=9) for(let wx=x+4; wx<x+w-4; wx+=7) if(Math.random()<.35) c.fillRect(wx,wy,3,4); x+=w+2; }
    c.fillStyle="rgba(255,211,107,.18)"; for(let y=N*.66;y<N;y+=6) c.fillRect(rnd(40,N-120),y,rnd(40,120),1.5);
    // as coordenadas (a miniatura de referência mostra o quadro com "?": a resposta só aparece montando)
    const quadro = (ctx, linhas) => { ctx.fillStyle="rgba(5,6,26,.78)"; ctx.beginPath(); ctx.roundRect(40,108,280,150,16); ctx.fill(); ctx.strokeStyle="#f3c969"; ctx.lineWidth=2; ctx.stroke();
      ctx.fillStyle="#f3c969"; ctx.textAlign="center"; ctx.font="700 15px Inter, sans-serif"; ctx.fillText("COORDENADAS PRA COPACABANA",180,132);
      ctx.font="900 34px Inter, sans-serif"; ctx.fillStyle="#fff4dc"; ctx.fillText(linhas[0],180,174); ctx.fillText(linhas[1],180,212); ctx.fillStyle="#ffd36b"; ctx.fillText(linhas[2],180,248); };
    const ref=document.createElement("canvas"); ref.width=ref.height=N; ref.getContext("2d").drawImage(cv,0,0);
    quadro(c, ["↑  ↑  ↓  ↓","←  →  ←  →","B  A"]); quadro(ref.getContext("2d"), ["?  ?  ?  ?","?  ?  ?  ?","?  ?"]);
    return { img: cv.toDataURL(), ref: ref.toDataURL() };
  }
  function mapa(){
    if(document.getElementById("anMapa")) return;
    const { img, ref } = desenhoMapa(), T=3;
    // 3 arrumações fixas, todas conferidas com solução (10, 12 e 14 movimentos no menor caminho); 8 = espaço vazio
    const FIXOS=[[0,1,2,6,3,7,5,4,8],[2,3,4,0,1,5,6,7,8],[3,5,0,6,2,7,4,1,8]];
    let qual=0; try{ qual=(+localStorage.getItem("anMapaQual")||0)%FIXOS.length; }catch(e){}
    let pos=[...FIXOS[qual]];
    const vazio=()=>pos.indexOf(T*T-1);
    const viz=i=>{ const r=Math.floor(i/T), c=i%T, v=[]; if(r>0)v.push(i-T); if(r<T-1)v.push(i+T); if(c>0)v.push(i-1); if(c<T-1)v.push(i+1); return v; };
    const el=mk(`<div class="an-pop-bg" id="anMapa" role="dialog" aria-label="Mapa de Copacabana"><div class="an-pop-card an-mapa">
      <div class="an-mapa-t">🗺️ Mapa de Copacabana</div><div class="an-mapa-s">Monte o mapa pra descobrir as coordenadas. Clique numa peça do lado do espaço vazio pra mover.<br>O mapa tem 9 pedaços, mas um fica de fora: deixe as peças 1 a 8 em ordem e o <b>espaço vazio no canto de baixo à direita</b>. O último pedaço aparece sozinho quando tudo estiver no lugar.</div>
      <div class="an-mapa-area"><div class="an-board" style="--img:url(${img})"></div>
        <div class="an-mapa-ref"><span>Como fica</span><div class="an-ref" style="--img:url(${ref})"></div><label><input type="checkbox" id="anNum"> Números nas peças</label><button class="an-mapa-mix" id="anMix">🔁 Recomeçar</button></div></div>
      <div class="an-mapa-m">Movimentos: <b>0</b></div>
      <div class="an-pop-foot"><span class="an-mapa-dica"></span><button class="btn gold" id="anMapaOk">Fechar</button></div></div></div>`);
    document.body.appendChild(el); requestAnimationFrame(()=>el.classList.add("on"));
    const board=el.querySelector(".an-board"); let mov=0, feito=false;
    const draw=()=>{ board.innerHTML=pos.map((p,i)=>p===T*T-1 && !feito ? `<i class="vz">${i===T*T-1?"":"9"}</i>` : `<button data-i="${i}" style="background-position:${(p%T)*50}% ${Math.floor(p/T)*50}%" aria-label="peça ${p+1}"><em>${p+1}</em></button>`).join(""); el.querySelector(".an-mapa-m b").textContent=mov; };
    el.querySelector("#anNum").onchange=e=>board.classList.toggle("num", e.target.checked);
    // recomeçar: passa pra próxima das 3 arrumações fixas
    el.querySelector("#anMix").onclick=()=>{ if(feito) return; qual=(qual+1)%FIXOS.length; try{ localStorage.setItem("anMapaQual", String(qual)); }catch(e){} pos=[...FIXOS[qual]]; mov=0; draw(); };
    board.onclick=e=>{ const b=e.target.closest("button[data-i]"); if(!b || feito) return; const i=+b.dataset.i, v=vazio(); if(!viz(v).includes(i)) return;
      [pos[v],pos[i]]=[pos[i],pos[v]]; mov++;
      if(pos.every((p,k)=>p===k)){ feito=true; board.classList.add("feito"); el.querySelector(".an-mapa-dica").textContent="Agora digite as coordenadas no teclado, na tela do app."; confete(innerWidth/2, innerHeight/2, 50); }
      draw(); };
    const fechar=()=>{ el.classList.add("out"); setTimeout(()=>el.remove(), 350); };
    // os quadros do mapa vazio ficam com a peça faltando, então mostra o espaço vazio no fim
    el.querySelector("#anMapaOk").onclick=fechar; el.onclick=e=>{ if(e.target===el) fechar(); };
    draw();
  }
  AN.mapa = mapa;

  function bolhas(){ for(let i=0;i<46;i++){ const b=document.createElement("i"); b.className="an-bolha";
    const sz=rnd(6,22); b.style.width=b.style.height=sz.toFixed(0)+"px"; b.style.left=rnd(2,98)+"vw";
    b.style.animationDuration=rnd(2.4,4.2).toFixed(2)+"s"; b.style.animationDelay=rnd(0,1.4).toFixed(2)+"s"; b.style.setProperty("--sw", rnd(-40,40).toFixed(0)+"px");
    document.body.appendChild(b); setTimeout(()=>b.remove(), 6000); } }
  window.AN = AN;
  // aplica já na abertura (no fim do arquivo: tudo acima já existe)
  try{ if(window.__ANON) AN.set(true); }catch(e){ console.error(e); }
  document.documentElement.classList.remove("anpre");
})();
