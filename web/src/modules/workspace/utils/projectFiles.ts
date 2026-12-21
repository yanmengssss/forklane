// DownloadProjectBundle saves the editable project as a local JSON file.
export function downloadProjectBundle(title: string, bundle: Record<string, unknown>) {
  const blob = new Blob([JSON.stringify(bundle)], { type: "application/json;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `${title.replace(/[<>:"/\\|?*\x00-\x1f]/g, "_") || "作品"}.forklane.json`;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
