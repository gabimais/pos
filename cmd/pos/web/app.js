const $ = (selector) => document.querySelector(selector);

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {'Content-Type':'application/json', ...(options.headers || {})}
  });
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error?.message || 'Não foi possível concluir a operação.');
  return data;
}

function centsFromDisplay(value) {
  const normalized = String(value).replace(/\./g,'').replace(',','.');
  const number = Number(normalized);
  return Number.isFinite(number) ? Math.round(number * 100) : 0;
}

function formatCurrency(cents) {
  return new Intl.NumberFormat('pt-BR',{style:'currency',currency:'BRL'}).format(cents/100);
}

const cart = [];

function renderCart() {
  const body = $('#cart-body');
  if (!body) return;
  if (!cart.length) {
    body.innerHTML = '<tr><td colspan="5" class="empty">Nenhum produto na venda.</td></tr>';
  } else {
    body.innerHTML = cart.map((item,index) => `
      <tr>
        <td>${item.name}<br><small>${item.sku}</small></td>
        <td><input data-index="${index}" class="quantity-input" type="number" min="0.001" step="0.001" value="${item.quantity_milli/1000}"></td>
        <td class="money">${formatCurrency(item.price_cents)}</td>
        <td class="money">${formatCurrency(item.price_cents * item.quantity_milli / 1000 - item.discount_cents)}</td>
        <td><button type="button" class="link-button remove-item" data-index="${index}">Remover</button></td>
      </tr>`).join('');
  }
  let subtotal = 0, discount = 0;
  for (const item of cart) {
    subtotal += item.price_cents * item.quantity_milli / 1000;
    discount += item.discount_cents || 0;
  }
  $('#subtotal').textContent = formatCurrency(subtotal);
  $('#discount').textContent = formatCurrency(discount);
  $('#grand-total').textContent = formatCurrency(subtotal-discount);
  $('#payment-button').disabled = cart.length === 0;
  $('#payment-button').textContent = cart.length ? 'Pagamento (F4)' : 'Aguardando itens';
  $('#hold-button').disabled = cart.length === 0;
  document.querySelectorAll('.quantity-input').forEach(input => input.addEventListener('change', (event) => {
    const index = Number(event.target.dataset.index);
    cart[index].quantity_milli = Math.max(1, Math.round(Number(event.target.value) * 1000));
    renderCart();
  }));
  document.querySelectorAll('.remove-item').forEach(button => button.addEventListener('click', (event) => {
    cart.splice(Number(event.target.dataset.index),1);
    renderCart();
  }));
}

async function searchProduct(query) {
  const data = await api(`/api/v1/products?q=${encodeURIComponent(query)}`);
  const results = $('#product-results');
  if (!results) return;
  results.innerHTML = data.items.length ? data.items.map(item => `
    <button type="button" class="product-result" data-id="${item.id}" data-name="${item.name}" data-sku="${item.sku}" data-price="${item.price_cents}">
      <span>${item.name}</span><strong class="money">${formatCurrency(item.price_cents)}</strong>
    </button>`).join('') : '<div class="empty">Nenhum produto encontrado.</div>';
  document.querySelectorAll('.product-result').forEach(button => button.addEventListener('click', () => {
    const existing = cart.find(item => item.id === Number(button.dataset.id));
    if (existing) existing.quantity_milli += 1000;
    else cart.push({id:Number(button.dataset.id),name:button.dataset.name,sku:button.dataset.sku,price_cents:Number(button.dataset.price),quantity_milli:1000,discount_cents:0});
    results.innerHTML = '';
    $('#product-query').value = '';
    renderCart();
  }));
}

const barcodeForm = $('#barcode-form');
if (barcodeForm) barcodeForm.addEventListener('submit', async (event) => {
  event.preventEventDefault?.();
  event.preventDefault();
  await searchProduct($('#product-query').value);
});

