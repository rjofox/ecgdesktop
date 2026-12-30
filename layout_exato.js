/* v0.16.0 layout exatamente como a imagem de referencia, desktop
   e web: menu, botoes grandes, barra paciente/exame, grade
   4x3 azul + D2 Ritmo, painel lateral (Qualidade do Sinal so se
   habilitado em Configuracao, FC, Dispositivo, Parametros) e
   rodape (FC, PR, QRS, QT, QTc, eixos, filtros, zoom, pronto).
   Medidas calculadas do sinal ao vivo; sem sinal valido, "--".
   Bateria nao informada pelos aparelhos: "indisponivel". */
(function(){
"use strict";
const DESKTOP=!!document.getElementById('liveCanvas');
const $=id=>document.getElementById(id);
window.ecgLeadLabel=n=>({D1:'DI',D2:'DII',D3:'DIII',AVR:'aVR',AVL:'aVL',AVF:'aVF'})[n]||n;
window.ECG_PARAMS={speed:25,gain:10,format:'3x4-d2',redeHz:60,muscularHz:35,
  baselineHz:0.05,notch:true,autoFilter:true,grid:true,zoom:100,quality:true,basic:false};
let examNumber='',examAt=null,acqStart=null,qualityData=null,lastStatus={};

const css=`
html,body{height:100%}
body{background:linear-gradient(180deg,#06294f,#031831 55%,#021225)!important;color:#f4f8ff}
#ecgShell{display:flex;flex-direction:column;height:100dvh;min-height:560px;
 background:linear-gradient(180deg,#072c54,#031831 60%,#021225);color:#f4f8ff;
 font-family:system-ui,Segoe UI,Arial,sans-serif;overflow:hidden}
#ecgShell *{box-sizing:border-box}
.ecg-titlebar{display:flex;align-items:center;gap:8px;padding:5px 12px;font-size:14px;
 background:#041e3d;border-bottom:1px solid #123f6e}
.ecg-titlebar .pulse{color:#5db2ff;font-weight:800}
.ecg-menubar{display:flex;gap:2px;padding:2px 8px;background:#052444;position:relative;z-index:30}
.ecg-menu{position:relative}
.ecg-menu>button{background:none;border:0;color:#eaf3ff;font-size:14px;padding:5px 10px;cursor:pointer;border-radius:4px}
.ecg-menu>button:hover,.ecg-menu.open>button{background:#0b5fae}
.ecg-dropdown{display:none;position:absolute;top:100%;left:0;min-width:250px;background:#07294f;
 border:1px solid #2b74b5;border-radius:6px;box-shadow:0 12px 30px rgba(0,0,0,.5);padding:5px;z-index:40}
.ecg-menu.open .ecg-dropdown{display:block}
.ecg-dropdown button{display:block;width:100%;text-align:left;background:none;border:0;color:#eaf3ff;
 font-size:14px;padding:8px 10px;border-radius:4px;cursor:pointer}
.ecg-dropdown button:hover:not(:disabled){background:#0b5fae}
.ecg-dropdown button:disabled{opacity:.65;color:#dceaff;cursor:default}
.ecg-toolbar{display:flex;gap:8px;align-items:stretch;padding:8px 10px;background:linear-gradient(180deg,#0a3563,#062544);
 border-bottom:1px solid #17548f}
.ecg-toolbar .tb{display:flex;gap:8px}
#ecgShell .ecg-toolbar button.tb-btn{width:118px!important;min-width:118px!important;min-height:78px;padding:7px 10px;display:inline-flex;
 flex-direction:column;align-items:center;justify-content:center;gap:4px;
 background:linear-gradient(180deg,#145a96,#0a3d6e);border:1px solid #2b74b5;border-radius:8px;
 color:#fff;font-size:15px;cursor:pointer;box-shadow:inset 0 1px 0 rgba(255,255,255,.18)}
.ecg-toolbar button.tb-btn:hover:not(:disabled){background:linear-gradient(180deg,#1a6cb2,#0d4a82)}
.ecg-toolbar button.tb-btn:disabled{opacity:.65;color:#dceaff;cursor:default}
.ecg-toolbar .tb-icon{font-size:30px;line-height:1;height:34px;display:flex;align-items:center}
.ecg-toolbar .tb-icon .rec{width:26px;height:26px;border-radius:50%;background:radial-gradient(circle at 35% 35%,#ff8a80,#e53935 60%,#b71c1c);
 box-shadow:0 0 0 4px rgba(255,255,255,.15)}
.ecg-devbox{margin-left:8px;padding:6px 14px;border-left:1px solid #17548f;display:flex;flex-direction:column;justify-content:center;gap:5px;min-width:250px}
.ecg-devbox .dev{font-size:15px}.ecg-devbox .sub{color:#b9cee6;font-size:13px}
#ecgUnit{display:flex;align-items:center;gap:8px}
#ecgUnitLogo{max-height:42px;max-width:140px;background:#fff;border-radius:5px;padding:3px}
.ecg-dot{display:inline-block;width:11px;height:11px;border-radius:50%;background:#35d07f;margin-right:7px;vertical-align:-1px}
.ecg-dot.off{background:#ff5964}.ecg-dot.wait{background:#ffb020}
.ecg-clock{margin-left:auto;display:flex;align-items:center;font-size:17px;padding:0 10px;white-space:nowrap}
.ecg-patientbar{display:grid;grid-template-columns:minmax(0,1fr) 300px;
 gap:8px;margin:6px 8px 0;align-items:start}
.ecg-patient-main{display:grid;grid-template-columns:minmax(360px,1.15fr) minmax(330px,1fr) 215px;
 background:linear-gradient(180deg,#0a3563,#062544);border:1px solid #17548f;
 border-radius:7px;overflow:hidden}
.ecg-patient-main>div{padding:8px 14px;border-right:1px solid #17548f;min-width:0}
.ecg-patient-main>div:last-child{border-right:0}
.ecg-patientbar.no-quality{grid-template-columns:minmax(0,1fr)}
.ecg-patientbar .lbl{color:#b9cee6;font-size:13px}
.ecg-patientbar .pname{font-size:21px;font-weight:700;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.ecg-patientbar .grid2{display:grid;grid-template-columns:auto 1fr;gap:3px 10px;font-size:14px;align-items:baseline}
.ecg-patientbar .grid4{display:grid;grid-template-columns:auto 1fr auto 1fr;gap:3px 10px;font-size:14px;align-items:baseline}
.ecg-patientbar .grid2 .v{font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.ecg-statusbox{font-size:15px;display:flex;flex-direction:column;gap:7px;justify-content:center}
.ecg-statusbox .row{display:flex;justify-content:space-between;gap:10px}
.ecg-content{flex:1 1 auto;min-height:0;display:grid;grid-template-columns:minmax(0,1fr) 300px;gap:8px;padding:8px}
.ecg-left{display:flex;flex-direction:column;gap:8px;min-height:0;min-width:0}
.ecg-left .ecg-canvaswrap{flex:1 1 auto}
.ecg-left .ecg-patientbar{margin:0}
.ecg-canvaswrap{position:relative;min-height:0;background:#073763;border:1px solid #17548f;border-radius:5px;overflow:hidden}
.ecg-canvaswrap canvas{position:absolute;inset:0;width:100%!important;height:100%!important;display:block;background:#073763}
.ecg-rhythm-label{position:absolute;left:10px;bottom:8px;color:#dceaff;font-size:13px;pointer-events:none;text-shadow:0 1px 2px #000}
.ecg-side{display:flex;flex-direction:column;gap:6px;min-height:0;overflow:auto;scrollbar-width:thin}
.ecg-panel{background:linear-gradient(180deg,#0a3563,#052444);border:1px solid #17548f;border-radius:7px;padding:9px 12px}
.ecg-panel h3{margin:0 0 6px;font-size:15px;font-weight:600}
.ecg-q-head{display:flex;align-items:center;gap:12px}
.ecg-q-check{width:42px;height:42px;border:3px solid #35d07f;border-radius:50%;color:#35d07f;
 display:flex;align-items:center;justify-content:center;font-size:25px;font-weight:800;flex:0 0 auto}
.ecg-q-check.warn{border-color:#ffb020;color:#ffb020}.ecg-q-check.bad{border-color:#ff5964;color:#ff5964}
.ecg-q-label{font-size:25px;font-weight:800;color:#35d07f;line-height:1.05}
.ecg-q-label.warn{color:#ffb020}.ecg-q-label.bad{color:#ff5964}
.ecg-q-sub{color:#b9cee6;font-size:13px}
.ecg-q-bar{display:flex;gap:2px;margin:7px 0}
.ecg-q-bar i{flex:1;height:13px;background:#123f6e;border-radius:2px}
.ecg-q-bar i.on{background:linear-gradient(180deg,#69f0ae,#00c853)}
.ecg-electrodes{display:grid;grid-template-columns:repeat(4,1fr);gap:4px 8px;font-size:13px;margin:4px 0}
.ecg-electrodes .e{display:flex;align-items:center;gap:6px}
.ecg-electrodes .d{width:10px;height:10px;border-radius:50%;background:#35d07f;flex:0 0 auto}
.ecg-electrodes .d.atencao{background:#ffb020}.ecg-electrodes .d.solto{background:#ff5964}
.ecg-electrodes .d.sem_sinal{background:#7d97b5}
.ecg-kv{display:flex;justify-content:space-between;gap:10px;font-size:13px;padding:2px 0}
.ecg-kv .k{color:#b9cee6}.ecg-kv .v{font-weight:600;text-align:right}
.ecg-mini-bar{display:inline-block;width:86px;height:10px;background:#123f6e;border-radius:3px;vertical-align:-1px;margin-right:7px;overflow:hidden}
.ecg-mini-bar i{display:block;height:100%;background:linear-gradient(90deg,#00c853,#69f0ae)}
.ecg-fc{display:flex;align-items:center;gap:14px}
.ecg-heart{font-size:44px;color:#e53935;line-height:1;text-shadow:0 2px 8px rgba(0,0,0,.4)}
.ecg-fc-num{font-size:44px;font-weight:800;line-height:1}
.ecg-fc-unit{font-size:18px;color:#dceaff}
.ecg-rhythm{font-size:14px;color:#dceaff;margin-top:2px}
#ecgMiniTrace{width:100%;height:30px;display:block;margin-top:7px;background:rgba(3,24,49,.5);border-radius:4px}
.ecg-params label{display:flex;justify-content:space-between;align-items:center;gap:10px;font-size:14px;color:#dceaff;margin:5px 0}
.ecg-params select{background:#041e3d;color:#fff;border:1px solid #2b74b5;border-radius:5px;padding:6px 8px;font-size:14px;min-width:138px}
.ecg-footer{display:flex;align-items:center;gap:0;margin:0 8px;background:linear-gradient(180deg,#0a3563,#052444);
 border:1px solid #17548f;border-radius:7px;padding:7px 10px;flex-wrap:wrap}
.ecg-measure{padding:2px 14px;border-right:1px solid #17548f;text-align:left;min-width:74px}
.ecg-measure .k{color:#b9cee6;font-size:13px}.ecg-measure .v{font-size:17px;font-weight:700;white-space:nowrap}
.ecg-footer .fcbox{display:flex;align-items:center;gap:8px;padding-right:14px;border-right:1px solid #17548f}
.ecg-footer .fcbox .heart{color:#e53935;font-size:26px}
.ecg-footer .fcbox .num{font-size:30px;font-weight:800}
.ecg-filters{display:grid;grid-template-columns:max-content max-content max-content;gap:5px 14px;align-items:center;padding:0 14px;font-size:13px;color:#dceaff}
.ecg-filters select{background:#041e3d;color:#fff;border:1px solid #2b74b5;border-radius:5px;padding:4px 6px;font-size:13px}
.ecg-filters label{display:flex;align-items:center;gap:6px;cursor:pointer}
.ecg-switch{position:relative;width:44px;height:24px;flex:0 0 auto}
.ecg-switch input{opacity:0;width:0;height:0}
.ecg-switch i{position:absolute;inset:0;background:#123f6e;border-radius:999px;transition:.15s;cursor:pointer}
.ecg-switch i:before{content:"";position:absolute;width:18px;height:18px;left:3px;top:3px;background:#fff;border-radius:50%;transition:.15s}
.ecg-switch input:checked+i{background:#00c853}
.ecg-switch input:checked+i:before{transform:translateX(20px)}
.ecg-zoom{margin-left:auto;display:flex;align-items:center;gap:6px}
.ecg-zoom button{background:#0a3d6e;border:1px solid #2b74b5;color:#fff;border-radius:5px;
 min-width:38px;height:34px;font-size:15px;cursor:pointer;padding:0 8px}
.ecg-ready{display:flex;align-items:center;gap:8px;font-size:15px;font-weight:600;padding-left:14px;white-space:nowrap}
.ecg-statusbar{display:flex;gap:16px;align-items:center;padding:5px 12px;font-size:13px;color:#b9cee6;
 background:#041e3d;border-top:1px solid #123f6e;margin-top:6px}
.ecg-statusbar .path{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex:1}
.ecg-hidden-old{display:none!important}
/* modo basico (v0.19.3): some o painel lateral (Qualidade do
   Sinal, FC, Dispositivo, Parametros) e o rodape de medidas/
   filtros; o tracado cobre toda a regiao dos dois */
#ecgShell.ecg-basic .ecg-side,#ecgShell.ecg-basic .ecg-footer{display:none!important}
#ecgShell.ecg-basic .ecg-content{grid-template-columns:minmax(0,1fr)}
#ecgShell.ecg-basic .ecg-patientbar{grid-template-columns:minmax(0,1fr)}
body.ecg-exact main{padding:0!important;max-width:none!important;margin:0!important}
body.ecg-exact header{display:none!important}
@media(max-width:1250px){
 .ecg-patient-main{grid-template-columns:1fr 1fr 190px}
 .ecg-toolbar button.tb-btn{min-width:92px;min-height:64px;font-size:13px}
 .ecg-devbox{min-width:190px}.ecg-clock{font-size:14px}
}
@media(max-width:900px){
 #ecgShell{height:auto;min-height:100dvh;overflow:visible}
 .ecg-menubar{overflow-x:auto}
 .ecg-toolbar{flex-wrap:wrap}.ecg-toolbar .tb{flex-wrap:wrap}
 .ecg-toolbar button.tb-btn{min-width:78px;min-height:58px}
 .ecg-patientbar{grid-template-columns:1fr}
 .ecg-patient-main{grid-template-columns:1fr}
 .ecg-patient-main>div{border-right:0;border-bottom:1px solid #17548f}
 .ecg-content{grid-template-columns:1fr}
 .ecg-canvaswrap{height:56dvh;min-height:340px}
 .ecg-side{display:grid;grid-template-columns:1fr 1fr}
 .ecg-filters{grid-template-columns:auto auto}
}
@media(max-width:560px){.ecg-side{grid-template-columns:1fr}.ecg-devbox{display:none}}
`;
const style=document.createElement('style');style.textContent=css;document.head.appendChild(style);
document.body.classList.add('ecg-exact');

function el(html){const t=document.createElement('template');t.innerHTML=html.trim();return t.content.firstElementChild;}
function esc(s){return String(s??'').replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));}
function fmtClock(d){return d.toLocaleDateString('pt-BR')+'  '+d.toLocaleTimeString('pt-BR');}
function fmtDur(sec){sec=Math.max(0,Math.floor(sec));const h=String(Math.floor(sec/3600)).padStart(2,'0'),
 m=String(Math.floor(sec%3600/60)).padStart(2,'0'),s=String(sec%60).padStart(2,'0');return h+':'+m+':'+s;}
