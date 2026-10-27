import { Card } from "../../../components/ui/card";
import { useImageUrl } from "../utils/useImageUrl";

// SavedPosterCard resolves a node's uploaded image key before showing it in the gallery.
export function SavedPosterCard({ title, imageKey }: { title: string; imageKey: string }) {
  const url = useImageUrl(imageKey);
  if (!url) return null;
  return <Card className="min-w-0 overflow-hidden border-[#6674aa66] bg-[#17213d] p-2">
    <img src={url} alt={title} className="aspect-video w-full rounded-md object-cover" />
    <p className="line-clamp-2 p-2 text-xs text-[#c9d4eb]">{title} · 上传封面</p>
  </Card>;
}
