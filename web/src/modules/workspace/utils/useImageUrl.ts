import { useEffect, useState } from "react";
import { resolveImage } from "../api/images";

// UseImageUrl resolves an OSS key for the current rendered scene.
export function useImageUrl(key?: string) {
  const [url, setUrl] = useState("");
  useEffect(() => {
    let active = true;
    setUrl("");
    if (key)
      resolveImage(key)
        .then((value) => {
          if (active) setUrl(value);
        })
        .catch(() => {});
    return () => {
      active = false;
    };
  }, [key]);
  return url;
}
