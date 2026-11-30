"use strict";

const state = {
  participants: [],
  slots: [],
  selectedSlot: null,
  displayTz: Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Shanghai",
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `请求失败 (${res.status})`);
    err.status = res.status;
    err.body = body;
    throw err;
  }
  return body;
}

function fmt(iso, tz) {
  return new Date(iso).toLocaleString("zh-CN", {
    timeZone: tz || state.displayTz,
    month: "2-digit", day: "2-digit", weekday: "short",
    hour: "2-digit", minute: "2-digit", hour12: false,
  });
}

function fmtRange(startIso, endIso, tz) {
  const s = new Date(startIso), e = new Date(endIso);
  const date = s.toLocaleDateString("zh-CN", { timeZone: tz || state.displayTz, month: "2-digit", day: "2-digit", weekday: "short" });
  const t = (d) => d.toLocaleTimeString("zh-CN", { timeZone: tz || state.displayTz, hour: "2-digit", minute: "2-digit", hour12: false });
  return `${date} ${t(s)}–${t(e)}`;
}

function selectedParticipantIds() {
  return [...document.querySelectorAll("#participantList input:checked")].map((c) => c.value);
}

function chosenParticipants() {
  const ids = selectedParticipantIds();
  return state.participants.filter((p) => ids.includes(p.id));
}

function readAgenda() {
  return [...document.querySelectorAll("#agendaEditor .agenda-row")]
    .map((row) => ({
      title: row.querySelector(".a-title").value.trim(),
      owner: row.querySelector(".a-owner").value.trim(),
      durationMinutes: parseInt(row.querySelector(".a-min").value, 10) || 0,
    }))
    .filter((it) => it.title);
}

// ---------- participants & form ----------

async function initParticipants() {
  state.participants = await api("/api/participants");
  const box = $("participantList");
  box.innerHTML = "";
  for (const p of state.participants) {
    const label = document.createElement("label");
    label.innerHTML = `<input type="checkbox" value="${p.id}" hidden> ${p.name} <span class="tz">${p.timeZone}</span>`;
    label.querySelector("input").addEventListener("change", (e) => {
      label.classList.toggle("checked", e.target.checked);
    });
    box.appendChild(label);
  }
}

function initTzPicker() {
  const zones = ["Asia/Shanghai", "Asia/Tokyo", "Europe/London", "America/New_York", "UTC"];
  if (!zones.includes(state.displayTz)) zones.unshift(state.displayTz);
  const sel = $("displayTz");
  sel.innerHTML = zones.map((z) => `<option ${z === state.displayTz ? "selected" : ""}>${z}</option>`).join("");
  sel.addEventListener("change", () => {
    state.displayTz = sel.value;
    if (state.slots.length) renderSlots(state.slots, $("slotList"), pickSlot);
    loadBookings();
  });
}

function addAgendaRow(item = {}) {
  const row = document.createElement("div");
  row.className = "agenda-row";
  row.innerHTML = `
    <input type="text" class="a-title" placeholder="议题" value="${item.title || ""}">
    <input type="text" class="a-owner" placeholder="负责人" value="${item.owner || ""}">
    <input type="number" class="a-min" min="5" step="5" placeholder="分钟" value="${item.durationMinutes || ""}">
    <button type="button" class="a-del">删除</button>`;
  row.querySelector(".a-del").addEventListener("click", () => row.remove());
  $("agendaEditor").appendChild(row);
}

// ---------- slot list ----------

async function findSlots() {
  $("formError").hidden = true;
  const ids = selectedParticipantIds();
  if (!ids.length) {
    $("formError").textContent = "请至少选择一位参与人";
    $("formError").hidden = false;
    return;
  }
  const req = {
    participantIds: ids,
    durationMinutes: parseInt($("duration").value, 10),
    prepMinutes: parseInt($("prep").value, 10),
    days: parseInt($("days").value, 10),
  };
  const data = await api("/api/slots", { method: "POST", body: JSON.stringify(req) });
  state.slots = data.slots || [];
  state.selectedSlot = null;
  $("confirmCard").hidden = true;
  $("slotsCard").hidden = false;
  renderSlots(state.slots, $("slotList"), pickSlot);
}

function localTimesLine(slot, participants) {
  return participants
    .map((p) => `${p.name} ${fmt(slot.start, p.timeZone)}`)
    .join("　");
}

