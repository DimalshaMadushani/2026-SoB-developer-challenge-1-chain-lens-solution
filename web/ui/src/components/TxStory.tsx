import React from "react";
import { buildTxStory } from "../lib/story";

export default function TxStory({ tx }: { tx: any }) {
  const s = buildTxStory(tx);

  return (
    <div className="story-grid">
      <StoryBox title="What Happened" icon="⟳">
        {s.whatHappened}
      </StoryBox>
      <StoryBox title="Who Paid Whom" icon="→">
        {s.whoPaidWhom}
      </StoryBox>
      <StoryBox title="What Did It Cost" icon="◈">
        {s.cost}
      </StoryBox>
      <StoryBox title="Anything Risky" icon="⚑">
        {s.risky.length === 0 ? (
          <span>No obvious red flags detected.</span>
        ) : (
          <ul className="story-risky-list">
            {s.risky.map((x: string, i: number) => (
              <li key={i} className="story-risky-item">{x}</li>
            ))}
          </ul>
        )}
      </StoryBox>
    </div>
  );
}

function StoryBox({ title, icon, children }: { title: string; icon: string; children: React.ReactNode }) {
  return (
    <div className="story-box">
      <div className="story-box-title">{icon} {title}</div>
      <div className="story-box-content">{children}</div>
    </div>
  );
}
