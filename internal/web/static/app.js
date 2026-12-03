(()=>{const root=document.documentElement;const saved=localStorage.getItem('so-theme');if(saved==='light')root.dataset.theme='light';document.getElementById('theme')?.addEventListener('click',()=>{root.dataset.theme=root.dataset.theme==='light'?'dark':'light';localStorage.setItem('so-theme',root.dataset.theme)});if(location.pathname==='/'&&document.querySelector('table'))setTimeout(()=>location.reload(),30000)})();

/* Provider-specific fields are progressive enhancements; the server validates selection. */
document.querySelectorAll('select[data-hosting-provider]').forEach(select=>{
 const form=select.closest('form');
 const custom=form?.querySelector('[data-hosting-custom]');
 const input=custom?.querySelector('input');
 if(!custom||!input)return;
 const sync=()=>{
  const visible=select.value==='other';
  custom.hidden=!visible;
  input.disabled=!visible;
  input.required=visible;
 };
 select.addEventListener('change',sync);
 sync();
});
