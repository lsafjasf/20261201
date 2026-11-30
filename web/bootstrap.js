/* 应用入口：事件绑定与初始渲染。 */
(function () {
  const { $, switchTab, updateNetBadge } = window.App;

  document.addEventListener("DOMContentLoaded", async () => {
    updateNetBadge();

    document.querySelectorAll(".tab").forEach((tab) => {
      tab.addEventListener("click", () => switchTab(tab.dataset.tab));
    });

    $("checkpoint").addEventListener("change", () => window.FormModule.renderOptions());
    $("photo-input").addEventListener("change", (event) => {
      const input = event.target;
      const count = input.files.length;
      $("file-picker-text").textContent =
        count > 0 ? `已选择 ${count} 个文件` : "未选择文件，可多选";
      window.PhotoModule.addFiles(input.files).then(() => {
        input.value = "";
      });
    });
    $("save-draft").addEventListener("click", () => window.FormModule.saveDraft());
    $("submit-now").addEventListener("click", () => window.FormModule.submitNow());
    $("retry-all").addEventListener("click", () => window.QueueModule.retryAll());

    window.addEventListener("online", () => window.QueueModule.handleOnline());
    window.addEventListener("offline", updateNetBadge);

    await window.FormModule.loadCheckpoints();
    await window.QueueModule.refresh();
    await window.RecordsModule.refresh();
    await window.RecordsModule.syncFromServer();
  });
})();