document.addEventListener('keydown', (event) => {
  if (event.key === 'F2') { event.preventDefault(); $('#product-query')?.focus(); }
  if (event.key === 'F4') { event.preventDefault(); if (!$('#payment-button')?.disabled) $('#payment-dialog')?.showModal(); }
  if (event.key === 'F8') { event.preventDefault(); $('#hold-button')?.click(); }
  if (event.key === 'Escape') document.querySelectorAll('dialog[open]').forEach(dialog => dialog.close());
});

$('#payment-button')?.addEventListener('click', () => {
  const subtotal = cart.reduce((sum,item) => sum + item.price_cents * item.quantity_milli / 1000 - item.discount_cents,0);
  $('#payment-total').textContent = formatCurrency(subtotal);
  $('#payment-dialog').showModal();
});

$('#payment-method')?.addEventListener('change', (event) => {
  const cash = event.target.value === 'cash';
  $('#received-label').hidden = !cash;
  $('#reference-label').hidden = cash;
  $('#received').value = cash ? '' : '';
});

$('#received')?.addEventListener('input', () => {
  const totalText = $('#payment-total').textContent;
  const total = centsFromDisplay(totalText.replace('R$','').trim());
  const received = centsFromDisplay($('#received').value);
  $('#change').textContent = `Troco: ${formatCurrency(Math.max(0,received-total))}`;
});

$('#hold-button')?.addEventListener('click', async () => {
  try {
    const sale = await api('/api/v1/sales',{method:'POST',body:JSON.stringify({items:cart.map(item => ({product_id:item.id,quantity_milli:item.quantity_milli,discount_cents:item.discount_cents}))})});
    await api(`/api/v1/sales/${sale.id}/hold`,{method:'POST',body:'{}'});
    alert('Venda suspensa.');
    cart.splice(0);
    renderCart();
  } catch (error) { alert(error.message); }
});

$('#complete-payment')?.addEventListener('click', async (event) => {
  event.preventDefault();
  try {
    const sale = await api('/api/v1/sales',{method:'POST',body:JSON.stringify({items:cart.map(item => ({product_id:item.id,quantity_milli:item.quantity_milli,discount_cents:item.discount_cents}))})});
    const method = $('#payment-method').value;
    const amount = method === 'cash' ? centsFromDisplay($('#received').value) : sale.total_cents;
    if (method === 'cash' && amount < sale.total_cents) throw new Error('O valor recebido é insuficiente.');
    const completed = await api(`/api/v1/sales/${sale.id}/complete`,{method:'POST',body:JSON.stringify({method,amount_cents:amount,reference:$('#payment-reference').value})});
    $('#payment-dialog').close();
    alert(completed.change_cents ? `Venda concluída. Troco: ${formatCurrency(completed.change_cents)}` : 'Venda concluída.');
    cart.splice(0);
    renderCart();
  } catch (error) {
    alert(error.message);
  }
});

$('#register-open-form')?.addEventListener('submit', async (event) => {
  event.preventDefault();
  const form = new FormData(event.target);
  try {
    await api('/api/v1/registers/open',{method:'POST',body:JSON.stringify({name:form.get('name'),opening_cents:centsFromDisplay(form.get('opening'))})});
    location.reload();
  } catch (error) { alert(error.message); }
});

$('#register-close')?.addEventListener('click', async () => {
  const actual = prompt('Valor contado no caixa (R$):','0,00');
  if (actual === null) return;
  try {
    const result = await api('/api/v1/registers/close',{method:'POST',body:JSON.stringify({actual_cents:centsFromDisplay(actual)})});
    alert(`Fechamento concluído. Diferença: ${formatCurrency(result.discrepancy_cents)}`);
    location.reload();
  } catch (error) { alert(error.message); }
});

const productForm = $('#product-form');
productForm?.addEventListener('submit', async (event) => {
  event.preventDefault();
  const form = new FormData(productForm);
  const price = String(form.get('price')).replace('R$','').trim();
  try {
    await api('/api/v1/products',{method:'POST',body:JSON.stringify({name:form.get('name'),sku:form.get('sku'),barcode:form.get('barcode'),unit:form.get('unit'),price,stock:form.get('stock')})});
    location.reload();
  } catch (error) { alert(error.message); }
});
