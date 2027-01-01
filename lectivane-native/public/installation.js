const form = document.querySelector('form');
const pg = document.querySelector('#pg');
const submit = form.querySelector('button');
const alert = form.querySelector('[role=alert]');
const label = submit.textContent;
const allowed = location.protocol === 'https:' || form.dataset.localHttp === 'true';
function refresh() {
  pg.hidden = form.elements.engine.value !== 'postgresql';
  pg.disabled = !allowed || pg.hidden;
  if (pg.hidden) form.elements.password.value = '';
}
form.addEventListener('change', refresh);
refresh();
if (!allowed) {
  alert.textContent = alert.dataset.insecure;
} else {
  document.querySelector('#notice').hidden = window.isSecureContext;
  form.elements.token.disabled = false;
  submit.disabled = false;
}
form.addEventListener('submit',async event=>{
  event.preventDefault();
  if (!allowed || submit.disabled) return;
  submit.disabled = true;
  submit.textContent = submit.dataset.busy;
  alert.textContent = '';
  try {
    const response = await fetch('/api/installation',{
      method:'POST', credentials:'omit', redirect:'error',
      headers:{'Content-Type':'application/json','X-Lectivane':'1'},
      body:JSON.stringify(Object.fromEntries(new FormData(form)))
    });
    const data = await response.json();
    if (response.ok && data.ok) {
      form.reset();
      window.location.replace('/connexion');
      return;
    }
    alert.textContent = data.error || alert.dataset.failure;
  } catch {
    alert.textContent = alert.dataset.failure;
  }
  submit.disabled = false;
  submit.textContent = label;
});
