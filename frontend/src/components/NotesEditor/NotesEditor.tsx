import { useEffect, useRef, useState } from "react";
import type { ApiChange } from "../../api/types";
import { updateNotes } from "../../api/client";
import { date } from "../../format";
import "./NotesEditor.css";
import { useViewState } from "../../viewState";
import { portalSession } from "../../portalSession";
import PortalNotes from "../../PortalNotes";

const MAX_NOTES = 4000;
const WARNING_THRESHOLD = 3600;

export interface NotesEditorProps {
  change: ApiChange;
  onSaved: (updated: ApiChange) => void;
  disabled?: boolean;
  isModal?: boolean;
  onClose?: () => void;
}

export default function NotesEditor(props: NotesEditorProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const triggerRef = useRef<HTMLElement | null>(
    typeof document !== "undefined" && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null
  );

  useEffect(() => {
    if (!props.isModal) return;
    const dialog = dialogRef.current;
    const trigger = triggerRef.current;
    if (dialog && typeof dialog.showModal === "function") {
      try {
        dialog.showModal();
      } catch {
        dialog.setAttribute("open", "");
      }
    }
    const closeBtn = dialog?.querySelector<HTMLElement>("button.close");
    closeBtn?.focus();

    return () => {
      if (dialog && typeof dialog.close === "function") {
        try {
          dialog.close();
        } catch {
          dialog.removeAttribute("open");
        }
      }
      trigger?.focus();
    };
  }, [props.isModal]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLDialogElement>) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      props.onClose?.();
      return;
    }
    if (e.key === "Tab") {
      const dialog = dialogRef.current;
      if (!dialog) return;
      const focusable = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )
      );
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];

      if (e.shiftKey) {
        if (document.activeElement === first) {
          e.preventDefault();
          last.focus();
        }
      } else {
        if (document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    }
  };

  const content = portalSession() ? (
    <PortalNotes change={props.change} />
  ) : (
    <LegacyNotesEditor {...props} />
  );

  if (props.isModal) {
    return (
      <dialog
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-label="Investigation notes"
        className="panel modal notes-editor-modal"
        onKeyDown={handleKeyDown}
        onCancel={(e) => {
          e.preventDefault();
          props.onClose?.();
        }}
      >
        <button
          className="close"
          aria-label="Close notes editor"
          onClick={props.onClose}
        >
          ×
        </button>
        {content}
      </dialog>
    );
  }

  return content;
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