function ageOf(birth){if(!birth)return'--';const b=new Date(birth+'T12:00:00');if(isNaN(b))return'--';
 const n=new Date();let a=n.getFullYear()-b.getFullYear();
 if(n<new Date(n.getFullYear(),b.getMonth(),b.getDate()))a--;return a>=0&&a<140?a+' anos':'--';}
function sexShort(s){return /^m/i.test(s||'')?'M':/^f/i.test(s||'')?'F':'--';}
function diskText(bytes){if(bytes===undefined||bytes===null||bytes<0)return'indisponível';
 const gb=bytes/1e9;return (gb>=10?gb.toFixed(0):gb.toFixed(1).replace('.',','))+' GB livres';}

/* ---------- medidas reais do sinal (DII + DI/aVF) ---------- */
function median(a){if(!a.length)return 0;const s=a.slice().sort((x,y)=>x-y);return s[Math.floor(s.length/2)];}
function percentile(a,p){if(!a.length)return 0;const s=a.slice().sort((x,y)=>x-y);
 return s[Math.min(s.length-1,Math.max(0,Math.floor(p*s.length)))];}
function ecgMeasures(leads,rate){
 const out={fc:0,pr:null,qrs:null,qt:null,qtc:null,axisQRS:null,axisT:null,regular:null,rr:null};
 if(!leads||!rate)return out;
 const d2=(leads.D2||[]).slice(-10*rate);
 if(d2.length<3*rate)return out;
 const med=median(d2),hi=percentile(d2,0.995);
 if(hi-med<25)return out; // sinal fraco: nao inventa medida
 const thr=med+(hi-med)*0.55,peaks=[];
 for(let i=1;i<d2.length-1;i++){
   if(d2[i]>thr&&d2[i]>=d2[i-1]&&d2[i]>=d2[i+1]){
     if(peaks.length&&i-peaks[peaks.length-1]<0.3*rate){
       if(d2[i]>d2[peaks[peaks.length-1]])peaks[peaks.length-1]=i;
     }else peaks.push(i);
   }
 }
 if(peaks.length<3)return out;
 const rrs=[];for(let i=1;i<peaks.length;i++){const rr=(peaks[i]-peaks[i-1])/rate;
   if(rr>=0.3&&rr<=2)rrs.push(rr);}
 if(rrs.length<2)return out;
 const rr=median(rrs);out.rr=rr;out.fc=Math.round(60/rr);
 const rrMean=rrs.reduce((a,b)=>a+b,0)/rrs.length;
 const rrSd=Math.sqrt(rrs.reduce((a,b)=>a+(b-rrMean)*(b-rrMean),0)/rrs.length);
 out.regular=rrMean>0&&(rrSd/rrMean)<0.08;
 // batimento mediano alinhado no R: -0,45 s .. +0,65 s
 const pre=Math.round(0.45*rate),post=Math.round(0.65*rate),len=pre+post;
 function medianBeat(name){
   const src=leads[name]||[],off=d2.length-src.length,beats=[];
   for(const p of peaks){const start=p-pre-off;
     if(start>=0&&start+len<=src.length)beats.push(src.slice(start,start+len));}
   if(beats.length<2)return null;
   const beat=new Array(len);
   for(let i=0;i<len;i++)beat[i]=median(beats.map(b=>b[i]));
   return beat;
 }
 const beat=medianBeat('D2');if(!beat)return out;
 const R=pre,rAmp=beat[R]-median(beat.slice(0,Math.round(0.1*rate)));
 if(rAmp<25)return out;
 const base=median(beat.slice(0,Math.round(0.08*rate)).concat(beat.slice(len-Math.round(0.08*rate))));
 const noise=Math.max(2,median(beat.slice(0,Math.round(0.1*rate)).map(v=>Math.abs(v-base)))*3);
 const level=Math.max(rAmp*0.06,noise);
 function walk(from,dir,limit){
   // atravessa cruzamentos de zero dentro do QRS (Q/R/S): so para
   // quando nao ha mais sinal acima do nivel nos proximos 25 ms
   let i=from;
   while(i>limit&&i<len-1){
     if(Math.abs(beat[i]-base)>level){i+=dir;continue;}
     let ahead=false;
     for(let k=1;k<=Math.round(0.025*rate);k++){
       const j=i+dir*k;
       if(j<0||j>=len)break;
       if(Math.abs(beat[j]-base)>level){ahead=true;break;}
     }
     if(!ahead)break;
     i+=dir;
   }
   return i;
 }
 const qrsOn=walk(R,-1,Math.round(0.2*rate));
 const qrsOff=walk(R,1,Math.min(len-1,R+Math.round(0.3*rate)));
 let qrsMs=(qrsOff-qrsOn)/rate*1000;
 if(qrsMs<20){
   // QRS muito estreito/filtrado: mede pela inclinacao do sinal
   const slope=i=>Math.abs(beat[Math.min(len-1,i+1)]-beat[Math.max(0,i-1)]);
   let maxSlope=0;
   for(let i=Math.max(1,R-Math.round(0.08*rate));i<Math.min(len-1,R+Math.round(0.08*rate));i++)
     maxSlope=Math.max(maxSlope,slope(i));
   if(maxSlope>0){
     let on=R,off=R;const sLevel=maxSlope*0.12;
     while(on>Math.round(0.15*rate)&&slope(on)>sLevel)on--;
     while(off<Math.min(len-1,R+Math.round(0.15*rate))&&slope(off)>sLevel)off++;
     qrsMs=(off-on)/rate*1000;
   }
 }
 if(qrsMs>=20&&qrsMs<=220)out.qrs=Math.round(qrsMs);
 // onda P: pico positivo 70-320 ms antes do QRS
 let pPeak=-1,pVal=0;
 for(let i=Math.max(0,qrsOn-Math.round(0.32*rate));i<qrsOn-Math.round(0.05*rate);i++)
   if(beat[i]-base>pVal){pVal=beat[i]-base;pPeak=i;}
 if(pPeak>0&&pVal>Math.max(rAmp*0.04,noise)){
   let pOn=pPeak;const pLevel=Math.max(pVal*0.25,noise*0.7);
   while(pOn>0&&beat[pOn]-base>pLevel)pOn--;
   const pr=(qrsOn-pOn)/rate*1000;
   if(pr>=60&&pr<=340)out.pr=Math.round(pr);
 }
 // onda T: pico 120-500 ms apos o fim do QRS, fim por limiar
 let tPeak=-1,tVal=0;
 for(let i=qrsOff+Math.round(0.08*rate);i<Math.min(len,qrsOff+Math.round(0.5*rate));i++)
   if(beat[i]-base>tVal){tVal=beat[i]-base;tPeak=i;}
 if(tPeak>0&&tVal>Math.max(rAmp*0.05,noise)){
   let tEnd=tPeak;const tLevel=Math.max(tVal*0.12,noise*0.7);
   while(tEnd<len-1&&beat[tEnd]-base>tLevel)tEnd++;
   const qt=(tEnd-qrsOn)/rate*1000;
   if(qt>=200&&qt<=650){out.qt=Math.round(qt);
     const qtc=qt/Math.sqrt(rr);if(qtc>=250&&qtc<=700)out.qtc=Math.round(qtc);}
   out._tEnd=tEnd;
 }
 function axis(from,to){
   const b1=medianBeat('D1'),bf=medianBeat('AVF');
   if(!b1||!bf||to<=from)return null;
   const area=b=>{const bb=median(b.slice(0,Math.round(0.08*rate)));
     let s=0;for(let i=from;i<to;i++)s+=b[i]-bb;return s;};
   const x=area(b1),y=area(bf);
   if(Math.hypot(x,y)<rate*0.4)return null;
   let deg=Math.atan2(y,x)*180/Math.PI;
   if(deg>180)deg-=360;if(deg<-180)deg+=360;
   return Math.round(deg);
 }
 out.axisQRS=axis(qrsOn,qrsOff);
 if(out._tEnd)out.axisT=axis(qrsOff,out._tEnd);
 delete out._tEnd;
 return out;
}
window.ecgMeasures=ecgMeasures;

