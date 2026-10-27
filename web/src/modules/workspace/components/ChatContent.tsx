// ChatContent renders plain text as readable paragraphs and simple lists without executing markup.
export function ChatContent({ content }: { content: string }) {
  const groups = content.trim().split(/\n\s*\n/);
  return (
    <div className="chat-content">
      {groups.map((group, index) => {
        const lines = group.split("\n").map((line) => line.trim());
        if (lines.every((line) => /^[-*•]\s+/.test(line)))
          return (
            <ul key={index}>
              {lines.map((line, item) => (
                <li key={item}>{line.replace(/^[-*•]\s+/, "")}</li>
              ))}
            </ul>
          );
        if (lines.every((line) => /^\d+[.、]\s*/.test(line)))
          return (
            <ol key={index}>
              {lines.map((line, item) => (
                <li key={item}>{line.replace(/^\d+[.、]\s*/, "")}</li>
              ))}
            </ol>
          );
        return <p key={index}>{group}</p>;
      })}
    </div>
  );
}
