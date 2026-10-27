// ClearLegacyBrowserData removes obsolete Forklane browser drafts and chat pointers.
export function clearLegacyBrowserData(storage: Storage) {
  for (let index = storage.length - 1; index >= 0; index--) {
    const key = storage.key(index);
    if (key?.startsWith("forklane-")) storage.removeItem(key);
  }
}
