const jsonHeaders = { "Content-Type": "application/json" };

async function request(path, options = {}) {
  const response = await fetch(path, {
    headers: options.body ? jsonHeaders : undefined,
    ...options,
  });
  let payload = null;
  const contentType = response.headers.get("Content-Type") || "";
  if (contentType.includes("application/json")) {
    payload = await response.json();
  }
  if (!response.ok) {
    throw new Error(payload?.error || `请求失败（${response.status}）`);
  }
  return payload;
}

function queryString(params) {
  const query = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== "") {
      query.set(key, value);
    }
  });
  const value = query.toString();
  return value ? `?${value}` : "";
}

export const api = {
  meta() {
    return request("/api/meta");
  },
  analytics(filters) {
    return request(`/api/analytics${queryString(filters)}`);
  },
  users(filters) {
    return request(`/api/users${queryString(filters)}`);
  },
  detail(userId) {
    return request(`/api/users/${encodeURIComponent(userId)}`);
  },
  diff(userId, from, to) {
    return request(`/api/users/${encodeURIComponent(userId)}/diff${queryString({ from, to })}`);
  },
  reanalyze(userId, body) {
    return request(`/api/users/${encodeURIComponent(userId)}/reanalyze`, {
      method: "POST",
      body: JSON.stringify(body),
    });
  },
  adjust(userId, body) {
    return request(`/api/users/${encodeURIComponent(userId)}/adjust`, {
      method: "POST",
      body: JSON.stringify(body),
    });
  },
};