/* ---------- shell ---------- */
const shell=el(`<section id="ecgShell" aria-label="ECG Manager">
 <div class="ecg-titlebar"><span class="pulse">∿</span><span>ECG Manager — Eletrocardiograma de 12 Derivações</span></div>
 <nav class="ecg-menubar" id="ecgMenus"></nav>
 <div class="ecg-toolbar"><div class="tb" id="ecgToolbar"></div>
   <div class="ecg-devbox">
     <div class="dev"><span class="ecg-dot off" id="ecgDevDot"></span><span id="ecgDevState">Procurando aparelho…</span></div>
     <div class="sub" id="ecgDevName">—</div>
     <div class="dev" id="ecgUnit"><img id="ecgUnitLogo" alt="Logotipo da unidade" style="display:none"><span id="ecgUnitIcon">🏥</span> <span id="ecgUnitName">Unidade não configurada</span></div>
     <div class="sub" id="ecgUnitSub"></div>
   </div>
   <div class="ecg-clock" id="ecgClock"></div>
 </div>
 <div class="ecg-patientbar" id="ecgPatientBar">
   <div class="ecg-patient-main">
   <div><div><span class="lbl">Paciente:</span> <span class="pname" id="ecgPatientName">Não cadastrado</span></div>
     <div class="grid4"><span class="lbl">ID:</span><span class="v" id="ecgPatientID">--</span>
     <span class="lbl">Data Nasc.:</span><span class="v" id="ecgPatientBirth">--</span>
     <span></span><span></span><span class="lbl">Idade:</span><span class="v" id="ecgPatientAge">--</span>
     <span></span><span></span><span class="lbl">Sexo:</span><span class="v" id="ecgPatientSex">--</span></div></div>
   <div class="grid2">
     <span class="lbl">Exame Nº:</span><span class="v" id="ecgExamNumber">--</span>
     <span class="lbl">Data/Hora:</span><span class="v" id="ecgExamAt">--</span>
     <span class="lbl">Médico Solicitante:</span><span class="v" id="ecgReqDoctor">--</span>
     <span class="lbl">Indicação:</span><span class="v" id="ecgIndication">--</span>
   </div>
   <div class="ecg-statusbox">
     <div class="row"><span>✔ Status:</span><strong id="ecgAcqStatus">Parado</strong></div>
     <div class="row"><span id="ecgRecLabel">Aguardando</span><strong id="ecgRecTimer">00:00:00</strong></div>
   </div>
   </div>
   <div id="ecgQualitySlot"></div>
 </div>
 <div class="ecg-content" id="ecgContent">
   <div class="ecg-canvaswrap" id="ecgCanvasWrap">
     <div class="ecg-rhythm-label" id="ecgRhythmLabel">D2 Ritmo<br>25 mm/s&nbsp;&nbsp;10 mm/mV</div>
   </div>
   <aside class="ecg-side">
     <div class="ecg-panel" id="ecgQualityPanel">
       <h3>Qualidade do Sinal</h3>
       <div class="ecg-q-head"><div class="ecg-q-check" id="ecgQCheck">✓</div>
         <div><div class="ecg-q-label" id="ecgQLabel">Sem sinal</div>
         <div class="ecg-q-sub" id="ecgQSub">Aguardando o aparelho</div></div></div>
       <div class="ecg-q-bar" id="ecgQBar"></div>
       <div class="ecg-electrodes" id="ecgElectrodes"></div>
       <div class="ecg-kv"><span class="k">Ruído de rede:</span><span class="v" id="ecgQNetwork">Indisponível</span></div>
       <div class="ecg-kv"><span class="k">Artefatos:</span><span class="v" id="ecgQArtifacts">Indisponível</span></div>
       <div class="ecg-kv"><span class="k">Contato de eletrodos:</span><span class="v" id="ecgQContact">Indisponível</span></div>
     </div>
     <div class="ecg-panel">
       <h3>FC (Frequência Cardíaca)</h3>
       <div class="ecg-fc"><div class="ecg-heart">♥</div>
         <div><span class="ecg-fc-num" id="ecgFC">--</span> <span class="ecg-fc-unit">bpm</span>
         <div class="ecg-rhythm" id="ecgRhythm">Ritmo: não classificado<br>Regularidade: --</div></div></div>
       <canvas id="ecgMiniTrace" width="520" height="104"></canvas>
     </div>
     <div class="ecg-panel">
       <h3>Dispositivo</h3>
       <div class="ecg-kv"><span class="k">Bateria</span><span class="v" id="ecgBattery">indisponível</span></div>
       <div class="ecg-kv"><span class="k">Conexão USB</span><span class="v" id="ecgUSB">—</span></div>
       <div class="ecg-kv"><span class="k">Memória</span><span class="v" id="ecgDisk">indisponível</span></div>
       <div class="ecg-kv"><span class="k">Calibração</span><span class="v" id="ecgCalib">10 mm/mV</span></div>
     </div>
     <div class="ecg-panel ecg-params">
       <h3>Parâmetros</h3>
       <label>Velocidade: <select id="ecgParamSpeed">
         <option value="12.5">12,5 mm/s</option><option value="25" selected>25 mm/s</option>
         <option value="50">50 mm/s</option></select></label>
       <label>Ganho: <select id="ecgParamGain">
         <option value="5">5 mm/mV</option><option value="10" selected>10 mm/mV</option>
         <option value="20">20 mm/mV</option></select></label>
       <label>Formato: <select id="ecgParamFormat">
         <option value="3x4-d2" selected>3x4 + D2 Ritmo</option>
         <option value="6x2-d2">6x2 + D2 Ritmo</option>
         <option value="12x1">12 derivações</option></select></label>
     </div>
   </aside>
 </div>
 <div class="ecg-footer">
   <div class="fcbox"><span>FC:</span><span class="heart">♥</span>
     <span class="num" id="ecgFCFooter">--</span><span>bpm</span></div>
   <div class="ecg-measure"><div class="k">PR:</div><div class="v" id="ecgPR">-- ms</div></div>
   <div class="ecg-measure"><div class="k">QRS:</div><div class="v" id="ecgQRS">-- ms</div></div>
   <div class="ecg-measure"><div class="k">QT:</div><div class="v" id="ecgQT">-- ms</div></div>
   <div class="ecg-measure"><div class="k">QTc:</div><div class="v" id="ecgQTc">-- ms</div></div>
   <div class="ecg-measure"><div class="k">Eixo QRS:</div><div class="v" id="ecgAxisQRS">--°</div></div>
   <div class="ecg-measure"><div class="k">Eixo T:</div><div class="v" id="ecgAxisT">--°</div></div>
   <div class="ecg-filters">
     <label>Filtro (rede): <select id="ecgFilterRede">
       <option value="0">Desligado</option><option value="50">50 Hz</option>
       <option value="60" selected>60 Hz</option></select></label>
     <label>Muscular: <select id="ecgFilterMusc">
       <option value="0">Desligado</option><option value="35" selected>35 Hz</option>
       <option value="150">150 Hz</option></select></label>
     <label><input type="checkbox" id="ecgAutoFilter" checked> Filtro automático</label>
     <label>Baseline: <select id="ecgBaseline">
       <option value="0.05" selected>0,05 Hz</option><option value="0.5">0,5 Hz</option></select></label>
     <label>Notch: <select id="ecgNotch">
       <option value="1" selected>Ativado</option><option value="0">Desativado</option></select></label>
     <label class="ecg-switch" title="Notch ativado/desativado">
       <input type="checkbox" id="ecgNotchSwitch" checked><i></i></label>
   </div>
   <div class="ecg-zoom">
     <button id="ecgSearch" title="Buscar exame">⌕</button>
     <button id="ecgZoomIn" title="Aumentar zoom">+</button>
     <button id="ecgZoomLabel" title="Zoom">100%</button>
     <button id="ecgGridBtn" title="Grade ligada/desligada">▦</button>
   </div>
   <div class="ecg-ready"><span class="ecg-dot off" id="ecgReadyDot"></span><span id="ecgReadyText">Aguardando aparelho</span></div>
 </div>
 <div class="ecg-statusbar">
   <span class="path" id="ecgPath">—</span>
   <span id="ecgScaleBar">10 mm/mV&nbsp;&nbsp;25 mm/s</span>
   <span id="ecgVersion">Software ECG</span>
   <span id="ecgMode">Modo: Aquisição contínua</span>
 </div>
</section>`);

