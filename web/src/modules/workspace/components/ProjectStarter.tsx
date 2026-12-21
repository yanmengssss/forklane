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
        <div className="mb-3 flex justify-between">
          <Label htmlFor="story-theme">故事主题</Label>
          <span className="text-xs text-muted-foreground tabular-nums">{theme.length} / 100</span>
        </div>
        <Textarea
          id="story-theme"
          value={theme}
          onChange={(event) => setTheme(event.target.value)}
          placeholder="例如，渡口只剩一条船，你会带谁离开？"
          rows={3}
          required
          maxLength={100}
        />
        <div className="starter-actions">
          <Select defaultValue={STORY_STYLE.LIFE_SIMULATION}>
            <SelectTrigger
              aria-label="作品类型"
              className="w-[145px] border-0 bg-secondary text-xs text-foreground"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent className="bg-card text-foreground">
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
