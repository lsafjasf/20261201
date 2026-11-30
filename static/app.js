const $ = (id) => document.getElementById(id);
let currentScript = null;
let versions = [];
let selectedVersion = null;
let comparePick = [];

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
}

async function loadScripts() {
  const list = await api("/api/scripts");
  $("scriptList").innerHTML = list.map((s) =>
    `<li data-id="${s.id}" class="${currentScript && currentScript.id === s.id ? "active" : ""}">
      ${esc(s.name)} <span class="meta">[${s.channel}]</span></li>`).join("");
  document.querySelectorAll("#scriptList li").forEach((li) =>
    li.addEventListener("click", () => openScript(li.dataset.id)));
}

async function openScript(id) {
  const data = await api("/api/scripts/" + id);
  currentScript = data.script;
  versions = data.versions || [];
  selectedVersion = null;
  comparePick = [];
  $("emptyTip").classList.add("hidden");
  $("scriptView").classList.remove("hidden");
  $("versionDetail").classList.add("hidden");
  $("compareView").classList.add("hidden");
  renderScript();
  renderTree();
  loadScripts();
}

function renderScript() {
  const sc = currentScript;
  $("scTitle").textContent = sc.name;
  $("scMeta").textContent =
    `渠道: ${sc.channel} · 称谓: ${sc.salutation || "无"} · 必含信息: ${(sc.requiredInfo || []).join("、") || "无"}`;
  $("factTable").querySelector("tbody").innerHTML = (sc.facts || []).map((f) =>
    `<tr><td>${esc(f.label)}</td>
       <td><input value="${esc(f.value)}" data-fact="${f.id}"></td>
       <td><button data-save="${f.id}">更新并标记</button></td></tr>`).join("");
  $("commitmentList").innerHTML = (sc.commitments || []).map((c) => `<span>${esc(c)}</span>`).join("") || "无";
  document.querySelectorAll("[data-save]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      const fid = btn.dataset.save;
      const value = document.querySelector(`[data-fact="${fid}"]`).value;
      const r = await api(`/api/scripts/${sc.id}/facts/${fid}`, "PUT", { value });
      alert(`事实已更新,${r.affectedVersions.length} 个版本被标记为受影响`);
      openScript(sc.id);
    }));
}

function flagBadges(v) {
  let b = `<span class="badge src-${v.source}">${v.source}</span>`;
  b += `<span class="badge" style="background:#ede9fe">${esc(v.branch)}</span>`;
  const fails = (v.checks || []).filter((c) => !c.pass).length;
  b += fails ? `<span class="badge warn">校验未过 ${fails}</span>`
             : `<span class="badge ok">校验通过</span>`;
  if ((v.addedCommitments || []).length)
    b += `<span class="badge warn">新增承诺 ${v.addedCommitments.length}</span>`;
  if ((v.omittedFacts || []).length)
    b += `<span class="badge warn">遗漏事实 ${v.omittedFacts.length}</span>`;
  if ((v.factAlerts || []).length)
    b += `<span class="badge alert">事实变更 ${v.factAlerts.length}</span>`;
  return b;
}

function renderTree() {
  $("versionTree").innerHTML = versions.map((v) => {
    const depth = v.parentId ? 1 : 0;
    return `<div class="vnode ${selectedVersion === v.id ? "selected" : ""}"
        style="margin-left:${depth * 24}px" data-vid="${v.id}">
      <label style="display:inline">
        <input type="checkbox" data-cmp="${v.id}" style="width:auto"
          ${comparePick.includes(v.id) ? "checked" : ""}> 比较</label>
      <b>${esc(v.id.slice(-8))}</b>
      <span class="meta">${esc(v.note || "")} · ${esc(v.createdAt)}</span>
      <div class="badges">${flagBadges(v)}</div>
    </div>`;
  }).join("");
  document.querySelectorAll(".vnode").forEach((el) =>
    el.addEventListener("click", (e) => {
      if (e.target.type === "checkbox") return;
      selectVersion(el.dataset.vid);
    }));
  document.querySelectorAll("[data-cmp]").forEach((cb) =>
    cb.addEventListener("change", () => {
      const id = cb.dataset.cmp;
      comparePick = cb.checked
        ? [...comparePick, id].slice(-2)
        : comparePick.filter((x) => x !== id);
      renderTree();
    }));
}

