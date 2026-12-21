import { useEffect, useMemo, useState } from "react";
import { RefreshCw } from "lucide-react";
import { Button } from "../../../components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "../../../components/ui/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../../components/ui/tabs";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { generateAssetVersion, listAssetLinks, listAssetSelections, selectAssetVersion } from "../api/artAssets";
import { listAssetJobs } from "../api/media";
import { ART_ASSET_KIND, ART_ASSET_LABEL, type ArtAssetKind } from "../enum/artAssets";
import type { AssetImageLink, ChatJob } from "../types/api";
import type { Project } from "../types/project";
import { buildArtAssets, type ArtAsset } from "../utils/artAssets";
import { ArtAssetCard } from "./ArtAssetCard";

const sections: ArtAssetKind[] = [ART_ASSET_KIND.CHARACTER, ART_ASSET_KIND.LOCATION, ART_ASSET_KIND.PROP, ART_ASSET_KIND.UNCLASSIFIED];

// ArtAssetsDialog manages reusable character, location, and prop references.
export function ArtAssetsDialog({ project, open, onOpenChange }: { project: Project; open: boolean; onOpenChange: (open: boolean) => void }) {
  const [jobs, setJobs] = useState<ChatJob[]>([]);
  const [selections, setSelections] = useState<Record<string, string>>({});
  const [links, setLinks] = useState<AssetImageLink[]>([]);
  const [loading, setLoading] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const assets = useMemo(() => buildArtAssets(project.revisionId, jobs, selections, links), [project.revisionId, jobs, selections, links]);
  const visibleSections = sections.filter((kind) => assets.some((asset) => asset.kind === kind));

  useEffect(() => {
    if (!open || !project.revisionId) return;
    let active = true;
    let timer: number | undefined;
    let failureNotified = false;
    // Refresh reads image jobs and chosen asset versions while the library is open.
    async function refresh() {
      try {
        const [items, chosen, associated] = await Promise.all([listAssetJobs(project.id, project.revisionId), listAssetSelections(project.id), listAssetLinks(project.id)]);
        if (active) { setJobs(items); setSelections(chosen); setLinks(associated); }
      } catch (error) {
        if (active && !failureNotified) {
          failureNotified = true;
          message.warning(`资产列表暂时无法刷新，正在自动重试：${errorMessage(error)}`);
        }
      } finally {
        if (active) {
          setLoading(false);
          timer = window.setTimeout(() => { void refresh(); }, 5000);
        }
      }
    }
    setJobs([]);
    setSelections({});
    setLinks([]);
    setLoading(true);
    void refresh();
    return () => { active = false; window.clearTimeout(timer); };
  }, [open, project.id, project.revisionId]);

  // GenerateVersion submits an edited prompt without replacing the selected reference.
  async function generateVersion(asset: ArtAsset, source: ChatJob, prompt: string) {
    setBusyId(asset.id);
    try {
      const job = await generateAssetVersion(project.id, asset.id, source.id, prompt, crypto.randomUUID());
      setJobs((current) => [job, ...current]);
      setLinks((current) => [{ imageJobId: job.id, assetId: asset.id, kind: asset.kind, name: asset.name, prompt }, ...current]);
      message.success("新版本已提交，完成后可选用");
      return true;
    } catch (error) { message.error(errorMessage(error)); return false; }
    finally { setBusyId(null); }
  }

  // SelectVersion persists the chosen image for future reference.
  async function selectVersion(asset: ArtAsset, job: ChatJob) {
    setBusyId(asset.id);
    try {
      await selectAssetVersion(project.id, asset.id, job.id);
      setSelections((current) => ({ ...current, [asset.id]: job.id }));
      message.success("已选用参考图");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setBusyId(null); }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] w-[min(96vw,1200px)] max-w-none overflow-y-auto border-border bg-card text-foreground sm:max-w-none">
        <DialogHeader>
          <DialogTitle>美术资产 · {project.title}</DialogTitle>
          <p className="text-sm text-muted-foreground">管理人物、场景和物品的共用参考图与提示词；剧情镜头图片在各节点的分镜图库查看。</p>
        </DialogHeader>
        <div className="flex justify-end">
          <Button type="button" variant="ghost" aria-label="刷新美术资产" onClick={() => {
            setLoading(true);
            void Promise.all([listAssetJobs(project.id, project.revisionId), listAssetSelections(project.id), listAssetLinks(project.id)])
              .then(([items, chosen, associated]) => { setJobs(items); setSelections(chosen); setLinks(associated); })
              .catch((error) => message.error(errorMessage(error)))
              .finally(() => setLoading(false));
          }}><RefreshCw size={14} /> 刷新</Button>
        </div>
        {loading && <p role="status">正在读取资产…</p>}
        {!loading && assets.length === 0 && <p className="rounded-lg bg-card p-4 text-sm text-muted-foreground">当前作品还没有美术设定资产。可通过美术设定生成角色、场景和物品参考图。</p>}
        {visibleSections.length > 0 && <Tabs defaultValue={visibleSections[0]}>
          <TabsList className="flex h-auto flex-wrap bg-card">
            {visibleSections.map((kind) => <TabsTrigger key={kind} value={kind}>{ART_ASSET_LABEL[kind]} · {assets.filter((asset) => asset.kind === kind).length}</TabsTrigger>)}
          </TabsList>
          {visibleSections.map((kind) => <TabsContent key={kind} value={kind} className="grid gap-4 pt-3 sm:grid-cols-2 xl:grid-cols-3">
            {assets.filter((asset) => asset.kind === kind).map((asset) => <ArtAssetCard key={asset.id} asset={asset} projectId={project.id} busy={busyId === asset.id} onGenerate={generateVersion} onSelect={selectVersion} />)}
          </TabsContent>)}
        </Tabs>}
      </DialogContent>
    </Dialog>
  );
}