shell.querySelector('#ecgQualitySlot').appendChild(shell.querySelector('#ecgQualityPanel'));
(function(){
 const patientBar=shell.querySelector('#ecgPatientBar');
 const content=shell.querySelector('#ecgContent');
 const left=document.createElement('div');left.className='ecg-left';
 const side=content.querySelector('.ecg-side');
 const quality=shell.querySelector('#ecgQualityPanel');
 // coluna direita continua: qualidade, FC, dispositivo, parametros
 side.prepend(quality);
 patientBar.querySelector('#ecgQualitySlot').remove();
 patientBar.classList.remove('no-quality');
 left.appendChild(patientBar);
 left.appendChild(content.querySelector('#ecgCanvasWrap'));
 content.prepend(left);
})();
const qbar=shell.querySelector('#ecgQBar');
for(let i=0;i<20;i++)qbar.appendChild(document.createElement('i'));

/* botoes/menus por modo, reaproveitando as funcoes existentes */
function tbBtn(id,icon,label,onclick){
 const b=document.createElement('button');b.className='tb-btn';if(id)b.id=id;
 b.innerHTML='<span class="tb-icon">'+icon+'</span><span>'+label+'</span>';
 if(onclick)b.onclick=onclick;return b;
}
function moveBtn(existing,icon,label){
 if(!existing)return tbBtn('',icon,label,null);
 existing.classList.add('tb-btn');existing.classList.remove('secondary','sec');
 existing.innerHTML='<span class="tb-icon">'+icon+'</span><span>'+label+'</span>';
 return existing;
}
const ICON={novo:'🗎<span style="color:#35d07f;font-size:22px;margin-left:-12px">＋</span>',
 registrar:'<span class="rec"></span>',salvar:'💾',imprimir:'🖨',config:'⚙',manual:'📖'};
