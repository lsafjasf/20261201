/* 照片读取、压缩、预览与本地 mock 模型识别。 */
(function () {
  const { $, state, escapeHTML } = window.App;

  const MAX_EDGE = 1280;
  const JPEG_QUALITY = 0.82;

  function fileToDataURL(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(file);
    });
  }

  // 压缩到最长边 MAX_EDGE，统一输出 JPEG，控制 base64 体积。
  function downscale(dataURL) {
    return new Promise((resolve) => {
      const img = new Image();
      img.onload = () => {
        let { width, height } = img;
        if (Math.max(width, height) <= MAX_EDGE) {
          resolve(dataURL);
          return;
        }
        const scale = MAX_EDGE / Math.max(width, height);
        width = Math.round(width * scale);
        height = Math.round(height * scale);
        const canvas = document.createElement("canvas");
        canvas.width = width;
        canvas.height = height;
        canvas.getContext("2d").drawImage(img, 0, 0, width, height);
        resolve(canvas.toDataURL("image/jpeg", JPEG_QUALITY));
      };
      img.onerror = () => resolve(dataURL);
      img.src = dataURL;
    });
  }

  async function addFiles(files) {
    for (const file of Array.from(files)) {
      if (!file.type.startsWith("image/")) continue;
      const raw = await fileToDataURL(file);
      const dataURL = await downscale(raw);
      state.pendingPhotos.push({
        name: file.name || "photo.jpg",
        mimeType: dataURL.startsWith("data:image/jpeg") ? "image/jpeg" : file.type,
        dataURL,
        analysis: "",
        model: "",
      });
    }
    render();
  }

  function removeAt(index) {
    state.pendingPhotos.splice(index, 1);
    render();
  }

  async function analyzeAt(index) {
    const photo = state.pendingPhotos[index];
    const button = $(`analyze-${index}`);
    if (button) {
      button.disabled = true;
      button.textContent = "识别中…";
    }
    try {
      const result = await InspectionAPI.analyzePhoto(photo);
      photo.analysis = result.analysis;
      photo.model = result.model;
    } catch (err) {
      photo.analysis = "识别失败：" + err.message;
      photo.model = "";
    }
    render();
  }

  function render() {
    const wrap = $("photo-preview");
    wrap.innerHTML = state.pendingPhotos
      .map((photo, index) => `
        <div class="photo-thumb">
          <img src="${photo.dataURL}" alt="${escapeHTML(photo.name)}" />
          <button type="button" class="thumb-remove" data-remove="${index}" aria-label="删除照片">×</button>
          <button type="button" class="analyze-btn" id="analyze-${index}" data-analyze="${index}">
            模型识别
          </button>
          <div class="thumb-meta">${escapeHTML(photo.name)}</div>
          ${photo.analysis ? `<div class="analysis-text">${escapeHTML(photo.analysis)}</div>` : ""}
        </div>`)
      .join("");

    wrap.querySelectorAll("[data-remove]").forEach((btn) => {
      btn.addEventListener("click", () => removeAt(Number(btn.dataset.remove)));
    });
    wrap.querySelectorAll("[data-analyze]").forEach((btn) => {
      btn.addEventListener("click", () => analyzeAt(Number(btn.dataset.analyze)));
    });
  }

  window.PhotoModule = { addFiles, removeAt, render };
})();
