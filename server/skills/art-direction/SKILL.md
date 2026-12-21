---
name: art-direction
description: 为 Forklane 互动作品建立可复用的画风、角色、场景和道具设定及版本引用；用于新作品视觉设定或局部视觉修改，不负责剧情跳转。
---

# 美术设定

先读 [交接契约](../contract.md)。读取已验证的故事、人物事实与所选主题配方。美术设定服务剧情和玩家视角，不从参考作品复制可识别画面。

## 任务

定义作品级视觉语言：画幅、媒介、线条/质感、色彩、光线、年代和禁止漂移的特征，并沉淀为一段可逐字复用的 `styleGuide.styleAnchor`（推荐英文，固定画风、16:9 构图、无文字/气泡/水印）。为每个主要角色建立稳定身份锚点 `identityAnchor`（年龄、脸型、五官、发型发色、标志特征、默认服装），区分恒定特征与随剧情变化的服装、伤痕和情绪；为反复出现的场景与关键道具建立空间、形状和状态说明。

如需要生成参考图，先完成角色/场景设定及生图提示词。为保证跨镜头一致性，所有资产 `imagePrompts` 必须遵守以下模板，**禁止把带复杂背景或强剧情光影的画面当作角色参考图**：
- **角色资产（character）**：中性浅灰棚拍纯色背景、均匀柔和无阴影打光、三视图/多角度（正面全身、四分之三身、面部特写，中性表情），逐字拼入 `styleAnchor` + 锁定外貌与默认服装；明确 `No background props, no dramatic colored lighting, no text labels`。
- **场景资产（location）**：**空镜无人（NO people or characters）**、平视广角、清晰建筑结构与固定标志物，逐字拼入 `styleAnchor` 与固定光色。
- **物品资产（prop）**：中性纯色底、居中特写、明确材质/颜色/形状细节，逐字拼入 `styleAnchor`。

系统会在本次结构化交付校验通过后，自动把 `imagePrompts` 提交到异步生图队列；你无需调用媒体接口，也不要在回复中声称无法提交生图任务。图片生成和挑选由后续媒体流程完成；文本设定不能代替已验证图片。每次设定变更列出引用它的镜头和可能受影响的节点视频。

## 交付

输出 `styleGuide`、`characterSheets`、`locationSheets`、`propSheets`、`referencePlan`、`imagePrompts`、`assumptions`、`issues`。`styleGuide` 须包含可直接拼接的 `styleAnchor` 字符串；每张设定卡含稳定 ID、版本、`identityAnchor`（锁定描述）、连续性约束及允许变化项；`imagePrompts` 每项包含稳定 `assetId` 和可直接生图的 `prompt`。设定经校验后提交生图队列；文本设定本身不是图片资产。

## 自查

对照剧本检查年龄、关系、地点、道具归属和阶段变化；检查同一角色跨路径可识别，分支导致的外观变化有明确触发点。不得把图像模型的随机一致性当作版本引用。
