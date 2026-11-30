/* 服务端 API 封装；模型在断网时回退到浏览器本地 mock。 */
(function () {
  const JSON_HEADERS = { "Content-Type": "application/json" };

  async function request(path, options = {}) {
    let response;
    try {
      response = await fetch(path, {
        headers: JSON_HEADERS,
        ...options,
      });
    } catch (err) {
      const error = new Error("网络不可用，请求未发出");
      error.offline = true;
      throw error;
    }
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      const error = new Error(payload.error || `服务端返回 ${response.status}`);
      error.status = response.status;
      throw error;
    }
    return payload;
  }

  const api = {
    isOnline() {
      return typeof navigator !== "undefined" && navigator.onLine;
    },

    getCheckpoints() {
      return request("/api/checkpoints");
    },

    getRecords() {
      return request("/api/records");
    },

    submitRecord(record) {
      return request("/api/records", {
        method: "POST",
        body: JSON.stringify(record),
      });
    },

    // analyzePhoto：优先调用服务端本地 mock 模型；
    // 断网时在浏览器内执行等价的本地 mock，保证离线也能识别。
    async analyzePhoto(photo) {
      if (!api.isOnline()) {
        return localMockAnalyze(photo);
      }
      try {
        return await request("/api/analyze", {
          method: "POST",
          body: JSON.stringify({ mimeType: photo.mimeType, dataURL: photo.dataURL }),
        });
      } catch (err) {
        if (err.offline) return localMockAnalyze(photo);
        throw err;
      }
    },
  };

  async function localMockAnalyze(photo) {
    const buffer = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode(photo.mimeType + "|" + photo.dataURL)
    );
    const bytes = new Uint8Array(buffer);
    const hex = Array.from(bytes.slice(0, 4))
      .map((b) => b.toString(16).padStart(2, "0"))
      .join("");
    const tags = ["表面正常", "轻微锈蚀", "标签清晰", "存在划痕", "光照不足"];
    const tag = tags[bytes[0] % tags.length];
    const confidence = 70 + (bytes[1] % 30);
    return {
      analysis: `模型识别：${tag}（置信度 ${confidence}%，样本 ${hex}）`,
      model: "mock-vision-v1-browser",
    };
  }

  window.InspectionAPI = api;
})();
