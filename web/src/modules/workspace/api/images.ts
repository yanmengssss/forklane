import { request } from "../../../utils/request";
import type { ImageAsset } from "../types/api";

const imageUrls = new Map<string, string>();

// ClearImageCache discards URL previews when the signed-in user changes.
export function clearImageCache() {
  imageUrls.clear();
}

// ResolveImage loads an owned image URL from the service and caches it in memory.
export async function resolveImage(key: string): Promise<string> {
  if (!key) return "";
  if (imageUrls.has(key)) return imageUrls.get(key)!;
  const image = (
    await request.get<{ image: ImageAsset }>("/images", { params: { key } })
  ).image;
  imageUrls.set(key, image.url);
  return image.url;
}

// UploadImage sends a file straight to OSS and registers its key on the server.
export async function uploadImage(file: File) {
  const ext = file.name.split(".").at(-1)?.toLowerCase();
  if (
    !file.type.startsWith("image/") ||
    !ext ||
    !["jpg", "jpeg", "png", "gif", "webp"].includes(ext)
  )
    throw new Error("请选择 JPG、PNG、GIF 或 WebP 图片");
  if (file.size > 10 * 1024 * 1024) throw new Error("图片不能超过 10 MB");
  const ticket = (
    await request.get<{
      upload: { token: string; key: string; uploadUrl: string };
    }>("/images/upload-token", { params: { ext } })
  ).upload;
  const form = new FormData();
  form.append("token", ticket.token);
  form.append("key", ticket.key);
  form.append("file", file, file.name);
  await request.uploadForm(ticket.uploadUrl, form);
  const image = (
    await request.post<{ image: ImageAsset }>("/images", { key: ticket.key })
  ).image;
  imageUrls.set(image.key, image.url);
  return image;
}