let printBtn,saveBtnWeb;
if(DESKTOP){
 const main=document.querySelector('main');
 main.insertBefore(shell,main.firstChild);
 const card=main.querySelector('section.card');
 if(card)card.classList.add('ecg-hidden-old');
 const tb=shell.querySelector('#ecgToolbar');
 tb.appendChild(moveBtn($('liveStart'),ICON.novo,'Novo Exame'));
 tb.appendChild(moveBtn($('liveCapture'),ICON.registrar,'Registrar'));
 tb.appendChild(moveBtn($('liveSave'),ICON.salvar,'Salvar'));
 printBtn=tbBtn('ecgPrint',ICON.imprimir,'Imprimir',async()=>{
   if(typeof pendingRecords!=='undefined'&&pendingRecords.length){
     openSaveExam();setTimeout(()=>printSaveSheet(),350);
   }else{const rs=$('recordStatus');if(rs){rs.className='warn';
     rs.textContent='Ainda não há registro para imprimir. Registre um traçado primeiro.';}}
 });
 tb.appendChild(printBtn);
 const cfgBtn=document.querySelector('button[onclick="openConfig()"]');
 tb.appendChild(moveBtn(cfgBtn,ICON.config,'Configuração'));
 tb.appendChild(moveBtn($('btnManual'),ICON.manual,'Manual'));
 shell.querySelector('#ecgCanvasWrap').prepend($('liveCanvas'));
 // status/avisos antigos continuam acessiveis abaixo do shell
 const st=$('liveStatus'),rs=$('recordStatus');
 if(st)st.style.display='none';
 if(rs){rs.style.cssText='position:fixed;left:12px;bottom:118px;z-index:45;max-width:640px;'+
   'background:rgba(4,30,61,.94);border:1px solid #2b74b5;border-radius:8px;padding:8px 12px;color:#eaf3ff';
   document.body.appendChild(rs);}
}else{
 const view=$('view-client');
 view.insertBefore(shell,view.firstChild);
 const tb=shell.querySelector('#ecgToolbar');
 tb.appendChild(moveBtn($('btn-new-exam'),ICON.novo,'Novo Exame'));
 tb.appendChild(moveBtn($('btn-record'),ICON.registrar,'Registrar'));
 saveBtnWeb=tbBtn('ecgSaveWeb',ICON.salvar,'Salvar',()=>{
   const id=window.__ecgLastExamId||(typeof currentExam!=='undefined'&&currentExam&&currentExam.id);
   if(id)window.location='/api/cliente/exames/'+id+'/exame.ecgpack';
   else msg('client-msg','Registre o exame primeiro; depois Salvar baixa o arquivo .ecgpack.');
 });
 tb.appendChild(saveBtnWeb);
 printBtn=tbBtn('ecgPrint',ICON.imprimir,'Imprimir',()=>{
   const cv=$('sheet');
   if(typeof currentExam!=='undefined'&&currentExam&&cv){
     const w=window.open('','_blank');
     if(w){
       const unitEl=$('ecgUnitName'),logoEl=$('ecgUnitLogo');
       const unitTxt=unitEl?unitEl.textContent:'';
       const logoHtml=(logoEl&&logoEl.style.display!=='none'&&logoEl.src)
         ?'<img style="max-height:56px;max-width:200px;vertical-align:middle;margin-right:12px" src="'+logoEl.src+'">':'';
       w.document.write('<title>ECG</title><div style="font-family:system-ui;margin:8px 0">'+logoHtml+
         '<strong style="font-size:20px;vertical-align:middle">ECG'+(unitTxt&&unitTxt.indexOf('não configurada')<0?' — '+unitTxt.replace(/^Unidade: /,''):'')+'</strong></div>'+
         '<img style="width:100%" src="'+cv.toDataURL('image/png')+'">');
       w.document.close();w.focus();setTimeout(()=>w.print(),300);}
   }else msg('client-msg','Abra um exame registrado em Exames enviados para imprimir a folha.');
 });
 tb.appendChild(printBtn);
 const cfgBtn=document.querySelector('#cadastro-card button[onclick="openConfig()"]');
 tb.appendChild(moveBtn(cfgBtn,ICON.config,'Configuração'));
 const manBtn=document.querySelector('#cadastro-card button[onclick*="manual"]');
 tb.appendChild(moveBtn(manBtn,ICON.manual,'Manual'));
 shell.querySelector('#ecgCanvasWrap').prepend($('live'));
 // cadastro vira painel abaixo do shell; Novo Exame rola ate ele
 const cad=$('cadastro-card');if(cad)shell.after(cad);
}

