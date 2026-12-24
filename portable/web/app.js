'use strict';

const incoming = location.hash.slice(1);
if (location.hash) history.replaceState(null, '', location.pathname + location.search);
let token = incoming;
try {
  if (incoming) sessionStorage.setItem('androidpad-session', incoming);
  else token = sessionStorage.getItem('androidpad-session') || '';
} catch { /* The launch URL still works if the browser disables storage. */ }

const $ = id => document.getElementById(id);
const button = action => document.querySelector('[data-action="' + action + '"]');
const statusLabels = {off:'已关机', starting:'正在启动', running:'运行中', blocked:'被占用'};
const phaseLabels = {checking:'正在检查', consent:'首次设置', installing:'正在安装', error:'需要处理'};
const phases = ['checking','consent','installing','error','ready'];
const primaryID = 'AndroidPad_1';
const sheet = $('sheet');
const accept = $('accept');
let state = {phase:'checking', devices:[], packages:[]};
let selection = '', pending = '', offline = false, timer, toastTimer, poll, generation = 0;
let catalog = null, deviceList = null, dialogAction = null;

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}
function icon(id, className = 'icon') {
  const make = tag => document.createElementNS('http://www.w3.org/2000/svg', tag);
  const svg = make('svg'), use = make('use');
  svg.setAttribute('class', className);
  svg.setAttribute('aria-hidden', 'true');
  use.setAttribute('href', '#' + id);
  svg.append(use);
  return svg;
}
function text(id, value) {
  if ($(id).textContent !== value) $(id).textContent = value;
}
function bytes(n) {
  const size = Math.max(Number(n) || 0, 0);
  const unit = Math.min(3, Math.max(0, Math.floor(Math.log10(size) / 3)));
  return (size / Math.pow(1000, unit)).toLocaleString('zh-CN', {maximumFractionDigits:unit > 1 ? 2 : 0}) +
    ' ' + ['B', 'KB', 'MB', 'GB'][unit];
}
function message(value, error = false) {
  clearTimeout(toastTimer);
  text('toast', value);
  $('toast').classList.toggle('failure', error);
  $('toast').hidden = false;
  toastTimer = setTimeout(() => { $('toast').hidden = true; }, error ? 7500 : 3000);
}
function selected() { return state.devices.find(d => d.id === selection); }
function title(device) { return device.name || device.id; }
function deviceStatus(device) { return statusLabels[device.state] || '状态未知'; }
function canStop(device) {
  return device?.state === 'running' || (device?.state === 'starting' && !!device.serial);
}

function showPackages() {
  const packages = state.packages;
  const signature = JSON.stringify(packages);
  const size = packages.reduce((sum, p) => sum + (Number(p.size) || 0), 0);
  text('total', '共需下载 ' + bytes(size || state.total));
  if (signature === catalog) return;
  if (sheet.open) sheet.close();
  catalog = signature;
  accept.checked = false;
  const list = $('packages'), licenses = $('licenses');
  list.replaceChildren();
  licenses.replaceChildren();
  const agreed = new Map();
  const valid = packages.length > 0 && packages.every(p => p.licenseText?.trim());
  accept.disabled = !valid;
  for (const p of packages) {
    const row = element('li');
    const kind = p.key + ' ' + p.title;
    const glyph = /tools/i.test(kind) ? 'terminal' : /emulator/i.test(kind) ? 'mobile' : 'package';
    const info = element('div', 'package-info');
    info.append(element('strong', '', p.title || p.key || 'Android 组件'));
    if (p.version) info.append(element('small', '', '版本 ' + p.version));
    row.append(icon(glyph, 'icon badge ' + glyph), info, element('span', 'size', bytes(p.size)));
    list.append(row);
    if (!p.licenseText) continue;
    const key = JSON.stringify([p.licenseID, p.licenseText]);
    if (!agreed.has(key)) agreed.set(key, {id:p.licenseID, body:p.licenseText, names:[]});
    agreed.get(key).names.push(p.title || p.key);
  }
  for (const item of agreed.values()) {
    const link = element('button','license');
    const label = item.id ? '阅读 ' + item.id : '阅读 Google 许可协议';
    link.append(icon('file'), element('span','',label), icon('arrow'));
    link.title = item.names.join('、');
    link.addEventListener('click', () => showDialog('license', null, item));
    licenses.append(link);
  }
  if (!valid) licenses.append(element('p','warning', '未取得完整的组件清单和许可协议，请刷新后重试。'));
}

