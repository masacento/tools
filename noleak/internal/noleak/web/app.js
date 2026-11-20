"use strict";
const $ = id => document.getElementById(id);
const token = document.querySelector('meta[name="noleak-token"]').content;
let state, selected, busy = false, polling = false;
const isOpen = f => ['pending', 'held'].includes(f.status);
const current = () => state?.session.findings.find(f => f.id === selected);
function message(text, error = false) {
  $('message').textContent = text;
  $('message').hidden = !text;
  $('message').className = error ? 'error' : '';
}
async function api(path, body) {
  const response = await fetch('/api/' + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: {'X-Noleak-Token': token, 'Content-Type': 'application/json'},
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || '処理に失敗しました');
  return data;
}
async function load() {
  state = await api('state');
  if (!current() || !isOpen(current())) selected = state.session.findings.find(f => f.status === 'pending')?.id;
  render();
}
function render() {
  const fs = state.session.findings, f = current();
  const pending = fs.filter(v => v.status === 'pending').length;
  const held = fs.filter(v => v.status === 'held').length;
  $('review').hidden = !f;
  $('empty').hidden = !!f;
  $('empty-text').textContent = held ? '未処理はありません。保留が' + held + '件あります。' : 'すべて処理しました。';
  $('review-held').hidden = !held;
  $('review-held').disabled = busy;
  if (!f) return;
  $('progress').textContent = '残り' + (pending + held) + '件' + (held ? '（保留' + held + '件）' : '') + (f.status === 'held' ? ' · 保留中' : '');
  $('file-path').textContent = (f.source_file || f.path) + ':' + f.line;
  $('file-path').title = f.source_path || f.path;
  $('secret').textContent = f.secret || '値がありません';
  $('secret-name').textContent = f.analysis?.name || f.secret_name || f.rule;
  $('record-meta').textContent = '日付: ' + (f.note_date || '—') + ' · タイトル: ' + (f.document_title || '—');
  $('context').textContent = f.context || '';
  $('context-wrap').hidden = !f.context;
  $('blocked').hidden = !f.blocked;
  $('blocked').textContent = f.blocked || '';
  $('analysis').hidden = !f.analysis;
  if (f.analysis) {
    const a = f.analysis, memo = state.memos?.[f.id];
    $('memo-title').textContent = memo?.title || a.name || f.secret_name || f.rule;
    $('memo-date').textContent = '日付: ' + (memo?.date || f.note_date || '—');
    $('memo-source').textContent = '元ファイル: ' + (f.source_path || f.path);
    $('memo-content').textContent = memo?.content || '';
    $('memo-target').textContent = memo?.path ? '保存先: ' + state.config.data + '/' + memo.path : '';
    $('explanation').textContent = memo?.description || a.explanation;
    $('verdict').textContent = ({secret: 'secretの可能性', likely_dummy: 'ダミーの可能性', uncertain: '判断保留'})[a.verdict] + ' · ' + ({archive: '退避を推奨', discard: '削除を推奨', review: '要確認'})[a.recommendation];
  }
  $('analysis-status').hidden = !!f.analysis;
  $('analysis-status').textContent = f.analysis_status === 'error' ? '判定できませんでした。' + (f.analysis_error || '') : f.analysis_status === 'running' ? '判定中…' : '判定待ち…';
  $('analyze').hidden = !!f.analysis || f.analysis_status !== 'error';
  $('analyze').disabled = busy;
  $('archive').disabled = busy || !!f.blocked || !f.analysis;
  $('discard').disabled = busy || !!f.blocked;
  $('hold').disabled = busy;
}
async function work(label, task) {
  if (busy) return;
  busy = true; render(); message(label);
  try { await task(); await load(); }
  catch (e) { message(e.message, true); }
  finally { busy = false; render(); }
}
$('analyze').onclick = () => {
  const id = selected;
  work('再試行を予約中…', async () => { await api('analyze', {id}); message(''); });
};
$('review-held').onclick = () => {
  selected = state.session.findings.find(f => f.status === 'held')?.id; message(''); render();
};
async function decide(action) {
  const f = current();
  if (!f || busy) return;
  work('処理中…', async () => {
    await api('decide', {id: f.id, action, scope: 'secret', note: ''});
    state = await api('state');
    const fs = state.session.findings, old = fs.findIndex(v => v.id === f.id);
    selected = fs.slice(old + 1).find(v => v.status === 'pending')?.id || fs.find(v => v.status === 'pending')?.id;
    if (!selected && f.status === 'held') selected = fs.find(v => v.id !== f.id && v.status === 'held')?.id;
    message(action === 'archive' ? '表示したメモを保存・照合し、削除しました。' : action === 'discard' ? '削除しました。' : '保留にしました。');
  });
}
for (const action of ['archive', 'discard', 'hold']) $(action).onclick = () => decide(action);
load().catch(e => message(e.message, true));
setInterval(async () => {
  if (busy || polling || !state) return;
  polling = true;
  try {
    const next = await api('state');
    if (!busy) {
      state = next;
      if (!current() || !isOpen(current())) selected = state.session.findings.find(f => f.status === 'pending')?.id;
      render();
    }
  } catch (_) { /* Keep the current item visible during a short disconnection. */ }
  finally { polling = false; }
}, 1200);
