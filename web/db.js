/* IndexedDB 封装：drafts 保存待提交草稿，records 保存已提交记录。 */
(function () {
  const DB_NAME = "inspection-db";
  const DB_VERSION = 1;
  const STORE_DRAFTS = "drafts";
  const STORE_RECORDS = "records";

  let dbPromise = null;

  function openDB() {
    if (dbPromise) return dbPromise;
    dbPromise = new Promise((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, DB_VERSION);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(STORE_DRAFTS)) {
          db.createObjectStore(STORE_DRAFTS, { keyPath: "clientId" });
        }
        if (!db.objectStoreNames.contains(STORE_RECORDS)) {
          db.createObjectStore(STORE_RECORDS, { keyPath: "clientId" });
        }
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error);
    });
    return dbPromise;
  }

  function tx(storeName, mode) {
    return openDB().then(
      (db) => db.transaction(storeName, mode).objectStore(storeName)
    );
  }

  function requestToPromise(request) {
    return new Promise((resolve, reject) => {
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
    });
  }

  function getAll(storeName) {
    return tx(storeName, "readonly").then((store) => requestToPromise(store.getAll()));
  }

  function put(storeName, value) {
    return tx(storeName, "readwrite").then((store) => requestToPromise(store.put(value)));
  }

  function remove(storeName, key) {
    return tx(storeName, "readwrite").then((store) =>
      requestToPromise(store.delete(key))
    );
  }

  window.InspectionDB = {
    getDrafts() {
      return getAll(STORE_DRAFTS).then((rows) =>
        rows.sort((a, b) => (a.createdAt < b.createdAt ? 1 : -1))
      );
    },
    putDraft(draft) {
      return put(STORE_DRAFTS, draft);
    },
    deleteDraft(clientId) {
      return remove(STORE_DRAFTS, clientId);
    },
    getRecords() {
      return getAll(STORE_RECORDS).then((rows) =>
        rows.sort((a, b) => (b.serverId || 0) - (a.serverId || 0))
      );
    },
    putRecord(record) {
      return put(STORE_RECORDS, record);
    },
  };
})();