function showDevices() {
  const devices = state.devices;
  const count = devices.filter(d => d.state === 'running').length;
  text('counts', devices.length + ' 台设备 · ' + count + ' 台运行中');
  if (!selected()) selection = devices[0]?.id || '';
  const stamp = JSON.stringify(devices.map(d => [d.id, d.name, d.state]));
  const nav = $('devices');
  if (stamp !== deviceList) {
    deviceList = stamp;
    const focused = nav.contains(document.activeElement) ? document.activeElement.dataset.id : '';
    const position = nav.scrollTop;
    const rows = devices.map(d => {
      const item = element('button', 'device');
      item.dataset.id = d.id;
      item.dataset.state = d.state;
      item.title = title(d);
      const info = element('span', 'device-info');
      const name = element('strong', '', title(d));
      const detail = element('small','',deviceStatus(d));
      detail.prepend(element('i'));
      info.append(name, detail);
      item.append(icon('phone','thumb'), info);
      if (d.id === primaryID) {
        const star = element('span','star','★');
        star.title = '主设备';
        star.setAttribute('aria-label','主设备');
        item.append(star);
      }
      item.addEventListener('click', () => { selection = d.id; paint(); });
      return item;
    });
    nav.replaceChildren(...rows);
    nav.scrollTop = position;
    if (focused) rows.find(r => r.dataset.id === focused)?.focus({preventScroll:true});
  }
  for (const item of nav.children) item.setAttribute('aria-pressed', String(item.dataset.id === selection));
}

function paint() {
  const {phase, devices, busy} = state;
  const ready = phase === 'ready', consent = phase === 'consent';
  const installing = phase === 'installing', error = phase === 'error';
  const blocked = !!pending || offline || !!busy;
  $('shell').classList.toggle('manager', ready);
  $('side').hidden = !ready;
  $('setup').hidden = !consent;
  $('task').hidden = ready || consent;
  $('manage').hidden = !ready || !devices.length;
  $('empty').hidden = !ready || !!devices.length;
  $('refresh-state').disabled = !!pending || offline;
  $('hero').dataset.phase = phase;
  if (ready) showDevices();
  const d = selected();
  let heading = '', subtitle = '', statusText = '';
  if (ready) {
    heading = d ? title(d) : '添加第一台设备';
    statusText = d ? deviceStatus(d) : '环境已就绪';
    subtitle = d ? 'Android 模拟器  ·  Google Play' : '安卓启动台';
    text('serial', d?.serial || '');
    const warning = state.detail || d?.message || '';
    $('notice').hidden = !warning;
    text('notice', warning);
    const notes = {
      running:'模拟器已在独立窗口运行',
      starting:'正在等待 Android 启动…',
      off:'启动后会打开独立窗口',
      blocked:'设备被占用，请检查其他模拟器窗口'
    };
    text('note', notes[d?.state] || '');
    button('startAll').disabled = blocked || !devices.some(device => device.state === 'off');
    button('stopAll').disabled = blocked || !devices.some(canStop);
    for (const b of document.querySelectorAll('[data-action="create"]')) b.disabled = blocked;
    for (const key of ['play','chat']) {
      button(key).disabled = blocked || d?.state !== 'running';
      button(key).title = d?.state !== 'running' ? '请先启动设备并等待 Android 就绪' :
        key === 'chat' ? '未安装时打开 Google Play 应用详情页' : '打开 Google Play';
    }
    button('rename').disabled = blocked || !d;
    button('remove').disabled = blocked || d?.id === primaryID || !!d?.removeBlocked || d?.state !== 'off';
    button('remove').title = d?.id === primaryID ? '主设备不能移除' : d?.removeBlocked ? '请先确认离线设备状态' : d?.state === 'off' ? '移除设备' : '请先关机';
  } else {
    statusText = phaseLabels[phase];
    heading = consent ? (state.title || '准备安卓环境') :
      installing ? '正在安装安卓环境' : error ? '安装需要处理' : '检查安卓环境';
    subtitle = consent ? (state.detail || '从 Google 官方仓库下载缺少的组件。') :
      installing ? '请保持启动台和本地服务运行。' :
      error ? '请检查下方提示，然后重试。' : '正在读取本机组件信息…';
    if (consent) {
      showPackages();
      button('install').disabled = blocked || accept.disabled || !accept.checked;
    } else {
      accept.checked = false;
      catalog = null;
      text('step', state.title || (error ? '无法完成安装' : statusText));
      text('detail', state.detail || (error ? '请检查网络和磁盘空间。' : ''));
      const meter = $('meter');
      meter.hidden = error;
      const total = Number(state.total), done = Math.max(0, Number(state.done) || 0);
      if (installing && total > 0) {
        meter.max = total;
        meter.value = Math.min(done,total);
        text('percent', bytes(done) + ' / ' + bytes(total) + '  ·  ' + Math.floor(100*meter.value/total) + '%');
      } else {
        meter.removeAttribute('value');
        text('percent', '');
      }
      button('retry').hidden = !error;
      button('retry').disabled = blocked;
      button('cancel').hidden = !installing;
      button('cancel').disabled = !!pending || offline;
    }
  }
  const launch = $('launch');
  launch.hidden = !ready || !d;
  if (ready && d) {
    const action = canStop(d) ? 'stop' : 'start';
    const label = canStop(d) ? '关机' : {off:'启动模拟器',starting:'正在启动',blocked:'被占用'}[d.state] || '暂不可用';
    if (launch.textContent !== label) launch.replaceChildren(icon(action === 'stop' ? 'power' : 'play'), label);
    launch.dataset.action = action;
    launch.disabled = blocked || (d.state !== 'off' && !canStop(d));
  }
  text('state-label', statusText);
  $('state').dataset.state = ready ? d?.state || 'ready' : phase;
  text('title', heading);
  $('title').title = heading;
  text('subtitle', subtitle);
  if (sheet.open && dialogAction && dialogAction.kind !== 'license') {
    $('confirm').disabled = blocked || !ready;
    const {kind, id} = dialogAction;
    const target = devices.find(device => device.id === id);
    if (!ready || (id && !target) || (kind === 'remove' && (target?.removeBlocked || target?.state !== 'off')) ||
        (kind === 'stop' && !canStop(target)) || (kind === 'stopAll' && !devices.some(canStop))) sheet.close();
  } else if (sheet.open && !consent) sheet.close();
}

