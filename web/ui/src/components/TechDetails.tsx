import React, { useState } from "react";

export default function TechDetails({ title, data }: { title: string; data: any }) {
  const [open, setOpen] = useState(false);

  return (
    <div className="tech-details-card">
      <div className="tech-details-header">
        <div className="tech-details-title">{ title }</div>
        <button className="btn-secondary" onClick={() => setOpen(v => !v)}>
          {open ? "↑ Hide" : "↓ Show"} raw JSON
        </button>
      </div>

      {open && (
        <pre className="tech-details-pre">
          {JSON.stringify(data, null, 2)}
        </pre>
      )}
    </div>
  );
}