function menu(name,items){
 const m=el('<div class="ecg-menu"><button type="button">'+name+'</button><div class="ecg-dropdown"></div></div>');
 const dd=m.querySelector('.ecg-dropdown');
 for(const [label,fn] of items){
   const b=document.createElement('button');b.type='button';b.textContent=label;
   b.onclick=()=>{m.classList.remove('open');if(fn)fn();};dd.appendChild(b);
 }
 m.querySelector('button').onclick=e=>{e.stopPropagation();
   document.querySelectorAll('.ecg-menu.open').forEach(x=>{if(x!==m)x.classList.remove('open');});
   m.classList.toggle('open');};
 return m;
}
document.addEventListener('click',()=>document.querySelectorAll('.ecg-menu.open')
 .forEach(x=>x.classList.remove('open')));
const menus=shell.querySelector('#ecgMenus');
if(DESKTOP){
 menus.append(
  menu('Arquivo',[
    ['Abrir exame registrado (.ecgpack)',()=>$('examFile').click()],
    ['Salvar exame',()=>{if(!$('liveSave').disabled)openSaveExam();}],
    ['Imprimir traçado',()=>printBtn.click()],
    ['Abrir pasta dos exames salvos',()=>openOutput()],
  ]),
  menu('Editar',[
    ['Cadastro do paciente (Novo Exame)',()=>newExam()],
    ['Modo apresentação',()=>togglePresentation()],
    ['Aumentar zoom',()=>setZoom(ECG_PARAMS.zoom+25)],
    ['Diminuir zoom',()=>setZoom(ECG_PARAMS.zoom-25)],
  ]),
  menu('Exame',[
    ['Novo Exame',()=>newExam()],
    ['Registrar traçado (10 s)',()=>{if(!$('liveCapture').disabled)captureRecord();}],
    ['Salvar exame',()=>{if(!$('liveSave').disabled)openSaveExam();}],
    ['Parar leitura',()=>liveStop()],
    ['Iniciar leitura',()=>liveStart()],
  ]),
  menu('Dispositivo',[
    ['Configuração do aparelho',()=>openConfig('aparelho')],
    ['Reconectar aparelho',()=>liveReconnect()],
    ['Diagnóstico',()=>openConfig('diagnostico')],
    ['Opções avançadas',()=>openConfig('avancadas')],
  ]),
  menu('Relatórios',[
    ['Exames salvos e busca',()=>{openConfig('avancadas');
      setTimeout(()=>{const i=$('packageSearch');if(i)i.focus();},80);}],
    ['Exames recentes',()=>{openConfig('avancadas');
      setTimeout(()=>{const i=$('recentSearch');if(i)i.focus();},80);}],
  ]),
  menu('Ajuda',[
    ['Manual do enfermeiro',()=>openManual()],
    ['Atalhos: Ctrl+N novo · Ctrl+R registrar · Ctrl+S salvar · Ctrl+P imprimir · Ctrl+M manual',null],
    ['Sobre: ECG Desktop v'+(lastStatus.version||''),null],
  ]));
}else{
 menus.append(
  menu('Arquivo',[
    ['Salvar exame (.ecgpack)',()=>saveBtnWeb.click()],
    ['Imprimir folha do exame',()=>printBtn.click()],
    ['Sair',()=>logout()],
  ]),
  menu('Editar',[
    ['Cadastro do paciente',()=>{const c=$('cadastro-card');
      if(c){c.scrollIntoView({behavior:'smooth'});$('p-name').focus();}}],
    ['Modo apresentação',()=>togglePresentation()],
    ['Aumentar zoom',()=>setZoom(ECG_PARAMS.zoom+25)],
    ['Diminuir zoom',()=>setZoom(ECG_PARAMS.zoom-25)],
  ]),
  menu('Exame',[
    ['Novo Exame',()=>novoExame()],
    ['Registrar traçado (10 s) e enviar',()=>{const b=$('btn-record');if(b&&!b.disabled)createAndRecord();}],
  ]),
  menu('Dispositivo',[
    ['Configuração do aparelho',()=>openConfig('aparelho')],
    ['Reiniciar conexão',()=>reiniciarConexao()],
    ['Conferir aparelho agora',()=>conferirAparelho()],
    ['Diagnóstico',()=>openConfig('diagnostico')],
    ['Suporte',()=>show('view-support')],
  ]),
  menu('Relatórios',[
    ['Exames enviados e busca',()=>{const i=$('client-search');
      if(i){i.scrollIntoView({behavior:'smooth'});i.focus();}}],
  ]),
  menu('Ajuda',[
    ['Manual do enfermeiro',()=>window.open('/manual','_blank')],
    ['Atalhos: Ctrl+N novo · Ctrl+R registrar · Ctrl+M manual',null],
  ]));
}

