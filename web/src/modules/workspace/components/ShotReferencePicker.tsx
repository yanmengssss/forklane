import { Checkbox } from "../../../components/ui/checkbox";
import { Label } from "../../../components/ui/label";
import { ART_ASSET_LABEL } from "../enum/artAssets";
import type { AssetImageLink } from "../types/api";

type Props = {
  shotId: string;
  assets: AssetImageLink[];
  selectedIds: string[];
  onChange: (ids: string[]) => void;
  loading?: boolean;
};

// ShotReferencePicker displays reusable art assets as directly selectable storyboard references.
export function ShotReferencePicker({ shotId, assets, selectedIds, onChange, loading = false }: Props) {
  return <section className="space-y-2" aria-label="关联角色、场景和道具">
    <p className="text-xs font-medium text-[#b6c4e2]">关联角色 / 场景 / 道具</p>
    {loading ? <p className="text-xs text-[#aab8d4]" role="status">正在加载美术资产…</p> : assets.length ? <div className="flex flex-wrap gap-2">
      {assets.map((asset) => {
        const checked = selectedIds.includes(asset.assetId);
        const id = `shot-ref-${shotId}-${asset.assetId}`;
        return <div key={asset.assetId} className={`flex min-w-0 items-center gap-2 rounded-lg border px-2.5 py-1.5 transition-colors ${checked ? "border-[#a99bff99] bg-[#a99bff1f]" : "border-[#6674aa55] bg-[#17213d] hover:border-[#8291b7]"}`}>
          <Checkbox id={id} checked={checked} onCheckedChange={(value) => onChange(value === true ? [...selectedIds, asset.assetId] : selectedIds.filter((item) => item !== asset.assetId))} />
          <Label htmlFor={id} className="cursor-pointer break-words text-xs text-[#e8eaff]">{asset.name || asset.assetId}<span className="ml-1 text-[#aab8d4]">{ART_ASSET_LABEL[asset.kind]}</span></Label>
        </div>;
      })}
    </div> : <p className="text-xs text-[#aab8d4]">暂无美术资产</p>}
  </section>;
}
