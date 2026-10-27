// StoryboardRequest describes the selected canvas scope without fixing the number of shots.
export function storyboardRequest(nodeId: string | null, title?: string) {
  return nodeId
    ? `为选中片段「${title || nodeId}」生成完整的多镜头分镜与每镜生图提示词，并提交每张镜头图片任务。只处理该片段。`
    : "为当前作品全部剧情和结局节点生成完整的多镜头分镜与每镜生图提示词，并提交所有镜头图片任务。必须覆盖全部节点。";
}

// VideoRequest asks for a node video assembled from completed shots in the selected scope.
export function videoRequest(nodeId: string | null, title?: string) {
  return nodeId
    ? `使用选中片段「${title || nodeId}」至少两张已完成的分镜图片，按剧情顺序生成这个片段的视频。只处理该片段。`
    : "使用当前作品每个剧情和结局节点至少两张已完成的分镜图片，按剧情顺序生成全部节点视频。必须覆盖全部节点。";
}