/* ---------- parametros/filtros ---------- */
function syncParamUI(){
 $('ecgParamSpeed').value=String(ECG_PARAMS.speed);
 $('ecgParamGain').value=String(ECG_PARAMS.gain);
 $('ecgParamFormat').value=ECG_PARAMS.format;
 $('ecgFilterRede').value=String(ECG_PARAMS.redeHz);
 $('ecgFilterMusc').value=String(ECG_PARAMS.muscularHz);
 $('ecgBaseline').value=String(ECG_PARAMS.baselineHz);
 $('ecgNotch').value=ECG_PARAMS.notch?'1':'0';
 $('ecgNotchSwitch').checked=!!ECG_PARAMS.notch;
 $('ecgAutoFilter').checked=!!ECG_PARAMS.autoFilter;
 $('ecgZoomLabel').textContent=ECG_PARAMS.zoom+'%';
 $('ecgRhythmLabel').innerHTML=(ECG_PARAMS.format==='12x1'?'12 derivações':'D2 Ritmo')+
   '<br>'+String(ECG_PARAMS.speed).replace('.',',')+' mm/s&nbsp;&nbsp;'+ECG_PARAMS.gain+' mm/mV';
 $('ecgScaleBar').innerHTML=ECG_PARAMS.gain+' mm/mV&nbsp;&nbsp;'+
   String(ECG_PARAMS.speed).replace('.',',')+' mm/s';
 $('ecgQualityPanel').style.display=ECG_PARAMS.quality?'':'none';
 shell.classList.toggle('ecg-basic',!!ECG_PARAMS.basic);

 const f60=$('filter_60hz'),fm=$('filter_muscular');
 if(f60)f60.checked=ECG_PARAMS.redeHz!==0&&ECG_PARAMS.notch;
 if(fm)fm.checked=ECG_PARAMS.muscularHz!==0;
 const cq=$('cfg_signal_quality_enabled');if(cq)cq.checked=!!ECG_PARAMS.quality;
 const sq=$('signal_quality_enabled');if(sq)sq.checked=!!ECG_PARAMS.quality;
 const bm=$('basic_mode_enabled');if(bm)bm.checked=!!ECG_PARAMS.basic;
 const cbm=$('cfg_basic_mode_enabled');if(cbm)cbm.checked=!!ECG_PARAMS.basic;
}
function redraw(){try{drawLive();}catch(e){}try{drawLeadZoom();}catch(e){}}
let saveTimer=null;
function persistParams(){
 syncParamUI();redraw();
 clearTimeout(saveTimer);
 saveTimer=setTimeout(()=>{
   if(DESKTOP){try{saveConfig();}catch(e){}}
   else{
     try{localStorage.setItem('ecg-params',JSON.stringify(ECG_PARAMS));}catch(e){}
     const body={filter_60hz:ECG_PARAMS.redeHz!==0&&ECG_PARAMS.notch,
       filter_muscular:ECG_PARAMS.muscularHz!==0,
       backup_enabled:$('cfg_backup_enabled')?$('cfg_backup_enabled').checked:true,
       display:{display_speed_mm_s:ECG_PARAMS.speed,display_gain_mm_mv:ECG_PARAMS.gain,
         display_format:ECG_PARAMS.format,filter_rede_hz:ECG_PARAMS.redeHz,
         filter_muscular_hz:ECG_PARAMS.muscularHz,baseline_hz:ECG_PARAMS.baselineHz,
         notch_enabled:ECG_PARAMS.notch,auto_filter:ECG_PARAMS.autoFilter,
         grid_enabled:ECG_PARAMS.grid,zoom_pct:ECG_PARAMS.zoom,
         signal_quality_enabled:ECG_PARAMS.quality,basic_mode_enabled:ECG_PARAMS.basic}};
     fetch('/api/cliente/filtros',{method:'POST',headers:{'Content-Type':'application/json','X-Piloto':'1'},
       body:JSON.stringify(body)}).catch(()=>{});
   }
 },250);
}
function setZoom(z){
 const steps=[50,75,100,125,150,200];
 ECG_PARAMS.zoom=steps.reduce((a,b)=>Math.abs(b-z)<Math.abs(a-z)?b:a,100);
 persistParams();
}
window.ecgApplyConfigParams=function(c){
 if(!c)return;
 if(c.display_speed_mm_s)ECG_PARAMS.speed=c.display_speed_mm_s;
 if(c.display_gain_mm_mv)ECG_PARAMS.gain=c.display_gain_mm_mv;
 if(c.display_format)ECG_PARAMS.format=c.display_format;
 if(c.filter_rede_hz!==undefined)ECG_PARAMS.redeHz=c.filter_rede_hz;
 if(c.filter_muscular_hz!==undefined)ECG_PARAMS.muscularHz=c.filter_muscular_hz;
 if(c.baseline_hz)ECG_PARAMS.baselineHz=c.baseline_hz;
 if(c.notch_enabled!==undefined&&c.notch_enabled!==null)ECG_PARAMS.notch=!!c.notch_enabled;
 if(c.auto_filter!==undefined&&c.auto_filter!==null)ECG_PARAMS.autoFilter=!!c.auto_filter;
 if(c.grid_enabled!==undefined&&c.grid_enabled!==null)ECG_PARAMS.grid=!!c.grid_enabled;
 if(c.zoom_pct)ECG_PARAMS.zoom=c.zoom_pct;
 if(c.signal_quality_enabled!==undefined&&c.signal_quality_enabled!==null)
   ECG_PARAMS.quality=!!c.signal_quality_enabled;
 if(c.basic_mode_enabled!==undefined&&c.basic_mode_enabled!==null)
   ECG_PARAMS.basic=!!c.basic_mode_enabled;
 syncParamUI();redraw();
};
$('ecgParamSpeed').onchange=e=>{ECG_PARAMS.speed=parseFloat(e.target.value);persistParams();};
$('ecgParamGain').onchange=e=>{ECG_PARAMS.gain=parseFloat(e.target.value);persistParams();};
$('ecgParamFormat').onchange=e=>{ECG_PARAMS.format=e.target.value;persistParams();};
$('ecgFilterRede').onchange=e=>{ECG_PARAMS.redeHz=parseInt(e.target.value,10);
 ECG_PARAMS.autoFilter=false;persistParams();};
$('ecgFilterMusc').onchange=e=>{ECG_PARAMS.muscularHz=parseInt(e.target.value,10);
 ECG_PARAMS.autoFilter=false;persistParams();};
$('ecgBaseline').onchange=e=>{ECG_PARAMS.baselineHz=parseFloat(e.target.value);persistParams();};
$('ecgNotch').onchange=e=>{ECG_PARAMS.notch=e.target.value==='1';persistParams();};
$('ecgNotchSwitch').onchange=e=>{ECG_PARAMS.notch=e.target.checked;persistParams();};
$('ecgAutoFilter').onchange=e=>{ECG_PARAMS.autoFilter=e.target.checked;
 if(ECG_PARAMS.autoFilter){ECG_PARAMS.redeHz=60;ECG_PARAMS.muscularHz=35;
   ECG_PARAMS.baselineHz=0.05;ECG_PARAMS.notch=true;}
 persistParams();};
$('ecgZoomIn').onclick=()=>setZoom(ECG_PARAMS.zoom+25);
$('ecgZoomLabel').onclick=()=>setZoom(100);
$('ecgGridBtn').onclick=()=>{ECG_PARAMS.grid=!ECG_PARAMS.grid;persistParams();};
$('ecgSearch').onclick=()=>{
 if(DESKTOP){openConfig('avancadas');setTimeout(()=>{const i=$('packageSearch');if(i)i.focus();},80);}
 else{const i=$('client-search');if(i){i.scrollIntoView({behavior:'smooth'});i.focus();}}
};
const cq=$('cfg_signal_quality_enabled');
if(cq)cq.onchange=()=>{ECG_PARAMS.quality=cq.checked;persistParams();};
const sq=$('signal_quality_enabled');
if(sq)sq.addEventListener('change',()=>{ECG_PARAMS.quality=sq.checked;syncParamUI();redraw();});
const bm=$('basic_mode_enabled');
if(bm)bm.addEventListener('change',()=>{ECG_PARAMS.basic=bm.checked;syncParamUI();
 requestAnimationFrame(redraw);});
const cbm=$('cfg_basic_mode_enabled');
if(cbm)cbm.addEventListener('change',()=>{ECG_PARAMS.basic=cbm.checked;syncParamUI();
 requestAnimationFrame(redraw);});
if(!DESKTOP){
 try{const saved=JSON.parse(localStorage.getItem('ecg-params')||'null');
   if(saved)Object.assign(ECG_PARAMS,saved);}catch(e){}
}

