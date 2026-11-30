const state = {
  notes: [],
  merges: [],
  selected: new Set(),
  current: null,
};

const $ = (id) => document.getElementById(id);

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.style.background = isError ? "#991b1b" : "#111827";
  el.classList.remove("hidden");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function formatTime(iso) {
  if (!iso) return "";
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}

async function refreshAll() {
  [state.notes, state.merges] = await Promise.all([
    api.listNotes(),
    api.listMerges(),
  ]);
  renderNotes();
  renderMergeList();
  if (state.current) {
    const latest = state.merges.find((m) => m.id === state.current.id);
    if (latest) {
      state.current = latest;
      renderWorkspace();
    }
  }
}

function renderNotes() {
  const container = $("noteList");
  container.innerHTML = state.notes.map((note) => {
    const checked = state.selected.has(note.id) ? "selected" : "";
    const tags = (note.tags || [])
      .map((tag) => `<span class="tag">${escapeHtml(tag)}</span>`)
      .join("");
    return `
      <div class="note-card ${checked}" data-id="${note.id}">
        <div class="title">
          <input type="checkbox" ${state.selected.has(note.id) ? "checked" : ""}
                 data-id="${note.id}" class="note-check" />
          <span>${escapeHtml(note.title)}</span>
        </div>
        <div class="sub">${escapeHtml(note.author || "佚名")} ·
          ${note.points.length} 条观点 · ${formatTime(note.updatedAt)}</div>
        <div class="tags">${tags}</div>
      </div>`;
  }).join("");

  container.querySelectorAll(".note-check").forEach((box) => {
    box.addEventListener("change", (event) => {
      const id = event.target.dataset.id;
      if (event.target.checked) state.selected.add(id);
      else state.selected.delete(id);
      renderNotes();
      updateSelectionBar();
    });
  });

  container.querySelectorAll(".note-card").forEach((card) => {
    card.addEventListener("click", (event) => {
      if (event.target.classList.contains("note-check")) return;
      openNoteView(card.dataset.id);
    });
  });
}

function updateSelectionBar() {
  const count = state.selected.size;
  $("selectionInfo").textContent = count
    ? `已选择 ${count} 篇笔记`
    : "未选择笔记";
  $("generateBtn").disabled = count < 2;
}

function renderMergeList() {
  const container = $("mergeList");
  if (!state.merges.length) {
    container.innerHTML = `<p class="hint">暂无合并稿</p>`;
    return;
  }
  container.innerHTML = state.merges.map((merge) => {
    const active = state.current && state.current.id === merge.id ? "active" : "";
    const status = merge.status === "finalized" ? "已定稿" : "草稿";
    return `
      <div class="merge-item ${active}" data-id="${merge.id}">
        <div>${escapeHtml(merge.title)}</div>
        <div class="sub">v${merge.currentVersion} · ${status} ·
          ${merge.sourceNoteIds.length} 篇来源 · ${formatTime(merge.updatedAt)}</div>
      </div>`;
  }).join("");

  container.querySelectorAll(".merge-item").forEach((item) => {
    item.addEventListener("click", async () => {
      state.current = await api.getMerge(item.dataset.id);
      renderWorkspace();
      renderMergeList();
    });
  });
}

async function openNoteView(noteId) {
  const note = state.notes.find((n) => n.id === noteId);
  if (!note) return;
  $("viewTitle").textContent = note.title;
  $("viewBody").innerHTML = `
    <p class="sub">${escapeHtml(note.author || "佚名")} ·
      ${(note.tags || []).map(escapeHtml).join(" / ")}</p>
    <ol>${note.points.map((p) =>
      `<li>${escapeHtml(p.content)}</li>`).join("")}</ol>`;
  $("viewDialog").showModal();
}

function bindStaticEvents() {
  $("viewClose").addEventListener("click", () => $("viewDialog").close());

  $("newNoteBtn").addEventListener("click", () => $("noteDialog").showModal());

  $("noteForm").addEventListener("submit", async (event) => {
    if (event.submitter && event.submitter.value !== "confirm") return;
    event.preventDefault();
    const form = new FormData($("noteForm"));
    const tags = String(form.get("tags") || "")
      .split(/[,，]/).map((t) => t.trim()).filter(Boolean);
    try {
      await api.createNote({
        title: String(form.get("title") || "").trim(),
        author: String(form.get("author") || "").trim(),
        tags,
        content: String(form.get("content") || "").trim(),
      });
      $("noteDialog").close();
      $("noteForm").reset();
      await refreshAll();
      toast("笔记已创建");
    } catch (err) {
      toast(err.message, true);
    }
  });

  $("generateBtn").addEventListener("click", async () => {
    try {
      const merge = await api.createMerge([...state.selected]);
      state.selected.clear();
      await refreshAll();
      state.current = await api.getMerge(merge.id);
      renderWorkspace();
      renderMergeList();
      updateSelectionBar();
      toast("合并稿已生成，并保存为 v1 版本");
    } catch (err) {
      toast(err.message, true);
    }
  });

  $("saveVersionBtn").addEventListener("click", async () => {
    try {
      state.current = await api.saveVersion(state.current.id, "");
      renderWorkspace();
      renderMergeList();
      toast(`已保存为 v${state.current.currentVersion}`);
    } catch (err) {
      toast(err.message, true);
    }
  });

  $("finalizeBtn").addEventListener("click", async () => {
    try {
      state.current = await api.finalize(state.current.id);
      renderWorkspace();
      renderMergeList();
      toast("已定稿，新版本已留存");
    } catch (err) {
      toast(err.message, true);
    }
  });

  $("reopenBtn").addEventListener("click", async () => {
    try {
      state.current = await api.reopen(state.current.id);
      renderWorkspace();
      renderMergeList();
      toast("已重新打开为草稿");
    } catch (err) {
      toast(err.message, true);
    }
  });
}

async function init() {
  try {
    const health = await api.health();
    $("modelBadge").textContent = health.model;
    await refreshAll();
    bindStaticEvents();
    updateSelectionBar();
  } catch (err) {
    toast("初始化失败: " + err.message, true);
  }
}

init();
