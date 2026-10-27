import { useEffect, useState } from "react";
import { Button } from "../../../components/ui/button";
import { Checkbox } from "../../../components/ui/checkbox";
import { Input } from "../../../components/ui/input";
import { Label } from "../../../components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "../../../components/ui/select";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { listAssetLinks, markAssetImage, unmarkAssetImage } from "../api/artAssets";
import { ART_ASSET_KIND, ART_ASSET_LABEL, type ArtAssetKind } from "../enum/artAssets";
import type { AssetImageLink } from "../types/api";
import type { ShotImage } from "../utils/projectMedia";

const kinds = [ART_ASSET_KIND.CHARACTER, ART_ASSET_KIND.LOCATION, ART_ASSET_KIND.PROP] as const;

// ShotAssetToggle lets a completed storyboard frame become a classified reusable reference.
export function ShotAssetToggle({ projectId, title, shot }: { projectId: string; title: string; shot: ShotImage }) {
  const [link, setLink] = useState<AssetImageLink | null>(null);
  const [editing, setEditing] = useState(false);
  const [kind, setKind] = useState<ArtAssetKind>(ART_ASSET_KIND.LOCATION);
  const [name, setName] = useState(`${title} · ${shot.shotId}`);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let active = true;
    setLink(null);
    setEditing(false);
    setName(`${title} · ${shot.shotId}`);
    void listAssetLinks(projectId)
      .then((items) => { if (active) setLink(items.find((item) => item.imageJobId === shot.id) || null); })
      .catch((error) => { if (active) message.error(errorMessage(error)); });
    return () => { active = false; };
  }, [projectId, shot.id, shot.shotId, title]);

  // ToggleAsset opens classification for a new asset or removes an existing association.
  async function toggleAsset(checked: boolean) {
    if (checked) { setEditing(true); return; }
    if (!link) { setEditing(false); return; }
    setBusy(true);
    try { await unmarkAssetImage(projectId, shot.id); setLink(null); setEditing(false); message.success("已从美术资产中移除"); }
    catch (error) { message.error(errorMessage(error)); }
    finally { setBusy(false); }
  }

  // SaveAsset persists the image, category, name, and existing prompt association.
  async function saveAsset() {
    if (!name.trim() || kind === ART_ASSET_KIND.UNCLASSIFIED) return;
    setBusy(true);
    try {
      const saved = await markAssetImage(projectId, shot.id, kind, name.trim());
      setLink(saved);
      setEditing(false);
      message.success("已加入美术资产");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setBusy(false); }
  }

  return <section className="space-y-3 rounded-lg bg-[#101a33] p-3" aria-label="资产关联">
    <div className="flex items-center gap-2">
      <Checkbox id={`asset-${shot.id}`} checked={!!link || editing} disabled={busy} onCheckedChange={(value) => { void toggleAsset(value === true); }} />
      <Label htmlFor={`asset-${shot.id}`} className="cursor-pointer">加入美术资产，供后续镜头保持一致</Label>
    </div>
    {link && !editing && <p className="text-xs text-[#c9d4eb]">{ART_ASSET_LABEL[link.kind]} · {link.name}</p>}
    {editing && <div className="grid gap-3 sm:grid-cols-[160px_1fr_auto] sm:items-end">
      <div className="space-y-1"><Label htmlFor={`asset-kind-${shot.id}`}>资产类型</Label><Select value={kind} onValueChange={(value) => setKind(value as ArtAssetKind)}><SelectTrigger id={`asset-kind-${shot.id}`} className="w-full bg-[#17213d]"><SelectValue /></SelectTrigger><SelectContent>{kinds.map((item) => <SelectItem key={item} value={item}>{ART_ASSET_LABEL[item]}</SelectItem>)}</SelectContent></Select></div>
      <div className="space-y-1"><Label htmlFor={`asset-name-${shot.id}`}>资产名称</Label><Input id={`asset-name-${shot.id}`} value={name} onChange={(event) => setName(event.target.value)} maxLength={120} className="border-transparent bg-[#17213d] focus-visible:ring-2" /></div>
      <Button type="button" size="sm" disabled={busy || !name.trim()} onClick={() => void saveAsset()}>保存资产</Button>
    </div>}
  </section>;
}
