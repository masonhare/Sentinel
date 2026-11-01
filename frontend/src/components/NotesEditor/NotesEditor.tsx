import { useState } from "react";
import type { ApiChange } from "../../api/types";
import { updateNotes } from "../../api/client";
import { date } from "../../format";
import "./NotesEditor.css";
import { useViewState } from "../../viewState";

const MAX_NOTES = 4000;

export default function NotesEditor({
  change,
  onSaved,
  disabled,
}: {
  change: ApiChange;
  onSaved: (updated: ApiChange) => void;
  disabled?: boolean;
}) {
  const [text, setText] = useState(change.notes ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [reviewer, setReviewer] = useViewState("reviewer.name", "");

  const reviewerChanged = reviewer.trim() !== "" && reviewer.trim() !== (change.reviewedBy ?? "");
  const unchanged = text === (change.notes ?? "") && !reviewerChanged;

  async function save() {
    setSaving(true);
    setError("");
    try {
      const updated = await updateNotes(change.id, text, reviewer.trim());
      onSaved(updated);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Notes could not be saved");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="notes-editor">
      <h3>Investigation notes</h3>
      <label className="reviewer-name">
        Your name
        <input
          value={reviewer}
          onChange={(e) => setReviewer(e.target.value)}
          maxLength={200}
          placeholder="Saved in this browser"
          disabled={disabled}
        />
      </label>
      {change.reviewedBy && <small>Last reviewed by {change.reviewedBy}</small>}
      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        maxLength={MAX_NOTES}
        rows={4}
        placeholder="What did you find? Who did you check with?"
        disabled={disabled || saving}
      />
      <div className="row">

        <small>
          {text.length} / {MAX_NOTES}
          {change.notesUpdatedAt && ` · Last saved ${date(change.notesUpdatedAt)}`}
        </small>


        <button
          className="push"
          onClick={() => void save()}
          disabled={disabled || saving || unchanged}
        >
          {saving ? "Saving…" : "Save notes"}
        </button>
      </div>
      {error && <p role="alert" className="notice error">{error}</p>}
    </div>
  );
}