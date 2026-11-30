function renderWorkspace() {
  const merge = state.current;
  if (!merge) {
    $("emptyState").classList.remove("hidden");
    $("workspace").classList.add("hidden");
    return;
  }
  $("emptyState").classList.add("hidden");
  $("workspace").classList.remove("hidden");

  $("mergeTitle").textContent = merge.title;
  const status = merge.status === "finalized" ? "已定稿" : "草稿";
  const statusEl = $("mergeStatus");
  statusEl.textContent = status;
  statusEl.className = `status-tag ${merge.status}`;

  const stats = countParagraphs(merge);
  $("mergeMeta").textContent =
    `${merge.sourceNoteIds.length} 篇来源 · ${stats.themes} 个主题 · ` +
    `${stats.active} 个有效段落 · 已接受 ${stats.accepted} 段 · ` +
    `当前 v${merge.currentVersion} · 模型 ${merge.modelName}`;

  $("finalizeBtn").classList.toggle("hidden", merge.status === "finalized");
  $("reopenBtn").classList.toggle("hidden", merge.status !== "finalized");

  renderThemes(merge);
  renderVersions(merge);
}

function countParagraphs(merge) {
  let active = 0;
  let accepted = 0;
  for (const theme of merge.themes) {
    for (const para of theme.paragraphs) {
      if (para.deleted) continue;
      active++;
      if (para.accepted) accepted++;
    }
  }
  return { themes: merge.themes.length, active, accepted };
}

function renderThemes(merge) {
  const readOnly = merge.status === "finalized";
  const themeOptions = merge.themes
    .map((t) => `<option value="${t.id}">${escapeHtml(t.name)}</option>`)
    .join("");

  $("themeContainer").innerHTML = merge.themes.map((theme) => {
    const keywordText = (theme.keywords || []).join(" / ");
    const paragraphs = theme.paragraphs.map((para) =>
      renderParagraph(merge, theme, para, themeOptions, readOnly)).join("");
    return `
      <div class="theme-block" data-theme-id="${theme.id}">
        <div class="theme-head">
          <div>
            <div class="name">${escapeHtml(theme.name)}</div>
            <div class="theme-keywords">关键词: ${escapeHtml(keywordText || "—")}</div>
          </div>
          ${readOnly ? "" : `
          <button class="btn small" data-action="rename-theme"
                  data-theme-id="${theme.id}">重命名主题</button>`}
        </div>
        ${paragraphs}
      </div>`;
  }).join("");

  bindWorkspaceEvents(merge, readOnly);
}

function renderParagraph(merge, theme, para, themeOptions, readOnly) {
  const sources = para.sources.map((src) => `
    <div class="source">
      <b>${escapeHtml(src.noteTitle)}</b>（${escapeHtml(src.noteId)} /
      ${escapeHtml(src.pointId)}）：${escapeHtml(src.content)}
    </div>`).join("");

  const classes = ["paragraph"];
  if (para.deleted) classes.push("deleted");
  if (para.accepted) classes.push("accepted");

  const controls = para.deleted ? (readOnly ? "" : `
    <button class="btn small" data-action="restore"
      data-theme-id="${theme.id}" data-para-id="${para.id}">恢复段落</button>`)
    : `
    ${readOnly ? "" : `
    <button class="btn small ${para.accepted ? "accepted" : ""}" data-action="accept"
      data-theme-id="${theme.id}" data-para-id="${para.id}"
      data-accepted="${para.accepted ? "false" : "true"}">
        ${para.accepted ? "取消接受" : "接受段落"}
    </button>`}
    ${readOnly ? "" : `
    <button class="btn small" data-action="edit"
      data-theme-id="${theme.id}" data-para-id="${para.id}">编辑</button>
    <button class="btn small danger" data-action="delete"
      data-theme-id="${theme.id}" data-para-id="${para.id}">删除</button>
    <div class="move-row">
      <span>换主题:</span>
      <select data-role="target-theme" data-theme-id="${theme.id}">
        ${themeOptions}
      </select>
      <button class="btn small" data-action="move"
        data-theme-id="${theme.id}" data-para-id="${para.id}">移动</button>
      <input type="text" data-role="new-theme" placeholder="或输入新主题名" />
      <button class="btn small" data-action="move-new"
        data-theme-id="${theme.id}" data-para-id="${para.id}">移到新主题</button>
    </div>`}`;

  return `
    <div class="${classes.join(" ")}" data-para-id="${para.id}">
      <div class="para-text" data-role="text"
           data-theme-id="${theme.id}" data-para-id="${para.id}">
        ${escapeHtml(para.text)}
      </div>
      <div class="sources">${sources}</div>
      <div class="para-actions">${controls}</div>
    </div>`;
}

function renderVersions(merge) {
  $("versionList").innerHTML = merge.versions.map((version) => {
    const current = version.version === merge.currentVersion ? "current" : "";
    return `
      <div class="version-item ${current}">
        <div>
          v${version.version} ${escapeHtml(version.label)}
          ${current ? "（当前）" : ""}
          <div class="sub">${escapeHtml(version.summary)}</div>
        </div>
        <div class="sub">
          ${formatTime(version.createdAt)}
          <button class="btn small" data-action="view-version"
                  data-version="${version.version}">查看快照</button>
        </div>
      </div>`;
  }).join("");

  $("versionList").querySelectorAll("[data-action='view-version']").forEach((btn) => {
    btn.addEventListener("click", () => {
      showVersionSnapshot(merge, Number(btn.dataset.version));
    });
  });
}