function renderSlots(slots, container, onPick, participants) {
  container.innerHTML = "";
  if (!slots.length) {
    container.innerHTML = '<p class="hint">该范围内没有候选时隙，请调整条件。</p>';
    return;
  }
  participants = participants || chosenParticipants();
  for (const slot of slots) {
    const div = document.createElement("div");
    div.className = "slot " + (slot.available ? "available" : "unavailable");
    const info = document.createElement("div");
    let html = `<div class="time">${fmtRange(slot.start, slot.end)}（${state.displayTz}）</div>`;
    if (slot.prepMinutes > 0) {
      html += `<div class="meta">准备时间 ${slot.prepMinutes} 分钟：${fmt(slot.prepStart)} 起</div>`;
    }
    if (participants.length) {
      html += `<div class="local-times">${localTimesLine(slot, participants)}</div>`;
    }
    if (slot.outsideHours && slot.outsideHours.length) {
      html += `<div class="conflicts">超出工作时间：${slot.outsideHours.join("、")}</div>`;
    }
    if (slot.conflicts && slot.conflicts.length) {
      html += '<div class="conflicts">' + slot.conflicts.map((c) =>
        `<div>⚠ ${c.participantName}：${c.eventTitle}（${fmtRange(c.start, c.end)}）${c.duringPrep ? "［准备时段］" : ""}</div>`
      ).join("") + "</div>";
    }
    info.innerHTML = html;
    div.appendChild(info);
    const side = document.createElement("div");
    if (slot.available) {
      const btn = document.createElement("button");
      btn.className = "primary";
      btn.textContent = "选择";
      btn.addEventListener("click", () => onPick(slot));
      side.appendChild(btn);
    } else {
      side.innerHTML = '<span class="badge warn">有冲突</span>';
    }
    div.appendChild(side);
    container.appendChild(div);
  }
}

// ---------- confirm & create ----------

function pickSlot(slot) {
  state.selectedSlot = slot;
  $("confirmCard").hidden = false;
  $("confirmError").hidden = true;
  const title = $("title").value.trim() || "（未命名会议）";
  const names = chosenParticipants().map((p) => p.name).join("、");
  $("confirmSummary").innerHTML = `
    <p><strong>${title}</strong></p>
    <p>时间：${fmtRange(slot.start, slot.end)}（${state.displayTz}）</p>
    ${slot.prepMinutes > 0 ? `<p>准备时间：${slot.prepMinutes} 分钟（${fmt(slot.prepStart)} 起）</p>` : ""}
    <p>参与人：${names}</p>
    <p class="hint">点击“确认预约”后系统将再次校验该时隙是否仍可用。</p>`;
  $("confirmCard").scrollIntoView({ behavior: "smooth" });
}

async function confirmBooking() {
  const slot = state.selectedSlot;
  if (!slot) return;
  const btn = $("confirmBooking");
  btn.disabled = true;
  $("confirmError").hidden = true;
  const req = {
    title: $("title").value.trim(),
    participantIds: selectedParticipantIds(),
    start: slot.start,
    durationMinutes: parseInt($("duration").value, 10),
    prepMinutes: parseInt($("prep").value, 10),
    agenda: readAgenda(),
  };
  try {
    await api("/api/bookings", { method: "POST", body: JSON.stringify(req) });
    state.selectedSlot = null;
    $("confirmCard").hidden = true;
    $("slotsCard").hidden = true;
    state.slots = [];
    await loadBookings();
  } catch (err) {
    // 创建失败：保留表单输入，刷新时隙列表让用户改选其他时隙。
    const msg = err.status === 409
      ? "该时隙刚被占用，请从更新后的列表中另选时隙。"
      : `创建失败：${err.message}`;
    $("confirmError").textContent = msg;
    $("confirmError").hidden = false;
    await findSlots();
    $("confirmCard").hidden = true;
  } finally {
    btn.disabled = false;
  }
}

// ---------- booking records ----------

