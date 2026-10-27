import React, { useRef, useState } from "react";
import { Button, Input } from "../../../components/ui";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { uploadImage } from "../api/images";

// SceneImageField uploads a scene image through a shadcn button and hidden file input.
export function SceneImageField({
  onUploaded,
}: {
  onUploaded: (key: string) => void;
}) {
  const [uploading, setUploading] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  // HandleImageUpload stores the chosen scene image and reports the saved key.
  async function handleImageUpload(event: React.ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file || uploading) return;
    setUploading(true);
    try {
      const image = await uploadImage(file);
      onUploaded(image.key);
      message.success("画面已上传");
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setUploading(false);
      event.target.value = "";
    }
  }

  return (
    <div className="mb-4 flex flex-col gap-2 text-[11px] font-semibold">
      <span>自定义节点封面</span>
      <Input
        ref={fileInput}
        type="file"
        className="sr-only"
        accept="image/jpeg,image/png,image/gif,image/webp"
        disabled={uploading}
        onChange={handleImageUpload}
      />
      <Button
        type="button"
        disabled={uploading}
        onClick={() => fileInput.current?.click()}
      >
        {uploading ? "上传中…" : "上传封面"}
      </Button>
    </div>
  );
}
