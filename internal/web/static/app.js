(()=>{const root=document.documentElement;const saved=localStorage.getItem('so-theme');if(saved==='light')root.dataset.theme='light';document.getElementById('theme')?.addEventListener('click',()=>{root.dataset.theme=root.dataset.theme==='light'?'dark':'light';localStorage.setItem('so-theme',root.dataset.theme)});if(location.pathname==='/'&&document.querySelector('table'))setTimeout(()=>location.reload(),30000)})();

/* Provider-specific fields are progressive enhancements; the server validates selection. */
document.querySelectorAll('select[data-hosting-provider]').forEach(select=>{
 const form=select.closest('form');
 const custom=form?.querySelector('[data-hosting-custom]');
 const input=custom?.querySelector('input');
 if(!custom||!input)return;
 const kind=form.querySelector('select[name="kind"]');
 const hint=form.querySelector('[data-hosting-provider-hint]');
 const loginLabel=form.querySelector('[data-hosting-login-label]');
 const sync=()=>{
  const visible=select.value==='other';
  custom.hidden=!visible;
  input.disabled=!visible;
  input.required=visible;
  const shared=kind?.value==='shared';
  if(loginLabel)loginLabel.textContent=shared&&select.value==='beget'?'Логин Beget (нужен для API)':'Логин (необязательно)';
  if(hint)hint.textContent=shared&&select.value==='beget'?'После создания можно подключить отдельный API-пароль Beget. Ручная дата доступна всегда.':shared&&select.value==='spaceweb'?'SpaceWeb: после создания аккаунта можно подключить Bearer-токен. Ручная дата доступна всегда.':'Для выбранного типа услуги доступен ручной мониторинг.';
 };
 select.addEventListener('change',sync);
 kind?.addEventListener('change',sync);
 sync();
});

/* Hosting dashboard: native details remain usable without JavaScript. */
(()=>{
 const profiles = [...document.querySelectorAll('details[data-hosting-profile]')];
 if(!profiles.length)return;
 const openTarget = ()=>{
  const hash=location.hash.slice(1);
  if(!/^hosting-(account|service)-[0-9]+$/.test(hash))return;
  const target=document.getElementById(hash);
  if(target){const profile=target.closest('details[data-hosting-profile]');if(profile)profile.open=true;target.scrollIntoView({block:'start'});}
 };
 document.querySelectorAll('a[href^="#hosting-account-"]').forEach(link=>{
  link.addEventListener('click',()=>{
   const target=profiles.find(profile=>'#'+profile.id===link.hash);
   if(target)target.open=true;
  });
 });
 document.querySelector('[data-hosting-expand]')?.addEventListener('click',()=>profiles.forEach(profile=>profile.open=true));
 document.querySelector('[data-hosting-collapse]')?.addEventListener('click',()=>profiles.forEach(profile=>profile.open=false));
 window.addEventListener('hashchange',openTarget);
 openTarget();
})();

document.querySelector('[data-hosting-create-link]')?.addEventListener('click',()=>{
 const form=document.getElementById('hosting-create-account');
 if(form)form.open=true;
});
if(location.hash==='#hosting-create-account'){
 const form=document.getElementById('hosting-create-account');
 if(form)form.open=true;
}

/* Read-only progress polling; leave the result table and forms untouched. */
(()=>{
 const root=document.querySelector('[data-page-progress-url]');
 if(!root)return;
 const status=root.querySelector('[data-progress-status]');
 if(!status)return;
 status.hidden=false;
 let running=false;
 const set=(selector,text)=>{const el=document.querySelector(selector);if(el)el.textContent=text;};
 const bar=(key,n,total,suffix='')=>{
  const percent=total>0?(100*n/total).toFixed(1):'0';
  set('[data-progress-text="'+key+'"]',n+' / '+total+suffix);
  set('[data-progress-percent="'+key+'"]',percent+'%');
  const el=document.querySelector('[data-progress-bar="'+key+'"]');
  if(el){el.max=Math.max(1,total);el.value=n;el.textContent=percent+'%';}
 };
 const refresh=async()=>{
  if(document.hidden||running)return;
  running=true;
  const controller=new AbortController();
  const timeout=setTimeout(()=>controller.abort(),10000);
  try{
   const response=await fetch(root.dataset.pageProgressUrl,{credentials:'same-origin',cache:'no-store',redirect:'error',signal:controller.signal});
   if(!response.ok||!response.headers.get('content-type')?.includes('application/json'))throw Error('progress unavailable');
   const d=await response.json();
   bar('checked',d.Checked,d.Total,' страниц');
   bar('known',d.Known,d.Total,' страниц');
   for(const [key,value] of Object.entries({missing:d.Missing,unknown:d.UnknownChecked,unchecked:d.Unchecked}))set('[data-progress-count="'+key+'"]',value);
   const m=d.Manual;
   const panel=document.querySelector('[data-manual-progress]');
   if(panel)panel.hidden=!m.StartedAt;
   if(m.StartedAt){
    bar('manual',Math.min(m.Total,m.Completed+m.Skipped),m.Total);
    set('[data-manual-state]',(m.Paused?'Приостановлен':m.Pending>0?'Выполняется':'Завершён')+' · Начало (UTC): '+m.StartedAt+(m.FinishedAt?' · Завершение: '+m.FinishedAt:''));
    set('[data-manual-counts]','Обработано: '+m.Completed+' · В очереди: '+m.Pending+' · Пропущено: '+m.Skipped);
   }
   const form=document.querySelector('[data-progress-recrawl-form]');
   const unavailable=document.querySelector('[data-progress-unavailable]');
   if(form)form.hidden=!d.ManualAllowed;
   if(unavailable)unavailable.hidden=d.ManualAllowed;
   const button=document.querySelector('[data-progress-recrawl]');
   if(button)button.disabled=!d.ManualAllowed||(m.FullSite&&m.Pending>0);
   status.textContent='Прогресс обновлён: '+new Date().toLocaleTimeString('ru-RU')+' · Таблица и счётчики замечаний обновляются вручную';
  }catch{
   status.textContent='Не удалось обновить прогресс. Показаны последние доступные данные.';
  }finally{clearTimeout(timeout);running=false;}
 };
 setInterval(refresh,30000);
 document.addEventListener('visibilitychange',()=>{if(!document.hidden)refresh();});
})();