function showDialog(kind, device, license) {
  const name = device ? title(device) : '';
  const editing = kind === 'create' || kind === 'rename';
  const reading = kind === 'license';
  const labels = {
    create:['新建设备', '给这台安卓设备起一个名称。', '新建'],
    rename:['重命名设备', '请输入新的设备名称。', '保存'],
    remove:['移除“' + name + '”？', '此设备会从列表移除，配置和数据盘将移到本机 AndroidPad-Recovery 恢复目录。', '移除'],
    stop:['关闭“' + name + '”？', '模拟器窗口将关闭，未保存的操作可能丢失。', '关机'],
    stopAll:['关闭全部设备？', '将关闭所有正在运行的模拟器，未保存的操作可能丢失。', '全部关机'],
    license:[license?.id || 'Google 许可协议', license?.names.join('、'), '知道了']
  };
  const [heading, prompt, confirm] = labels[kind];
  dialogAction = {kind, id:device?.id || ''};
  text('sheet-title', heading);
  text('prompt', prompt);
  text('confirm', confirm);
  const input = $('device-name');
  input.hidden = !editing;
  input.required = editing;
  input.value = kind === 'rename' ? name : '';
  input.setCustomValidity('');
  $('terms').hidden = !reading;
  text('terms', license?.body || '');
  $('dismiss').hidden = reading;
  $('confirm').disabled = false;
  $('confirm').classList.toggle('danger', !editing && !reading);
  sheet.classList.toggle('reading', reading);
  sheet.showModal();
  if (editing) { input.focus(); input.select(); }
  else if (reading) { $('terms').scrollTop = 0; $('terms').focus(); }
  else $('dismiss').focus();
}
$('device-name').addEventListener('input', () => $('device-name').setCustomValidity(''));
$('dismiss').addEventListener('click', () => sheet.close());
$('form').addEventListener('submit', event => {
  event.preventDefault();
  const {kind,id} = dialogAction;
  const name = $('device-name').value.trim();
  if ((kind === 'create' || kind === 'rename') && !name) {
    $('device-name').setCustomValidity('请输入设备名称。');
    $('device-name').reportValidity();
    return;
  }
  sheet.close();
  if (kind !== 'license') send(kind,id,name);
});
$('devices').addEventListener('keydown', event => {
  const items = Array.from($('devices').children);
  const index = items.indexOf(event.target);
  if (index < 0 || !['ArrowUp','ArrowDown','Home','End'].includes(event.key)) return;
  event.preventDefault();
  const next = {ArrowUp:index-1, ArrowDown:index+1, Home:0, End:items.length-1}[event.key];
  const item = items[Math.max(0,Math.min(items.length-1,next))];
  item.focus();
  item.click();
});
accept.addEventListener('change', paint);
$('shell').addEventListener('click', event => {
  const control = event.target.closest('[data-action]');
  if (!control || control.disabled || offline || pending) return;
  const action = control.dataset.action;
  const d = ['rename','remove','stop','play','chat','start'].includes(action) ? selected() : null;
  if (action === 'remove' && (!d || d.id === primaryID || d.removeBlocked || d.state !== 'off')) return;
  if (['create','rename','remove','stop','stopAll'].includes(action)) showDialog(action,d);
  else send(action,d?.id || '');
});

