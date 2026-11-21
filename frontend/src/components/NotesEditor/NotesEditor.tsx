import { useState } from "react";
import type { ApiChange } from "../../api/types";
import { updateNotes } from "../../api/client";
import { date } from "../../format";
import "./NotesEditor.css";
import { useViewState } from "../../viewState";
import { portalSession } from "../../portalSession";
import PortalNotes from "../../PortalNotes";

const MAX_NOTES = 4000;
const WARNING_THRESHOLD = 3600;

export default function NotesEditor(props: { change: ApiChange; onSaved: (updated: ApiChange) => void; disabled?: boolean }) {
  return portalSession() ? <PortalNotes change={props.change}/> : <LegacyNotesEditor {...props}/>;
}
function LegacyNotesEditor({
  change,
  onSaved,
  disabled,
}: {
  change: ApiChange;
  onSaved: (updated: ApiChange) => void;
  disabled?: boolean;
}) {
  const [draft, setText] = useState<string | null>(null);
  const text = draft ?? change.notes ?? "";
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [statusMessage, setStatusMessage] = useState("");
  const [reviewer, setReviewer] = useViewState("reviewer.name", "");

  const reviewerChanged =
    reviewer.trim() !== "" && reviewer.trim() !== (change.reviewedBy ?? "");
  const unchanged = text === (change.notes ?? "") && !reviewerChanged;

  const isNearLimit = text.length >= WARNING_THRESHOLD;
  const isAtLimit = text.length >= MAX_NOTES;

  async function save() {
    setSaving(true);
    setError("");
    setStatusMessage("");
    try {
      const updated = await updateNotes(change.id, text, reviewer.trim());
      onSaved(updated);
      setText(null);
      setStatusMessage(text.trim() === "" ? "Notes cleared" : "Notes saved");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Notes could not be saved");
    } finally {
      setSaving(false);
    }
  }

  function clearNote() {
    setText("");
    setStatusMessage("");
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
        onChange={(e) => {
          setText(e.target.value);
          setStatusMessage("");
        }}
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
        {isNearLimit && (
          <span
            role="status"
            aria-live="polite"
            className={`char-warning ${isAtLimit ? "limit-reached" : ""}`}
          >
            {isAtLimit
              ? "Character limit reached (4,000 max)"
              : "Approaching character limit"}
          </span>
        )}
        <div className="notes-actions">
          {text.length > 0 && (
            <button
              type="button"
              className="clear-button"
              onClick={clearNote}
              disabled={disabled || saving}
              aria-label="Clear note"
            >
              Clear note
            </button>
          )}
          <button
            className="push"
            onClick={() => void save()}
            disabled={disabled || saving || unchanged}
            aria-label="Save notes"
          >
            {saving ? "Saving…" : "Save notes"}
          </button>
        </div>
      </div>
      {statusMessage && (
        <p role="status" aria-live="polite" className="notice success">
          {statusMessage}
        </p>
      )}
      {error && (
        <p role="alert" className="notice error">
          {error}
        </p>
      )}
      {disabled && (
        <p className="footnote">Notes editing is disabled.</p>
      )}
    </div>
  );
}