async function loadBookings() {
  const data = await api("/api/bookings");
  const list = $("bookingList");
  list.innerHTML = "";
  const bookings = data.bookings || [];
  if (!bookings.length) {
    list.innerHTML = '<p class="hint">暂无预约记录。</p>';
    return;
  }
  for (const b of bookings) {
    const div = document.createElement("div");
    div.className = "booking";
    const names = (b.participants || []).map((p) => `${p.name}(${p.timeZone})`).join("、");
    const agenda = (b.agendaDetail && b.agendaDetail.items) || [];
    const agendaHtml = agenda.length
      ? `<div class="agenda">议程（同步时间：${fmt(b.agendaDetail.meetingStart)}）：` +
        agenda.map((it) => `• ${it.title}${it.owner ? "／" + it.owner : ""}${it.durationMinutes ? " " + it.durationMinutes + "分钟" : ""}`).join("　") + "</div>"
      : "";
    div.innerHTML = `
      <div class="head">
        <span class="title">${b.title}</span>
        <span class="badge ${b.status === "cancelled" ? "cancelled" : "ok"}">${b.status === "cancelled" ? "已取消" : "已确认"}</span>
      </div>
      <div class="sub">${fmtRange(b.start, b.end)}（${state.displayTz}）｜准备 ${b.prepMinutes} 分钟</div>
      <div class="sub">参与人：${names}</div>
      ${agendaHtml}
      <div class="actions-row"></div>`;
    if (b.status !== "cancelled") {
      const row = div.querySelector(".actions-row");
      const reBtn = document.createElement("button");
      reBtn.textContent = "改期";
      reBtn.addEventListener("click", () => openReschedule(b));
      const cancelBtn = document.createElement("button");
      cancelBtn.textContent = "取消预约";
      cancelBtn.className = "danger";
      cancelBtn.addEventListener("click", () => cancelBooking(b));
      row.append(reBtn, cancelBtn);
    }
    list.appendChild(div);
  }
}

async function cancelBooking(b) {
  if (!confirm(`确定取消「${b.title}」吗？`)) return;
  await api(`/api/bookings/${b.id}/cancel`, { method: "POST" });
  await loadBookings();
}

// ---------- reschedule ----------

let rescheduleTarget = null;

async function openReschedule(booking) {
  rescheduleTarget = booking;
  $("rescheduleError").hidden = true;
  $("rescheduleInfo").textContent =
    `「${booking.title}」当前时间 ${fmtRange(booking.start, booking.end)}，改期后议程时间将同步更新。`;
  $("rescheduleModal").hidden = false;
  await loadRescheduleSlots();
}

async function loadRescheduleSlots() {
  const b = rescheduleTarget;
  const durationMin = Math.round((new Date(b.end) - new Date(b.start)) / 60000);
  const req = {
    participantIds: (b.participants || []).map((p) => p.id),
    durationMinutes: durationMin,
    prepMinutes: b.prepMinutes,
    days: 7,
  };
  const data = await api("/api/slots", { method: "POST", body: JSON.stringify(req) });
  // 改期时忽略本预约自身占用的时隙，其余冲突照常标注。
  const slots = (data.slots || []).map((s) => {
    const conflicts = (s.conflicts || []).filter((c) => c.bookingId !== b.id);
    return { ...s, conflicts, available: conflicts.length === 0 && !(s.outsideHours || []).length };
  });
  renderSlots(slots, $("rescheduleSlots"), doReschedule, b.participants || []);
}

async function doReschedule(slot) {
  const b = rescheduleTarget;
  $("rescheduleError").hidden = true;
  try {
    await api(`/api/bookings/${b.id}/reschedule`, {
      method: "POST",
      body: JSON.stringify({ start: slot.start }),
    });
    $("rescheduleModal").hidden = true;
    rescheduleTarget = null;
    await loadBookings();
  } catch (err) {
    $("rescheduleError").textContent =
      err.status === 409 ? "该时隙刚被占用，请另选。" : `改期失败：${err.message}`;
    $("rescheduleError").hidden = false;
    await loadRescheduleSlots();
  }
}

// ---------- init ----------

window.addEventListener("DOMContentLoaded", async () => {
  initTzPicker();
  addAgendaRow();
  $("addAgendaItem").addEventListener("click", () => addAgendaRow());
  $("findSlots").addEventListener("click", () => {
    findSlots().catch((e) => {
      $("formError").textContent = e.message;
      $("formError").hidden = false;
    });
  });
  $("confirmBooking").addEventListener("click", confirmBooking);
  $("cancelConfirm").addEventListener("click", () => { $("confirmCard").hidden = true; });
  $("closeReschedule").addEventListener("click", () => {
    $("rescheduleModal").hidden = true;
    rescheduleTarget = null;
  });
  await initParticipants();
  await loadBookings();
});
