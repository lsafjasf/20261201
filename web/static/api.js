// 全部接口走同源 /api，无外部依赖。
const api = {
  async request(path, options = {}) {
    const res = await fetch(path, {
      headers: { "Content-Type": "application/json" },
      ...options,
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(body.error || `请求失败 (${res.status})`);
    }
    return body;
  },

  health() {
    return this.request("/api/health");
  },
  listNotes() {
    return this.request("/api/notes");
  },
  createNote(payload) {
    return this.request("/api/notes", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
  listMerges() {
    return this.request("/api/merges");
  },
  createMerge(noteIds) {
    return this.request("/api/merges", {
      method: "POST",
      body: JSON.stringify({ noteIds }),
    });
  },
  getMerge(id) {
    return this.request(`/api/merges/${id}`);
  },

  post(mergeId, action, payload) {
    return this.request(`/api/merges/${mergeId}/${action}`, {
      method: "POST",
      body: JSON.stringify(payload || {}),
    });
  },

  accept(mergeId, themeId, paragraphId, accepted) {
    return this.post(mergeId,
      `paragraphs/${paragraphId}/accept`, { themeId, accepted });
  },
  edit(mergeId, themeId, paragraphId, text) {
    return this.post(mergeId,
      `paragraphs/${paragraphId}/edit`, { themeId, text });
  },
  remove(mergeId, themeId, paragraphId) {
    return this.post(mergeId,
      `paragraphs/${paragraphId}/delete`, { themeId });
  },
  restore(mergeId, themeId, paragraphId) {
    return this.post(mergeId,
      `paragraphs/${paragraphId}/restore`, { themeId });
  },
  move(mergeId, themeId, paragraphId, targetThemeId, newThemeName) {
    return this.post(mergeId,
      `paragraphs/${paragraphId}/move`,
      { themeId, targetThemeId, newThemeName });
  },
  renameTheme(mergeId, themeId, name) {
    return this.post(mergeId, `themes/${themeId}/rename`, { name });
  },
  saveVersion(mergeId, label) {
    return this.post(mergeId, "versions", { label });
  },
  finalize(mergeId) {
    return this.post(mergeId, "finalize", {});
  },
  reopen(mergeId) {
    return this.post(mergeId, "reopen", {});
  },
};
