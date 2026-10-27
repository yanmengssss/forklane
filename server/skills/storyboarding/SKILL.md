---
name: storyboarding
description: 将 Forklane 的剧情节点拆成有顺序的镜头、画面动作、旁白对应和声音提示；用于节点视频分镜或单镜头修改，不决定玩家分支规则。
---

# 分镜

先读 [交接契约](../contract.md)。以已验证剧本和美术设定版本为输入，逐节点做分镜；玩家选择发生在节点视频结束或指定的互动点，由播放器显示选项，不把所有选项预先讲成已发生事实。

## 任务

每个镜头说明叙事作用、画面正在发生的动作、景别或视角、角色/场景/道具引用及声音提示。标明它覆盖的旁白句或对白 ID、与上镜连续的动作/道具状态，以及进入下一镜的原因。镜头可为静态漫画画面或后续视频素材，不把镜头运动写成必须生成连续动作视频。

分支发生前的公共节点不得泄露某条分支的既定结果；不同路线共享镜头时确认人物与道具状态兼容。关键选择之前留出读懂处境的画面；选项出现时保证画面和字幕不互相遮挡。

## 交付

输出 `nodeBoards`、`assetReferences`、`audioCues`、`assumptions`、`issues`。`nodeBoards[nodeId].shots` 是有序镜头对象，至少有稳定 `shotId`、`purpose`、`visualAction`、`framing`、`imagePrompt`、`subtitle`、`durationSeconds`、`narrationIds`、`characterVersionIds`、`locationVersionId`、`continuityAnchor`。每个 `imagePrompt` 对应一个异步生图任务；`subtitle` 是该镜头实际展示的短句，应与当前节点剧情正文一致，不提前叙述尚未作出的玩家选择；`durationSeconds` 为 1–10 秒，按字幕阅读和画面动作安排。声音提示区分旁白、对白、环境音、音效和音乐意图。当前 `story.shots` 只校验字符串数组，详细镜头对象不得直接写入该字段。

每个镜头的 `referenceAssetIds` 从上下文的 `selectedArtAssets` 选取实际出镜的人物、场景或物品资产 ID，最多三个；没有合适的已选参考图时使用空数组。生图任务会固定提交时选中的图片版本，不能用其他镜头图或未选用的资产冒充参考图。

## 时间与验收

可以先估算节奏，但不得把估算时长当最终时间线。配音生成后以实际音频和分句时间校准镜头、字幕与节点视频，三者消费同一份时间数据。检查每个镜头有明确功能、引用版本存在、画面与声音关系可解释，并能局部返工而不重做整条路线。
