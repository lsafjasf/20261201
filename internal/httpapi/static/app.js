const state = { courses: [], learners: [], materials: [], view: null };

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (res.status === 204) return null;
  const body = await res.json();
  if (!res.ok) throw Object.assign(new Error(body.error || "请求失败"), { body, status: res.status });
  return body;
}

function currentSelection() {
  return {
    courseId: $("courseSelect").value,
    version: $("versionSelect").value,
    learnerId: $("learnerSelect").value,
  };
}

async function loadAll() {
  [state.courses, state.learners, state.materials] = await Promise.all([
    api("/api/courses"),
    api("/api/learners"),
    api("/api/materials"),
  ]);
  fillSelect($("courseSelect"), state.courses.map((c) => ({ value: c.id, label: c.name })));
  fillSelect($("learnerSelect"), state.learners.map((l) => ({ value: l.id, label: l.name })));
  fillVersions();
  renderMaterials();
}

function fillSelect(select, options) {
  select.innerHTML = options.map((o) => `<option value="${o.value}">${escapeHtml(o.label)}</option>`).join("");
}

function fillVersions() {
  const course = state.courses.find((c) => c.id === $("courseSelect").value);
  const versions = course ? Object.values(course.versions) : [];
  fillSelect($("versionSelect"), versions.map((v) => ({ value: v.version, label: `${v.version}（${v.note || ""}）` })));
}

async function loadPath() {
  const { courseId, version, learnerId } = currentSelection();
  if (!courseId || !version) return;
  state.view = await api(`/api/courses/${courseId}/versions/${version}/path?learnerId=${encodeURIComponent(learnerId)}`);
  renderPath();
  renderIssues();
}

function renderPath() {
  const body = $("pathBody");
  const { courseId, version } = currentSelection();
  body.innerHTML = state.view.nodes.map((node, i) => {
    const statusBadge = node.status === "online"
      ? `<span class="badge online">在线</span>`
      : `<span class="badge offline">已下架</span>`;
    const done = node.completed
      ? `<span class="badge done">已完成${node.carriedOver ? "（版本继承）" : ""}</span>`
      : `<button class="secondary" onclick="markComplete('${node.effectiveId || node.materialId}')">标记完成</button>`;
    const suggestion = node.suggestions?.length
      ? `<div class="muted">建议替代：${node.suggestions.join(", ")}</div>` : "";
    const effective = node.effectiveId
      ? `<div class="muted">实际生效：${node.effectiveId}</div>` : "";
    const replace = `<button class="secondary" onclick="replaceNode('${node.materialId}')">人工替换</button>`;
    return `<tr>
      <td>${i + 1}</td>
      <td><strong>${escapeHtml(node.title)}</strong><div class="mono muted">${node.materialId}</div>${effective}${suggestion}</td>
      <td class="mono">${(node.prerequisites || []).join("<br>") || "—"}</td>
      <td>${statusBadge}</td>
      <td>${done}</td>
      <td class="actions">${replace}<button class="danger" onclick="delist('${node.effectiveId || node.materialId}')">下架</button></td>
    </tr>`;
  }).join("");

  const banner = $("statusBanner");
  if (state.view.conflict) {
    banner.className = "banner warn";
    banner.textContent = "存在阻断性冲突（缺失前置/循环依赖），已保留原路径顺序，请人工处理后再重排。";
  } else {
    banner.className = "banner ok";
    banner.textContent = "路径已按前置关系排序；如有警告项请查看下方系统提示。";
  }
}

function renderIssues() {
  const list = $("issueList");
  if (!state.view.issues.length) {
    list.innerHTML = `<li class="muted">无异常</li>`;
    return;
  }
  list.innerHTML = state.view.issues.map((is) => {
    const cls = is.severity === "error" ? "issue-error" : "issue-warning";
    const target = is.materialId ? `[${is.materialId}] ` : "";
    return `<li class="${cls}"><strong>${labelOfKind(is.kind)}</strong> ${escapeHtml(target + is.message)}</li>`;
  }).join("");
}

function labelOfKind(kind) {
  return {
    missing_prereq: "缺失前置",
    cycle: "循环依赖",
    off_path_prereq: "前置不在课程",
    replaced: "版本替换",
    offline: "资料下架",
  }[kind] || kind;
}

function renderMaterials() {
  const body = $("materialBody");
  body.innerHTML = [...state.materials]
    .sort((a, b) => a.id.localeCompare(b.id))
    .map((m) => {
      const extra = m.replacementId
        ? `替代 → ${m.replacementId}`
        : m.replaces ? `替换旧版 ${m.replaces}` : "—";
      return `<tr>
        <td class="mono">${m.id}</td>
        <td>${escapeHtml(m.title)}</td>
        <td>${m.tags.map((t) => `<span class="tag">${escapeHtml(t)}</span>`).join("")}</td>
        <td><span class="badge ${m.status}">${m.status === "online" ? "在线" : "已下架"}</span></td>
        <td class="mono">${extra}</td>
        <td class="actions"><button class="danger" onclick="delist('${m.id}')">下架</button></td>
      </tr>`;
    }).join("");
}

window.markComplete = async (materialId) => {
  const { courseId, learnerId } = currentSelection();
  await api(`/api/learners/${learnerId}/complete`, {
    method: "POST",
    body: JSON.stringify({ courseId, materialId }),
  });
  await refresh();
};

window.delist = async (materialId) => {
  const replacementId = prompt(`下架 ${materialId}：输入替代资料 ID（留空则由模型推荐）`) ?? "";
  try {
    await api(`/api/materials/${materialId}/delist`, {
      method: "POST",
      body: JSON.stringify({ replacementId }),
    });
  } catch (err) {
    alert(err.message);
  }
  await refresh();
};

window.replaceNode = async (oldId) => {
  const { courseId, version } = currentSelection();
  const newId = prompt(`人工替换节点 ${oldId}，输入新资料 ID：`);
  if (!newId) return;
  try {
    await api(`/api/courses/${courseId}/versions/${version}/replace`, {
      method: "POST",
      body: JSON.stringify({ oldId, newId }),
    });
  } catch (err) {
    alert(err.message);
  }
  await refresh();
};

$("reorderBtn").onclick = async () => {
  const { courseId, version } = currentSelection();
  try {
    await api(`/api/courses/${courseId}/versions/${version}/reorder`, { method: "POST" });
  } catch (err) {
    if (err.status !== 409) {
      alert(err.message);
    }
  }
  await refresh();
};

$("switchBtn").onclick = async () => {
  const { courseId, version, learnerId } = currentSelection();
  try {
    await api(`/api/learners/${learnerId}/switch-version`, {
      method: "POST",
      body: JSON.stringify({ courseId, targetVersion: version }),
    });
    await refresh();
  } catch (err) {
    alert(err.message);
  }
};

$("courseSelect").onchange = async () => {
  fillVersions();
  await loadPath();
};
$("versionSelect").onchange = loadPath;
$("learnerSelect").onchange = loadPath;

async function refresh() {
  await loadAll();
  await loadPath();
}

function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

loadAll().then(loadPath).catch((err) => alert(err.message));
