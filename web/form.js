/* 巡检表单：检查点、选项、备注；保存草稿与立即提交。 */
(function () {
  const { $, state, uuid, nowISO, currentCheckpoint } = window.App;

  function renderOptions() {
    const cp = currentCheckpoint();
    const box = $("options");
    if (!cp) {
      box.innerHTML = "";
      return;
    }
    box.innerHTML = cp.options
      .map(
        (option, index) => `
        <label>
          <input type="radio" name="result" value="${window.App.escapeHTML(option)}"
            ${index === 0 ? "checked" : ""} />
          ${window.App.escapeHTML(option)}
        </label>`
      )
      .join("");
  }

  async function loadCheckpoints() {
    const select = $("checkpoint");
    try {
      state.checkpoints = await InspectionAPI.getCheckpoints();
    } catch (err) {
      // 离线启动时使用内置兜底检查点，保证仍可填写。
      state.checkpoints = [
        { id: "cp-offline", name: "离线巡检点", options: ["正常", "异常", "待复核"] },
      ];
      setMessage("当前离线，使用内置检查点，联网后可重新加载", "info");
    }
    select.innerHTML = state.checkpoints
      .map((cp) => `<option value="${cp.id}">${window.App.escapeHTML(cp.name)}</option>`)
      .join("");
    renderOptions();
  }

  function selectedResult() {
    const checked = document.querySelector('input[name="result"]:checked');
    return checked ? checked.value : "";
  }

  function buildDraft(status) {
    const cp = currentCheckpoint();
    return {
      clientId: uuid(),
      checkpoint: cp ? cp.id : "",
      checkpointName: cp ? cp.name : "",
      result: selectedResult(),
      note: $("note").value.trim(),
      photos: state.pendingPhotos.map((photo) => ({ ...photo })),
      createdAt: nowISO(),
      updatedAt: nowISO(),
      status,
      error: "",
    };
  }

  function validateDraft(draft) {
    if (!draft.checkpoint) return "请选择检查点";
    if (!draft.result) return "请选择检查结果";
    return "";
  }

  function resetForm() {
    $("note").value = "";
    state.pendingPhotos.length = 0;
    window.PhotoModule.render();
    setMessage("", "info");
  }

  function setMessage(text, kind) {
    const msg = $("form-msg");
    msg.textContent = text;
    msg.className = "form-msg " + (kind || "");
  }

  // 保存草稿：始终写入 IndexedDB，不依赖网络。
  async function saveDraft() {
    const draft = buildDraft("draft");
    const problem = validateDraft(draft);
    if (problem) {
      setMessage(problem, "err");
      return;
    }
    await InspectionDB.putDraft(draft);
    resetForm();
    setMessage("草稿已保存到本机浏览器", "ok");
    window.QueueModule.refresh();
  }

  // 立即提交：进入函数同步加锁，同一时刻只允许一个在途请求，
  // 连点时后续点击在第一个 await 之前即被拦截。
  async function submitNow() {
    if (state.submitting) return;
    state.submitting = true;
    const button = $("submit-now");
    button.disabled = true;
    button.textContent = "提交中…";
    try {
      const draft = buildDraft("queued");
      const problem = validateDraft(draft);
      if (problem) {
        setMessage(problem, "err");
        return;
      }
      await InspectionDB.putDraft(draft);
      const ok = await window.QueueModule.submitOne(draft.clientId);
      if (ok) {
        resetForm();
        setMessage("提交成功，已存入已提交记录", "ok");
      } else {
        setMessage("当前离线或提交失败，已保存为草稿，可在“草稿”中重试", "info");
      }
    } finally {
      state.submitting = false;
      button.disabled = false;
      button.textContent = "提交记录";
      window.QueueModule.refresh();
    }
  }

  window.FormModule = { loadCheckpoints, renderOptions, saveDraft, submitNow, setMessage };
})();
