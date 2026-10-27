export const ART_ASSET_KIND = {
  CHARACTER: "character",
  LOCATION: "location",
  PROP: "prop",
  UNCLASSIFIED: "unclassified",
} as const;

export type ArtAssetKind = typeof ART_ASSET_KIND[keyof typeof ART_ASSET_KIND];

export const ART_ASSET_LABEL: Record<ArtAssetKind, string> = {
  character: "人物",
  location: "场景",
  prop: "物品",
  unclassified: "待归类",
};
