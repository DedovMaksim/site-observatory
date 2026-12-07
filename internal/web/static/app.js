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