/* ---------- paciente/exame/status ---------- */
function patientInfo(){
 if(DESKTOP){
   const p=(typeof patientData!=='undefined')?patientData:{};
   return {name:p.name,id:p.id,birth:p.birth,sex:p.sex,
     doctor:p.requesting_doctor,indication:p.indication,
     number:p.exam_number,at:p.exam_at};
 }
 const v=id=>{const e=$(id);return e?e.value.trim():'';};
 if(!examNumber){examNumber='ECG-'+new Date().toISOString().slice(0,10).replace(/-/g,'')+
   '-'+String(Date.now()).slice(-6);examAt=new Date();}
 return {name:v('p-name'),id:v('p-id'),birth:v('p-birth'),sex:v('p-sex'),
   doctor:v('p-doctor'),indication:v('p-indication'),number:examNumber,at:examAt};
}
function leadsNow(){
 if(DESKTOP)return (typeof liveData!=='undefined')?liveData:null;
 return (typeof liveLeads!=='undefined')?liveLeads:null;
}
function drawMini(){
 const cv=$('ecgMiniTrace');if(!cv)return;
 const ctx=cv.getContext('2d'),w=cv.width,h=cv.height;
 ctx.clearRect(0,0,w,h);
 const leads=leadsNow(),vals=leads?(leads.D2||[]).slice(-1500):[];
 ctx.strokeStyle='rgba(185,206,230,.35)';ctx.lineWidth=1;
 ctx.beginPath();ctx.moveTo(0,h/2);ctx.lineTo(w,h/2);ctx.stroke();
 if(vals.length<2)return;
 const med=median(vals),amp=Math.max(30,percentile(vals,0.995)-med);
 ctx.strokeStyle='#fff';ctx.lineWidth=2;ctx.beginPath();
 vals.forEach((v,i)=>{const x=i/(vals.length-1)*w;
   let y=h/2-(v-med)/amp*(h/2-6);y=Math.max(3,Math.min(h-3,y));
   i?ctx.lineTo(x,y):ctx.moveTo(x,y);});
 ctx.stroke();
}
function renderQuality(){
 if(!ECG_PARAMS.quality)return;
 const q=qualityData;
 const label=$('ecgQLabel'),sub=$('ecgQSub'),check=$('ecgQCheck');
 if(!q){label.textContent='Sem sinal';label.className='ecg-q-label bad';
   sub.textContent='Aguardando o aparelho';check.className='ecg-q-check bad';check.textContent='!';}
 else{
   label.textContent=q.label||'—';
   const cls=q.overall==='bom'?'':q.overall==='atencao'?' warn':' bad';
   label.className='ecg-q-label'+cls;check.className='ecg-q-check'+cls;
   check.textContent=q.overall==='bom'?'✓':'!';
   sub.textContent=q.overall==='bom'?'Sinal estável':(q.message||'');
   const bars=qbar.children,on=Math.round((q.score||0)/5);
   for(let i=0;i<bars.length;i++)bars[i].className=i<on?'on':'';
   $('ecgElectrodes').innerHTML=(q.electrodes||[]).map(e=>
     '<span class="e"><span class="d '+esc(e.status)+'"></span>'+esc(e.name)+'</span>').join('');
   $('ecgQNetwork').textContent=q.network_noise||'Indisponível';
   $('ecgQArtifacts').textContent=q.artifacts||'Indisponível';
   $('ecgQContact').textContent=q.contact||'Indisponível';
 }
}
async function fetchQuality(){
 if(!ECG_PARAMS.quality||ECG_PARAMS.basic)return;
 try{
   const r=await fetch(DESKTOP?'/api/qualidade':'/api/cliente/qualidade',
     {headers:{'X-Piloto':'1'}});
   if(r.ok)qualityData=await r.json();
 }catch(e){}
 renderQuality();
}
function tick(){
 $('ecgClock').textContent=fmtClock(new Date());
 const st=window.__ecgStatus||{};lastStatus=st;
 const state=st.state||(typeof liveState!=='undefined'?liveState:'parado');
 const running=state==='rodando',connecting=state==='conectando';
 const ready=DESKTOP?!!st.ready:(typeof examReady!=='undefined'&&examReady);
 if(running&&!acqStart)acqStart=Date.now();
 if(!running&&!connecting)acqStart=null;
 const devName=st.device_name||'';
 $('ecgDevState').textContent=running?'Dispositivo conectado':
   connecting?'Conectando dispositivo…':state==='erro'?'Dispositivo não encontrado':'Dispositivo desconectado';
 $('ecgDevDot').className='ecg-dot '+(running?'':connecting?'wait':'off');
 $('ecgDevName').textContent=devName?(devName+(st.port?' · '+st.port:'')):'—';
 const doc=st.doctor_name||'';
 const liveTop=window.__ecgLive||{};
 const unit=(st.unit_name||liveTop.unit_name||(typeof me!=='undefined'&&me?me.username:'')||'').trim();
 $('ecgUnitName').textContent=unit?('Unidade: '+unit):'Unidade não configurada';
 $('ecgUnitSub').textContent=unit?'':'Configure o nome da unidade em Configuração';
 // logotipo da unidade no topo, se cadastrado (v0.19.2)
 const logoSet=!!(st.unit_logo_set||liveTop.unit_logo_set);
 const logoVer=st.unit_logo_version||liveTop.unit_logo_version||'';
 const logoImg=$('ecgUnitLogo');
 if(logoImg){
   const want=logoSet?((DESKTOP?'/api/unidade/logo':'/api/cliente/unidade/logo')+'?v='+logoVer):'';
   if(want&&logoImg.dataset.src!==want){logoImg.dataset.src=want;logoImg.src=want;}
   logoImg.style.display=logoSet?'':'none';
   const icon=$('ecgUnitIcon');if(icon)icon.style.display=logoSet?'none':'';
 }
 $('ecgUSB').innerHTML=running?'<span class="ecg-dot"></span>Conectado':
   connecting?'Conectando…':'Desconectado';
 $('ecgDisk').textContent=diskText(st.disk_free_bytes);
 const counts=st.counts_per_mv||0;
 $('ecgCalib').textContent=ECG_PARAMS.gain+' mm/mV '+(counts?'OK':'sem calibração em mV');
 $('ecgVersion').textContent='Software ECG v'+(st.version||'0.16.0');
 $('ecgMode').textContent='Modo: '+(running?'Aquisição contínua':'Parado');
 const p=patientInfo();
 const presentation=document.body.classList.contains('presentation');
 $('ecgPatientName').textContent=presentation?'Oculto (apresentação)':(p.name||'Não cadastrado');
 $('ecgPatientID').textContent=presentation?'--':(p.id||'--');
 $('ecgPatientBirth').textContent=p.birth?p.birth.split('-').reverse().join('/'):'--';
 $('ecgPatientAge').textContent=ageOf(p.birth);
 $('ecgPatientSex').textContent=sexShort(p.sex);
 $('ecgExamNumber').textContent=p.number||'--';
 $('ecgExamAt').textContent=p.at?fmtClock(new Date(p.at)):'--';
 $('ecgReqDoctor').textContent=p.doctor||doc||'--';
 $('ecgIndication').textContent=p.indication||'--';
 $('ecgAcqStatus').textContent=running?(ready?'Em aquisição':'Preparando'):
   connecting?'Conectando':state==='erro'?'Erro':'Parado';
 const recording=DESKTOP?(typeof capturingNow!=='undefined'&&capturingNow):
   (typeof recordingNow!=='undefined'&&recordingNow);
 $('ecgRecLabel').textContent=recording?'Registrando...':running?'Registrando...':'Aguardando';
 $('ecgRecTimer').textContent=fmtDur(acqStart?(Date.now()-acqStart)/1000:0);
 const path=st.output_folder||'';
 $('ecgPath').textContent=DESKTOP?(path?(path.replace(/\\+$/,'')+'\\'+(p.number||'exame')+'.ecgpack'):'—'):
   ((st.unit_name||(typeof me!=='undefined'&&me?me.username:''))+' · exames enviados para a plataforma');
 // FC + medidas
 const m=ecgMeasures(leadsNow(),300);
 let fc=0;
 if(st.heart_rate>0&&ready)fc=Math.round(st.heart_rate);
 else if(m.fc&&ready)fc=m.fc;
 $('ecgFC').textContent=fc||'--';$('ecgFCFooter').textContent=fc||'--';
 $('ecgRhythm').innerHTML='Ritmo: não classificado<br>Regularidade: '+
   (m.regular===null?'--':m.regular?'Regular':'Irregular');
 const set=(id,v,unit)=>{$(id).textContent=(v===null||v===undefined?'--':v)+' '+unit;};
 set('ecgPR',m.pr,'ms');set('ecgQRS',m.qrs,'ms');set('ecgQT',m.qt,'ms');
 set('ecgQTc',m.qtc,'ms');
 $('ecgAxisQRS').textContent=(m.axisQRS===null?'--':m.axisQRS)+'°';
 $('ecgAxisT').textContent=(m.axisT===null?'--':m.axisT)+'°';
 const readyNow=ready&&running;
 $('ecgReadyDot').className='ecg-dot '+(readyNow?'':running||connecting?'wait':'off');
 $('ecgReadyText').textContent=readyNow?'Pronto para registrar':
   running?'Preparando o aparelho':connecting?'Conectando…':'Aguardando aparelho';
 drawMini();
}
syncParamUI();tick();
setInterval(tick,500);
setInterval(fetchQuality,2000);fetchQuality();
window.addEventListener('resize',redraw);
setTimeout(redraw,300);
})();
