const form = document.querySelector('form');
const pg = document.querySelector('#pg');
const submit = form.querySelector('button');
const alert = form.querySelector('[role=alert]');
const label = submit.textContent;
function refresh() {
  pg.hidden = pg.disabled = form.elements.engine.value !== 'postgresql';
  if (pg.hidden) form.elements.password.value = '';
}
form.addEventListener('change', refresh);
refresh();
if (!window.isSecureContext) {
  alert.textContent = alert.dataset.insecure;
  for (const field of form.querySelectorAll('input')) field.disabled = true;
} else {
  submit.disabled = false;
}
form.addEventListener('submit',async event=>{
  event.preventDefault();
  if (submit.disabled) return;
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
