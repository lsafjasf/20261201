const statusText = {
  blocked: "阻塞",
  pending: "待处理",
  in_progress: "进行中",
  done: "已完成",
  cancelled: "已取消",
};

async function api(path, body) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}),
  });
  const data = await res.json();
  if (!res.ok) {
    alert(data.error || "请求失败");
    throw new Error(data.error);
  }
  return data;
}

async function refresh() {
  const res = await fetch("/api/state");
  const state = await res.json();
  renderContracts(state.contracts || []);
  renderTasks(state.tasks || []);
  renderEvents(state.events || []);
}

function renderContracts(contracts) {
  const tbody = document.querySelector("#contracts tbody");
  tbody.innerHTML = "";
  for (const c of contracts) {
    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td>${c.id}</td>
      <td>${c.customer}</td>
      <td>${c.owner}</td>
      <td>${c.endDate}</td>
      <td>¥${(c.amount / 100).toLocaleString()}</td>
      <td></td>`;
    const ops = tr.lastElementChild;
    ops.append(
      btn("生成续约计划", async () => {
        await api("/api/plans/generate", { contractId: c.id });
        refresh();
      }),
      btn("延期", async () => {
        const d = prompt("新的到期日 (YYYY-MM-DD):", c.endDate);
        if (!d) return;
        await api(`/api/contracts/${c.id}/extend`, { newEnd: d });
        refresh();
      }),
      btn("切换负责人", async () => {
        const o = prompt("新的客户经理:", c.owner);
        if (!o) return;
        await api(`/api/contracts/${c.id}/owner`, { owner: o });
        refresh();
      })
    );
    tbody.appendChild(tr);
  }
}

function renderTasks(tasks) {
  const tbody = document.querySelector("#tasks tbody");
  tbody.innerHTML = "";
  for (const t of tasks) {
    const tr = document.createElement("tr");
    const lockMark = t.locked ? ' <span class="locked">[锁定]</span>' : "";
    tr.innerHTML = `
      <td>${t.id}</td>
      <td>${t.contractId}</td>
      <td>${t.title}${lockMark}</td>
      <td>${t.dueDate}</td>
      <td>${t.assignee}</td>
      <td><span class="badge ${t.status}">${statusText[t.status] || t.status}</span></td>
      <td>${(t.dependsOn || []).join(", ") || "-"}</td>
      <td>${(t.sources || []).length} 个来源</td>
      <td></td>`;
    const ops = tr.lastElementChild;
    if (t.status !== "done" && t.status !== "cancelled") {
      ops.append(
        btn("完成", async () => {
          await api(`/api/tasks/${t.id}/complete`);
          refresh();
        })
      );
    }
    ops.append(
      btn(t.locked ? "解锁" : "锁定", async () => {
        await api(`/api/tasks/${t.id}/lock`, { locked: !t.locked });
        refresh();
      })
    );
    tbody.appendChild(tr);
  }
}

function renderEvents(events) {
  const ul = document.querySelector("#events");
  ul.innerHTML = "";
  for (const e of events.slice().reverse()) {
    const li = document.createElement("li");
    li.innerHTML = `<span class="time">${e.time.replace("T", " ").slice(0, 19)}</span>[${e.type}] ${e.message}`;
    ul.appendChild(li);
  }
}

function btn(label, onClick) {
  const b = document.createElement("button");
  b.textContent = label;
  b.addEventListener("click", onClick);
  return b;
}

refresh();
