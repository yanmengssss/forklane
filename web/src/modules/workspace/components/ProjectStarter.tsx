import React, { useState } from "react";
import { Plus } from "lucide-react";
import { Button, Textarea } from "../../../components/ui";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../../components/ui/select";
import { Label } from "../../../components/ui/label";
import { STORY_STYLE, STORY_STYLE_LABEL } from "../enum/workspace";

// ProjectStarter collects a theme and opens a blank editable story draft.
export function ProjectStarter({
  onCreate,
}: {
  onCreate: (theme: string, style: string) => void;
}) {
  const [theme, setTheme] = useState("");
  // Submit creates an empty draft after validating the entered theme.
  function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (theme.trim()) onCreate(theme.trim(), STORY_STYLE.LIFE_SIMULATION);
  }
  return (
    <section className="starter-wrap">
      <div className="starter-heading">
        <h1>新建作品</h1>
      </div>
      <form className="starter-card" onSubmit={submit}>
        <Label htmlFor="story-theme">故事主题</Label>
        <Textarea
          id="story-theme"
          value={theme}
          onChange={(event) => setTheme(event.target.value)}
          placeholder="输入故事主题"
          rows={3}
          required
          maxLength={100}
        />
        <div className="starter-actions">
          <Select defaultValue={STORY_STYLE.LIFE_SIMULATION}>
            <SelectTrigger
              aria-label="作品类型"
              className="w-[145px] border-0 bg-[#141e3b] text-xs text-[#f4f2ff]"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent className="bg-[#17213d] text-[#f4f2ff]">
              {Object.entries(STORY_STYLE_LABEL).map(([value, label]) => (
                <SelectItem key={value} value={value}>
                  {label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button variant="primary" type="submit" disabled={!theme.trim()}>
            <Plus size={16} />
            创建作品
          </Button>
        </div>
      </form>
    </section>
  );
}
