function bindWorkspaceEvents(merge, readOnly) {
  const root = $("themeContainer");

  root.querySelectorAll("[data-action]").forEach((btn) => {
    btn.addEventListener("click", () => handleAction(btn, merge, readOnly));
  });
}

async function handleAction(btn, merge, readOnly) {
  const action = btn.dataset.action;
  const themeId = btn.dataset.themeId;
  const paraId = btn.dataset.paraId;

  try {
    switch (action) {
      case "accept":
        state.current = await api.accept(
          merge.id, themeId, paraId, btn.dataset.accepted === "true");
        break;
      case "delete":
        if (!confirm("删除该段落？删除会保留在数据中并可恢复。")) return;
        state.current = await api.remove(merge.id, themeId, paraId);
        break;
      case "restore":
        state.current = await api.restore(merge.id, themeId, paraId);
        break;
      case "edit":
        await editParagraph(merge.id, themeId, paraId);
        return;
      case "move":
        await moveToExisting(merge.id, themeId, paraId, btn);
        return;
      case "move-new":
        await moveToNewTheme(merge.id, themeId, paraId, btn);
        return;
      case "rename-theme":
        await renameTheme(merge.id, themeId);
        return;
      default:
        return;
    }
    renderWorkspace();
    renderMergeList();
  } catch (err) {
    toast(err.message, true);
  }
}

async function editParagraph(mergeId, themeId, paraId) {
  const textEl = document.querySelector(
    `.para-text[data-para-id="${paraId}"][data-theme-id="${themeId}"]`);
  if (!textEl) return;
  if (textEl.dataset.editing === "1") return;

  const original = textEl.textContent.trim();
  textEl.contentEditable = "true";
  textEl.dataset.editing = "1";
  textEl.focus();

  const actions = textEl.parentElement.querySelector(".para-actions");
  const bar = document.createElement("div");
  bar.className = "move-row";
  bar.style.marginTop = "8px";
  bar.innerHTML = `
    <button class="btn small primary" data-role="save">保存修改</button>
    <button class="btn small" data-role="cancel">取消</button>`;
  actions.prepend(bar);

  const cleanup = () => {
    textEl.contentEditable = "false";
    delete textEl.dataset.editing;
    bar.remove();
  };

  bar.querySelector('[data-role="save"]').addEventListener("click", async () => {
    const text = textEl.textContent.trim();
    if (!text) {
      toast("段落内容不能为空", true);
      return;
    }
    try {
      state.current = await api.edit(mergeId, themeId, paraId, text);
      renderWorkspace();
      renderMergeList();
      toast("段落已更新，来源出处保持不变");
    } catch (err) {
      toast(err.message, true);
    }
  });

  bar.querySelector('[data-role="cancel"]').addEventListener("click", () => {
    textEl.textContent = original;
    cleanup();
  });
}

async function moveToExisting(mergeId, themeId, paraId, btn) {
  const block = btn.closest(".theme-block");
  const select = block.querySelector('[data-role="target-theme"]');
  const targetThemeId = select.value;
  if (targetThemeId === themeId) {
    toast("段落已在该主题下");
    return;
  }
  state.current = await api.move(mergeId, themeId, paraId, targetThemeId, "");
  renderWorkspace();
  renderMergeList();
  toast("段落已换主题");
}

async function moveToNewTheme(mergeId, themeId, paraId, btn) {
  const block = btn.closest(".theme-block");
  const input = block.querySelector('[data-role="new-theme"]');
  const name = input.value.trim();
  if (!name) {
    toast("请输入新主题名称", true);
    return;
  }
  state.current = await api.move(mergeId, themeId, paraId, "", name);
  renderWorkspace();
  renderMergeList();
  toast("已移动到新主题");
}

async function renameTheme(mergeId, themeId) {
  const name = prompt("新的主题名称：");
  if (!name || !name.trim()) return;
  state.current = await api.renameTheme(mergeId, themeId, name.trim());
  renderWorkspace();
  renderMergeList();
  toast("主题已重命名");
}

function showVersionSnapshot(merge, versionNumber) {
  const version = merge.versions.find((v) => v.version === versionNumber);
  if (!version) return;
  $("viewTitle").textContent =
    `${merge.title} — v${version.version} ${version.label}（只读快照）`;
  $("viewBody").innerHTML = `
    <p class="sub">${escapeHtml(version.summary)} · ${formatTime(version.createdAt)}</p>
    ${version.themes.map((theme) => `
      <div class="theme">
        <h4>${escapeHtml(theme.name)}</h4>
        ${theme.paragraphs.filter((p) => !p.deleted).map((para) => `
          <div class="para">${escapeHtml(para.text)}
            ${para.accepted ? "<span class='tag'>已接受</span>" : ""}
            <div class="src">来源：${para.sources
              .map((s) => escapeHtml(s.noteTitle)).join("、")}</div>
          </div>`).join("")}
      </div>`).join("")}`;
  $("viewDialog").showModal();
}