function selectVersion(id) {
  selectedVersion = id;
  const v = versions.find((x) => x.id === id);
  $("versionDetail").classList.remove("hidden");
  $("vdId").textContent = `${v.id} · ${v.source} · 分支 ${v.branch}`;
  let flags = "";
  (v.checks || []).forEach((c) => {
    flags += `<div class="flag-block ${c.pass ? "good" : "bad"}">
      ${c.pass ? "✓" : "✗"} [${esc(c.rule)}] ${esc(c.detail)}</div>`;
  });
  (v.addedCommitments || []).forEach((c) =>
    flags += `<div class="flag-block bad">⚠ 新增承诺(超出边界): ${esc(c)}</div>`);
  (v.omittedFacts || []).forEach((f) =>
    flags += `<div class="flag-block bad">⚠ 遗漏事实: ${esc(f)}</div>`);
  (v.factAlerts || []).forEach((a) =>
    flags += `<div class="flag-block alert">⚑ 共享事实「${esc(a.label)}」已由
      ${esc(a.oldValue)} 变更为 ${esc(a.newValue)}(${esc(a.at)}),本版本仍引用旧值</div>`);
  $("vdFlags").innerHTML = flags || '<div class="flag-block good">无标记</div>';
  $("vdText").textContent = v.text;
  $("editText").value = v.text;
  renderTree();
}

$("btnNewScript").addEventListener("click", () =>
  $("newScriptPanel").classList.toggle("hidden"));

$("btnCreateScript").addEventListener("click", async () => {
  const facts = $("nsFacts").value.split("\n")
    .map((l) => l.trim()).filter(Boolean)
    .map((l) => {
      const i = l.indexOf("=");
      return { label: l.slice(0, i), value: l.slice(i + 1) };
    });
  const sc = await api("/api/scripts", "POST", {
    name: $("nsName").value,
    channel: $("nsChannel").value,
    salutation: $("nsSalutation").value,
    requiredInfo: $("nsRequired").value.split(/[,,]/).map((s) => s.trim()).filter(Boolean),
    facts,
    commitments: $("nsCommitments").value.split(/[,,]/).map((s) => s.trim()).filter(Boolean),
  });
  await api(`/api/scripts/${sc.id}/versions`, "POST", { text: $("nsText").value });
  $("newScriptPanel").classList.add("hidden");
  await openScript(sc.id);
});

$("btnGenerate").addEventListener("click", async () => {
  if (!selectedVersion) return alert("请先在版本树中选择一个父版本");
  const v = await api(`/api/scripts/${currentScript.id}/generate`, "POST", {
    parentId: selectedVersion,
    style: $("genStyle").value,
  });
  await openScript(currentScript.id);
  selectVersion(v.id);
});

$("btnSaveEdit").addEventListener("click", async () => {
  if (!selectedVersion) return;
  const v = await api(`/api/versions/${selectedVersion}/edit`, "POST", {
    text: $("editText").value,
    note: $("editNote").value || "人工修改",
  });
  await openScript(currentScript.id);
  selectVersion(v.id);
});

$("btnCompare").addEventListener("click", async () => {
  if (comparePick.length !== 2) return alert("请勾选恰好两个版本进行比较");
  const r = await api(`/api/compare?a=${comparePick[0]}&b=${comparePick[1]}`);
  $("compareView").classList.remove("hidden");
  $("cmpMeta").textContent = `A: ${r.a.id}(${r.a.source}/${r.a.branch}) ↔ B: ${r.b.id}(${r.b.source}/${r.b.branch})`;
  $("cmpFlags").innerHTML =
    `<div class="flag-block">A 标记: 新增承诺 ${(r.a.addedCommitments || []).length} ·
       遗漏事实 ${(r.a.omittedFacts || []).length} · 事实变更 ${(r.a.factAlerts || []).length}</div>
     <div class="flag-block">B 标记: 新增承诺 ${(r.b.addedCommitments || []).length} ·
       遗漏事实 ${(r.b.omittedFacts || []).length} · 事实变更 ${(r.b.factAlerts || []).length}</div>`;
  $("cmpDiff").innerHTML = r.diff.map((d) =>
    d.kind === "same" ? `<span>${esc(d.text)}</span>`
    : d.kind === "add" ? `<span class="diff-add">+ ${esc(d.text)}</span>`
    : `<span class="diff-del">- ${esc(d.text)}</span>`).join("\n");
  $("compareView").scrollIntoView({ behavior: "smooth" });
});

loadScripts();