async function api(path, options) {
  const response = await fetch('/api/' + path, {
    cache: 'no-store', credentials:'omit', redirect:'error',
    headers: {'X-AndroidPad':token, 'Content-Type':'application/json'},
    ...options
  });
  if (response.status === 401 || response.status === 403) throw new Error('启动台会话已过期，请从本地服务重新打开。');
  const body = await response.json();
  if (!response.ok || body.error) throw new Error(body.error || '本地服务返回错误，请重试。');
  return body;
}
function connection(error) {
  offline = !!error;
  $('offline').hidden = !offline;
  text('connection', error || '');
  $('reconnect').hidden = !token;
}
async function refresh() {
  clearTimeout(timer);
  if (!token) {
    connection('缺少启动凭据，请从本机的安卓启动台重新打开。');
    paint();
    return;
  }
  if (pending) return;
  const current = ++generation;
  poll?.abort();
  const controller = new AbortController();
  poll = controller;
  const timeout = setTimeout(() => controller.abort(), 10000);
  try {
    const data = await api('state', {signal:controller.signal});
    if (current !== generation) return;
    if (!phases.includes(data.phase)) throw new Error('无法识别服务状态。');
    connection('');
    const fresh = Array.isArray(data.devices) ? data.devices.filter(d => d?.id) : [];
    if (pendingCreate) {
      const created = fresh.find(d => !pendingCreate.has(d.id));
      if (created) { selection = created.id; pendingCreate = null; }
    }
    state = {...data, devices:fresh, packages:Array.isArray(data.packages) ? data.packages.filter(Boolean) : []};
    paint();
  } catch (err) {
    if (current !== generation) return;
    connection(err instanceof TypeError || err instanceof DOMException || err instanceof SyntaxError ?
      '与本地服务的连接已中断。请确认安卓启动台仍在运行。' : err.message);
    paint();
  } finally {
    clearTimeout(timeout);
    if (current === generation) {
      poll = null;
      timer = setTimeout(refresh, offline || state.phase === 'ready' ? 3000 : 1000);
    }
  }
}
let pendingCreate = null;
const feedback = {
  install:'已提交安装请求', cancel:'已请求取消安装', retry:'正在重新检查',
  start:'正在启动模拟器', stop:'已请求关机', play:'已请求打开 Google Play', chat:'已请求打开 ChatGPT',
  create:'已新建设备', remove:'已移除设备', rename:'已保存设备名称', startAll:'已请求全部启动', stopAll:'已请求全部关机'
};
async function send(action, id = '', name = '') {
  if (pending || offline || (state.busy && action !== 'cancel')) return;
  const accepted = action === 'install' && !accept.disabled && accept.checked && state.phase === 'consent';
  if (action === 'install' && !accepted) return;
  ++generation;
  poll?.abort();
  clearTimeout(timer);
  pending = action;
  if (action === 'create') pendingCreate = new Set(state.devices.map(d => d.id));
  paint();
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 120000);
  const indicator = setTimeout(() => message('正在处理，请稍候…'), 700);
  try {
    const result = await api('action', {method:'POST',body:JSON.stringify({action,id,name,accepted}),signal:controller.signal});
    if (result.ok !== true) throw new Error('服务未确认操作，请刷新状态。');
    message(feedback[action]);
  } catch (err) {
    if (action === 'create') pendingCreate = null;
    message(err instanceof TypeError || err instanceof DOMException || err instanceof SyntaxError ?
      '未收到本地服务确认，请刷新状态后再试。' : err.message, true);
  } finally {
    clearTimeout(indicator);
    clearTimeout(timeout);
    pending = '';
    refresh();
  }
}
$('refresh-state').addEventListener('click', refresh);
$('reconnect').addEventListener('click', refresh);
refresh();
