const API = {
  async listCandidates() {
    const res = await fetch('/api/candidates');
    return res.json();
  },
  async getCandidate(id) {
    const res = await fetch('/api/candidates/' + encodeURIComponent(id));
    if (!res.ok) throw new Error((await res.json()).error);
    return res.json();
  },
  async createCandidate(rawContent, source) {
    const res = await fetch('/api/candidates', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ raw_content: rawContent, source }),
    });
    return unwrap(res);
  },
  async uploadVersion(id, rawContent, source) {
    const res = await fetch(`/api/candidates/${encodeURIComponent(id)}/versions`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ raw_content: rawContent, source }),
    });
    return unwrap(res);
  },
  async decide(id, payload) {
    const res = await fetch(`/api/candidates/${encodeURIComponent(id)}/decisions`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return unwrap(res);
  },
  async rollback(id, payload) {
    const res = await fetch(`/api/candidates/${encodeURIComponent(id)}/rollback`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return unwrap(res);
  },
};

async function unwrap(res) {
	const body = await res.json();
	if (!res.ok) {
	  const err = new Error(body.error || '请求失败');
	  err.status = res.status;
	  err.body = body;
	  throw err;
	}
	return body;
}

const FIELD_LABELS = {
  name: '姓名', email: '邮箱', phone: '电话', headline: '求职意向',
  location: '所在地', skills: '技能', summary: '个人简介', experience: '工作经历',
};
const FIELD_ORDER = Object.keys(FIELD_LABELS);
const STATUS_LABELS = {
  pending: '待确认', accepted: '已采纳', rejected: '已拒绝', conflict: '冲突',
};
const ACTION_LABELS = {
  init: '初始导入', upload: '新版上传', accept: '采纳',
  reject: '拒绝', rollback: '回退', conflict: '冲突拦截',
};

function esc(text) {
  return String(text ?? '').replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

function fmtTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n) => String(n).padStart(2, '0');
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

function toast(message, kind) {
  const el = document.getElementById('toast');
  el.textContent = message;
  el.className = kind || '';
  clearTimeout(toast._timer);
  toast._timer = setTimeout(() => el.classList.add('hidden'), 6000);
}
